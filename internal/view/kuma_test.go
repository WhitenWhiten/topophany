package view

import (
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestKumaMonitorsAgeStatusWithoutChangingHeartbeatTime(t *testing.T) {
	at := time.Date(2026, time.December, 1, 15, 0, 0, 0, time.UTC)
	check := model.Check{ID: "page.42.status", Name: "Web", External: &model.ExternalBinding{
		Source: "page", Object: "42", Report: model.ReportTypeStatus,
	}}
	v := View{Now: at, Snapshot: model.Snapshot{
		GeneratedAt: at,
		Topology:    model.Config{Sources: []model.Source{{ID: "page", Adapter: "uptime-kuma"}}, Checks: []model.Check{check}},
		External: []model.ExternalBindingView{{
			Check: check.ID, Source: "page", ReportType: model.ReportTypeStatus,
			Freshness: "fresh", SampledAt: at, ValidUntil: at.Add(5 * time.Second),
			Report: &model.ExternalReport{Status: &model.StatusReport{Status: "down", UpstreamLatencyMS: new(int64(0))}},
		}},
	}}
	monitors := v.KumaMonitors()
	if len(monitors) != 1 || monitors[0].Status != "down" || monitors[0].Freshness != "fresh" ||
		monitors[0].LatencyMS == nil || *monitors[0].LatencyMS != 0 || !monitors[0].HeartbeatAt.Equal(at) {
		t.Fatalf("unexpected reported status: %+v", monitors)
	}
	v.Now = at.Add(5 * time.Second)
	monitors = v.KumaMonitors()
	if len(monitors) != 1 || monitors[0].Status != "unknown" || monitors[0].Freshness != "stale" ||
		monitors[0].LatencyMS != nil || !monitors[0].HeartbeatAt.Equal(at) {
		t.Fatalf("expired heartbeat surfaced as current: %+v", monitors)
	}
	v.Snapshot.External = nil
	monitors = v.KumaMonitors()
	if len(monitors) != 1 || monitors[0].Status != "unknown" || monitors[0].Freshness != "never" || !monitors[0].HeartbeatAt.IsZero() {
		t.Fatalf("missing heartbeat surfaced as current: %+v", monitors)
	}
}
