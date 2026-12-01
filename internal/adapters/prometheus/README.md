# Prometheus and OpenMetrics

A `prometheus` check makes one GET of a reviewed exporter URL. It accepts
classic Prometheus text 0.0.4 and the corresponding OpenMetrics 1.0 sample
syntax. The 1 MiB response limit includes all metric families.

```json
{
  "kind": "prometheus",
  "target": "https://exporter.example.invalid/metrics",
  "adapter": {
    "prometheus": {
      "metric": "quota_usage",
      "labels": {"region": "primary"},
      "max": 0.9
    }
  }
}
```

The selector must match one finite sample. The check reports that number
and a policy result when the sample falls outside `min` or `max`.
Missing, ambiguous and unreadable metrics produce monitor errors.
The viewer does not receive the label selectors or authentication references.
The check records exporter-reported evidence.

`adapter.token_env` supplies a bearer token. To use Basic Auth, set
`adapter.prometheus.basic_auth_password_env` and optionally
`basic_auth_user_env`. For Uptime Kuma, select `monitor_status` by
`monitor_name` and use the API key as the Basic Auth password.
Private CA files and configured proxy paths follow the probe's TLS and
routing rules. [Text format](https://prometheus.io/docs/instrumenting/exposition_formats/),
[Uptime Kuma metrics](https://github.com/louislam/uptime-kuma/wiki/Prometheus-Integration)

Run `go test ./internal/probe -run TestPrometheusCheck` for the local fixture.
