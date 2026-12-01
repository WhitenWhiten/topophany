# Xray and V2Ray traffic counters

The `xray` and `v2ray` checks issue a StatsService GetStats RPC for the
single counter named in `adapter.proxy_stats.counter`. Optional inclusive
`min` and `max` compare the total number of bytes. The only reported sample
fact is the exact integer total. The counter's tag stays private.

Enable the daemon's StatsService and point the check at a literal loopback
host:port. The worker uses the daemon's local uncompressed gRPC interface.
The call omits the reset flag. Missing or unreadable counters return a
monitor error. [Xray StatsService](https://github.com/XTLS/Xray-core/blob/main/app/stats/command/command.proto),
[V2Ray StatsService](https://github.com/v2fly/v2ray-core/blob/master/app/stats/command/command.proto)

Run `go test ./internal/probe -run TestProxyStats` for the local wire fixture.
