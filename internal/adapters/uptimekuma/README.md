# Uptime Kuma public status

Use `adapter: "uptime-kuma"` and the published status-page URL, including
`/status/SLUG`. Use HTTPS except explicitly permitted local/direct HTTP.
Do not supply `credential_env`: this adapter never authenticates or enumerates
private monitors. Custom-domain root pages need their explicit `/status/SLUG`
URL. Prefix mounts such as `/monitor/status/public` are supported.

A collection makes two requests. The default page budget for this adapter is 2. The first request is
`GET /api/status-page/SLUG`, checking `config.published` and `publicGroupList`;
the second is `GET /api/status-page/heartbeat/SLUG`. Direct profiles set this
budget automatically. Bind a decimal monitor ID with `external.report: "status"`.
No resource assertions or primary disk apply to a status binding.

```json
{
  "sources": [{"id":"kuma","adapter":"uptime-kuma","observer":"home","target":"https://status.example.invalid/status/public","max_pages":2}],
  "checks": [{"id":"public-site","kind":"external","observer":"home","external":{"source":"kuma","object":"42","report":"status","node":"site","max_age_seconds":180}}]
}
```

Add the declared observer and node to the surrounding topology. Discovery
returns up to 1000 public monitor IDs/names; selection remains bounded by the
normal direct limits. Both requests obey the source's byte/time budgets and
same-origin, no-redirect transport rules.

The newest returned heartbeat supplies UTC time and optional latency in
milliseconds. Status 0 maps to down, 1 to up, and 2/3 (pending/maintenance) to
unknown. Missing timestamps, malformed data, private pages and collection
failures never synthesize current target availability. Repeat/cache reads do
not refresh the sample time. Messages, incident text, URLs and secrets are not
imported into reports. This is reported evidence, not a Topophany probe.

Wire mapping was checked against Uptime Kuma 2.0.2 in the upstream [public status-page router](https://github.com/louislam/uptime-kuma/blob/2.0.2/server/routers/status-page-router.js)
and [public heartbeat model](https://github.com/louislam/uptime-kuma/blob/2.0.2/server/model/heartbeat.js).
Run `python3 scripts/accept_uptime_kuma.py` to verify the production CLI against
an isolated Uptime Kuma 2.0.2 container with real up, down and stale heartbeats.
Authentication/private Socket.IO APIs and historical uptime percentages are outside
this adapter's contract.
