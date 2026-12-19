package outbox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestEnrichedDeliveryTelemetryKeepsHeartbeatBudget(t *testing.T) {
	now := time.Now().UTC()
	event := model.TransportEvent{At: now, Stage: "ack", Code: "ack_identity_mismatch", HTTPStatus: 202, DurationMS: 120000, Attempts: 16, AddressAttempts: 8, RetryOutcome: "failed", PreviousCode: "connection_closed", PreviousStage: "response", ConnectionKnown: true, ConnectionReused: true}
	d := &Delivery{Now: func() time.Time { return now }, reports: map[string]model.DeliveryStatus{}}
	for i := range 8 {
		rid := fmt.Sprintf("%016x", i)
		d.reports[rid] = model.DeliveryStatus{Collector: rid, ReportedAt: now, LastAck: now, LastContact: now, RetryAt: now.Add(time.Minute), Code: "ack_identity_mismatch", Stage: "ack", HTTPStatus: 202, PendingRecords: 1000000, PendingBytes: 1 << 40, QuarantineBytes: 1 << 40, QuarantinedSamples: 1000000, Attempt: event, LastFailure: event}
	}
	beat := d.beat(&destination{}, &model.Heartbeat{Observer: "home", Boot: "boot", SampledAt: now}, now)
	raw, err := json.Marshal(beat)
	if err != nil || len(raw) > model.MaxHeartbeatBytes || len(beat.Delivery) != 8 || !model.ValidDelivery(beat.Delivery, now) {
		t.Fatal(len(raw), beat, err)
	}
}

func TestBacklogReservesFullHeartbeatBudget(t *testing.T) {
	now := time.Now().UTC()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b model.Batch
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if r.ContentLength > 1<<20 || b.Heartbeat == nil {
			t.Errorf("upload bytes=%d heartbeat=%v", r.ContentLength, b.Heartbeat != nil)
		}
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]any{"project": b.Project, "revision": b.Revision, "accepted": len(b.Observations)})
	}))
	defer srv.Close()
	b := makeBatch(1)
	d, err := NewDelivery(client.Profile{Project: b.Project, Servers: []client.Endpoint{{URL: srv.URL, Token: workerToken}}}, b.Revision)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.reports = map[string]model.DeliveryStatus{}
	for i := range 8 {
		id := fmt.Sprintf("%016x", i)
		if i == 0 {
			id = d.Recipients()[0]
		}
		event := model.TransportEvent{At: now, Code: "connection_closed", Stage: "response", Attempts: 1, AddressAttempts: 1, DurationMS: 1234}
		d.reports[id] = model.DeliveryStatus{Collector: id, ReportedAt: now, LastAck: now, LastContact: now, Attempt: event, LastFailure: event, Code: "connection_closed"}
	}
	q, err := Open(t.TempDir(), b.Project, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	// The combined observations leave 4.5 KiB, enough for a small heartbeat
	// but less than a worker reporting diagnostics for eight destinations.
	for i := range 2 {
		part := makeBatch(uint64(i + 1))
		part.Observations[0].Detail = strings.Repeat("x", 520000)
		if i == 1 {
			b.Observations = append(b.Observations, part.Observations...)
			raw, _ := json.Marshal(b)
			part.Observations[0].Detail += strings.Repeat("x", (1<<20)-4608-len(raw))
		}
		if err := q.Add(part, d.Recipients()); err != nil {
			t.Fatal(err)
		}
		b = part
	}
	for range 2 {
		hb := &model.Heartbeat{Observer: "home", Boot: "boot", SampledAt: now}
		if r := d.Tick(t.Context(), q, hb)[0]; r.Error != "" || r.Accepted != 1 {
			t.Fatal(r)
		}
		now = now.Add(time.Second)
	}
}
