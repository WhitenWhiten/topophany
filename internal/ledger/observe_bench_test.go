package ledger

import (
	"fmt"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func BenchmarkLedgerTick(b *testing.B) {
	now := time.Now().UTC()
	snap := model.Snapshot{}
	for i := range 512 {
		snap.Checks = append(snap.Checks, model.CheckState{ID: fmt.Sprintf("c%d", i), Freshness: "fresh", Health: "up"})
	}
	for _, mode := range []string{"healthy", "ongoing", "recovering"} {
		b.Run(mode, func(b *testing.B) {
			l := New()
			s := snap
			s.Checks = append([]model.CheckState(nil), snap.Checks...)
			if mode != "healthy" {
				s.Incidents = []model.Incident{{ID: "problem", Scope: "home/check", Checks: []string{"c0"}, Since: now}}
			}
			if _, err := l.Observe(s, now, true); err != nil {
				b.Fatal(err)
			}
			if mode == "recovering" {
				s.Incidents = nil
				s.Checks[0].Health = "degraded"
				s.Checks[0].Last = &model.Observation{Outcome: "ok"}
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := l.Observe(s, now, true); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
