#!/usr/bin/env python3
"""Exercise MEL against two isolated Yggdrasil nodes over local sockets."""
from contextlib import ExitStack
import json
import os
from pathlib import Path
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.request import ProxyHandler, build_opener


def free_port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def wait_for(probe, condition):
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        value = probe()
        if condition(value):
            return value
        time.sleep(0.1)
    raise RuntimeError(f"diagnostics check did not reach its expected state: {value}")


def start(stack, root, name, args, env=None):
    log = stack.enter_context((root / f"{name}.log").open("w", encoding="utf-8"))
    proc = subprocess.Popen(args, cwd=root, env=env, stdout=log, stderr=log)

    def stop():
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()

    stack.callback(stop)
    return stop


def write_config(path, config):
    with open(path, "x", encoding="utf-8", opener=lambda name, flags: os.open(name, flags, 0o600)) as out:
        json.dump(config, out)


def main():
    if len(sys.argv) != 3:
        raise SystemExit("usage: smoke-yggdrasil.py MEL_BINARY YGGDRASIL_BINARY")
    mel, ygg = (str(Path(arg).resolve()) for arg in sys.argv[1:])
    with tempfile.TemporaryDirectory(prefix="mel-ygg-") as tmp, ExitStack() as stack:
        root = Path(tmp)
        admin_a = root / "a.sock"
        peer_port = free_port()

        def node(name, admin, listeners, peers):
            cfg = json.loads(subprocess.check_output([ygg, "-genconf", "-json"]))
            cfg.update(AdminListen=f"unix://{admin}", IfName="none", MulticastInterfaces=[],
                       Listen=listeners, Peers=peers, InterfacePeers={})
            path = root / f"{name}.json"
            write_config(path, cfg)
            return start(stack, root, name, [ygg, "-useconffile", str(path)])

        def cli():
            result = subprocess.run([mel, "inspect", "yggdrasil", "--socket", str(admin_a)],
                                    capture_output=True, text=True, timeout=5)
            snapshot = json.loads(result.stdout)
            assert (result.returncode == 0) == (snapshot["state"] == "observed")
            return snapshot

        stop_a = node("a", admin_a, [f"tcp://127.0.0.1:{peer_port}"], [])
        idle = wait_for(cli, lambda result: result["state"] == "observed")
        assert idle["peers"] == {"reported": 0, "up": 0, "down": 0}

        node("b", root / "b.sock", [], [f"tcp://127.0.0.1:{peer_port}"])
        connected = wait_for(cli, lambda result: result.get("peers", {}).get("up") == 1)
        assert connected["scope"] == "local_daemon_diagnostics"
        assert set(connected["node"]) == {"routing_entries"}
        assert set(connected["peers"]) == {"reported", "up", "down"}

        cfg_path = root / "mel.json"
        write_config(cfg_path, {"yggdrasil_admin_socket": str(admin_a)})
        port = free_port()
        database = root / "mel.db"
        env = dict(os.environ, MEL_BIND_API=f"127.0.0.1:{port}", MEL_DATA_DIR=tmp,
                   MEL_DB_PATH=str(database))
        start(stack, root, "mel", [mel, "serve", "--config", str(cfg_path)], env)
        opener = build_opener(ProxyHandler({}))

        def get(path):
            try:
                with opener.open(f"http://127.0.0.1:{port}{path}", timeout=5) as response:
                    return response.status, json.load(response)
            except HTTPError as err:
                return err.code, json.load(err)
            except URLError:
                return None, {}

        route = "/api/v1/interoperability/yggdrasil"
        http_status, snapshot = wait_for(lambda: get(route), lambda result: result[0] == 200)
        assert http_status == 200 and snapshot["peers"] == connected["peers"]
        status, ready = get("/api/v1/readyz")
        assert status == 200 and ready["ready"] and not ready["ingest_ready"]
        with sqlite3.connect(database) as db:
            assert db.execute("select count(*) from messages").fetchone()[0] == 0
            assert db.execute("select count(*) from imported_remote_evidence").fetchone()[0] == 0

        stop_a()
        assert cli()["state"] == "unavailable"
        status, snapshot = get(route)
        assert status == 503 and snapshot["state"] == "unavailable"
    print("Yggdrasil smoke: idle, connected, unavailable, CLI/API parity, and MEL ingest boundaries passed")


if __name__ == "__main__":
    main()
