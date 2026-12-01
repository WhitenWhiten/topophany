package api

import (
	"fmt"
	"net/http"
)

func (s *Server) readiness() string {
	switch {
	case s.Store != nil && !s.Store.Ready():
		return "storage_unavailable"
	case s.Ledger != nil && !s.Ledger.Durable():
		return "incident_ledger_unavailable"
	case s.AlertHealth != nil && !s.AlertHealth().QueueDurable:
		return "alert_queue_unavailable"
	}
	return ""
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	if code := s.readiness(); code != "" {
		writeError(w, http.StatusServiceUnavailable, code)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) metrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	ready := 0
	if s.readiness() == "" {
		ready = 1
	}
	fmt.Fprintf(w, "# TYPE topophany_collector_ready gauge\ntopophany_collector_ready %d\n", ready)
	fmt.Fprintf(w, "# TYPE topophany_auth_denied_total counter\ntopophany_auth_denied_total{status=\"401\"} %d\ntopophany_auth_denied_total{status=\"403\"} %d\n", s.unauthorized.Load(), s.forbidden.Load())
	if s.Store != nil {
		use := s.Store.Usage()
		fmt.Fprintf(w, "topophany_storage_state_bytes %d\ntopophany_storage_state_limit_bytes %d\ntopophany_storage_receipts %d\ntopophany_storage_receipt_limit %d\n", use.StateBytes, use.MaxStateBytes, use.Receipts, use.MaxReceipts)
	}
	if s.AlertHealth != nil {
		alerts := s.AlertHealth()
		fmt.Fprintf(w, "topophany_alerts_pending %d\ntopophany_alerts_failing_destinations %d\n", alerts.Pending, alerts.FailingDestinations)
	}
}
