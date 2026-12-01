# sing-box Clash API

Set the check kind to `sing-box` and `target` to the Clash API base URL.
Set `adapter.token_env` to the controller secret's environment variable
when authentication is enabled. The expected mode is optional. A
`root_proxy` makes the check confirm that the named group reports a current
selection. Upstream member names stay private.

The probe reads `GET /configs` and optionally `GET /proxies`. Each response
has a 1 MiB limit. The two reads describe the engine's configuration and
selected group. The latest mode may be `rule`, `global`, `direct`, or
`custom` in the facts. A configured mode mismatch is a policy result.
[Clash API configuration](https://sing-box.sagernet.org/configuration/experimental/clash-api/)

Run `go test ./internal/probe -run TestSingBoxReads` for the local fixture.
