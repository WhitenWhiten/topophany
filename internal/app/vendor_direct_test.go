package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/tui"
	"github.com/WhitenWhiten/topophany/internal/view"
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
					fmt.Fprintf(w, `{"success":true,"data":[{"id":42,"name":"Fixture Nezha","last_active":%q,"host":{"mem_total":1000,"disk_total":1000,"swap_total":1024},"state":{"cpu":25,"mem_used":500,"disk_used":250,"swap_used":128,"net_in_speed":5120,"net_out_speed":2048,"load_1":0.75,"load_5":0.5,"load_15":0.25}}]}`, now.Format(time.RFC3339))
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
			status := run("status", "--source", "direct", "--profile", "desktop")
			if !bytes.Contains(status, []byte(label)) {
				t.Fatalf("source mislabeled: %s", status)
			}
			reportKind := "resource"
			if adapter == "uptime-kuma" {
				reportKind = "status"
			}
			detail := run("show", "checks", "vendor.42."+reportKind, "--json", "--source", "direct", "--profile", "desktop")
			if !bytes.Contains(detail, []byte("reported")) {
				t.Fatalf("reported evidence missing from check detail: %s", detail)
			}
			var entry, checkList tabJSON
			checks := run("show", "checks", "--json", "--source", "direct", "--profile", "desktop")
			if json.Unmarshal(detail, &entry) != nil || json.Unmarshal(checks, &checkList) != nil ||
				len(entry.Rows) != 1 || !slices.Equal(entry.Columns, checkList.Columns) ||
				len(entry.Columns) != len(entry.Rows[0].Cols)+1 {
				t.Fatalf("check headings differ between detail %v and list %v", entry.Columns, checkList.Columns)
			}
			cols := entry.Rows[0].Cols
			if adapter == "uptime-kuma" && (len(cols) == 0 || entry.Columns[len(cols)] != "LAST HEARTBEAT" ||
				cols[len(cols)-1] != now.Local().Format(view.StampLayout)) {
				t.Fatal("the last heartbeat does not match its heading")
			}
			m := tui.Model{Snapshot: snap, Direct: true, Now: now, Width: 164, Height: 40, NoColor: true}
			overview := strings.Join(m.Render(), "\n")
			if !strings.Contains(overview, label) {
				t.Fatalf("TUI source mislabeled: %s", overview)
			}
			if adapter == "uptime-kuma" {
				if !strings.Contains(overview, "6 Uptime Kuma monitors") {
					t.Fatal("the Overview has no way to find Kuma checks")
				}
				m.Key("6")
				list := strings.Join(m.Render(), "\n")
				for _, field := range []string{"Fixture Kuma", "Kuma · up", "11 ms reported", "LAST HEARTBEAT", now.Local().Format(view.StampLayout)} {
					if !strings.Contains(list, field) {
						t.Errorf("Kuma checks list omitted %q\n%s", field, list)
					}
				}
				if !bytes.Contains(status, []byte("Uptime Kuma monitors")) ||
					!bytes.Contains(status, []byte("Fixture Kuma")) || !bytes.Contains(status, []byte(now.Local().Format(view.StampLayout))) {
					t.Fatalf("status omitted the Kuma monitor: %s", status)
				}
			} else {
				m.Tab = view.Servers
				list := strings.Join(m.Render(), "\n")
				for _, field := range []string{"↓5.0K", "↑2.0K", "swap", "12%", "load", "0.75"} {
					if !strings.Contains(list, field) {
						t.Errorf("Nezha servers list omitted %q\n%s", field, list)
					}
				}
			}
		})
	}
}
