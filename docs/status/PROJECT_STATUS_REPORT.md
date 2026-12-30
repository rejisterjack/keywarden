# Keywarden project status

30 December 2026 · Local candidate on dev, based on `7d26478`. **Hold public release.** The private stack and local demo passed. The hosted dashboard is disabled and the new revision has no main-branch release evidence. See [verification](RELEASE_VERIFICATION.md), [plan](IMPLEMENTATION_PLAN.md) and the [current feature export](project-status.json).

## 1. Project overview

| Area | Implementation | Evidence |
| --- | --- | --- |
| Runtime | Go 1.27.5, PostgreSQL 16, Node 24 and TypeScript | go.mod, .github/workflows/ci.yml, dashboard/package.json |
| Product | Self-hosted MCP proxy, JSON admin API, CLI and server-rendered operator dashboard | VISION.md, cmd/keywarden/main.go, internal/httpapi/server.go, dashboard/app/ |
| Proxy entry points | serve, seed, ready, task, org, audit, policy, version | cmd/keywarden/main.go, cmd/keywarden/cli.go |
| Server dependencies | pgx for database access, UUID for IDs, OPA for Rego, AWS SDK core, credentials and STS for signing and role sessions | go.mod direct requirements, internal/store/, internal/upstream/awshttp.go |
| Dashboard | Next 16.5.3, React and React DOM 19.3.1. Fontsource provides IBM Plex Mono, IBM Plex Sans and Newsreader. | dashboard/package.json, dashboard/app/layout.tsx |
| Development | TypeScript and Node/React types, ESLint and Next rules, Node tests, Playwright and axe. Full indirect graphs are pinned in the manifests. | dashboard/package-lock.json, go.mod, go.sum |

## 2. Folder structure map

- `.github/workflows/` covers main-only checks and the reusable publication workflow.
- `cmd/keywarden/` covers CLI routing, readiness and service lifecycle.
- `internal/` covers config, logging, rate limits, validation, vault and token primitives.
- `internal/store/` covers organization context, five migrations, tasks, approvals and chained audit persistence.
- `internal/httpapi/` covers admin handlers and integration tests using a disposable database.
- `internal/proxy/, internal/approval/` covers MCP dispatch, decisions, approval waiting and outcome recording.
- `internal/policy/, internal/canonical/, internal/redact/` covers rules, Rego, SQL classification, canonical JSON and sensitive data handling.
- `internal/mcp/, internal/upstream/, internal/secret/` covers transport sessions, tool dispatch and credential validation.
- `internal/fixture/, internal/seed/` covers fictional catalog, orders and starter policy.
- `dashboard/app/` covers public landing, login, fallback routes and six console screens.
- `dashboard/components/, dashboard/lib/` covers views, forms, session handling and server actions.
- `dashboard/tests/, dashboard/e2e/` covers form tests, workflows, accessibility and responsive checks.
- `deploy/` covers proxy Dockerfile, compose recipes, database setup and port override.
- `docs/` covers architecture, limitations, operations, testing and current status.
- `examples/` covers ordered rules and Rego policies.
- `scripts/` covers repeatable demo and private-stack exercises.

## 3. Product phases summary

The vision defines the workflow and success criteria without numbered milestones. These phases describe implementation dependencies. The final product governs agent tool calls that travel through the proxy and offers operator review and a per-organization audit trail.

### Phase 1 · Identity and storage

Start safely with a recoverable vault, isolated organizations and bounded task grants.

- DATA-01 Postgres schema migrations
- DATA-02 Organization scope and the default org
- DATA-03 Demo seed
- VAULT-01 AES-GCM tool vault
- VAULT-02 Tool secrets stay write-only
- AUTH-01 Process admin token and org admin token
- AUTH-02 Create organizations and org tokens
- AUTH-03 Cross-organization isolation
- AUTH-04 Task lifetime and revoke
- API-01 Liveness and readiness
- API-02 GET /v1/meta
- API-03 Agents
- API-06 Tasks admin API
- RATE-01 MCP rate limit
- CLI-01 serve and seed
- CLI-02 task, org, policy, audit, and version
- DEMO-01 Demo secret allow-list
- DEMO-02 Demo lock on mutations
- DEMO-03 Fixture MCP handler
- SEC-03 Timeouts and shutdown

