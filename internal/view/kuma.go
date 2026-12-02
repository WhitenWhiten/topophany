package view

import (
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

// KumaMonitor presents the current upstream status and the last heartbeat of
// a selected public status-page monitor.
type KumaMonitor struct {
	Check, Name, Source string
	Status, Freshness   string
	LatencyMS           *int64
	HeartbeatAt         time.Time
}

func (v View) KumaMonitors() []KumaMonitor {
	sources := map[string]bool{}
	for _, src := range v.Snapshot.Topology.Sources {
		if src.Adapter == "uptime-kuma" {
			sources[src.ID] = true
		}
	}
	if len(sources) == 0 {
		return nil
	}
	reports := make(map[string]model.ExternalBindingView)
	for _, b := range v.Snapshot.External {
		if sources[b.Source] && b.ReportType == model.ReportTypeStatus {
			reports[b.Check] = b
		}
	}
	var monitors []KumaMonitor
	for _, check := range v.Snapshot.Topology.Checks {
		if b := check.External; b == nil || !sources[b.Source] || b.Report != model.ReportTypeStatus {
			continue
		}
		b := reports[check.ID]
		m := KumaMonitor{
			Check: check.ID, Name: check.Name, Source: check.External.Source,
			Status: "unknown", Freshness: b.Freshness, HeartbeatAt: b.SampledAt,
		}
		if m.Name == "" {
			m.Name = check.ID
		}
		switch {
		case m.Freshness == "":
			m.Freshness = "never"
		case externalUsable(v, b) && b.Report.Status != nil:
			m.Status = b.Report.Status.Status
			if b.Report.Status.UpstreamLatencyMS != nil {
				m.LatencyMS = new(*b.Report.Status.UpstreamLatencyMS)
			}
		case m.Freshness == "fresh":
			m.Freshness = "stale"
		}
		monitors = append(monitors, m)
	}
	return monitors
}
