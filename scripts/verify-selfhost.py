"""Run the private stack with fresh credentials and a throwaway database."""
import base64
from concurrent.futures import ThreadPoolExecutor
import json
import os
import secrets
import subprocess

import quickstart as demo

project = "kwcheck-" + secrets.token_hex(6)
env = {k: v for k, v in os.environ.items() if not k.startswith(("KEYWARDEN_", "COMPOSE_"))}
for name in ("ADMIN_TOKEN", "DB_PASSWORD", "POSTGRES_PASSWORD", "SESSION_SECRET", "DASHBOARD_PASSWORD"):
    env["KEYWARDEN_" + name] = secrets.token_hex(32)
env.update(KEYWARDEN_VAULT_KEY=base64.b64encode(secrets.token_bytes(32)).decode(),
           KEYWARDEN_PROXY_PORT="0", KEYWARDEN_DASHBOARD_PORT="0")


def compose(*args, data=None):
    return subprocess.run(["docker", "compose", "--env-file", os.devnull, "-p", project,
                           "-f", "deploy/compose/docker-compose.selfhost.yml", *args],
                          env=env, input=data, text=True, stdout=subprocess.PIPE,
                          check=True).stdout.strip()


def cli(*args, data=None):
    return compose("exec", "-T", "keywarden", "/keywarden", *args, data=data)


def exercise():
    compose("up", "--build", "-d", "--wait", "--wait-timeout", "150")
    demo.BASE = "http://" + compose("port", "keywarden", "8080")
    admin = env["KEYWARDEN_ADMIN_TOKEN"]
    meta = demo.request("/v1/meta")
    demo.check(not meta["demo"] and meta["version"] == cli("version"), "unexpected mode or version")
    demo.check(not demo.request("/v1/agents", admin)["agents"], "unseeded database expected")
    demo.request("/v1/agents", admin, {"id": "support", "name": "QA"})
    password = secrets.token_hex(24)
    compose("exec", "-T", "postgres", "psql", "-U", "postgres", "-v", "ON_ERROR_STOP=1",
            data=f"CREATE ROLE qa LOGIN PASSWORD '{password}'; CREATE DATABASE qa OWNER qa;")
    dsn = f"postgres://qa:{password}@postgres:5432/qa?sslmode=disable"
    demo.request("/v1/tools", admin, {"id": "orders", "kind": "postgres", "name": "QA",
                                     "config": {}, "secret": {"dsn": dsn}})
    demo.check(password not in json.dumps(demo.request("/v1/tools", admin)), "tool secret exposed")
    org = json.loads(cli("org", "create", "--slug", "second", "--name", "Second"))
    scoped = json.loads(cli("org", "token", "--org", org["organization"]["id"]))["token"]
    demo.check(not demo.request("/v1/agents", scoped)["agents"], "tenant boundary failed")
    task = json.loads(cli("task", "create", "--agent", "support", "--ttl", "5m", "--tool", "orders"))
    token = task["token"]
    statement = "SELECT 101 AS marker"
    demo.check(demo.sql(token, statement)[0], "call without a policy should be denied")
    for example in ("policy.rego.json", "policy.json"):
        with open("examples/" + example, encoding="utf-8") as file:
            cli("policy", "apply", "-", data=file.read())
        failed, text = demo.sql(token, statement)
        demo.check(not failed and "101" in text, "example did not authorize a read")
    print("non-demo default deny, tenant isolation, CLI and both policies passed")
    compose("restart", "keywarden")
    compose("up", "-d", "--wait", "--wait-timeout", "90")
    cli("ready")
    # A random published port can be reallocated by Docker on restart.
    demo.BASE = "http://" + compose("port", "keywarden", "8080")
    with ThreadPoolExecutor(max_workers=50) as pool:
        results = list(pool.map(lambda _: demo.sql(token, statement), range(50)))
    demo.check(all(not failed and "101" in text for failed, text in results), "concurrent reads failed")
    cli("task", "revoke", task["task"]["id"])
    demo.rpc(token, "tools/list", expected=(401,))
    print("restart, 50 concurrent reads, revoke and", cli("audit", "verify"))
    logs = compose("logs", "--no-color", "keywarden", "dashboard")
    for value in (token, password, admin, scoped, env["KEYWARDEN_VAULT_KEY"]):
        demo.check(value not in logs, "credential in service logs")


if __name__ == "__main__":
    try:
        exercise()
    finally:
        compose("down", "-v", "--rmi", "local", "--remove-orphans")