### Phase 2 · Decisions and audit

Make each decision on the authorized input and record a verifiable outcome before returning control.

- CORE-01 Proxy pipeline
- CORE-02 JSON rules policy
- CORE-03 Rego policy engine
- CORE-04 SQL classifier
- CORE-05 tools/list visibility
- APPROVE-01 Approval wait and decision
- APPROVE-02 Approval bound to the argument hash
- APPROVE-03 Timeout and restart do not forward
- AUDIT-01 Per-organization hash chain
- AUDIT-02 Audit verify
- API-05 Policies
- API-07 Approvals admin API
- API-08 Audit list
- SEC-01 Secret redaction

### Phase 3 · Tools and transport

Use narrowly configured providers and keep the credential and session inside the proxy.

- MCP-01 POST /mcp JSON-RPC
- MCP-02 GET and DELETE /mcp
- MCP-03 Task token authentication
- MCP-04 toolId__toolName calls
- TOOL-01 Postgres tool
- TOOL-02 mcp_http upstream
- TOOL-03 mcp_stdio
- TOOL-04 http tool
- TOOL-05 aws_http SigV4
- TOOL-06 gcp_http bearer helper
- TOOL-07 azure_http bearer helper
- API-04 Tools
- SEC-02 MCP body size limit

### Phase 4 · Operator experience

Let an operator configure policy, issue access, resolve requests and trace the results from the browser.

- DASH-01 Dashboard password session
- DASH-02 Operator console
- DASH-03 Marketing landing
- DASH-04 Proxy unreachable
- DASH-05 Dashboard production build
- DASH-06 Custom not-found page
- E2E-01 Playwright console journey
- GAP-01 Root dashboard error page

### Final phase · Delivery

Package and exercise private and fictional stacks, then verify the actual public release.

- CLI-03 quickstart script
- E2E-02 CI compose journey
- DEVOPS-01 GitHub Actions CI
- DEVOPS-02 Proxy Docker image
- DEVOPS-03 Docker Compose demo
- DEVOPS-04 Release workflow
- DEVOPS-05 Railway config
- TEST-01 Go test suite
- OPS-01 Private deployment and restore readiness (inferred)
- OPS-02 Hosted demo availability
- OPS-03 Reproducible dependency checks (inferred)

## 4. Verification results

Go unit and integration checks, race detection, static analysis, dependency scans, dashboard tests and production builds, both Docker stacks, repeatable quickstart, restore, browser tests, cross-compilation and OCI inspection passed locally. Public GET requests returned HTTP 402 for the dashboard and HTTP 200 for the old proxy. [Commands, counts and limitations](RELEASE_VERIFICATION.md) identify what was executed.

## 5. Master feature status

The feature ID maps to the corresponding section in [the historical report](../../SHIP_REPORT.md). Evidence uses repository-relative lines at this candidate. Local implementation and public operation are counted separately.

