const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const { randomBytes } = require("node:crypto");
const { createServer } = require("node:net");
const { setTimeout: delay } = require("node:timers/promises");
const { io } = require("socket.io-client");

const base = "http://127.0.0.1:3001";
const slug = "topophany-acceptance";
const profile = "acceptance";
const root = "/tmp/topophany-kuma-direct";
const monitorName = "Isolated TCP monitor";
const source = { id: "kuma", name: "Acceptance Kuma", adapter: "uptime-kuma", url: base + "/status/" + slug };
const direct = ["--source", "direct", "--profile", profile];

function topo(args, input, wanted = 0) {
    const call = spawnSync("/tmp/topo", [...args, "--direct-root", root], {
        input, encoding: "utf8", timeout: 18000,
    });
    if (call.error) throw call.error;
    assert.equal(call.status, wanted, "unexpected Topophany exit " + call.status + ": " + call.stderr);
    return call.stdout;
}

async function waitFor(label, duration, read) {
    const deadline = performance.now() + duration;
    while (performance.now() < deadline) {
        const result = await read();
        if (result) return result;
        await delay(500);
    }
    throw new Error("timed out waiting for " + label);
}

async function heartbeat(id, query = "") {
    const response = await fetch(base + "/api/status-page/heartbeat/" + slug + query, {
        signal: AbortSignal.timeout(2500),
    });
    assert.equal(response.status, 200);
    const body = await response.json();
    return body.heartbeatList[id]?.at(-1);
}

function upstreamTime(beat) {
    return Date.parse(beat.time.includes("T") ? beat.time : beat.time.replace(" ", "T") + "Z");
}

function latest(wantedStatus, freshness) {
    const snapshot = JSON.parse(topo([...direct, "--json"]));
    assert.equal(snapshot.external.length, 1);
    const binding = snapshot.external[0];
    assert.equal(binding.freshness, freshness);
    assert.equal(binding.report.status.status, wantedStatus);
    assert.equal(binding.time_basis, "upstream_sample");
    return { binding, revision: snapshot.direct.profile_revision };
}

function expectMonitorRow(status, freshness, heartbeatAt, latencyMS) {
    const table = JSON.parse(topo(["show", "checks", "--json", ...direct]));
    const row = table.rows.find((candidate) => candidate.title === monitorName);
    assert.ok(row);
    assert.equal(row.cols[table.columns.indexOf("KIND") - 1], "Kuma · " + status);
    assert.equal(row.cols[table.columns.indexOf("FRESHNESS") - 1], freshness);
    const heartbeat = row.cols[table.columns.indexOf("LAST HEARTBEAT") - 1];
    assert.equal(Date.parse(heartbeat), Math.floor(Date.parse(heartbeatAt) / 1000) * 1000);
    const latency = row.cols[table.columns.indexOf("TIME") - 1];
    assert.equal(latency, latencyMS === undefined ? "—" : latencyMS + " ms reported");
}

async function main() {
    await waitFor("the Kuma HTTP listener", 35000, async () => {
        try {
            const response = await fetch(base, { redirect: "manual", signal: AbortSignal.timeout(2000) });
            return response.status < 500;
        } catch {
            return false;
        }
    });
    const socket = io(base, { timeout: 4000, reconnection: false });
    const target = createServer((conn) => conn.end());
    const request = async (event, ...args) => {
        const result = await socket.timeout(7000).emitWithAck(event, ...args);
        assert.equal(result?.ok, true, event + " failed: " + (result?.msg || "no response"));
        return result;
    };
    try {
        await new Promise((resolve, reject) => {
            socket.once("connect", resolve);
            socket.once("connect_error", reject);
        });
        const password = randomBytes(24).toString("hex");
        await request("setup", "acceptance", password);
        await request("login", { username: "acceptance", password, token: "" });
        await new Promise((resolve, reject) => {
            target.once("error", reject);
            target.listen(0, "127.0.0.1", resolve);
        });
        const monitor = await request("add", {
            name: monitorName, type: "port", hostname: "127.0.0.1", port: target.address().port,
            interval: 20, retryInterval: 20, maxretries: 0, active: true,
            accepted_statuscodes: ["200-299"], notificationIDList: {}, conditions: [],
            kafkaProducerBrokers: [], kafkaProducerSaslOptions: {}, rabbitmqNodes: [],
        });
        const id = monitor.monitorID;
        assert.ok(Number.isInteger(id) && id > 0);
        await request("addStatusPage", "Topophany acceptance", slug);
        const { config } = await request("getStatusPage", slug);
        await request("saveStatusPage", slug, config, config.icon || "/icon.svg", [
            { name: "Acceptance", monitorList: [{ id }] },
        ]);
        await waitFor("an up heartbeat", 23000, async () => {
            // Use a separate cache key until Kuma has generated its first beat.
            return (await heartbeat(id, "?readiness=" + Date.now()))?.status === 1;
        });
        const setup = [profile, source.id, source.name, source.adapter, source.url, "anonymous", "#1", ""].join("\n");
        assert.match(topo(["setup", "--task", "direct"], setup), /Isolated TCP monitor reported at/);
        const up = latest("up", "fresh");
        assert.equal(Date.parse(up.binding.sampled_at), upstreamTime(await heartbeat(id)));
        assert.ok(Number.isInteger(up.binding.report.status.latency_ms));
        expectMonitorRow("up", "fresh", up.binding.sampled_at, up.binding.report.status.latency_ms);
        assert.match(topo(["status", ...direct]), /Uptime Kuma monitors/);
        console.log("PASS live Kuma up heartbeat and latency");

        await new Promise((resolve) => target.close(resolve));
        // The unmodified public endpoint caches heartbeats for one minute.
        const downHeartbeat = await waitFor("a public down heartbeat", 75000, async () => {
            const beat = await heartbeat(id);
            return beat?.status === 0 ? beat : null;
        });
        const down = latest("down", "fresh");
        assert.equal(Date.parse(down.binding.sampled_at), upstreamTime(downHeartbeat));
        expectMonitorRow("down", "fresh", down.binding.sampled_at, down.binding.report.status.latency_ms);
        assert.ok(Date.parse(down.binding.sampled_at) > Date.parse(up.binding.sampled_at));
        console.log("PASS live Kuma down heartbeat");

        await request("pauseMonitor", id);
        topo(["sources", "save", "--json-stdin"], JSON.stringify({
            schema: 1, request_id: "expire-heartbeat", profile, base_revision: down.revision,
            source: { ...source, max_age_seconds: 1 }, auth: { mode: "saved" },
            selected_objects: [String(id)],
        }));
        await delay(Math.max(0, Date.parse(down.binding.sampled_at) + 2000 - Date.now()));
        const stale = latest("down", "stale");
        assert.equal(stale.binding.sampled_at, down.binding.sampled_at);
        expectMonitorRow("unknown", "stale", down.binding.sampled_at);
        assert.match(topo(["status", ...direct], undefined, 3), /unknown.*stale/);
        console.log("PASS cached Kuma heartbeat expires at its original sample time");
    } finally {
        if (target.listening) target.close();
        socket.close();
    }
}

main().catch((error) => {
    console.error(error.stack);
    process.exitCode = 1;
});
