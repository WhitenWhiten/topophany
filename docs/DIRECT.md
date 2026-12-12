# Direct resource and status reads

Direct connects the `topo` process to Beszel, Komari, CF-Server-Monitor,
Nezha Dashboard or a published Uptime Kuma status page. It runs without a Topophany collector. The Servers
page shows CPU, memory and disk, plus the upstream's network rates, swap and
1/5/15-minute load averages when present.

The supported resource mapping is Beszel v0.21.0 plus the four-integer `mem`
schema documented in the [adapter guide](../internal/adapters/beszel/README.md).
Authentication uses ordinary PocketBase `users` password/refresh endpoints, as
specified in the [Records API](https://pocketbase.io/docs/api-records/#auth-refresh).
The new authentication workflow has synthetic loopback coverage. It has not been
validated by logging into a user's Hub; arbitrary Beszel/PocketBase versions,
SSO and complete MFA flows are not promised. Recognized MFA requires a token.
Komari supports the pinned 1.6.0 resource schema, API keys and anonymous public
nodes. CF-Server-Monitor supports public reads and pre-issued Worker JWTs.
Komari, CF-Server-Monitor and Nezha report aggregate disk usage. Uptime Kuma
provides reported monitor status and latency, not host resource metrics. A profile can mix supported
adapters, with separate credentials, selected nodes and polling per source.

## Connect a source with the wizard

Run `topo setup --task direct` and enter the profile name, source ID, display
name, adapter and URL. Use the Hub base URL for `beszel`, the server base URL
for `komari`, the Worker base URL for `cf-server-monitor`, the Dashboard base
URL for `nezha`, or the published `/status/SLUG` URL for `uptime-kuma`.

The wizard lists the authentication modes for the adapter. Enter secrets at
the masked prompt or use a private `--credential-file`. The `env` mode takes
the name of an environment variable. For a private HTTPS CA, enter its PEM
path at the terminal prompt or pass `--ca-file`. For a LAN HTTP URL,
explicitly confirm HTTP when prompted or pass `--allow-insecure`.

The wizard checks credentials before connecting. A Beszel account can use
up to 256 UTF-8 bytes and its password up to 4096 UTF-8 bytes. Tokens must
contain 1 to 1024 printable ASCII characters without spaces. The masked
prompt accepts up to 512 characters. Use a private file for longer values.

Choose up to 20 objects using the displayed numbers, such as `#1,#3`, or
their upstream IDs. After saving the profile, setup reads the selected objects
from that source and prints the readings with their upstream sample times.
It reports missing or stale samples and connection errors alongside the saved
profile.

Run `topo setup --task direct --reauth` to choose an existing profile and
source ID and supply new authentication. The credential must have access to
the selected objects. For a changed private CA, pass its new PEM path with
`--ca-file`.

## Configure through stdin

`topo sources list --json` lists direct profiles without contacting the network.
It is separate from `topo monitor stream --profiles`, which continues to list
collector client profiles only. The private root defaults to
`os.UserConfigDir()/topophany/direct`; `--direct-root /absolute/path` overrides it
for every direct read/configuration command. Direct never reads `credentials.json`.
Directories are 0700 and private files 0600 on POSIX.

`inspect`, `save`, `remove` take one JSON object through EOF via `--json-stdin`.
Passwords and tokens belong in stdin, never command arguments. These commands
return one JSON envelope: `schema`, `request_id`, `ok`, and either `data` or
`error:{code,message,retryable}`. Exit codes are 0 success, 1 business/network/
storage failure, 2 invalid command/JSON/known-field structure. Unknown extension
fields are ignored. Input/output limits are 256 KiB / 1 MiB.

For an advanced environment-based setup, first provision `TOPO_BESZEL_TOKEN` in
this process's environment using your own secret workflow, then send:

```sh
topo sources inspect --json-stdin <<'JSON'
{"schema":1,"request_id":"inspect-1","profile":"desktop","source":{"id":"bs-00000000000000000000000000000001","name":"Home Beszel","adapter":"beszel","url":"https://beszel.example.invalid"},"auth":{"mode":"env","name":"TOPO_BESZEL_TOKEN"}}
JSON
```

The URL above is illustrative. Use the discovered **systems.id**, never a server
name, for selection. New clients generate `bs-` plus a UUID's lowercase 32 hex
characters, retaining that ID across save retries. Inspect does not create files,
keep a draft token or save a password. Authentication is checked independently
of whether system discovery returns any systems. A truncated discovery result
is marked `truncated:true`; it is not the complete list.

Save repeats the source and authentication union and adds `base_revision` and
`selected_objects`. First creation uses `base_revision:""`; subsequent edits use
the revision returned by list/save/remove. The selected ID here is synthetic:

```json
{"schema":1,"request_id":"save-1","profile":"desktop","base_revision":"","source":{"id":"bs-00000000000000000000000000000001","name":"Home Beszel","adapter":"beszel","url":"https://beszel.example.invalid"},"auth":{"mode":"env","name":"TOPO_BESZEL_TOKEN"},"selected_objects":["000000000000000"]}
```

Other auth forms are `{mode:"password",identity,password}`, `{mode:"token",token}`
and `{mode:"saved"}`. They are strictly exclusive. Saved requires the same existing
profile, source, adapter, URL and `ca_file` path. To change the trusted CA path,
supply explicit authentication when saving the change. Password mode stores the login result, never the
password; list reports auth_mode=password. Env stores only a reference. Replacing
an env token with another principal requires explicit reauthentication/save.

Save upserts one source and preserves other sources. Names come from discovery.
Generated nodes are `source_id + "." + object_id`; the original object ID remains
separate. Renaming does not change identity. Source defaults are 60s collection,
8s timeout, 180s contact and data windows. Generated resource-only bindings set
`max_pages` explicitly and `primary_disk:"root"`; root is the adapter's primary
filesystem ID, not a guessed `/` mount. No alarm thresholds or native active
probes are inserted. Limits: 64 sources/profile, 20 objects/source, 256 objects/
profile, 128 template rows. Accepted state is bounded to 32 MiB/profile and
4 MiB/source when multiple sources exist; collection batches remain limited to
2 MiB. These bounds accommodate the full 256-sample identity history for all
256 objects, including Komari's longer sample IDs. They bound encoded state,
not process RSS.

Remove takes `{schema:1,request_id,profile,base_revision,source_id}`. It only removes
that local source, never an upstream system; the last removal preserves an empty
profile. A conflict requires list and review before retry, without automatic
overwrite. Stable source IDs also make an uncertain save outcome recoverable:
list first, then retry using the same source ID and the current revision.

Credentials are committed before a configuration can reference them. Failures
before publication preserve the old profile. A storage error after an uncertain
filesystem replacement must be reconciled by list; a potentially referenced
credential is retained. Renewals coordinate per credential reference across
processes, then check the current reference and version under the commit lock.
A late response cannot restore a removed source or overwrite a newer credential.
Renewal does not change profile_revision or dataset_id. No password is retained
for an expired nonrenewable token. A renewable token renews within the minute
before its expiry; a nonrenewable token, which has no refresh, stays usable
until it expires.

## HTTP on a LAN or Tailscale network

HTTPS is the default for non-loopback URLs. To use HTTP through the JSON API,
explicitly set `source.allow_insecure:true` in both inspect and save requests:

```json
{"id":"km-home","name":"Home Komari","adapter":"komari","url":"http://100.86.138.20:25774","allow_insecure":true,"interval_seconds":30}
```

The same option supports Beszel, LAN IPs and hostnames. It permits HTTP for
authentication, discovery and resource reads for that source. The setting is
saved with the profile and returned by inspect/list; subsequent TUI, status,
show and monitor reads use it automatically. Include it again when editing an
HTTP source, including with saved authentication. Omitting it or setting it to
false keeps the default policy; literal loopback HTTP needs no opt-in.

HTTP sends passwords and tokens without TLS; use this option only on a network
you trust. It does not disable certificate verification for HTTPS URLs. The
client-mode `--allow-insecure` flag does not override a direct profile: the
consent belongs to each source. Capability discovery advertises
`direct.allow_insecure:true` when this field is supported.

## Configure Komari

Use `adapter:"komari"` with the same inspect/save/list/remove commands. Auth
supports `{mode:"token",token:"RAW_ADMIN_API_KEY"}`, `{mode:"env",name:"TOPO_KOMARI_API_KEY"}`,
`{mode:"saved"}`, or `{mode:"anonymous"}` for public nodes. Password login and
PocketBase token refresh do not apply. API keys are opaque and nonrenewable;
an authentication failure requires replacing the key or retrying explicitly.
Changing an environment key requires inspect/save with explicit `env` auth;
`saved` and resource reads reject an environment key with a changed fingerprint.
Saved credentials are bound to both the adapter and exact base URL.

With the API key already provisioned in the environment:

```sh
topo sources inspect --json-stdin <<'JSON'
{"schema":1,"request_id":"komari-inspect","profile":"desktop","source":{"id":"km-home","name":"Home Komari","adapter":"komari","url":"https://komari.example.com","interval_seconds":30},"auth":{"mode":"env","name":"TOPO_KOMARI_API_KEY"}}
JSON
```

Use the discovered canonical lowercase client UUID in `selected_objects`:

```sh
topo sources save --json-stdin <<'JSON'
{"schema":1,"request_id":"komari-save","profile":"desktop","base_revision":"","source":{"id":"km-home","name":"Home Komari","adapter":"komari","url":"https://komari.example.com","interval_seconds":30},"auth":{"mode":"env","name":"TOPO_KOMARI_API_KEY"},"selected_objects":["d4c8d9a1-4ec5-4c1b-9b95-4c1c8f930b0d"]}
JSON
topo --source direct --profile desktop
```

Replace the example URL and UUID. For an existing profile, use the revision
returned by `sources list --json` as `base_revision`. For anonymous reads,
replace auth with `{"mode":"anonymous"}` in both requests.

Authenticated discovery reads only `GET /api/admin/client/list` (a raw array).
The endpoint requires administrator access, so a successful empty listing still
verifies the API key. Anonymous discovery reads only `GET /api/nodes` (a success
envelope). There is no fallback from authenticated discovery to guest reads;
the public endpoint cannot validate a key. Only UUIDs and sanitized names leave
the discovery adapter; private agent tokens, addresses and other fields are
discarded. Discovery is bounded to 1000 nodes and a 1 MiB response, and refuses
an oversized listing rather than selecting from a silently incomplete result.

Generated bindings use `primary_disk:"aggregate"`. Collection reuses the
GET-only resource adapter at `/api/recent/<uuid>` with the same sample identity,
exact byte counters and upstream receive time. The recent cache holds about
one minute of reports; a 30-second interval is shown above to reduce missed
reporting bursts. The shared default remains 60 seconds. Online presence,
per-filesystem disks and history are unsupported. See the
[Komari adapter guide](../internal/adapters/komari/README.md) for mapping limits.

## Configure CF-Server-Monitor

Run `topo setup --task direct` and select `cf-server-monitor`. Enter the Worker
base URL and select the UUIDs of the servers you want to view. For a public
Worker choose `anonymous`. For a private Worker choose `token` and enter the
JWT issued by the Worker. Setup reads the token without echo in a terminal or
from a private file supplied with `--credential-file`.

```sh
topo --source direct --profile desktop --page servers
```

The JSON configuration commands use the same `adapter: "cf-server-monitor"`
and accept `anonymous`, `token`, `env` or `saved` auth. For example, with the
JWT already in the named environment variable:

```sh
topo sources inspect --json-stdin <<'JSON'
{"schema":1,"request_id":"cfsm-inspect","profile":"desktop","source":{"id":"cfsm-home","name":"Home Worker","adapter":"cf-server-monitor","url":"https://cfsm.example.invalid"},"auth":{"mode":"env","name":"TOPO_CFSM_JWT"}}
JSON
```

Save with the same source and auth, the selected UUIDs in `selected_objects`,
and the profile's `base_revision`. Use an empty revision for a new profile.
JWTs expire. Save an updated token or repeat the explicit `env` save after
changing the variable. Saved auth is bound to the exact Worker URL and
credential.

Discovery reads `GET /api/servers`, with an additional `GET /api/config` to
verify a configured JWT. It returns up to 1,000 IDs and sanitized names within
a 1 MiB response budget. Each poll reads `GET /api/server?id=<uuid>` for the
selected servers. Resource readings retain the Worker's original
`last_updated`. [Worker adapter guide](../internal/adapters/cfservermonitor/README.md)

## Read current resources and reported status

```sh
topo --source direct --profile desktop
topo --source direct --profile desktop --json --wait 15s
topo status --source direct --profile desktop --json
topo show servers --source direct --profile desktop --json
topo show servers SOURCE_ID.OBJECT_ID --source direct --profile desktop
```

`--json` retains the standard Snapshot; status and show retain their existing
view shapes and add structured source status. One-shot commands wait for all
first attempts or an overall deadline (default 15s, `--wait 0..5m`), output what
is known including missing/loading resources, and close their own session.
Status exits 0 acquisition ready, 2 some selected samples need attention, 3 no current samples,
4 all selected sources failed contact. Configuration/argument errors exit 1.
`history --source direct` always returns `history_unsupported_in_direct_mode`,
even for an unknown check. The TUI identifies direct reported reads and
explains that resource history is unsupported.
`topo problems --source direct` returns `problems_unsupported_in_direct_mode`
before loading a profile or polling a source. Direct reports cannot confirm
incidents. Use `topo status --source direct --profile NAME` for current readings.

Each process independently polls; two processes may see different records because
of timing. They share configuration/credentials but no samples or confirmation
counts. Equal evidence, config and evaluation time give equal judgments.

For file output:

```sh
topo monitor configure desktop --source direct --profile desktop --output /absolute/path/metrics.json
topo monitor run desktop
```

The default direct template uses `sources.status` as its bar and
`servers.list` with each server's current `resource_metrics` when available.
Custom templates can request `server.card` and the node-scoped
`resource.*` scalars in the [monitor reference](REFERENCE.md#persistent-monitor-panels). File operations
show/preview/path/export keep their previous meanings. File output cannot overlap
the private direct root. An explicit --direct-root on configure is retained in
that local monitor configuration; run can override it for integration tests.

## Stream and freshness

`topo monitor stream --capabilities` advertises `direct.schema=1`, config_api=1,
adapters=[beszel,komari,cf-server-monitor,nezha,uptime-kuma], retry and hard limits. Capability discovery does no filesystem,
credential or Hub I/O. Do not use the binary version as a feature test.

The [D1 specification and fixtures](contracts/direct-v1/contract.md) define exact
request/frame fields. A new valid request immediately emits running + loading.
Failures remain source-scoped data, including missing or invalid local CA files.
Other sources continue reading while the affected source reports `tls_error`;
repairing its CA file allows a later retry to recover. Invalid requests and revision conflicts keep
the previous request installed. Every explicit request reloads public config;
there is no mandatory file watcher. Template, display interval and observer
changes preserve collection. Changed acquisition settings replace only affected
source loops and reject their late execution generations.

Source polling is independent of the 5s default display cadence. Desktop transient
backoff is approximately 5/10/20/40/60s, capped and jittered; collector/worker
backoff is unchanged. retry_nonce triggers an explicit coalesced retry with a 5s
per-source debounce and never overrides Retry-After. The session retains 1024
nonce identities; further new values are rejected with state_budget rather than
evicting old identities and retrying a replay. Permanent authentication and
permission failures wait for explicit retry or new authentication. A refreshable
401 permits one renewal/read retry; another 401 stops that cycle.

A record's sample time is its adapter's upstream timestamp (for example Beszel
`created`, Nezha `last_active` or Kuma heartbeat `time`), not receipt, contact or publication.
Repeated reads can renew successful Hub contact but cannot renew that sample.
Counts partition selected objects into current/stale/missing. When all sources
are connected but no samples are current and at least one is expired,
`sources_status.reason` (and the `sources.status` value) is `samples_stale`.
This distinguishes expired readings from failed source contact without changing
the existing state vocabulary. `attention` counts
stale+missing selected objects, including status monitors, not incidents. Origin identifies the selected resource's
actual adapter/source/object; Beszel is not the machine's provider. Unknown
provider/location remains unknown. Empty profiles are no_data, never ready.

Bar widgets must label direct data as an as-of snapshot and expire at the first
relevant row/resource deadline. The previous 30m+15m widget lease cannot extend
resource validity. Tokens never belong in stream frames or App Group handoffs.

## Synthetic acceptance Hub

Build and test with isolated directories:

```sh
make build
python3 scripts/direct-contract.py --topo "$PWD/bin/topo" --out "$(mktemp -d /tmp/topophany-direct.XXXXXX)"
python3 scripts/direct-contract.py --serve-fixture-hub --ready-file /absolute/new/temp/ready.json
```

The latter binds literal 127.0.0.1 and runs until SIGINT/SIGTERM. Its new 0600
ready file contains only the synthetic URL, login, token and system IDs. Options:
`--objects 0..1001`; `--scenario ready|missing|stale|auth_required|forbidden|rate_limited|unavailable|mfa`;
`--delay-seconds 0..60` simulates timeout. Rate limit uses Retry-After:60; stale
returns a fixed record already 600s old; missing returns a successful empty stats
list. Ordinary fixture records stay unchanged after startup, allowing expiry
checks with a short max_age_seconds. Restart with ready to exercise reconnect.
Canonical serialization fixtures use the separate fixed clock
2026-10-21T12:00:00Z and synthetic identifiers. Live harness timing is relative to
its startup. See [HANDOFF](contracts/direct-v1/HANDOFF.md) for actual test evidence.

## Move a profile to collector-backed monitoring

```sh
topo sources export --profile desktop --observer source-worker --output collector-topology.json
```

The exporter reads the selected profile without contacting its sources or reading
credential records. It preserves project identity, source/object selections,
node IDs, resource-check IDs and primary-disk semantics. All exported checks are
paused, and the new file is private; existing output files are refused. The
result lists one distinct credential environment variable per authenticated
source. Provision tokens separately, review and enable the intended checks,
then use `topo setup` to prepare collector and worker bundles.

Direct-only consent for non-loopback HTTP cannot be copied into topology JSON.
Configure a verified HTTPS source before exporting such a profile. Anonymous
sources need no credential variable. Beszel renewable login tokens need
an appropriate runtime credential lifecycle; the collector adapter does not
inherit the direct profile's login renewal session.

After `topo doctor` confirms current samples, select the collector profile in
Data sources settings. Node IDs are unchanged. In Data sources settings, choose **Use pins from direct
profile** to copy the original selection into the collector profile; pin sets
are scoped per profile, so switching alone does not overwrite collector pins. Keep the direct profile until the new deployment is verified.
There is no direct history to import and the exporter never claims to migrate it.


## Nezha Dashboard

Choose `nezha` in `topo setup --task direct`, enter the Dashboard base URL and
supply a Bearer token from a private `--credential-file` or the masked terminal
prompt. JSON setup accepts `auth.mode: "token"`, `"env"` or `"saved"`; password
login and anonymous access are not supported. Token values are nonrenewable and
environment values are fingerprint-bound: explicitly save with env auth after
rotating the variable. Discovery offers decimal server IDs as strings, with
sanitized server names; select only the intended IDs.

```json
{"schema":1,"request_id":"nezha-inspect","profile":"desktop","source":{"id":"nz-home","name":"Nezha Dashboard","adapter":"nezha","url":"https://nezha.example.invalid"},"auth":{"mode":"env","name":"TOPO_NEZHA_TOKEN"}}
```

Pass that object to `topo sources inspect --json-stdin`. To save it, add
`"base_revision":""` and `"selected_objects":["42"]`, then use
`topo sources save --json-stdin`. Subsequent changes use the returned revision.
CPU, memory and aggregate disk keep `last_active` as their upstream sample time;
network rates, swap and load averages use the same sample time. Missing fields
remain unknown. Ordinary collector topology bindings can add
resource assertions; direct setup keeps its existing resource-only selection
contract and does not infer service availability.

## Uptime Kuma public status pages

Choose `uptime-kuma`, a published URL such as
`https://status.example.invalid/status/public`, and `anonymous` authentication.
Subdirectory mounts such as `/monitor/status/public` are supported. Only public
status-page APIs are used; no administrator credentials, Socket.IO login, private
monitor enumeration, or API-token endpoints are used.

```json
{"schema":1,"request_id":"kuma-inspect","profile":"desktop","source":{"id":"kuma-home","name":"Public monitors","adapter":"uptime-kuma","url":"https://status.example.invalid/status/public"},"auth":{"mode":"anonymous"}}
```

Inspect and save as above using decimal monitor IDs, for example
`"selected_objects":["42"]`. A saved anonymous configuration can use
`auth.mode: "saved"`; token, env and password auth are rejected. Each collection
rechecks `config.published` and public monitor membership, then reads heartbeat
history. The newest returned heartbeat's own UTC time controls freshness;
repeated cached responses do not extend it. Down/up map to reported down/up;
pending and maintenance map to unknown. Missing or malformed sample times never
become a current report using the fetch time. A removed monitor or unpublished
page cannot provide a fresh replacement sample.

The direct Overview links to **Uptime Kuma monitors** with the `6` key. The
Checks list and `topo status --source direct --profile PROFILE` show each
monitor's reported status, latency and last heartbeat. As a heartbeat expires,
the current status becomes unknown and the last heartbeat time remains visible.
The JSON snapshot carries these reports in `snapshot.external`.
For ordinary collector sources, use
`max_pages: 2` (metadata plus heartbeat), no `credential_env`, `report: "status"`,
and the same numeric monitor ID. See the [Kuma mapping](../internal/adapters/uptimekuma/README.md).
