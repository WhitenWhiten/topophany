package alert

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/report"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestRegressionGroupExplicitResourceNode(t *testing.T) {
	c := testkit.Config()
	c.Checks = nil
	resource := model.ExternalBinding{Node: "dmit", Report: model.ReportTypeResource, Object: "asset", MaxAgeSeconds: 300, Assertions: &model.ResourceAssertions{CPUPercentMax: new(80.0)}}
	for _, observer := range []string{"home", "cloud"} {
		sourceID := "panel-" + observer
		c.Sources = append(c.Sources, model.Source{ID: sourceID, Adapter: "komari", Observer: observer, Target: "https://example.invalid", IntervalSeconds: 30, TimeoutSeconds: 5, StaleSeconds: 90, MaxPages: 1, MaxObjects: 5, MaxResponseBytes: 1 << 20, MaxReportBytes: 16 << 10})
		binding := resource
		binding.Source = sourceID
		c.Checks = append(c.Checks, model.Check{ID: "res-" + observer, Kind: "external", Observer: observer, External: &binding})
	}
	for i, node := range c.Nodes {
		if node.ID == "dmit" {
			c.Nodes[i].ResourceChecks = []string{"res-home", "res-cloud"}
		}
	}
	config.Defaults(&c)
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	external := model.NewExternalState()
	sample := model.ExternalReport{ReportMeta: model.ReportMeta{Schema: model.ReportSchema, Object: "asset", SampleID: "sample-1", ObservedAt: now, TimeBasis: model.TimeBasisUpstreamSample}, Resource: &model.ResourceReport{CPU: &model.CPUReport{Percent: new(95.0)}}}
	normalized, err := report.Normalize(sample, 16<<10)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range c.Checks {
		sourceID := check.External.Source
		external.Sources[sourceID] = report.MergeSource(model.SourceState{}, sourceID, now, true, "", 1)
		state, _ := report.MergeBinding(check.ID, config.Contract(c, check), *check.External, model.BindingState{}, normalized, now)
		external.Bindings[check.ID] = state
	}
	snap := engine.NewPlan(c).PrepareExternal(nil, nil, nil, external).Build("replica", "", now)
	book := ledger.New()
	changes, err := book.Observe(snap, now, true)
	if err != nil || len(changes) != 2 {
		t.Fatal("expected two source incidents", changes, err)
	}
	snap.Ledger = book.Recent("", now)
	h := &hook{Webhook: Webhook{ID: "ops", Events: []string{"incidents"}, GroupByTarget: true}, wake: make(chan struct{}, 1)}
	q := &queue{}
	n := &Notifier{hooks: map[string]*hook{"ops": h}, queues: map[string]*queue{"ops": q}}
	n.Observe(snap, changes, true)
	if len(q.Waiting) != 1 || q.Waiting[0].Event.TargetGroup != "node/dmit/warning" {
		t.Errorf("two observers, one declared node and severity: queued events=%+v", q.Waiting)
	}
}

