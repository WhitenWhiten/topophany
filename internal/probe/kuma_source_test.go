package probe

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/report"
	"github.com/WhitenWhiten/topophany/internal/source"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestKumaOrdinarySourceRequiresPublishedMembershipAndUpstreamTime(t *testing.T) {
	for _, tt := range []struct {
		name, page, beats string
		want              int
		code              string
	}{
		{"fresh", `{"config":{"published":true},"publicGroupList":[{"monitorList":[{"id":42,"name":"Public"}]}]}`, `{"heartbeatList":{"42":[{"status":0,"time":"2026-11-01 10:00:00"},{"status":1,"time":"2026-11-01 10:00:01.123","ping":19}],"43":[{"status":1,"time":"2026-11-01 10:00:01"}]}}`, 1, ""},
		{"unpublished", `{"config":{"published":false},"publicGroupList":[]}`, `{}`, 0, "kuma_page_not_published"},
		{"removed", `{"config":{"published":true},"publicGroupList":[{"monitorList":[{"id":43}]}]}`, `{}`, 0, ""},
		{"no heartbeat time", `{"config":{"published":true},"publicGroupList":[{"monitorList":[{"id":42}]}]}`, `{"heartbeatList":{"42":[{"status":1}]}}`, 0, "kuma_heartbeat"},
		{"duplicate json", `{"config":{"published":true},"config":{"published":false},"publicGroupList":[]}`, `{}`, 0, "kuma_json"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var pages atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Header.Get("Authorization") != "" {
					t.Error("public adapter sent private request")
				}
				pages.Add(1)
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/prefix/api/status-page/api" {
					fmt.Fprint(w, tt.page)
				} else if r.URL.Path == "/prefix/api/status-page/heartbeat/api" {
					fmt.Fprint(w, tt.beats)
				} else {
					t.Error("unexpected endpoint", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			c := testkit.Config()
			c.Sources = []model.Source{{ID: "kuma", Adapter: "uptime-kuma", Observer: "home", Target: server.URL + "/prefix/status/api/"}}
			config.Defaults(&c)
			runtime := NewSourceRuntime(ProductionSourceAdapters())
			s := c.Sources[0]
			readings, err := runtime.Collect(t.Context(), c, s, []source.Request{{Object: "42", Reports: []string{model.ReportTypeStatus}}})
			if tt.code != "" {
				if err == nil || source.Code(err) != tt.code {
					t.Fatal(err)
				}
				if strings.HasPrefix(tt.name, "unpublished") && pages.Load() != 1 {
					t.Fatal("read unpublished heartbeat")
				}
				return
			}
			if err != nil || len(readings) != tt.want {
				t.Fatal(readings, err)
			}
			if tt.name == "removed" && pages.Load() != 1 {
				t.Fatal("downloaded heartbeats without a selected public monitor")
			}
			if len(readings) > 0 {
				r := readings[0].Report
				if r.Status.Status != "up" || *r.Status.UpstreamLatencyMS != 19 || r.TimeBasis != model.TimeBasisUpstreamSample || !r.ObservedAt.Equal(time.Date(2026, 11, 1, 10, 0, 1, 123000000, time.UTC)) {
					t.Fatal(r)
				}
			}
			before := pages.Load()
			s.MaxPages = 1
			if _, err := runtime.Collect(t.Context(), c, s, []source.Request{{Object: "42", Reports: []string{model.ReportTypeStatus}}}); source.Code(err) != "page_budget" || pages.Load() != before {
				t.Fatal("budget not checked before request", err)
			}
		})
	}
}

func TestNezhaOrdinarySourceEvaluatesResourceAssertions(t *testing.T) {
	now := time.Now().UTC()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"success":true,"data":[{"id":42,"last_active":%q,"host":{"mem_total":1000,"disk_total":2000},"state":{"cpu":95,"mem_used":500,"disk_used":1000}}]}`, now.Format(time.RFC3339Nano))
	}))
	defer server.Close()
	t.Setenv("TOPO_NEZHA_ASSERT_TEST", "synthetic-nezha-assertion-token")
	c := testkit.Config()
	c.Sources = []model.Source{{ID: "nz", Adapter: "nezha", Observer: "home", Target: server.URL, CredentialEnv: "TOPO_NEZHA_ASSERT_TEST"}}
	maxCPU := 90.0
	binding := model.ExternalBinding{Source: "nz", Object: "42", Report: model.ReportTypeResource, Node: "dmit", PrimaryDisk: "aggregate", MaxAgeSeconds: 60, Assertions: &model.ResourceAssertions{CPUPercentMax: &maxCPU}}
	c.Checks = append(c.Checks, model.Check{ID: "nz-resource", Observer: "home", Kind: "external", External: &binding})
	config.Defaults(&c)
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	readings, err := NewSourceRuntime(ProductionSourceAdapters()).Collect(t.Context(), c, c.Sources[0], []source.Request{{Object: "42", Reports: []string{model.ReportTypeResource}}})
	if err != nil || len(readings) != 1 {
		t.Fatal(readings, err)
	}
	if policy := report.Evaluate(binding, readings[0].Report); policy.Outcome != report.PolicyViolation {
		t.Fatal("resource threshold was not evaluated", policy)
	}
	readings[0].Report.Resource.CPU.Percent = nil
	if policy := report.Evaluate(binding, readings[0].Report); policy.Outcome != report.PolicyUnknown {
		t.Fatal("missing CPU passed assertion", policy)
	}
}

func TestKumaPublicPageCanContainMoreThan128MonitorHeartbeats(t *testing.T) {
	var beats strings.Builder
	beats.WriteString(`{"heartbeatList":{`)
	for i := 1; i <= 150; i++ {
		if i > 1 {
			beats.WriteByte(',')
		}
		fmt.Fprintf(&beats, `"%d":[{"status":1,"time":"2026-11-01 10:00:01"}]`, i)
	}
	beats.WriteString(`}}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/heartbeat/") {
			fmt.Fprint(w, beats.String())
		} else {
			fmt.Fprint(w, `{"config":{"published":true},"publicGroupList":[{"monitorList":[{"id":42}]}]}`)
		}
	}))
	defer server.Close()
	c := testkit.Config()
	c.Sources = []model.Source{{ID: "kuma", Adapter: "uptime-kuma", Observer: "home", Target: server.URL + "/status/public", MaxPages: 2, MaxObjects: 1000}}
	config.Defaults(&c)
	readings, err := NewSourceRuntime(ProductionSourceAdapters()).Collect(t.Context(), c, c.Sources[0], []source.Request{{Object: "42", Reports: []string{model.ReportTypeStatus}}})
	if err != nil || len(readings) != 1 {
		t.Fatal("valid public page rejected by per-object JSON member budget", err)
	}
}