| Feature | Phase | Status | Evidence | What's Missing |
| --- | --- | --- | --- | --- |
| DATA-01 Postgres schema migrations | Phase 1 · Identity and storage | ✅ Done | `internal/store/migrate.go#L17`, `scripts/verify-selfhost.py#L58` · `SHIP_REPORT.md#L96` | — |
| DATA-02 Organization scope and the default org | Phase 1 · Identity and storage | ✅ Done | `internal/store/orgctx.go#L26`, `internal/httpapi/flow_test.go#L559` · `SHIP_REPORT.md#L121` | — |
| DATA-03 Demo seed | Phase 1 · Identity and storage | ✅ Done | `internal/seed/seed.go#L32`, `cmd/keywarden/main.go#L108` · `SHIP_REPORT.md#L146` | — |
| VAULT-01 AES-GCM tool vault | Phase 1 · Identity and storage | ✅ Done | `internal/vault/vault.go#L27`, `internal/httpapi/flow_test.go#L370` · `SHIP_REPORT.md#L168` | — |
| VAULT-02 Tool secrets stay write-only | Phase 1 · Identity and storage | ✅ Done | `internal/store/store.go#L181`, `internal/httpapi/flow_test.go#L354` · `SHIP_REPORT.md#L190` | — |
| AUTH-01 Process admin token and org admin token | Phase 1 · Identity and storage | ✅ Done | `internal/httpapi/server.go#L92`, `internal/store/orgs.go#L185` · `SHIP_REPORT.md#L587` | — |
| AUTH-02 Create organizations and org tokens | Phase 1 · Identity and storage | ✅ Done | `internal/store/orgs.go#L45`, `scripts/verify-selfhost.py#L45` · `SHIP_REPORT.md#L612` | — |
| AUTH-03 Cross-organization isolation | Phase 1 · Identity and storage | ✅ Done | `internal/store/calls.go#L130`, `internal/httpapi/governance_test.go#L105` · `SHIP_REPORT.md#L633` | — |
| AUTH-04 Task lifetime and revoke | Phase 1 · Identity and storage | ✅ Done | `internal/store/store.go#L484`, `internal/httpapi/governance_test.go#L20` · `SHIP_REPORT.md#L657` | — |
| API-01 Liveness and readiness | Phase 1 · Identity and storage | ✅ Done | `internal/httpapi/server.go#L154`, `cmd/keywarden/main.go#L220` · `SHIP_REPORT.md#L782` | — |
| API-02 GET /v1/meta | Phase 1 · Identity and storage | ✅ Done | `internal/httpapi/server.go#L162`, `scripts/quickstart.py#L53` · `SHIP_REPORT.md#L804` | — |
| API-03 Agents | Phase 1 · Identity and storage | ✅ Done | `internal/httpapi/server.go#L263`, `dashboard/e2e/console.spec.ts#L113` · `SHIP_REPORT.md#L828` | — |
| API-06 Tasks admin API | Phase 1 · Identity and storage | ✅ Done | `internal/httpapi/server.go#L365`, `internal/httpapi/flow_boundary_test.go#L74` · `SHIP_REPORT.md#L899` | — |
| RATE-01 MCP rate limit | Phase 1 · Identity and storage | ✅ Done | `internal/limit/limit.go#L28`, `internal/limit/limit_test.go#L25` · `SHIP_REPORT.md#L970` | — |
| CLI-01 serve and seed | Phase 1 · Identity and storage | ✅ Done | `cmd/keywarden/main.go#L88`, `cmd/keywarden/main.go#L169` · `SHIP_REPORT.md#L991` | — |
| CLI-02 task, org, policy, audit, and version | Phase 1 · Identity and storage | ✅ Done | `cmd/keywarden/cli.go#L35`, `cmd/keywarden/cli_test.go#L29` · `SHIP_REPORT.md#L1013` | — |
| DEMO-01 Demo secret allow-list | Phase 1 · Identity and storage | ✅ Done | `internal/secret/secret.go#L80`, `internal/secret/secret_test.go#L5` · `SHIP_REPORT.md#L1057` | — |
| DEMO-02 Demo lock on mutations | Phase 1 · Identity and storage | ✅ Done | `internal/httpapi/server.go#L111`, `internal/httpapi/governance_test.go#L242` · `SHIP_REPORT.md#L1079` | — |
| DEMO-03 Fixture MCP handler | Phase 1 · Identity and storage | ✅ Done | `internal/fixture/fixture.go#L12`, `scripts/quickstart.py#L112` · `SHIP_REPORT.md#L1104` | — |
| SEC-03 Timeouts and shutdown | Phase 1 · Identity and storage | ✅ Done | `cmd/keywarden/main.go#L139`, `cmd/keywarden/main.go#L159` · `SHIP_REPORT.md#L1162` | — |
| CORE-01 Proxy pipeline | Phase 2 · Decisions and audit | ✅ Done | `internal/proxy/proxy.go#L48`, `internal/httpapi/flow_test.go#L156` · `SHIP_REPORT.md#L215` | — |
| CORE-02 JSON rules policy | Phase 2 · Decisions and audit | ✅ Done | `internal/policy/policy.go#L92`, `internal/policy/policy_test.go#L60` · `SHIP_REPORT.md#L240` | — |
| CORE-03 Rego policy engine | Phase 2 · Decisions and audit | ✅ Done | `internal/policy/rego.go#L25`, `internal/httpapi/flow_test.go#L271` · `SHIP_REPORT.md#L263` | — |
| CORE-04 SQL classifier | Phase 2 · Decisions and audit | ✅ Done | `internal/policy/sql.go#L13`, `internal/httpapi/flow_boundary_test.go#L184` · `SHIP_REPORT.md#L285` | — |
| CORE-05 tools/list visibility | Phase 2 · Decisions and audit | ✅ Done | `internal/proxy/proxy.go#L135`, `internal/policy/policy_test.go#L142` · `SHIP_REPORT.md#L306` | — |
| APPROVE-01 Approval wait and decision | Phase 2 · Decisions and audit | ✅ Done | `internal/approval/wait.go#L13`, `dashboard/e2e/console.spec.ts#L57` · `SHIP_REPORT.md#L679` | — |
| APPROVE-02 Approval bound to the argument hash | Phase 2 · Decisions and audit | ✅ Done | `internal/store/calls.go#L141`, `internal/httpapi/flow_boundary_test.go#L111` · `SHIP_REPORT.md#L701` | — |
| APPROVE-03 Timeout and restart do not forward | Phase 2 · Decisions and audit | ✅ Done | `internal/store/calls.go#L414`, `internal/httpapi/flow_test.go#L226` · `SHIP_REPORT.md#L720` | — |
| AUDIT-01 Per-organization hash chain | Phase 2 · Decisions and audit | ✅ Done | `internal/store/audit.go#L46`, `internal/store/audit.go#L133` · `SHIP_REPORT.md#L740` | — |
| AUDIT-02 Audit verify | Phase 2 · Decisions and audit | ✅ Done | `cmd/keywarden/cli.go#L212`, `dashboard/app/(console)/audit/page.tsx#L26` · `SHIP_REPORT.md#L761` | — |
| API-05 Policies | Phase 2 · Decisions and audit | ✅ Done | `internal/httpapi/server.go#L343`, `dashboard/e2e/console.spec.ts#L130` · `SHIP_REPORT.md#L878` | — |
| API-07 Approvals admin API | Phase 2 · Decisions and audit | ✅ Done | `internal/httpapi/server.go#L422`, `internal/httpapi/governance_test.go#L105` · `SHIP_REPORT.md#L924` | — |
| API-08 Audit list | Phase 2 · Decisions and audit | ✅ Done | `internal/store/audit.go#L98`, `internal/httpapi/governance_test.go#L195` · `SHIP_REPORT.md#L945` | — |
| SEC-01 Secret redaction | Phase 2 · Decisions and audit | ✅ Done | `internal/redact/redact.go#L25`, `internal/redact/redact_test.go#L5` · `SHIP_REPORT.md#L1123` | — |
| MCP-01 POST /mcp JSON-RPC | Phase 3 · Tools and transport | ✅ Done | `internal/proxy/proxy.go#L47`, `internal/mcp/rpc.go#L67` · `SHIP_REPORT.md#L328` | — |
| MCP-02 GET and DELETE /mcp | Phase 3 · Tools and transport | ✅ Done | `internal/proxy/proxy.go#L53`, `internal/httpapi/flow_boundary_test.go#L13` · `SHIP_REPORT.md#L353` | — |
| MCP-03 Task token authentication | Phase 3 · Tools and transport | ✅ Done | `internal/store/store.go#L620`, `internal/httpapi/flow_boundary_test.go#L27` · `SHIP_REPORT.md#L374` | — |
| MCP-04 toolId__toolName calls | Phase 3 · Tools and transport | ✅ Done | `internal/proxy/proxy.go#L351`, `scripts/quickstart.py#L112` · `SHIP_REPORT.md#L399` | — |
| TOOL-01 Postgres tool | Phase 3 · Tools and transport | ✅ Done | `internal/upstream/upstream.go#L156`, `scripts/verify-selfhost.py#L50` · `SHIP_REPORT.md#L421` | — |
| TOOL-02 mcp_http upstream | Phase 3 · Tools and transport | ✅ Done | `internal/mcp/client.go#L71`, `internal/mcp/client_test.go#L18` · `SHIP_REPORT.md#L443` | — |
| TOOL-03 mcp_stdio | Phase 3 · Tools and transport | ✅ Done | `internal/mcp/stdio.go#L16`, `internal/mcp/stdio_test.go#L22` · `SHIP_REPORT.md#L468` | — |
| TOOL-04 http tool | Phase 3 · Tools and transport | ✅ Done | `internal/upstream/httpproxy.go#L31`, `internal/httpapi/flow_test.go#L309` · `SHIP_REPORT.md#L490` | — |
| TOOL-05 aws_http SigV4 | Phase 3 · Tools and transport | ✅ Done | `internal/upstream/awshttp.go#L48`, `internal/upstream/awshttp_test.go#L32` · `SHIP_REPORT.md#L515` | — |
| TOOL-06 gcp_http bearer helper | Phase 3 · Tools and transport | ✅ Done | `internal/upstream/cloudhttp.go#L29`, `internal/upstream/cloudhttp_test.go#L21` · `SHIP_REPORT.md#L537` | — |
| TOOL-07 azure_http bearer helper | Phase 3 · Tools and transport | ✅ Done | `internal/upstream/cloudhttp.go#L39`, `internal/upstream/cloudhttp_test.go#L57` · `SHIP_REPORT.md#L562` | — |
| API-04 Tools | Phase 3 · Tools and transport | ✅ Done | `internal/httpapi/server.go#L296`, `internal/httpapi/flow_test.go#L354` · `SHIP_REPORT.md#L853` | — |
| SEC-02 MCP body size limit | Phase 3 · Tools and transport | ✅ Done | `internal/proxy/proxy.go#L389`, `internal/httpapi/flow_boundary_test.go#L206` · `SHIP_REPORT.md#L1142` | — |
| DASH-01 Dashboard password session | Phase 4 · Operator experience | ✅ Done | `dashboard/lib/session.ts#L31`, `dashboard/e2e/console.spec.ts#L42` · `SHIP_REPORT.md#L1182` | — |
| DASH-02 Operator console | Phase 4 · Operator experience | ✅ Done | `dashboard/components/task-issuer.tsx#L9`, `dashboard/app/(console)/approvals/page.tsx#L7` · `SHIP_REPORT.md#L1211` | — |
| DASH-03 Marketing landing | Phase 4 · Operator experience | ✅ Done | `dashboard/app/page.tsx#L15`, `dashboard/e2e/console.spec.ts#L26` · `SHIP_REPORT.md#L1240` | — |
| DASH-04 Proxy unreachable | Phase 4 · Operator experience | ✅ Done | `dashboard/components/proxy-down.tsx#L3`, `dashboard/e2e/console.spec.ts#L188` · `SHIP_REPORT.md#L1268` | — |
| DASH-05 Dashboard production build | Phase 4 · Operator experience | ✅ Done | `dashboard/package.json#L5`, `dashboard/Dockerfile#L7` · `SHIP_REPORT.md#L1291` | — |
| DASH-06 Custom not-found page | Phase 4 · Operator experience | ✅ Done | `dashboard/app/not-found.tsx#L3`, `dashboard/e2e/console.spec.ts#L26` · `SHIP_REPORT.md#L1311` | — |
| E2E-01 Playwright console journey | Phase 4 · Operator experience | ✅ Done | `dashboard/e2e/console.spec.ts#L57`, `dashboard/e2e/console.spec.ts#L169` · `SHIP_REPORT.md#L1338` | — |
| GAP-01 Root dashboard error page | Phase 4 · Operator experience | ✅ Done | `dashboard/app/error.tsx#L6`, `dashboard/app/(console)/error.tsx#L3` · `SHIP_REPORT.md#L1493` | — |
| CLI-03 quickstart script | Final phase · Delivery | ✅ Done | `scripts/quickstart.py#L110`, `scripts/quickstart.py#L80` · `SHIP_REPORT.md#L1036` | — |
| E2E-02 CI compose journey | Final phase · Delivery | ✅ Done | `.github/workflows/ci.yml#L79`, `scripts/quickstart.py#L133` · `SHIP_REPORT.md#L1357` | — |
| DEVOPS-01 GitHub Actions CI | Final phase · Delivery | 🔄 Partial | `.github/workflows/ci.yml#L38`, `.github/workflows/ci.yml#L62` · `SHIP_REPORT.md#L1376` | Run CI on the intended main SHA and retain the result. |
| DEVOPS-02 Proxy Docker image | Final phase · Delivery | ✅ Done | `deploy/Dockerfile#L1`, `deploy/Dockerfile#L11` · `SHIP_REPORT.md#L1395` | — |
| DEVOPS-03 Docker Compose demo | Final phase · Delivery | ✅ Done | `deploy/compose/docker-compose.yml#L11`, `deploy/compose/docker-compose.local.yml#L9` · `SHIP_REPORT.md#L1414` | — |
| DEVOPS-04 Release workflow | Final phase · Delivery | 🔄 Partial | `.github/workflows/ci.yml#L127`, `.github/workflows/release.yml#L62` · `SHIP_REPORT.md#L1434` | Publish, pull anonymously and validate the actual release artifacts. |
| DEVOPS-05 Railway config | Final phase · Delivery | ✅ Done | `railway.toml#L3`, `railway.toml#L7` · `SHIP_REPORT.md#L1454` | — |
| TEST-01 Go test suite | Final phase · Delivery | ✅ Done | `.github/workflows/ci.yml#L38`, `internal/httpapi/governance_test.go#L54` · `SHIP_REPORT.md#L1474` | — |
| OPS-01 Private deployment and restore readiness (inferred) | Final phase · Delivery | ✅ Done | `deploy/compose/docker-compose.selfhost.yml#L28`, `scripts/verify-selfhost.py#L30`, `internal/store/store.go#L336` · `docs/deploy.md#L78` | — |
| OPS-02 Hosted demo availability | Final phase · Delivery | 🛑 Broken | `docs/deploy.md#L67`, `GET / and /login at keywarden.rejisterjack.com returned 402 DEPLOYMENT_DISABLED on 2026-12-30` · `VISION.md#L42` | Restore Vercel service, promote the intended builds, verify TLS, public login and the locked fictional flow. |
| OPS-03 Reproducible dependency checks (inferred) | Final phase · Delivery | ✅ Done | `.github/workflows/ci.yml#L35`, `.github/workflows/ci.yml#L61` · `docs/testing.md#L58` | — |

