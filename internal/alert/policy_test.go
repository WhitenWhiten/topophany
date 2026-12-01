package alert

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestRecurringMaintenanceSuppressesNewEvents(t *testing.T) {
	window := RecurringWindow{Start: "23:00", End: "01:00", Weekdays: []string{"mon"}}
	schedule, err := compileWindow(window)
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)
	want := monday.Add(90 * time.Minute)
	for _, now := range []time.Time{monday, monday.Add(time.Hour)} {
		if got := schedule.deadline(now); got != want {
			t.Fatalf("overnight maintenance deadline = %s, want %s", got, want)
		}
	}
	if !schedule.deadline(want).IsZero() || !schedule.deadline(monday.AddDate(0, 0, 1)).IsZero() {
		t.Fatal("window includes time outside its weekday or close boundary")
	}
	n := &Notifier{Instance: "local"}
	defer n.Close()
	n.Configure(Config{Webhooks: []Webhook{{ID: "ops", MaintenanceMode: "suppress", Recurring: []RecurringWindow{window}}}})
	n.Observe(model.Snapshot{GeneratedAt: monday, Observers: []model.ObserverState{{ID: "home", Health: "unknown"}}}, nil, true)
	n.mu.Lock()
	queued := len(n.queues["ops"].Waiting)
	n.mu.Unlock()
	if queued != 0 {
		t.Fatal("suppressed notification entered the delivery queue")
	}
}

func TestStandbyTakesOverAfterContinuousPrimaryFailure(t *testing.T) {
	now := time.Now().UTC()
	h := &hook{Webhook: Webhook{ID: "ops", Format: "json", URL: "https://example.invalid", PrimaryInstance: "primary", Failover: &FailoverPolicy{StandbyInstance: "secondary", AfterSeconds: 10, PrimaryHealthURL: "https://primary.example/healthz"}}, wake: make(chan struct{}, 1)}
	q := &queue{}
	n := &Notifier{Instance: "secondary", hooks: map[string]*hook{"ops": h}, queues: map[string]*queue{"ops": q}}
	if err := validateFailover(h.Webhook); err != nil {
		t.Fatal(err)
	}
	n.Observe(model.Snapshot{GeneratedAt: now, Observers: []model.ObserverState{{ID: "home", Health: "unknown"}}}, nil, true)
	if len(q.Waiting) != 0 || len(h.shadow.Waiting) != 1 {
		t.Fatal("standby wrote to the delivery queue before takeover")
	}
	n.primaryHealth(h, now, false)
	n.primaryHealth(h, now.Add(9*time.Second), false)
	if n.sender(h) {
		t.Fatal("standby took over before the delay")
	}
	n.primaryHealth(h, now.Add(10*time.Second), false)
	if !n.sender(h) || len(q.Waiting) != 1 || q.Waiting[0].Event.Kind != "observer.silent" {
		t.Fatal("standby did not assume delivery of buffered events")
	}
	n.primaryHealth(h, now.Add(11*time.Second), true)
	if n.sender(h) {
		t.Fatal("standby did not release delivery after the primary recovered")
	}
}

func TestQuietDeadlineAndServiceMembership(t *testing.T) {
	now := time.Now()
	c := model.Config{Services: []model.Service{{ID: "web"}, {ID: "db"}}, Checks: []model.Check{{ID: "http", Service: "web"}, {ID: "sql", Service: "db"}}}
	w := Webhook{ID: "ops", Format: "json", URL: "https://example.invalid", Services: []string{"web"}, Windows: []QuietWindow{{Start: now.Add(-time.Minute), End: now.Add(time.Minute)}}}
	if err := Validate(Config{Schema: 1, Webhooks: []Webhook{w}}, c); err != nil {
		t.Fatal(err)
	}
	w = BindServices(Config{Webhooks: []Webhook{w}}, c).Webhooks[0]
	if w.quietDeadline(now).IsZero() || !w.quietDeadline(now.Add(2*time.Minute)).IsZero() {
		t.Fatal("maintenance boundary")
	}
	for _, id := range []string{"http", "sql"} {
		event := Event{Kind: "incident.opened", Incident: &model.IncidentRecord{Checks: []string{id}}}
		if w.wantsEvent(event) != (id == "http") {
			t.Fatal("service routing", id)
		}
	}
	if w.wantsEvent(Event{Kind: "observer.silent"}) {
		t.Fatal("service route accepted unrelated observer event")
	}
	w.Windows = append(w.Windows, w.Windows[0])
	if Validate(Config{Schema: 1, Webhooks: []Webhook{w}}, c) == nil {
		t.Fatal("overlap accepted")
	}
}