func TestRegressionFailbackWithPending(t *testing.T) {
	snap, changes := failing(t)
	firstAttempt := make(chan struct{})
	release := make(chan struct{})
	delivered := make(chan string, 4)
	var attemptOnce, releaseOnce sync.Once
	var primaryUp atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			if !primaryUp.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case "/notify":
			if !primaryUp.Load() {
				attemptOnce.Do(func() { close(firstAttempt) })
				select {
				case <-release:
				case <-r.Context().Done():
				}
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			select {
			case delivered <- func() string {
				var event struct {
					Kind string `json:"event"`
				}
				_ = json.NewDecoder(r.Body).Decode(&event)
				return event.Kind
			}():
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer target.Close()
	releaseAttempt := func() { releaseOnce.Do(func() { close(release) }) }
	n := &Notifier{Path: filepath.Join(t.TempDir(), "queue.json"), Project: "demo", Instance: "west", Backoff: func(int) time.Duration { return 20 * time.Millisecond }}
	n.Configure(Config{Schema: 1, Webhooks: []Webhook{{ID: "ops", Format: "json", URL: target.URL + "/notify", Events: []string{"incidents"}, PrimaryInstance: "east", Failover: &FailoverPolicy{StandbyInstance: "west", PrimaryHealthURL: target.URL + "/healthz", AfterSeconds: 10}}}})
	defer n.Close()
	defer releaseAttempt()
	n.mu.Lock()
	h := n.hooks["ops"]
	n.mu.Unlock()
	now := time.Now()
	n.primaryHealth(h, now, false)
	n.primaryHealth(h, now.Add(11*time.Second), false)
	n.Observe(snap, changes, true)
	select {
	case <-firstAttempt:
	case <-time.After(2 * time.Second):
		t.Fatal("standby never attempted its queued opening")
	}
	closed := changes[0].Record
	snap.GeneratedAt = snap.GeneratedAt.Add(time.Second)
	closed.State, closed.Ended, closed.Closed = "closed", "recovered", snap.GeneratedAt
	n.Observe(snap, []ledger.Change{{Kind: "closed", Record: closed}}, true)
	primaryUp.Store(true)
	n.primaryHealth(h, now.Add(12*time.Second), true)
	n.mu.Lock()
	state := n.statusLocked(now.Add(13 * time.Second)).Webhooks[0]
	n.mu.Unlock()
	if state.Mode != "draining" || state.Pending != 2 {
		t.Fatalf("handoff status: %+v", state)
	}
	persisted, err := ReadStatus(n.Path)
	if err != nil || len(persisted.Webhooks) != 1 || persisted.Webhooks[0].Mode != "draining" {
		t.Fatalf("persisted status: %+v %v", persisted, err)
	}
	releaseAttempt()
	for _, expected := range []string{"incident.opened", "incident.closed"} {
		select {
		case kind := <-delivered:
			if kind != expected {
				t.Fatalf("delivery order %s, want %s", kind, expected)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("handoff failed to drain %s", expected)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		n.mu.Lock()
		state = n.statusLocked(time.Now()).Webhooks[0]
		n.mu.Unlock()
		if state.Pending == 0 && state.Sent == 2 && state.Mode == "standby" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("drain did not settle to standby: %+v", state)
}

func TestStandbyRestartDrainsDurableIncidentPair(t *testing.T) {
	snap, changes := failing(t)
	opened := changes[0].Record
	closed := opened
	closed.State = "closed"
	closed.Ended = "recovered"
	closed.Closed = snap.GeneratedAt.Add(time.Second)
	path := filepath.Join(t.TempDir(), "queue.json")
	pending := &Notifier{Path: path, queues: map[string]*queue{"ops": {Waiting: []queued{
		{Queued: time.Now(), Observer: "home", Event: Event{Kind: "incident.opened", At: opened.Opened, Incident: &opened}},
		{Queued: time.Now(), Observer: "home", Event: Event{Kind: "incident.closed", At: closed.Closed, Incident: &closed}},
	}}}}
	pending.save()
	got := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/notify" {
			var e Event
			if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
				t.Error(err)
			}
			got <- e.Kind
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	n := &Notifier{Path: path, Instance: "west"}
	if err := n.Load(); err != nil {
		t.Fatal(err)
	}
	n.Configure(Config{Schema: 1, Webhooks: []Webhook{{ID: "ops", URL: server.URL + "/notify", Format: "json", Events: []string{"incidents"}, PrimaryInstance: "east", Failover: &FailoverPolicy{StandbyInstance: "west", PrimaryHealthURL: server.URL + "/healthz", AfterSeconds: 10}}}})
	defer n.Close()
	for _, expected := range []string{"incident.opened", "incident.closed"} {
		select {
		case kind := <-got:
			if kind != expected {
				t.Fatalf("persisted order %s, want %s", kind, expected)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("standby lost persisted %s", expected)
		}
	}
}
