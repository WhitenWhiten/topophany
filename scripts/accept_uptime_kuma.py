#!/usr/bin/env python3
"""Verify direct monitoring against a disposable, pinned Uptime Kuma service."""

import os
from pathlib import Path
import secrets
import signal
import subprocess
import sys
import tempfile


REPO = Path(__file__).resolve().parents[1]
IMAGE = ("louislam/uptime-kuma:2.0.2@"
         "sha256:4c364ef96aaddac7ec4c85f5e5f31c3394d35f631381ccbbf93f18fd26ac7cba")


def main():
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(130))
    arch = subprocess.check_output(
        ["docker", "info", "--format", "{{.Architecture}}"], text=True, timeout=15
    ).strip()
    goarch = {"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}[arch]
    name = "topo-kuma-accept-" + secrets.token_hex(6)
    with tempfile.TemporaryDirectory(prefix="topo-kuma-accept-") as tmp:
        binary = Path(tmp) / "topo"
        subprocess.run(
            ["go", "build", "-o", str(binary), "./cmd/topo"],
            cwd=REPO, env=dict(os.environ, GOOS="linux", GOARCH=goarch, CGO_ENABLED="0"),
            check=True, timeout=120,
        )
        try:
            subprocess.run(
                ["docker", "run", "-d", "--rm", "--init", "--network", "none",
                 "--name", name, "--label", "org.topophany.acceptance=uptime-kuma",
                 "--tmpfs", "/app/data", "--env", "UPTIME_KUMA_DB_TYPE=sqlite", IMAGE],
                check=True, timeout=600, stdout=subprocess.DEVNULL,
            )
            subprocess.run(["docker", "cp", str(binary), name + ":/tmp/topo"], check=True, timeout=20)
            with (REPO / "deploy/adapter-lab/uptime-kuma.js").open("rb") as fixture:
                subprocess.run(
                    ["docker", "exec", "-i", "-w", "/app", name, "node", "-"],
                    stdin=fixture, check=True, timeout=175,
                )
        except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
            subprocess.run(["docker", "logs", "--tail", "30", name], timeout=10)
            raise
        finally:
            subprocess.run(
                ["docker", "rm", "-f", "-v", name], timeout=20,
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
            remaining = subprocess.check_output(
                ["docker", "ps", "-aq", "--filter", "name=^/" + name + "$"], text=True, timeout=10,
            ).strip()
            if remaining:
                raise RuntimeError("Uptime Kuma acceptance container was not removed")


if __name__ == "__main__":
    main()