## 6. Completion summary

| Phase | Rows | Done | Partial | Pending | Broken | Unknown | Done % |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Phase 1 · Identity and storage | 20 | 20 | 0 | 0 | 0 | 0 | 100.0% |
| Phase 2 · Decisions and audit | 14 | 14 | 0 | 0 | 0 | 0 | 100.0% |
| Phase 3 · Tools and transport | 13 | 13 | 0 | 0 | 0 | 0 | 100.0% |
| Phase 4 · Operator experience | 8 | 8 | 0 | 0 | 0 | 0 | 100.0% |
| Final phase · Delivery | 11 | 8 | 2 | 0 | 1 | 0 | 72.7% |
| Total | 66 | 63 | 2 | 0 | 1 | 0 | 95.5% |

Each row counts once. The percentage measures completed entries, not production reliability. Three open rows contain five checks for release sign-off.

1. Restore service on the disabled dashboard host.
2. Verify the locked demo and browser flow over the intended TLS endpoints.
3. Obtain green CI for the intended commit on main.
4. Verify the published binaries and checksums on the GitHub release.
5. Pull the versioned image anonymously and confirm both published architecture manifests.

## 7. Critical path to final phase

Identity and storage → policy and atomic audit → provider dispatch → browser workflows → private and demo deployments → **blocked on approved release commit and main CI** → public artifacts → **blocked on dashboard availability** → live locked-demo acceptance. Hosting repair may proceed independently of packaging.

## 8. Assumptions and corrections

- The 63 historical entries are the inventory, with three operational entries added. DEVOPS-05 describes the optional Railway configuration only. No deployment to Railway was requested.
- The November result covered another build. Its public availability and Next.js version claims are superseded. The root error page already existed on dev. Metadata is public by design for preflight checks. Railway now uses database-aware readiness.
- A single proxy owns one control database. The private and demo installations use separate volumes. The private dashboard still needs TLS browser verification on its intended deployment.
- The upstream cloud helpers are verified with synthetic inputs. Live provider access, organizational identity, billing, SIEM export, full OPA services, inbound SSE, UI themes and organization-token revocation are outside this acceptance run. See SHIP_REPORT.md GAP-02 through GAP-08 and docs/limitations.md.
- No mobile application, browser extension or separate hosted SaaS is part of the documented product. Browser viewport checks cover responsive behavior.
