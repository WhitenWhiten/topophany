package alert

import (
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
)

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
