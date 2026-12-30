"""Exercise only a seeded fictional demo. Keep credentials in memory."""
import json
import os
import secrets
import sys
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from urllib.error import HTTPError
from urllib.request import build_opener, HTTPRedirectHandler, Request

BASE = os.environ.get("KEYWARDEN_URL", "http://127.0.0.1:8080").rstrip("/")
ADMIN = os.environ.get("KEYWARDEN_ADMIN_TOKEN")


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def request(path, token=None, data=None, expected=(200, 201, 204), request_id=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    if request_id:
        headers["X-Request-Id"] = request_id
    req = Request(BASE + path, None if data is None else json.dumps(data).encode(), headers)
    try:
        response = build_opener(NoRedirect).open(req, timeout=20)
    except HTTPError as err:
        response = err
    with response:
        check(response.status in expected, f"{path} returned HTTP {response.status}")
        body = response.read()
        return json.loads(body) if body else None


def ready():
    for _ in range(30):
        try:
            if all(request(p)["status"] == "ok" for p in ("/healthz", "/readyz")):
                break
        except (OSError, RuntimeError):
            pass
        time.sleep(1)
    else:
        raise RuntimeError("proxy did not become ready")
    meta = request("/v1/meta")
    check(meta["demo"] is True and meta["version"], "requires a fictional demo")
    return meta


def rpc(token, method, params=None, request_id=None, **kwargs):
    body = {"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}
    return request("/mcp", token, body, request_id=request_id, **kwargs)


def sql(token, statement, request_id=None):
    params = {"name": "orders__query", "arguments": {"sql": statement}}
    result = rpc(token, "tools/call", params, request_id)["result"]
    return result["isError"], result["content"][0]["text"]


def tenants():
    suffix = secrets.token_hex(4)
    tokens = [request("/v1/orgs", ADMIN, {"slug": "qa" + suffix + name, "name": "QA " + name})["token"]
              for name in ("a", "b")]
    probe = "probe" + suffix
    request("/v1/agents", tokens[0], {"id": probe, "name": "Probe"})
    others = request("/v1/agents", tokens[1])["agents"]
    check(all(a["id"] != probe for a in others), "agent crossed organizations")
    return tokens[1]


def decide(token, decision, other_org):
    # A real modification statement with no matching rows, even on a shared demo.
    statement = "DELETE FROM orders WHERE id = 1042 AND false"
    rid = str(uuid.uuid4())
    with ThreadPoolExecutor(max_workers=1) as pool:
        future = pool.submit(sql, token, statement, rid)
        for _ in range(80):
            pending = request("/v1/approvals?status=pending", ADMIN)["approvals"]
            matches = [a for a in pending if a["request_id"] == rid and
                       a["agent_id"] == "support" and a["tool_id"] == "orders" and
                       a["args_redacted"] == {"sql": statement}]
            if matches:
                break
            if future.done():
                future.result()
                raise RuntimeError("mutation returned before review")
            time.sleep(0.1)
        check(len(matches) == 1 and not future.done(), "no unique pending call for this request")
        path = "/v1/approvals/" + matches[0]["id"]
        if other_org:
            request(path, other_org, {"decision": "deny"}, expected=(404,))
        request(path, ADMIN, {"decision": decision, "comment": "quickstart"})
        failed, text = future.result()
        if decision == "approve":
            check(not failed and json.loads(text)["command"] == "DELETE 0", "approved call failed")
        else:
            check(failed and "denied" in text.lower(), "rejection was not enforced")
        print("approval", decision, "ok")


def journey(token, locked):
    names = {t["name"] for t in rpc(token, "tools/list")["result"]["tools"]}
    check({"orders__query", "catalog__lookup_order"} <= names, "missing seeded tools")
    result = rpc(token, "tools/call", {"name": "catalog__lookup_order",
                                     "arguments": {"order_id": "1042"}})["result"]
    check(not result["isError"] and "Ada Lovelace" in result["content"][0]["text"], "catalog failed")
    read = "SELECT status, customer FROM orders WHERE id = 1042"
    failed, text = sql(token, read)
    check(not failed and "Ada Lovelace" in text, "expected fictional order")
    text_before = text
    print("catalog and SQL read allowed")
    failed, text = sql(token, "DROP TABLE IF EXISTS qa_" + secrets.token_hex(12))
    check(failed and "denied" in text.lower(), "destructive SQL was not denied")
    print("destructive SQL denied")
    if locked:
        request("/v1/agents", ADMIN, {"id": "probe", "name": "Probe"}, expected=(403,))
        print("demo lock confirmed")
    other_org = None if locked else tenants()
    decide(token, "deny", other_org)
    decide(token, "approve", other_org)
    check(sql(token, read) == (False, text_before), "order changed during quickstart")


def main():
    check(ADMIN, "set KEYWARDEN_ADMIN_TOKEN")
    meta = ready()
    task = request("/v1/tasks", ADMIN, {"agent_id": "support", "ttl_seconds": 180,
                                       "tool_ids": ["orders", "catalog"]})
    token = task["token"]
    try:
        journey(token, meta["demo_lock"])
    finally:
        request("/v1/tasks/" + task["task"]["id"] + "/revoke", ADMIN, {})
    rpc(token, "tools/list", expected=(401,))
    print("revocation confirmed")
    result = request("/v1/audit/verify", ADMIN)
    check(result["ok"] and result["events"] > 0, "audit verification failed")
    print("audit chain ok", result["events"], "events")


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, OSError, ValueError, KeyError) as exc:
        sys.exit(f"quickstart failed: {exc}")
