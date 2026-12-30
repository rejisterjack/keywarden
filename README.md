# Keywarden

Keywarden keeps credentials in a proxy, evaluates tool calls against policy and records who requested each action and how it was decided.

[Get started](#run-the-demo) · [Contribute](CONTRIBUTING.md) · [Get help](SUPPORT.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md)

It is a least-privilege proxy for tool calls, MCP first. The agent gets a short-lived task token. The real secret stays in the proxy. A safe call goes through. A denied call fails before the upstream is contacted. A risky call waits for a person.

Keywarden sits next to [Undoom](https://github.com/rejisterjack/undoom) (did a known failure come back) and [Boxwren](https://github.com/rejisterjack/boxwren) (where untrusted code runs). Use Keywarden when the question is permission.

## Run the demo

Docker Compose is the path that includes Postgres, the proxy, and the dashboard. It loads fictional data only.

```bash
docker compose -f deploy/compose/docker-compose.yml up --build
```

Open http://localhost:3000 and sign in with `local-demo-password`. The proxy is on http://localhost:8080.

The optional [hosted demo](https://keywarden.rejisterjack.com) returned HTTP 402 on 30 December 2026. Use the local demo while hosting is unavailable. See [release verification](docs/status/RELEASE_VERIFICATION.md) for the current gate results.

Then, from another shell:

```bash
export KEYWARDEN_ADMIN_TOKEN=local-dev-admin-token
./scripts/quickstart.sh
```

You should see a `SELECT` succeed, a `DROP` come back denied, and a `DELETE` complete only after the script approves it. `audit verify` reports the chain intact. The script rejects one request, approves a second zero-row deletion and verifies order 1042 still exists. It uses only its own request IDs. The unlocked demo also creates two synthetic organizations to test isolation.

The Compose defaults are public. They are for the fictional demo. For real use, start the separate [private stack](docs/deploy.md#real-self-host) with fresh secrets and an empty volume. See [docs/deploy.md](docs/deploy.md).

## Use it

1. Register an agent and a tool. The tool secret is write-only. Tool kinds are `mcp_http`, `postgres`, `mcp_stdio`, `http` (plain HTTPS `request`), `aws_http` (SigV4-signed `request`), `gcp_http` and `azure_http` (Bearer `access_token` helpers).
2. Apply a policy. [examples/policy.json](examples/policy.json) is the one the demo loads: reads are allowed, mutations wait, destructive SQL is denied.
3. Issue a task token and point the agent at `POST /mcp` with `Authorization: Bearer kwt_…`. MCP is POST-only; there is no GET SSE stream (see [docs/limitations.md](docs/limitations.md)).
4. Call tools as `toolId__toolName`. `orders__query` takes `{ "sql": "…" }`.
5. Approve or deny the waiting call in the dashboard. Read the audit log after.

```bash
export KEYWARDEN_URL=http://127.0.0.1:8080
export KEYWARDEN_ADMIN_TOKEN=local-dev-admin-token

keywarden task create --agent support --ttl 15m --tool orders
keywarden policy apply examples/policy.json
keywarden audit verify
keywarden version
```

`serve` and `seed` talk to Postgres directly. `task`, `org`, `policy`, and `audit` talk to a running proxy.

Multi-tenant operators create orgs with the process admin token, then use the returned `kwa_…` token as `KEYWARDEN_ADMIN_TOKEN` for that org:

```bash
keywarden org create --slug acme --name Acme
keywarden org token --org <org-id> --label ci
```

## What a policy looks like

Rules are matched in order. The first match wins. If none match, the call is denied. A policy can also set `"engine": "rego"` and carry a Rego module instead of rules; the module decides `allow`, `deny`, or `require_approval` from the same call input. See [examples/policy.rego.json](examples/policy.rego.json).

```json
{
  "version": 1,
  "rules": [
    {
      "id": "orders-read",
      "match": { "agent": "support", "tool": "orders", "name": "query" },
      "when": { "sql": "read" },
      "effect": "allow"
    },
    {
      "id": "orders-mutate",
      "match": { "agent": "support", "tool": "orders", "name": "query" },
      "when": { "sql": "mutating" },
      "effect": "require_approval",
      "timeout_seconds": 120
    }
  ]
}
```

`when.sql` is `read`, `mutating`, or `destructive`. An approval covers that call's argument hash and nothing else.

## Tenancy

Compose defaults to one organization (`KEYWARDEN_SINGLE_TENANT=1`). Agents, tools, policies, approvals, and the audit chain are org-scoped. On a private deployment with seeding disabled, set `KEYWARDEN_SINGLE_TENANT=0`, then `POST /v1/orgs` (or `keywarden org create`) with the process `KEYWARDEN_ADMIN_TOKEN` to create tenants and receive per-org `kwa_…` admin tokens.

## Develop

Use Go 1.27.5 and Node 24 to match CI. Integration tests **truncate the target database**. Point this command at an isolated disposable Postgres database.

```bash
export KEYWARDEN_TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5432/keywarden?sslmode=disable
go test ./...
```

Run `python3 -B scripts/verify-selfhost.py` from the root to exercise a new private Compose stack with temporary credentials. It removes the test project on exit. See [testing](docs/testing.md) for the remaining gates.

The dashboard is the Next.js app in `dashboard/`. It needs `KEYWARDEN_API_URL`, `KEYWARDEN_ADMIN_TOKEN`, `KEYWARDEN_DASHBOARD_PASSWORD`, and `KEYWARDEN_SESSION_SECRET`.

## CI/CD

Workflows run only on a push to `main`. A pull request, any other branch, a tag push, a schedule, and a manual run do not start CI or CD. The only deploy target is production. Connect Render, Railway, or Vercel to `main` and leave preview and pull-request deploys off.

A production publish runs on that same push when the commit subject starts with `release: v` and a version (`release: v1.2.3`). That publish builds the proxy binaries, pushes `ghcr.io/rejisterjack/keywarden:<version>` and `:latest`, and creates the GitHub Release. Any other push to `main` runs checks only. Pushing a tag does not start a workflow.

## Read this before you trust it

Keywarden only governs calls that reach it. A credential the agent already has somewhere else is untouched. A rule you wrote as allow will allow the call. The public demo is fake data. The details are in [docs/limitations.md](docs/limitations.md), and the shape of the system is in [docs/architecture.md](docs/architecture.md). Operational notes are in [SECURITY.md](SECURITY.md).

## Community

[Report a bug](https://github.com/rejisterjack/keywarden/issues/new?template=bug_report.yml) · [Request a feature](https://github.com/rejisterjack/keywarden/issues/new?template=feature_request.yml) · [Improve the docs](https://github.com/rejisterjack/keywarden/issues/new?template=documentation.yml)

Read the [contribution guide](CONTRIBUTING.md) and [code of conduct](CODE_OF_CONDUCT.md). For sensitive findings, [report privately](https://github.com/rejisterjack/keywarden/security/advisories/new).

[Release verification](docs/status/RELEASE_VERIFICATION.md) · [Project status](docs/status/PROJECT_STATUS_REPORT.md) · [MIT](LICENSE)