func TestSeverityAndApplicationRoutesIncludeExplicitObserverEvents(t *testing.T) {
	c := model.Config{
		Applications: []model.Application{{ID: "online"}}, Nodes: []model.Node{{ID: "node", Group: "east"}},
		Services: []model.Service{{ID: "shop", Node: "node", Application: "online", Environment: "production"}},
		Checks:   []model.Check{{ID: "shop-http", Service: "shop"}},
	}
	w := Webhook{ID: "ops", URL: "https://example.invalid", Format: "json", Services: []string{"shop"}, Applications: []string{"online"}, Environments: []string{"production"}, NodeGroups: []string{"east"}, Severities: []string{"warning"}, Events: []string{"incidents", "observers"}, SkipUnconfirmed: true}
	a := Config{Schema: 1, Webhooks: []Webhook{w}}
	if err := Validate(a, c); err != nil {
		t.Fatal(err)
	}
	w = BindServices(a, c).Webhooks[0]
	e := Event{Kind: "incident.opened", Incident: &model.IncidentRecord{Scope: "home/asset/node/policy", Checks: []string{"shop-http"}}}
	if !w.wantsEvent(e) || !w.wantsEvent(Event{Kind: "observer.silent"}) {
		t.Fatal("warning or explicitly subscribed observer event was lost")
	}
	e.Kind, e.Incident.Ended = "incident.closed", "unconfirmed"
	if w.wantsEvent(e) {
		t.Fatal("unconfirmed close escaped filtering")
	}
	e.Kind, e.Incident.Scope = "incident.opened", "home/asset/node"
	if w.wantsEvent(e) {
		t.Fatal("critical outage matched warning-only destination")
	}
}
func TestStandbyPromotionAndQuietDelivery(t *testing.T) {
	sent := make(chan struct{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") == "" {
			t.Error("missing event key")
		}
		sent <- struct{}{}
		w.WriteHeader(204)
	}))
	defer server.Close()
	n := &Notifier{Instance: "secondary", queues: map[string]*queue{"ops": {Waiting: []queued{{Queued: time.Now(), Event: Event{Kind: "incident.opened", At: time.Now()}, Observer: "home"}}}}}
	defer n.Close()
	w := Webhook{ID: "ops", Format: "json", URL: server.URL, PrimaryInstance: "primary"}
	n.Configure(Config{Schema: 1, Webhooks: []Webhook{w}})
	select {
	case <-sent:
		t.Fatal("standby sent notification")
	case <-time.After(30 * time.Millisecond):
	}
	w.PrimaryInstance = "secondary"
	w.QuietUntil = time.Now().Add(100 * time.Millisecond)
	n.Configure(Config{Schema: 1, Webhooks: []Webhook{w}})
	select {
	case <-sent:
		t.Fatal("quiet notification sent early")
	case <-time.After(30 * time.Millisecond):
	}
	select {
	case <-sent:
	case <-time.After(2 * time.Second):
		t.Fatal("quiet notification did not resume")
	}
}
func TestEventKeysTrackEvidenceNotCollectorClock(t *testing.T) {
	e := Event{Kind: "incident.opened", At: time.Now(), Incident: &model.IncidentRecord{Scope: "home/path/main", Since: time.Now(), Checks: []string{"a", "b"}}}
	first := EventKey(e, "project")
	e.At = e.At.Add(time.Minute)
	e.Incident.Checks = []string{"b", "a"}
	if EventKey(e, "project") != first {
		t.Fatal("same evidence key changed")
	}
	e.Kind = "incident.closed"
	if EventKey(e, "project") == first {
		t.Fatal("open and close collided")
	}
}
