"""Process and configuration helpers for isolated protocol smoke tests."""
import json
import os
import socket
import subprocess
import time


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
