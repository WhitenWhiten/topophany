package alert

import (
	"slices"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestSameDeclaredTargetGroupsObservationsUntilLastClosure(t *testing.T) {
	snap, changes := failing(t)
	h := &hook{Webhook: Webhook{ID: "ops", GroupByTarget: true, Events: []string{"incidents"}}, wake: make(chan struct{}, 1)}
	q := &queue{}
	n := &Notifier{hooks: map[string]*hook{h.ID: h}, queues: map[string]*queue{h.ID: q}}
	home := changes[0].Record
	cloud := home
	cloud.ID, cloud.Scope, cloud.Checks = "cloud-observation", "cloud/path/contrast", []string{"cloud-http"}
	snap.Ledger = []model.IncidentRecord{home, cloud}
	n.Observe(snap, append(changes, ledger.Change{Kind: "opened", Record: cloud}), true)
	if len(q.Waiting) != 1 || q.Waiting[0].Event.TargetGroup != "node/dmit/critical" || !slices.Equal(q.Waiting[0].Event.Observers, []string{"cloud", "home"}) {
		t.Fatalf("same target was not grouped: %+v", q.Waiting)
	}
	snap.GeneratedAt = snap.GeneratedAt.Add(time.Second)
	snap.Ledger = []model.IncidentRecord{cloud}
	home.State, home.Ended, home.Closed = "closed", "recovered", snap.GeneratedAt
	n.Observe(snap, []ledger.Change{{Kind: "closed", Record: home}}, true)
	if len(q.Waiting) != 1 {
		t.Fatal("one observer closed the still-active group")
	}
	snap.Ledger = nil
	cloud.State, cloud.Ended, cloud.Closed = "closed", "recovered", snap.GeneratedAt
	n.Observe(snap, []ledger.Change{{Kind: "closed", Record: cloud}}, true)
	if len(q.Waiting) != 2 || q.Waiting[1].Event.Kind != "incident.closed" || q.Waiting[1].Event.TargetGroup != q.Waiting[0].Event.TargetGroup {
		t.Fatalf("last closure did not close the same group: %+v", q.Waiting)
	}
}
