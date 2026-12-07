#!/usr/bin/env python3
"""Check MEL against a real local Reticulum daemon and a restarted collector."""
from contextlib import ExitStack
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import socket
import sqlite3
import subprocess
import sys
import tempfile
from urllib.error import HTTPError, URLError
from urllib.request import ProxyHandler, build_opener
from uuid import uuid4

from smoke_support import free_port, start, wait_for, write_config


def main():
    if len(sys.argv) != 3:
        raise SystemExit("usage: smoke-reticulum.py MEL_BINARY RETICULUM_BIN_DIR")
    mel, rns = (Path(arg).resolve() for arg in sys.argv[1:])
    with tempfile.TemporaryDirectory(prefix="mel-rns-") as tmp, ExitStack() as stack:
        root = Path(tmp)
        cfg_dir = root / "rns"
        cfg_dir.mkdir(mode=0o700)
        status_file = root / "rns-status.json"
        interface_port = free_port()
        (cfg_dir / "config").write_text(f"""[reticulum]
share_instance = yes
shared_instance_type = unix
instance_name = mel-smoke-{uuid4().hex}
enable_transport = no
\n[interfaces]
  [[private-interface-name]]
    type = TCPServerInterface
    enabled = yes
    listen_ip = 127.0.0.1
    listen_port = {interface_port}
""", encoding="utf-8")

        def collect():
            result = subprocess.run([mel, "collect", "reticulum", "--rnstatus", rns / "rnstatus",
                                     "--config-dir", cfg_dir, "--status-file", status_file],
                                    capture_output=True, text=True, timeout=8)
            snapshot = json.loads(result.stdout)
            assert (result.returncode == 0) == (snapshot["state"] == "observed")
            return snapshot

        def listening():
            try:
                with socket.create_connection(("127.0.0.1", interface_port), timeout=0.2):
                    return True
            except OSError:
                return False

        def daemon():
            stop = start(stack, root, "rnsd", [rns / "rnsd", "--config", cfg_dir])
            # Reticulum opens its application interface after starting the shared instance.
            wait_for(listening, bool)
            return stop

        stop = daemon()
        sample = wait_for(collect, lambda item: item["state"] == "observed")
        counts = sample["interfaces"]
        assert counts["online"] >= 1 and counts["reported"] == counts["online"] + counts["offline"]
        assert "private-interface-name" not in status_file.read_text()
        assert "127.0.0.1" not in status_file.read_text()
        assert status_file.stat().st_mode & 0o777 == 0o640

        cfg_path = root / "mel.json"
        write_config(cfg_path, {"reticulum_status_file": str(status_file)})
        port = free_port()
        database = root / "mel.db"
        env = {k: v for k, v in os.environ.items() if not k.startswith("MEL_")}
        env.update(MEL_BIND_API=f"127.0.0.1:{port}", MEL_DATA_DIR=tmp, MEL_DB_PATH=str(database))
        start(stack, root, "mel", [mel, "serve", "--config", cfg_path], env)
        opener = build_opener(ProxyHandler({}))

        def get(route):
            try:
                with opener.open(f"http://127.0.0.1:{port}{route}", timeout=5) as response:
                    return response.status, response.headers, json.load(response)
            except HTTPError as error:
                return error.code, error.headers, json.load(error)
            except URLError:
                return None, {}, {}

        route = "/api/v1/interoperability/reticulum"
        code, headers, response = wait_for(lambda: get(route), lambda item: item[0] == 200)
        assert code == 200 and headers["Cache-Control"] == "no-store" and response["interfaces"] == counts
        inspected = json.loads(subprocess.check_output([mel, "inspect", "reticulum", "--status-file", status_file]))
        assert inspected["sampled_at"] == response["sampled_at"] and inspected["interfaces"] == counts

        record = json.loads(status_file.read_text())
        record["sampled_at"] = (datetime.now(timezone.utc) - timedelta(minutes=3)).isoformat()
        status_file.write_text(json.dumps(record))
        code, _, response = get(route)
        assert code == 503 and response["state"] == "stale" and "interfaces" not in response

        stop()
        assert collect()["state"] == "unavailable"
        code, _, response = get(route)
        assert code == 503 and response["state"] == "unavailable" and "interfaces" not in response

        daemon()
        wait_for(collect, lambda item: item["state"] == "observed")
        assert get(route)[2]["state"] == "observed"
        code, _, ready = get("/api/v1/readyz")
        assert code == 200 and ready["ready"] and not ready["ingest_ready"]
        with sqlite3.connect(database) as db:
            assert db.execute("select count(*) from messages").fetchone()[0] == 0
            assert db.execute("select count(*) from imported_remote_evidence").fetchone()[0] == 0

    print("Reticulum smoke: real daemon collection, redaction, stale data, outage, recovery, and ingest isolation passed")


if __name__ == "__main__":
    main()
