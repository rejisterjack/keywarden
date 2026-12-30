# Limitations

Keywarden governs tool calls that actually go through it. That boundary is the product, and it is also the limit.

## It cannot see around itself

If an agent still has a database password, a cloud key, or a direct MCP URL in its own configuration, Keywarden cannot revoke that path and will not have a record of it. Point the agent at Keywarden and remove the other credential.

## A bad policy still allows a bad call

No matching rule means deny. A rule you wrote as `allow` will allow the call, including a `SELECT` that invokes a dangerous function. The SQL classifier marks `DROP`, `TRUNCATE`, `ALTER`, `GRANT`, `REVOKE`, other DDL, and multi-statement batches as `destructive`, and `INSERT`, `UPDATE`, `DELETE`, and `MERGE` as `mutating`. It does not understand every function in every extension. Read the rule before you rely on it.

## A stolen admin token approves calls

The dashboard password and the org admin token (`KEYWARDEN_ADMIN_TOKEN` in single-tenant mode, or a per-org `kwa_…` token) are the human gate. Keywarden is not an identity provider. Put the proxy on a private network, and do not publish admin tokens. Org isolation is enforced in the store; a token for org A cannot read or decide org B's approvals.

## Approvals are for one call

An approval is bound to the hash of that call's arguments. It does not grant the agent the same tool for later calls. Restart recovery expires unfinished calls without replaying them. An upstream may already have acted on a dispatched call. Reconcile the result before retrying. Revocation prevents a held call from being dispatched and cannot undo an operation already running.

## Upstream trust

Successful results flow back to the agent. Register only trusted tools, keep credentials out of public configuration, use restricted upstream roles and constrain network egress. Redaction covers known fields and patterns. It cannot classify every business secret in arbitrary output, comments or SQL.

## Stdio is the host

An `mcp_stdio` tool runs on the proxy machine as the proxy's user. Demo mode disables it. Do not register a stdio server you would not run yourself.

## The public demo is fake

The hosted demo refuses secrets that are not part of the seeded fictional set, and the locked demo refuses agent, tool, and policy edits. Do not type a real password, DSN, or API token into it.

## MCP is POST-only

The data plane is Streamable HTTP over `POST /mcp`. `GET /mcp` is not an SSE event stream: clients that require server-sent events for session resume or server-push notifications are not supported. Use a client that speaks POST-based Streamable HTTP (JSON-RPC request/response). `DELETE /mcp` is accepted as a no-op session end.

## Out of scope

Keywarden is not a secrets manager for the rest of your company, a SIEM, or a replacement for cloud IAM. The rego policy engine covers the same decision vocabulary as the rules evaluator; it does not bring the wider OPA ecosystem (bundles, sidecars, data APIs) with it.

The `http` and `aws_http` tool kinds cover ordinary HTTPS and SigV4-signed AWS calls. `gcp_http` and `azure_http` are basic HTTPS helpers that inject a sealed Bearer `access_token` (plus optional extra headers). They are not Cloud IAM, Workload Identity, Entra ID, or ARM role assignment. You still mint and rotate the token outside Keywarden.

**Won't-build (closed):** Full OPA (bundles/sidecars/data APIs), IdP integration, and SIEM shipping stay out of product scope. Rego-in-process and the audit chain remain the governance surface.
