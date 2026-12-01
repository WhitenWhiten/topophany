package prometheus

import (
	"context"
	"errors"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/adapters"
	"github.com/WhitenWhiten/topophany/internal/adapters/promtext"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

const PathEvidence = "prometheus_runtime_reported"

var metricName = regexp.MustCompile(`^[A-Za-z_:][A-Za-z0-9_:]{0,127}$`)
var labelName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
var environmentName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

func Validate(x model.Check, target string) error {
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery ||
		(u.Scheme != "https" && u.Scheme != "http") || len(target) > 2048 || secure.Text(target) != target {
		return errors.New("prometheus requires a reviewed HTTP(S) scrape URL without query or credentials")
	}
	p := x.Adapter.Prometheus
	if p == nil || !metricName.MatchString(p.Metric) || len(p.Labels) > 16 {
		return errors.New("prometheus requires one classic metric name and up to 16 label selectors")
	}
	for name, value := range p.Labels {
		if !labelName.MatchString(name) || len(value) > 256 || secure.Text(value) != value {
			return errors.New("invalid prometheus label selector")
		}
	}
	for _, v := range []*float64{p.Min, p.Max} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return errors.New("prometheus thresholds must be finite")
		}
	}
	if p.Min != nil && p.Max != nil && *p.Min > *p.Max {
		return errors.New("prometheus min cannot exceed max")
	}
	for _, name := range []string{x.Adapter.TokenEnv, p.BasicAuthUserEnv, p.BasicAuthPasswordEnv} {
		if name != "" && !environmentName.MatchString(name) {
			return errors.New("invalid prometheus credential environment reference")
		}
	}
	if p.BasicAuthPasswordEnv == "" && p.BasicAuthUserEnv != "" || p.BasicAuthPasswordEnv != "" && x.Adapter.TokenEnv != "" {
		return errors.New("prometheus Basic Auth requires a password and is exclusive with bearer")
	}
	if x.Adapter.TokenEnv != "" || p.BasicAuthPasswordEnv != "" {
		ip := net.ParseIP(u.Hostname())
		if u.Scheme != "https" && (ip == nil || !ip.IsLoopback() || x.ResolveIP != "" && !net.ParseIP(x.ResolveIP).IsLoopback()) {
			return errors.New("prometheus credentials require HTTPS or a literal loopback target")
		}
	}
	return nil
}

func Collect(ctx context.Context, client *http.Client, secret func(string) (string, error), x model.Check, target string, o *model.Observation) error {
	if err := Validate(x, target); err != nil {
		return adapters.Local("setup", "invalid_prometheus_options")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return adapters.Local("setup", "invalid_adapter_url")
	}
	request.Header.Set("Accept", "application/openmetrics-text; version=1.0.0, text/plain; version=0.0.4; q=0.9")
	if secret == nil {
		secret = secure.SecretEnv
	}
	p := x.Adapter.Prometheus
	var credentials []string
	if x.Adapter.TokenEnv != "" {
		value, err := secret(x.Adapter.TokenEnv)
		if err != nil || strings.ContainsAny(value, " \r\n\t") || value == "" || len(value) > 4096 {
			return adapters.Local("setup", "adapter_secret_missing")
		}
		request.Header.Set("Authorization", "Bearer "+value)
		credentials = append(credentials, value)
	}
	if p.BasicAuthPasswordEnv != "" {
		pass, err := secret(p.BasicAuthPasswordEnv)
		user := ""
		if err == nil && p.BasicAuthUserEnv != "" {
			user, err = secret(p.BasicAuthUserEnv)
		}
		if err != nil || pass == "" || len(user)+len(pass) > 4096 || strings.Contains(user, ":") {
			return adapters.Local("setup", "adapter_secret_missing")
		}
		request.SetBasicAuth(user, pass)
		credentials = append(credentials, pass)
		if user != "" {
			credentials = append(credentials, user)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return adapters.Local("adapter_api", "metrics_transport_unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return adapters.Local("adapter_api", "metrics_http_"+strconv.Itoa(response.StatusCode))
	}
	if raw := response.Header.Get("Content-Type"); raw != "" {
		kind, _, err := mime.ParseMediaType(raw)
		if err != nil || kind != "text/plain" && kind != "application/openmetrics-text" {
			return adapters.Local("adapter_api", "metrics_content_type")
		}
	}
	b, err := io.ReadAll(io.LimitReader(response.Body, promtext.Budget+1))
	if err != nil || len(b) > promtext.Budget {
		return adapters.Local("adapter_api", "metrics_response_unavailable")
	}
	value, code := selectedValue(b, *p)
	if code != "" {
		return adapters.Local("adapter_api", code)
	}
	number := strconv.FormatFloat(value, 'g', -1, 64)
	for _, credential := range credentials {
		if strings.Contains(number, credential) {
			return adapters.Local("adapter_api", "metrics_credential_reflected")
		}
	}
	o.Outcome, o.Stage = "ok", "adapter_api"
	o.Facts["metric_value"] = number
	if p.Min != nil && value < *p.Min || p.Max != nil && value > *p.Max {
		o.Outcome, o.Code, o.Detail = "policy", "metric_threshold", "exporter metric is outside the configured bounds"
	}
	return nil
}

func selectedValue(body []byte, p model.PrometheusOptions) (float64, string) {
	var value float64
	found := false
	for s := range promtext.Samples(body, func(name string) bool { return name == p.Metric }) {
		matches := true
		for name, wanted := range p.Labels {
			got, ok := s.Labels[name]
			matches = matches && ok && got == wanted
		}
		if !matches {
			continue
		}
		if found {
			return 0, "metric_ambiguous"
		}
		var err error
		value, err = strconv.ParseFloat(string(s.Value), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, "metric_nonfinite"
		}
		found = true
	}
	if !found {
		return 0, "metric_missing"
	}
	return value, ""
}
