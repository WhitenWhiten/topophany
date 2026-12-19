package outbox

import (
	"fmt"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func BenchmarkWorkerHeartbeat(b *testing.B) {
	now := time.Now().UTC()
	dest := &destination{}
	base := &model.Heartbeat{Observer: "home", Boot: "boot", SampledAt: now}
	for _, count := range []int{2, 8} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			d := &Delivery{reports: map[string]model.DeliveryStatus{}}
			ev := model.TransportEvent{At: now, Code: "connection_closed", Stage: "response", Attempts: 1, AddressAttempts: 1, DurationMS: 1234}
			for i := range count {
				id := fmt.Sprintf("%016x", i)
				d.reports[id] = model.DeliveryStatus{Collector: id, ReportedAt: now, LastAck: now, LastContact: now, Attempt: ev, LastFailure: ev, Code: "connection_closed"}
			}
			b.ReportAllocs()
			for b.Loop() {
				if len(d.beat(dest, base, now).Delivery) != count {
					b.Fatal("lost telemetry")
				}
			}
		})
	}
}
