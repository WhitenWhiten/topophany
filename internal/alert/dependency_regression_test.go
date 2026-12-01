package alert

import (
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestRegressionCandidateDependency(t *testing.T) {
	c := testkit.Config()
	for i, p := range c.Paths {
		if p.ID == "direct" {
			c.Paths[i].DependsOn = []string{"residential"}
		}
	}
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	var rows []model.Observation
	var sequence uint64
	for _, id := range []string{"home-http", "home-ssh", "primary-http", "backup-http", "cdn-http"} {
		for i := 1; i <= 3; i++ {
			sequence++
			rows = append(rows, testkit.Observation(c, id, sequence, now.Add(-time.Duration(4-i)*time.Second), "fail"))
		}
	}
	snap := engine.Build(c, "test", "", rows, nil, now)
	states := map[string]model.EntityState{}
	for _, p := range snap.Paths {
		states[p.ID] = p
	}
	if states["residential"].Health != "down" || !states["direct"].Affected {
		t.Fatalf("bad fixture: %#v", states)
	}
	book := ledger.New()
	changes, e := book.Observe(snap, now, true)
	if e != nil {
		t.Fatal(e)
	}
	snap.Ledger = book.Recent("", now)
	h := &hook{Webhook: Webhook{ID: "ops", Events: []string{"incidents"}, InhibitDependencies: true}, wake: make(chan struct{}, 1)}
	q := &queue{}
	n := &Notifier{hooks: map[string]*hook{"ops": h}, queues: map[string]*queue{"ops": q}}
	n.Observe(snap, changes, true)
	for _, item := range q.Waiting {
		if item.Event.Incident.Scope == "home/path/direct" {
			t.Errorf("parent residential=%s, dependent direct affected=%t, but queued %s", states["residential"].Health, states["direct"].Affected, item.Event.Incident.Scope)
		}
	}
}
func TestRegressionNativeCriticalSeverity(t *testing.T) {
	c := testkit.Config()
	c.Checks = []model.Check{{ID: "policy", Kind: "tcp", Observer: "home", Target: "127.0.0.1:8888", FailureThreshold: 1}}
	config.Defaults(&c)
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	snap := engine.Build(c, "test", "", []model.Observation{testkit.Observation(c, "policy", 1, now, "fail")}, nil, now)
	book := ledger.New()
	changes, e := book.Observe(snap, now, true)
	if e != nil || len(changes) != 1 {
		t.Fatal(e, changes)
	}
	if snap.Checks[0].Health != "down" {
		t.Fatal(snap.Checks[0])
	}
	critical := Webhook{Severities: []string{"critical"}}
	event := Event{Kind: "incident.opened", Observer: "home", Incident: &changes[0].Record}
	if !critical.wantsEvent(event) {
		t.Errorf("check=%s, health=%s, scope=%s, routed severity=%s", c.Checks[0].ID, snap.Checks[0].Health, event.Incident.Scope, event.severity())
	}
}

func TestDependencyFailureFromAnotherObserverDoesNotInhibit(t *testing.T) {
	snap, changes := failing(t)
	snap.Topology.Services[0].DependsOn = []string{"upstream"}
	snap.Topology.Services = append(snap.Topology.Services, model.Service{ID: "upstream"})
	snap.Topology.Checks = append(snap.Topology.Checks, model.Check{ID: "foreign-upstream", Kind: "tcp", Service: "upstream", Observer: "cloud"})
	snap.Checks = append(snap.Checks, model.CheckState{ID: "foreign-upstream", Health: "down", Freshness: "fresh"})
	q := &queue{}
	h := &hook{Webhook: Webhook{ID: "ops", Events: []string{"incidents"}, InhibitDependencies: true}, wake: make(chan struct{}, 1)}
	n := &Notifier{hooks: map[string]*hook{"ops": h}, queues: map[string]*queue{"ops": q}}
	n.Observe(snap, changes, true)
	if len(q.Waiting) != 1 || len(q.Inhibited) != 0 {
		t.Fatalf("foreign observer inhibited local outage: %+v", q)
	}
}
