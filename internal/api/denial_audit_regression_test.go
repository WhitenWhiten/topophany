package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestAuthorizationDenialsUseFixedAuditCodes(t *testing.T) {
	s, h, _ := fixture(t)
	var audit []string
	s.AuditDenial = func(status int, code string) { audit = append(audit, fmt.Sprintf("%d/%s", status, code)) }
	for _, tc := range []struct {
		token, method, path, code string
		status                    int
	}{
		{"", "GET", "/v1/config?canary=private-path", "authentication_required", 401},
		{strings.Repeat("c", 64), "GET", "/v1/config", "invalid_token", 401},
		{viewerToken, "POST", "/v1/observations", "role_forbidden", 403},
		{workerToken, "GET", "/v1/snapshot", "role_forbidden", 403},
	} {
		w := request(h, tc.method, tc.path, tc.token, "application/json", []byte("{}"))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) {
			t.Fatalf("denial %d %s", w.Code, w.Body.String())
		}
	}
	expected := []string{"401/authentication_required", "401/invalid_token", "403/role_forbidden", "403/role_forbidden"}
	if !reflect.DeepEqual(audit, expected) {
		t.Fatalf("audit is not fixed-code only: %v", audit)
	}
	s.ExposeMetrics = true
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	for _, status := range []string{"401", "403"} {
		if !strings.Contains(w.Body.String(), "topophany_auth_denied_total{status=\""+status+"\"} 2") {
			t.Fatal("denial count lost", w.Body.String())
		}
	}
}

func TestSnapshotExposesAggregateNotificationQueueHealth(t *testing.T) {
	s, h, _ := fixture(t)
	expected := model.AlertHealth{QueueDurable: false, Pending: 7, Sent: 11, Dropped: 2, FailingDestinations: 3}
	s.AlertHealth = func() model.AlertHealth { return expected }
	w := request(h, "GET", "/v1/snapshot", viewerToken, "", nil)
	var snapshot model.Snapshot
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &snapshot) != nil || snapshot.Alerts == nil || *snapshot.Alerts != expected {
		t.Fatalf("snapshot omitted queue status: %d %s", w.Code, w.Body.String())
	}
}

func TestIngestionScopeDenialsAreAuditedWithoutPayload(t *testing.T) {
	for _, heartbeat := range []bool{false, true} {
		s, h, b := fixture(t)
		expected := "observer_scope_violation"
		if heartbeat {
			b.Heartbeat = &model.Heartbeat{Observer: "cloud", Boot: "boot", SampledAt: s.Now()}
			expected = "heartbeat_scope_violation"
		} else {
			b.Observations[0].Observer = "cloud"
		}
		var codes []string
		s.AuditDenial = func(status int, code string) {
			if status != 403 {
				t.Errorf("audit status %d", status)
			}
			codes = append(codes, code)
		}
		raw, _ := json.Marshal(b)
		w := request(h, "POST", "/v1/observations", workerToken, "application/json", raw)
		if w.Code != 403 || !reflect.DeepEqual(codes, []string{expected}) {
			t.Fatalf("scope audit %d %v", w.Code, codes)
		}
	}
}
