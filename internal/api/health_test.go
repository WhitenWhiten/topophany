package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestReadinessAndCollectorMetrics(t *testing.T) {
	s, _, _ := fixture(t)
	durable := true
	s.AlertHealth = func() model.AlertHealth { return model.AlertHealth{QueueDurable: durable, Pending: 7} }
	s.ExposeMetrics = true
	h := s.Handler()
	get := func(path string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Code, w.Body.String()
	}
	if status, _ := get("/healthz"); status != 200 {
		t.Fatal("healthy collector refused readiness", status)
	}
	durable = false
	if status, body := get("/healthz"); status != 503 || !strings.Contains(body, "alert_queue_unavailable") {
		t.Fatal("readiness did not catch queue failure", status, body)
	}
	if status, _ := get("/v1/config"); status != 401 {
		t.Fatal("configuration accepted an anonymous request", status)
	}
	if status, body := get("/metrics"); status != 200 || !strings.Contains(body, "topophany_auth_denied_total{status=\"401\"} 1") || !strings.Contains(body, "topophany_alerts_pending 7") || !strings.Contains(body, "topophany_collector_ready 0") {
		t.Fatal("metrics missing relevant collector counters", status, body)
	}
}
