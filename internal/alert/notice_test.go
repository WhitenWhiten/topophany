package alert

import (
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestEscalationRequiresFreshFailureAndPairsClosures(t *testing.T) {
	snap, changes := failing(t)
	open := changes[0].Record
	open.Opened = snap.GeneratedAt
	changes[0].Record = open
	fresh := snap.Incidents
	start := snap.GeneratedAt
	snap.Ledger = []model.IncidentRecord{open}
	h := &hook{Webhook: Webhook{ID: "tier-two", Events: []string{"incidents"}, EscalationSeconds: 30}, wake: make(chan struct{}, 1)}
	q := &queue{}
	n := &Notifier{hooks: map[string]*hook{h.ID: h}, queues: map[string]*queue{h.ID: q}}
	n.Observe(snap, changes, true)
	if len(q.Waiting) != 0 {
		t.Fatal("notified on first open")
	}
	closeAt := func(seconds int) {
		snap.GeneratedAt = start.Add(time.Duration(seconds) * time.Second)
		snap.Ledger, snap.Incidents = nil, nil
		closed := open
		closed.State, closed.Ended, closed.Closed = "closed", "recovered", snap.GeneratedAt
		n.Observe(snap, []ledger.Change{{Kind: "closed", Record: closed}}, true)
	}
	closeAt(20)
	if len(q.Waiting) != 0 {
		t.Fatal("queued a closure for an incident that resolved before escalation")
	}
	snap.GeneratedAt = start.Add(21 * time.Second)
	open.Opened = snap.GeneratedAt
	snap.Ledger, snap.Incidents = []model.IncidentRecord{open}, fresh
	n.Observe(snap, []ledger.Change{{Kind: "opened", Record: open}}, true)
	snap.GeneratedAt, snap.Incidents = open.Opened.Add(30*time.Second), nil
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 0 {
		t.Fatal("escalated stale evidence")
	}
	snap.Incidents = fresh
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 1 || q.Waiting[0].Event.Kind != "incident.opened" {
		t.Fatal("did not escalate a confirmed persistent incident")
	}
	q.Waiting = nil
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 0 {
		t.Fatal("queued a duplicate escalation")
	}
	closeAt(52)
	if len(q.Waiting) != 1 || q.Waiting[0].Event.Kind != "incident.closed" {
		t.Fatal("did not send a paired closure")
	}
}

func TestNotificationRepeatsFreshFailureAndCoalescesQuickFlaps(t *testing.T) {
	snap, changes := failing(t)
	open := changes[0].Record
	start := snap.GeneratedAt
	active := snap.Incidents
	snap.Ledger = []model.IncidentRecord{open}
	h := &hook{Webhook: Webhook{ID: "ops", Events: []string{"incidents"}, RepeatSeconds: 30, FlapSeconds: 10}, wake: make(chan struct{}, 1)}
	q := &queue{}
	n := &Notifier{hooks: map[string]*hook{h.ID: h}, queues: map[string]*queue{h.ID: q}}
	n.Observe(snap, changes, true)
	if len(q.Waiting) != 1 {
		t.Fatal("missing initial open")
	}
	q.Waiting = nil
	snap.GeneratedAt = start.Add(30 * time.Second)
	snap.Incidents = nil
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 0 {
		t.Fatal("reminder emitted on lapsed evidence")
	}
	snap.Incidents = active
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 1 || q.Waiting[0].Event.Kind != "incident.repeated" {
		t.Fatal("missing fresh reminder")
	}
	q.Waiting = nil

	closeAt := func(seconds int) {
		snap.GeneratedAt = start.Add(time.Duration(seconds) * time.Second)
		snap.Ledger, snap.Incidents = nil, nil
		closed := open
		closed.Closed, closed.State, closed.Ended = snap.GeneratedAt, "closed", "recovered"
		n.Observe(snap, []ledger.Change{{Kind: "closed", Record: closed}}, true)
	}
	openAt := func(seconds int) {
		snap.GeneratedAt = start.Add(time.Duration(seconds) * time.Second)
		open.Opened = snap.GeneratedAt
		snap.Ledger, snap.Incidents = []model.IncidentRecord{open}, active
		n.Observe(snap, []ledger.Change{{Kind: "opened", Record: open}}, true)
	}
	closeAt(31)
	if len(q.Waiting) != 1 || q.Waiting[0].Event.Kind != "incident.closed" {
		t.Fatal("lost closure for a notified incident")
	}
	q.Waiting = nil
	openAt(34)
	closeAt(36)
	if len(q.Waiting) != 0 {
		t.Fatal("brief reopen emitted an unpaired notification")
	}
	openAt(38)
	snap.GeneratedAt = start.Add(41 * time.Second)
	n.Observe(snap, nil, true)
	if len(q.Waiting) != 1 || q.Waiting[0].Event.Kind != "incident.opened" {
		t.Fatal("sustained reopen was lost after the cooldown")
	}
}
