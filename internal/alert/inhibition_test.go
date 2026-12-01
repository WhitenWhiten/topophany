package alert

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestDependentIncidentWaitsBehindFreshSameObserverFailure(t *testing.T) {
	snap, changes := failing(t)
	dependent := changes[0].Record
	snap.Topology.Services[0].DependsOn = []string{"backend"}
	snap.Topology.Services = append(snap.Topology.Services, model.Service{ID: "backend"})
	snap.Topology.Checks = append(snap.Topology.Checks, model.Check{ID: "backend", Service: "backend", Observer: "home"})
	snap.Checks = append(snap.Checks, model.CheckState{ID: "backend", Health: "down", Freshness: "fresh"})
	snap.Ledger = []model.IncidentRecord{dependent}
	h := &hook{Webhook: Webhook{ID: "ops", Events: []string{"incidents"}, InhibitDependencies: true}, wake: make(chan struct{}, 1)}
	q := &queue{}
	path := filepath.Join(t.TempDir(), "alerts.json")
	n := &Notifier{Path: path, hooks: map[string]*hook{h.ID: h}, queues: map[string]*queue{h.ID: q}}
	n.Observe(snap, changes, true)
	if len(q.Waiting) != 0 || len(q.Inhibited) != 1 {
		t.Fatal("dependent alert escaped the down upstream service")
	}
	n = &Notifier{Path: path, hooks: n.hooks}
	if err := n.Load(); err != nil {
		t.Fatal(err)
	}
	q = n.queues[h.ID]
	snap.GeneratedAt = snap.GeneratedAt.Add(time.Second)
	snap.Checks[len(snap.Checks)-1].Health = "up"
	// The downstream evidence has lapsed. It cannot become a new outage
	// notification solely because the upstream service is healthy again.
	fresh := snap.Incidents
	snap.Incidents = nil
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 0 || len(q.Inhibited) != 1 {
		t.Fatal("released a dependent incident without fresh evidence")
	}
	snap.Incidents = fresh
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 1 || len(q.Inhibited) != 0 || q.Waiting[0].Event.Incident.ID != dependent.ID {
		t.Fatal("fresh dependent incident was not released after dependency recovered")
	}
}
