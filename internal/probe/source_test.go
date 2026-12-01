package probe

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/source"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestNezhaInventoryReportsOnlyBoundFreshResources(t *testing.T) {
	const token = "nzp_synthetic_credential"
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/dashboard/api/v1/server" ||
			r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("unexpected inventory request")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 2 {
			io.WriteString(w, `{"success":true}`)
			return
		}
		io.WriteString(w, `{"success":true,"data":[
			{"id":3,"name":"unbound","state":{"cpu":100},"last_active":"2026-11-22T12:00:00Z"},
			{"id":7,"name":"nzp_synthetic_credential","last_active":"2026-11-22T13:00:00+01:00",
			 "host":{"mem_total":18014398509481986,"disk_total":512},"geoip":{"ip":"192.0.2.1"},
			 "state":{"mem_used":9007199254740993,"disk_used":513}},
			{"id":8,"last_active":"0001-01-01T00:00:00Z","state":{}}
		]}`)
	}))
	defer server.Close()
	t.Setenv("TOPO_TEST_NEZHA_TOKEN", token)
	c := testkit.Config()
	c.Sources = []model.Source{{
		ID: "dashboard", Adapter: "nezha", Observer: "home", Target: server.URL + "/dashboard",
		CredentialEnv: "TOPO_TEST_NEZHA_TOKEN",
	}}
	config.Defaults(&c)
	s := c.Sources[0]
	requests := []source.Request{
		{Object: "7", Reports: []string{model.ReportTypeResource}},
		{Object: "8", Reports: []string{model.ReportTypeResource}},
	}
	runtime := NewSourceRuntime(ProductionSourceAdapters())
	got, err := runtime.Collect(t.Context(), c, s, requests)
	if err != nil || len(got) != 1 {
		t.Fatalf("resources = %#v, %v", got, err)
	}
	report := got[0].Report
	if got[0].Object != "7" || report.TimeBasis != model.TimeBasisUpstreamSample ||
		report.ObservedAt != time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC) ||
		report.Fields["cpu.percent"] != model.FieldMissing || report.Resource.CPU.Percent != nil ||
		report.Resource.Memory.UsedBytes == nil || *report.Resource.Memory.UsedBytes != 9007199254740993 ||
		report.Resource.Memory.Percent == nil || *report.Resource.Memory.Percent != 50 ||
		report.Fields["disk.aggregate.percent"] != model.FieldInvalid || report.Resource.Disks[0].Percent != nil {
		t.Fatalf("wrong resource mapping: %+v", report)
	}
	raw, err := json.Marshal(report)
	if err != nil || strings.Contains(string(raw), token) || strings.Contains(string(raw), "192.0.2.1") {
		t.Fatal("upstream credential or address appeared in the normalized resource")
	}
	got, err = runtime.Collect(t.Context(), c, s, requests)
	if err != nil || len(got) != 0 || calls.Load() != 2 {
		t.Fatalf("empty inventory = %#v, %v, calls %d", got, err, calls.Load())
	}
}

func TestProductionRegistryDoesNotContainSyntheticAdapters(t *testing.T) {
	c := testkit.Config()
	c.Sources = []model.Source{{ID: "probe-api", Adapter: "synthetic-list", Observer: "home", Target: "https://probe.invalid/v1/objects", IntervalSeconds: 30, TimeoutSeconds: 5, StaleSeconds: 90, MaxResponseBytes: 1 << 20, MaxPages: 1, MaxObjects: 10, MaxReportBytes: 16 << 10}}
	c.Checks = append(c.Checks, model.Check{ID: "status", Observer: "home", Kind: "external", External: &model.ExternalBinding{Source: "probe-api", Object: "svc", Report: model.ReportTypeStatus, Node: "dmit", MaxAgeSeconds: 60}})
	config.Defaults(&c)
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	if err := NewSourceRuntime(ProductionSourceAdapters()).Validate(c); err == nil {
		t.Fatal("production registry accepted a synthetic source")
	}
}
