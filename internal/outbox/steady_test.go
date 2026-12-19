package outbox

import (
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func BenchmarkIdleDeliveryRound(b *testing.B) {
	d, err := NewDelivery(client.Profile{Project: "lab", Servers: []client.Endpoint{{URL: "http://127.0.0.1:1234", Token: workerToken}}}, "rev")
	if err != nil {
		b.Fatal(err)
	}
	defer d.Close()
	now := time.Now().UTC()
	d.Now = func() time.Time { return now }
	q := &Queue{}
	ctx := b.Context()
	hb := &model.Heartbeat{Observer: "home", Boot: "worker", SampledAt: now}
	d.SetHeartbeatInterval(15 * time.Second)
	d.keptBeat(&d.destinations[0], "rev", hb)
	beat := func() *model.Heartbeat { return hb }
	report := func(r Result) {}
	d.drain(ctx, q, 0, beat, report)
	b.ReportAllocs()
	for b.Loop() {
		d.drain(ctx, q, 0, beat, report)
	}
}
