package direct

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/view"
)

func TestNezhaAndKumaDirectSavedSessions(t *testing.T) {
	for _, adapter := range []string{"nezha", "uptime-kuma"} {
		t.Run(adapter, func(t *testing.T) {
			const token = "synthetic-nezha-direct-canary"
			now := time.Now().UTC().Truncate(time.Second)
			var hidden atomic.Bool
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.RawQuery != "" {
					t.Error("unexpected request", r.Method, r.URL)
					w.WriteHeader(405)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/prefix/api/v1/server":
					if adapter != "nezha" || r.Header.Get("Authorization") != "Bearer "+token {
						w.WriteHeader(401)
						return
					}
					fmt.Fprintf(w, `{"success":true,"data":[{"id":42,"name":"Selected Nezha","last_active":%q,"host":{"mem_total":1000,"disk_total":2000},"state":{"cpu":95,"mem_used":500,"disk_used":1000}},{"id":43,"name":%q}]}`, now.Format(time.RFC3339), token)
				case "/prefix/api/status-page/public":
					if r.Header.Get("Authorization") != "" {
						t.Error("credential sent to public status page")
					}
					fmt.Fprintf(w, `{"config":{"published":%t},"publicGroupList":[{"monitorList":[{"id":42,"name":"Selected Kuma"},{"id":43,"name":"Not selected"}]}]}`, !hidden.Load())
				case "/prefix/api/status-page/heartbeat/public":
					if r.Header.Get("Authorization") != "" {
						t.Error("credential sent to public heartbeat")
					}
					fmt.Fprintf(w, `{"heartbeatList":{"42":[{"status":1,"time":%q,"ping":23}],"43":[{"status":0,"time":%q}]}}`, now.Format("2006-01-02 15:04:05"), now.Format(time.RFC3339))
				default:
					t.Error("unexpected endpoint", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer h.Close()
			mode := Auth{Mode: "env", Name: "TOPO_NEZHA_DIRECT_TEST"}
			t.Setenv(mode.Name, token)
			url := h.URL + "/prefix"
			if adapter == "uptime-kuma" {
				url += "/status/public"
				mode = Auth{Mode: "anonymous"}
			}
			r := Request{Schema: 1, Profile: "desktop", Source: SourceConfig{ID: "vendor", Name: "Vendor", Adapter: adapter, URL: url, Interval: 30, Timeout: 5, Stale: 90, MaxAge: 60}, Auth: mode, Selected: []string{"42"}}
			st := testStore(t)
			p := saveFixture(t, st, r)
			entry := p.Sources[0]
			credential, err := st.credential(entry.Credential)
			if err != nil || credential.Token != "" || credential.Renewable {
				t.Fatal("unsafe saved credential", err)
			}
			if b, _ := json.Marshal(p); strings.Contains(string(b), token) {
				t.Fatal("public profile leaked credential")
			}
			r.Auth = Auth{Mode: "saved"}
			r.BaseRevision = p.Revision
			p = saveFixture(t, st, r)
			s, err := NewSession(t.Context(), st, p, Options{Now: func() time.Time { return now }})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			s.Wait(ctx)
			snap, err := s.Snapshot("", now)
			if err != nil || len(snap.External) != 1 || snap.External[0].Freshness != "fresh" {
				t.Fatalf("missing selected report: %+v %v", snap.External, err)
			}
			if adapter == "nezha" {
				card := (view.View{Snapshot: snap, Now: now}).SelectResources()[entry.Nodes[0].ID].Selected
				if !card.Current || card.Report == nil || card.Report.Resource == nil || *card.Report.Resource.CPU.Percent != 95 {
					t.Fatal("missing Nezha resource card", card)
				}
				t.Setenv(mode.Name, "rotated-synthetic-credential")
				if _, err := st.Token(t.Context(), p.Profile, entry, now); AsError(err).Code != "auth_required" {
					t.Fatal("rotated environment bypassed discovery", err)
				}
			} else {
				c, err := p.Config()
				if err != nil || c.Checks[0].External.Report != model.ReportTypeStatus || len(c.Nodes[0].ResourceChecks) != 0 {
					t.Fatal("Kuma represented as host resources", c, err)
				}
				hidden.Store(true)
				conn := &bearerConnection{source: entry.Source}
				if _, _, err := conn.Discover(t.Context(), credential); err == nil {
					t.Fatal("unpublished status page accepted")
				}
				for _, mode := range []string{"token", "env", "password"} {
					r.Auth = Auth{Mode: mode, Token: token, Name: "TOPO_NEZHA_DIRECT_TEST"}
					if _, _, err := st.Authenticate(t.Context(), r); AsError(err).Code != "auth_method_unsupported" {
						t.Fatal("Kuma accepted private auth", mode, err)
					}
				}
			}
			stale, err := s.Snapshot("", now.Add(61*time.Second))
			if err != nil || len(stale.External) != 1 || stale.External[0].Freshness != "stale" {
				t.Fatal("fetch time refreshed upstream freshness", err)
			}
			r.Auth = Auth{Mode: "saved"}
			r.Source.URL += "/different"
			if _, _, err := st.Authenticate(t.Context(), r); AsError(err).Code != "invalid_request" {
				t.Fatal("saved credential crossed URL", err)
			}
		})
	}
}
