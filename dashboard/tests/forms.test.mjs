import { test } from "node:test";
import assert from "node:assert/strict";
import { isSlug, isUUID, policyInput, taskInput } from "../lib/forms.ts";
import { secureCookies } from "../lib/cookies.ts";

function task() {
  const form = new FormData();
  form.set("agent_id", "support");
  form.set("ttl_seconds", "900");
  return form;
}

test("omitted tools require explicit unrestricted scope", () => {
  const form = task();
  assert.ok(taskInput(form).error);
  form.set("scope", "all");
  assert.deepEqual(taskInput(form).body, { agent_id: "support", ttl_seconds: 900 });
  form.set("tool_ids", "orders");
  assert.ok(taskInput(form).error);
  form.delete("scope");
  form.append("tool_ids", "catalog");
  assert.deepEqual(taskInput(form).body.tool_ids, ["orders", "catalog"]);
});

test("task duration is validated before issuance", () => {
  const form = task();
  form.set("scope", "all");
  for (const ttl of ["", "0", "1.1", "86401", "x"]) {
    form.set("ttl_seconds", ttl);
    assert.ok(taskInput(form).error);
  }
  form.set("ttl_seconds", "86400");
  assert.equal(taskInput(form).body.ttl_seconds, 86400);
});

test("action identifiers match the API grammar", () => {
  assert.ok(isSlug("agent-1"));
  assert.ok(isUUID("00000000-0000-4000-8000-000000000099"));
  for (const id of ["../tasks", "agent__id", "tool/name", "a".repeat(64)]) {
    assert.equal(isSlug(id), false);
    assert.equal(isUUID(id), false);
  }
});

test("Rego drafts serialize as policy documents and JSON drafts require an object", () => {
  const form = new FormData();
  for (const source of ["", "null", "[]", "bad"]) {
    form.set("document", source);
    assert.ok(policyInput(form).error);
  }
  const rego = 'package keywarden\ndecision := {"effect":"deny"}';
  form.set("document", rego);
  form.set("mode", "rego");
  assert.deepEqual(JSON.parse(policyInput(form).body), { version: 1, engine: "rego", rego });
});

test("HTTPS cookie security supports explicit deployment settings", () => {
  delete process.env.KEYWARDEN_COOKIE_SECURE;
  process.env.KEYWARDEN_API_URL = "https://example.com";
  assert.equal(secureCookies(), true);
  process.env.KEYWARDEN_API_URL = "http://keywarden:8080";
  assert.equal(secureCookies(), false);
  assert.equal(secureCookies("https"), true);
  process.env.KEYWARDEN_COOKIE_SECURE = "1";
  assert.equal(secureCookies(), true);
});
