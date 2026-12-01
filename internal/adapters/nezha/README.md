# Nezha Dashboard external resources

Use `adapter: "nezha"`, a Dashboard base URL, and `credential_env` pointing to
a Bearer token. Prefer a Dashboard personal access token with
`nezha:inventory:read` and an allowlist of server IDs. The adapter makes one
`GET /api/v1/server` request per collection. Private CA, pinned resolution,
proxy routes and collection budgets use the regular source settings.

For each external check set `external.report` to `resource` and
`external.object` to the decimal server ID as a string, for example `"42"`.
Use `external.primary_disk: "aggregate"` for disk display and assertions.
CPU percent and memory and disk byte counters are taken from the visible
server's agent state and host totals. Freshness is based on the Dashboard's
`last_active` receive time. Omitted counters, including omitted zeroes,
are unavailable for assertions. Server names, notes and network addresses
are discarded. A resource report is separate from service availability.

The synthetic fixtures model Dashboard v2.3.14. [Nezha API contract](https://nezha.wiki/en_US/guide/api.html#get-server-list)
