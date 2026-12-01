package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/tui"
)

func TestNezhaKumaDirectCommandLifecycle(t *testing.T) {
	for _, adapter := range []string{"nezha", "uptime-kuma"} {
		t.Run(adapter, func(t *testing.T) {
			const token = "synthetic-vendor-api-token"
			now := time.Now().UTC().Truncate(time.Second)
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method != "GET" {
					t.Error("unexpected source write")
					w.WriteHeader(405)
					return
				}
				switch r.URL.Path {
				case "/api/v1/server":
					if r.Header.Get("Authorization") != "Bearer "+token {
						w.WriteHeader(401)
						return
					}
					fmt.Fprintf(w, `{"success":true,"data":[{"id":42,"name":"Fixture Nezha","last_active":%q,"host":{"mem_total":1000,"disk_total":1000},"state":{"cpu":25,"mem_used":500,"disk_used":250}}]}`, now.Format(time.RFC3339))
				case "/api/status-page/public":
					fmt.Fprint(w, `{"config":{"published":true},"publicGroupList":[{"monitorList":[{"id":42,"name":"Fixture Kuma"}]}]}`)
				case "/api/status-page/heartbeat/public":
					fmt.Fprintf(w, `{"heartbeatList":{"42":[{"status":1,"time":%q,"ping":11}]}}`, now.Format(time.RFC3339))
				default:
					t.Error("unexpected endpoint", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer h.Close()
			root := filepath.Join(t.TempDir(), "direct")
			target := h.URL
			auth := map[string]any{"mode": "token", "token": token}
			label := "Nezha direct"
			if adapter == "uptime-kuma" {
				target += "/status/public"
				auth = map[string]any{"mode": "anonymous"}
				label = "Uptime Kuma direct"
			}
			request := map[string]any{"schema": 1, "request_id": "vendor-setup", "profile": "desktop", "base_revision": "", "source": map[string]any{"id": "vendor", "name": "Vendor", "adapter": adapter, "url": target}, "auth": auth, "selected_objects": []string{"42"}}
			run := func(args ...string) []byte {
				t.Helper()
				input, _ := json.Marshal(request)
				var out, diag bytes.Buffer
				a := &App{In: bytes.NewReader(input), Out: &out, Err: &diag, Now: func() time.Time { return now }}
				if err := a.Run(context.Background(), append(args, "--direct-root", root)); err != nil {
					t.Fatalf("%v: %v %s", args, err, out.String())
				}
				if strings.Contains(out.String()+diag.String(), token) {
					t.Fatal("credential leaked in CLI output")
				}
				return append([]byte(nil), out.Bytes()...)
			}
			if out := run("sources", "inspect", "--json-stdin"); !bytes.Contains(out, []byte(`"42"`)) {
				t.Fatal("discovery absent", string(out))
			}
			run("sources", "save", "--json-stdin")
			if out := run("sources", "list", "--json"); !bytes.Contains(out, []byte(adapter)) {
				t.Fatal("source absent", string(out))
			}
			var snap model.Snapshot
			if err := json.Unmarshal(run("--source", "direct", "--profile", "desktop", "--json"), &snap); err != nil || len(snap.External) != 1 || snap.External[0].Freshness != "fresh" {
				t.Fatal("no current selected evidence", snap.External, err)
			}
			if out := run("status", "--source", "direct", "--profile", "desktop"); !bytes.Contains(out, []byte(label)) {
				t.Fatalf("source mislabeled: %s", out)
			}
			reportKind := "resource"
			if adapter == "uptime-kuma" {
				reportKind = "status"
			}
			detail := run("show", "checks", "vendor.42."+reportKind, "--json", "--source", "direct", "--profile", "desktop")
			if !bytes.Contains(detail, []byte("reported")) {
				t.Fatalf("reported evidence missing from check detail: %s", detail)
			}
			m := tui.Model{Snapshot: snap, Direct: true, Now: now, Width: 140, Height: 40, NoColor: true}
			if out := strings.Join(m.Render(), "\n"); !strings.Contains(out, label) {
				t.Fatalf("TUI source mislabeled: %s", out)
			}
		})
	}
}
