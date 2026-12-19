package outbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestEnrollmentRejectionsKeepQueuedSamplesAndStopAliasRetries(t *testing.T) {
	for _, status := range []int{401, 403, 404, 429} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			cfg := testkit.Config()
			good, st := collector(t, cfg, nil)
			var aliases atomic.Int32
			alias := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				aliases.Add(1)
				w.WriteHeader(503)
			}))
			defer alias.Close()
			var repaired atomic.Bool
			target, _ := url.Parse(good.URL)
			proxy := httputil.NewSingleHostReverseProxy(target)
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if repaired.Load() {
					proxy.ServeHTTP(w, r)
					return
				}
				if r.URL.Path != "/v1/worker" {
					t.Error("sample submitted before enrollment")
				}
				w.Header().Set("Retry-After", "20")
				w.Header().Set("Content-Length", "12")
				w.WriteHeader(status)
			}))
			defer primary.Close()
			p := client.Profile{Project: cfg.Project, Servers: []client.Endpoint{{URL: primary.URL, AlternateURLs: []string{alias.URL}, CollectorID: st.CollectorID(), Token: workerToken}}}
			if _, _, err := client.ResolveAvailableDeliveryTargets(t.Context(), p); (err == nil) != (status == 429) {
				t.Fatalf("pinned enrollment HTTP %d: %v", status, err)
			}
			d, err := NewDelivery(p, config.Revision(cfg))
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			q := queue(t)
			if err = q.Add(makeBatch(1), d.Recipients()); err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			d.Now = func() time.Time { return now }
			r := d.Tick(t.Context(), q, nil)[0]
			if n, _ := q.Stats(); n != 1 || r.Quarantined != 0 || r.Diagnostic.HTTPStatus != status || r.Diagnostic.Stage != "identity" || aliases.Load() != 0 {
				t.Fatalf("enrollment failure changed queue or retried an alias: %+v items=%d aliases=%d", r, n, aliases.Load())
			}
			if got := d.Statuses()[0].RetryAt; got.Before(now.Add(20 * time.Second)) {
				t.Fatal("did not honor Retry-After", got)
			}
			repaired.Store(true)
			now = now.Add(time.Minute)
			if r = d.Tick(t.Context(), q, nil)[0]; r.Accepted != 1 || r.Error != "" {
				t.Fatal("repair did not deliver the pending sample", r)
			}
		})
	}
}

func TestAliasGatewayFailoverPreservesRecipientRejections(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		code   string
		retry  bool
	}{
		{"bad_gateway", 502, "", true},
		{"unavailable", 503, "", true},
		{"gateway_timeout", 504, "", true},
		{"edge_gateway", 520, "", true},
		{"authorization", 401, "invalid_token", false},
		{"permission", 403, "role_forbidden", false},
		{"configuration", 409, "contract_mismatch", false},
		{"throttling", 429, "rate_limited", false},
		{"storage", 503, "storage_receipt_capacity", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testkit.Config()
			good, st := collector(t, c, nil)
			target, err := url.Parse(good.URL)
			if err != nil {
				t.Fatal(err)
			}
			proxy := httputil.NewSingleHostReverseProxy(target)
			var posts atomic.Int32
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					proxy.ServeHTTP(w, r)
					return
				}
				posts.Add(1)
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": tc.code})
			}))
			defer primary.Close()
			d, err := NewDelivery(client.Profile{Project: c.Project, Servers: []client.Endpoint{{URL: primary.URL, AlternateURLs: []string{good.URL}, CollectorID: st.CollectorID(), Token: workerToken}}}, config.Revision(c))
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			q := queue(t)
			batch := makeBatch(1)
			if err = q.Add(batch, d.Recipients()); err != nil {
				t.Fatal(err)
			}
			result := d.Tick(context.Background(), q, nil)[0]
			rows, _ := st.View()
			if posts.Load() != 1 {
				t.Fatal("primary POST count", posts.Load())
			}
			if !tc.retry {
				if result.Error == "" || result.Accepted != 0 || len(rows) != 0 || d.destinations[0].address != 0 {
					t.Fatal("recipient rejection bypassed", result, rows)
				}
				return
			}
			if result.Error != "" || result.Accepted != 1 || len(rows) != 1 || rows[0].ID != batch.Observations[0].ID || !rows[0].SampledAt.Equal(batch.Observations[0].SampledAt) {
				t.Fatal("gateway failover changed or lost sample", result, rows)
			}
			if n, _ := q.Stats(); n != 0 || d.destinations[0].address != 1 {
				t.Fatal("successful address was not retained or receipt still pending", n)
			}
		})
	}
}

func TestInvalidWorkerIdentityPreventsDelivery(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const valid = `"project":"lab","observer":"home","collector_id":"` + id + `"`
	for name, prefix := range map[string]string{
		"project":   `"project":"another",`,
		"observer":  `"Observer":"other",`,
		"collector": `"collector\u005fid":null,`,
		"unicode":   `"instance":"\ud800",`,
		"length":    "",
	} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != "/v1/worker" {
					t.Error("unexpected delivery", r.URL.Path)
					w.WriteHeader(503)
					return
				}
				if name == "length" {
					w.Header().Set("Content-Length", "4097")
				}
				w.Write([]byte("{" + prefix + valid + "}"))
			}))
			defer srv.Close()
			b := makeBatch(1)
			d, err := NewDelivery(client.Profile{Project: b.Project, Servers: []client.Endpoint{{URL: srv.URL, AlternateURLs: []string{srv.URL + "/alias"}, CollectorID: id, Token: workerToken}}}, b.Revision)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			d.VerifyObserver = "home"
			q := queue(t)
			if err := q.Add(b, d.Recipients()); err != nil {
				t.Fatal(err)
			}
			got := d.Tick(t.Context(), q, nil)[0]
			if n, _ := q.Stats(); n != 1 || got.Accepted != 0 || got.Quarantined != 0 || requests.Load() != 1 || got.Diagnostic.Code != "collector_identity_mismatch" {
				t.Fatal(got, n, requests.Load())
			}
		})
	}
}
