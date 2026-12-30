# Changelog

## Unreleased

- Added structured issue forms and a private security reporting route.

- Recheck held calls at dispatch, scope audit and admin changes transactionally, and record tenant-specific outcomes.
- Isolate upstream sessions and validate policy, tool credentials, HTTP requests and task scope more strictly.
- Add explicit dashboard task scopes, one-time receipts, approval history, audit paging and filtering, plus JSON and Rego editing.
- Separate local demo and private Compose stacks. Reject published demo keys outside the unlocked local demo and check restored credentials before serving.
- Gate publication on PostgreSQL race tests, dashboard checks, both Compose trials, browser journeys, package verification and image availability.

Review [deployment](docs/deploy.md) before upgrading. Existing registrations must meet the new validation rules. Explicit empty tool lists and fractional CLI durations are rejected. Omit the list only to grant unrestricted tool scope.

## 0.1.1

- The release workflow publishes only the proxy binaries.
- CI runs the Compose quickstart and a dashboard smoke against a running proxy.
- Boundary tests cover auth, policy, SQL, approval hashes, and task tokens that must not appear in the task list.

## 0.1.0

First release of the least-privilege proxy for agent tool calls.

- Short-lived task tokens. The real secret stays in the proxy.
- Default-deny policy, with ordered rules or an in-process Rego module.
- Human approval for one call, bound to that call's argument hash.
- Hash-chained audit log, verified with `keywarden audit verify`.
- Tool kinds: MCP over HTTP, MCP over stdio, Postgres, plain HTTPS, AWS SigV4, and GCP or Azure Bearer HTTPS.
- Single-tenant by default, with org admin tokens when one database serves more than one team.
- Dashboard for approvals, tasks, agents, tools, policy, and the audit chain.
