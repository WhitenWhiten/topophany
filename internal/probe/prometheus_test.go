package probe

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestPrometheusCheckUsesOneSelectedSeriesAndReportsPolicy(t *testing.T) {
	t.Setenv("TOPO_METRICS_TEST_KEY", "synthetic-metrics-key")
	response := "quota_usage{region=\"lab\",node=\"private-node\"} 2.5 100 # ignored\n" +
		"quota_usage{region=\"other\"} 0.5\n# EOF\n"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, password, ok := r.BasicAuth()
		if r.Method != "GET" || r.URL.Path != "/metrics" || !ok || password != "synthetic-metrics-key" {
			t.Error("unexpected metrics request")
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/openmetrics-text; version=1.0.0")
		_, _ = io.WriteString(w, response)
	}))
	defer s.Close()
	c := testkit.Config()
	x := c.Checks[0]
	maximum := 2.0
	x.Kind, x.Target = "prometheus", s.URL+"/metrics"
	x.Adapter = model.AdapterOptions{Prometheus: &model.PrometheusOptions{
		Metric: "quota_usage", Labels: map[string]string{"region": "lab"}, Max: &maximum, BasicAuthPasswordEnv: "TOPO_METRICS_TEST_KEY",
	}}
	c.Checks[0] = x
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	if got := (Runner{}).Run(context.Background(), c, x); got.Outcome != "policy" || got.Evidence != "reported" || got.Connectivity || got.Facts["metric_value"] != "2.5" || len(got.Facts) != 1 {
		t.Fatalf("incorrect metrics evidence: %+v", got)
	}
	public := config.Public(c).Checks[0].Adapter.Prometheus
	if public.BasicAuthPasswordEnv != "" || public.Labels != nil {
		t.Fatal("public topology exposed private selectors or credentials")
	}
	x.Adapter.Prometheus.Labels = nil
	if got := (Runner{}).Run(context.Background(), c, x); got.Outcome != "error" || got.Code != "metric_ambiguous" {
		t.Fatalf("multiple matched series were taken as evidence: %+v", got)
	}
}
