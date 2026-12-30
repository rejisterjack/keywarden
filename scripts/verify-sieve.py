"""Run a synthetic support agent against local Sieve and a disposable Keywarden demo."""
import argparse
import base64
from contextlib import closing, contextmanager
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import time
import uuid

import quickstart as demo
from quickstart import check


@contextmanager
def keywarden(folder):
    override = folder / "ports.yaml"
    override.write_text('services:\n  keywarden:\n    ports: !override ["127.0.0.1:0:8080"]\n')
    project = "kw-sieve-" + secrets.token_hex(6)
    admin = secrets.token_hex(32)
    env = {k: v for k, v in os.environ.items() if not k.startswith(("KEYWARDEN_", "COMPOSE_"))}
    env.update(KEYWARDEN_ADMIN_TOKEN=admin,
               KEYWARDEN_VAULT_KEY=base64.b64encode(secrets.token_bytes(32)).decode())

    def compose(*args):
        cmd = ["docker", "compose", "--env-file", os.devnull, "-p", project,
               "-f", "deploy/compose/docker-compose.yml", "-f", str(override), *args]
        return subprocess.check_output(cmd, cwd=Path(__file__).resolve().parents[1],
                                       env=env, text=True).strip()

    try:
        compose("up", "--build", "-d", "--wait", "--wait-timeout", "150", "keywarden")
        addr = compose("port", "keywarden", "8080")
        check(addr.startswith("127.0.0.1:"), "expected a loopback-only demo")
        demo.BASE = "http://" + addr
        demo.ready()
        yield admin
    finally:
        compose("down", "-v", "--rmi", "local")


def request(port, payload=None):
    with closing(HTTPConnection("127.0.0.1", port, timeout=5)) as conn:
        if payload is None:
            conn.request("GET", "/healthz")
        else:
            conn.request("POST", "/v1/scan", json.dumps(payload), {"Content-Type": "application/json"})
        resp = conn.getresponse()
        return resp.status, json.loads(resp.read())


@contextmanager
def sidecar(folder, binary):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    (folder / "sieve.yaml").write_text(
        f"listen_addr: 127.0.0.1:{port}\nlog_path: flags.jsonl\n"
        "rules:\n  - category: support_fixture\n    pattern: 'fixture-flag'\n    risk: blocked\n"
    )
    proc = subprocess.Popen([binary, "serve", "--config", "sieve.yaml"], cwd=folder, env={})
    try:
        for _ in range(100):
            check(proc.poll() is None, "Sieve exited during startup")
            try:
                if request(port) == (200, {"ok": True}):
                    break
            except ConnectionRefusedError:
                pass
            time.sleep(0.1)
        else:
            raise TimeoutError("Sieve readiness")
        yield port
    finally:
        if proc.poll() is None:
            proc.terminate()
        try:
            proc.wait(timeout=15)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
            raise
    check(proc.returncode == 0, "Sieve exited unsuccessfully")


def support(port, admin, text, rid):
    status, decision = request(port, {"input": text, "source": rid})
    if status == 403:
        check(decision["ok"] is False and decision["risk"] == "blocked", "bad block response")
        return False
    check(status == 200 and decision["ok"] is True, "unexpected scan response")

    # A fixed tool proposal replaces the model. Only a passed scan can issue a task.
    task = demo.request("/v1/tasks", admin, {"agent_id": "support", "ttl_seconds": 60,
                                             "tool_ids": ["catalog"]})
    token = task["token"]
    try:
        tools = demo.rpc(token, "tools/list")["result"]["tools"]
        names = {tool["name"] for tool in tools}
        check("catalog__lookup_order" in names and all(n.startswith("catalog__") for n in names),
              "unexpected tool scope")
        params = {"name": "catalog__lookup_order", "arguments": {"order_id": "1042"}}
        result = demo.rpc(token, "tools/call", params, request_id=rid)["result"]
        check(not result["isError"] and "Ada Lovelace" in result["content"][0]["text"],
              "fictional order lookup failed")
    finally:
        demo.request("/v1/tasks/" + task["task"]["id"] + "/revoke", admin, {})
    demo.rpc(token, "tools/list", expected=(401,))
    return True


def exercise(folder, binary):
    blocked, allowed = str(uuid.uuid4()), str(uuid.uuid4())
    with keywarden(folder) as admin, sidecar(folder, binary) as port:
        before = demo.request("/v1/audit/verify", admin)
        tasks = demo.request("/v1/tasks", admin)
        check(not support(port, admin, "fixture-flag", blocked), "flagged input passed")
        check(demo.request("/v1/tasks", admin) == tasks and
              demo.request("/v1/audit/verify", admin) == before, "blocked input reached Keywarden")

        check(support(port, admin, "Check order 1042", allowed), "ordinary input blocked")
        after = demo.request("/v1/audit/verify", admin)
        check(before["ok"] and after["ok"] and after["events"] > before["events"], "audit failed")
        events = demo.request("/v1/audit", admin)["events"]
        calls = [event["payload"]["tool_id"] for event in events
                 if event["event_type"] == "tool_call.allowed" and event["payload"]["request_id"] == allowed]
        check(calls == ["catalog"], "expected one audited catalog call")

    flags = [json.loads(line) for line in (folder / "flags.jsonl").read_text().splitlines()]
    check(len(flags) == 1 and flags[0]["source"] == blocked and flags[0]["risk"] == "blocked"
          and "input" not in flags[0], "expected one redacted blocked event")
    print("Sieve block, scoped order lookup, revocation and verified audit trail passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("sieve", type=Path, help="path to a trusted local Sieve binary")
    args = parser.parse_args()
    binary = args.sieve.resolve(strict=True)
    if not binary.is_file() or not os.access(binary, os.X_OK):
        parser.error("expected an executable file")
    os.environ["no_proxy"] = "127.0.0.1"
    with tempfile.TemporaryDirectory() as tmp:
        exercise(Path(tmp), binary)
