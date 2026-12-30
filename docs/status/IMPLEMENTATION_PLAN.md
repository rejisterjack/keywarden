# Keywarden implementation plan

Retrospective work breakdown and remaining release actions for dev starting at `7d26478`. [Machine import](implementation-plan.json) · [Progress](IMPLEMENTATION_PROGRESS.md) · [Evidence](RELEASE_VERIFICATION.md)

## Summary

25 tasks across five stages. The last two require external promotion and hosting access. Estimates indicate relative scope.

M 18, L 4, S 3.

| Phase | Proxy | Store | CLI | Tools | Dashboard | Delivery | Hosting | Total |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Phase 1 · Identity and storage | 3 | 2 | 1 | 0 | 0 | 0 | 0 | 6 |
| Phase 2 · Decisions and audit | 2 | 2 | 0 | 0 | 0 | 0 | 0 | 4 |
| Phase 3 · Tools and transport | 0 | 0 | 0 | 3 | 0 | 0 | 0 | 3 |
| Phase 4 · Operator experience | 0 | 0 | 0 | 0 | 5 | 0 | 0 | 5 |
| Final phase · Delivery | 0 | 0 | 0 | 0 | 0 | 5 | 2 | 7 |
| All | 5 | 4 | 1 | 3 | 5 | 5 | 2 | 25 |

## Shared gates

Use a disposable PostgreSQL database for Go. The CI journey supplies the local dashboard, second outage dashboard, demo admin token and browser settings. Run the checks in [release verification](RELEASE_VERIFICATION.md) after integration. File actions refer to the starting commit. Source feature IDs link the item to the matching report row.

## Phase 1 · Identity and storage

Start safely with a recoverable vault, isolated organizations and bounded task grants.

### K01 · Validate startup flags, demo boundaries and listener health

Proxy · M · CLI-01 DATA-03 DEMO-02 SEC-03 · Dependencies None

- Modify `internal/config/config.go`, `internal/config/config_test.go`, `cmd/keywarden/main.go`
- [ ] Invalid booleans, numeric limits, deployment defaults and same-database seeding fail before serving. The ready command rejects redirects.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K02 · Scope identities and commit organization creation, token and audit together

Store · L · DATA-02 AUTH-01 AUTH-02 AUTH-03 AUDIT-01 · Dependencies K01

- Modify `internal/store/orgs.go`, `internal/store/orgctx.go`, `internal/store/store.go`, `internal/httpapi/server.go`
- Create `internal/httpapi/governance_test.go`
- [ ] A tenant administrator has a stable audit identity. Another tenant cannot read or decide its requests. Demo lock blocks bootstrap writes.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K03 · Check stored credentials before serving or seeding

Store · M · VAULT-01 VAULT-02 · Dependencies K01, K02

- Modify `internal/store/store.go`, `cmd/keywarden/main.go`, `internal/httpapi/flow_test.go`
- [ ] A different key fails on a populated store. Tool responses omit ciphertext and plaintext.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K04 · Validate task duration and tool scope at the API

Proxy · M · AUTH-04 API-06 · Dependencies K02

- Modify `internal/httpapi/server.go`, `internal/store/store.go`
- Create `internal/httpapi/governance_test.go`
- [ ] An omitted scope remains distinguishable from an invalid empty list. Out-of-range or null durations fail.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K05 · Bound admin requests, validate arguments and support policy stdin

CLI · S · CLI-02 API-01 · Dependencies K04

- Modify `cmd/keywarden/cli.go`, `cmd/keywarden/main.go`, `cmd/keywarden/cli_test.go`
- [ ] Invalid slugs, durations and IDs fail. Redirects and empty issuance results fail. Piped policy applies.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K06 · Reclaim idle rate buckets without resetting other callers

Proxy · S · RATE-01 · Dependencies K01

- Modify `internal/limit/limit.go`, `internal/limit/limit_test.go`
- [ ] A full map keeps active budgets intact and accepts a new key after stale buckets refill.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

## Phase 2 · Decisions and audit

Make each decision on the authorized input and record a verifiable outcome before returning control.

### K07 · Apply ordered visibility and strict embedded policy decisions

Proxy · M · CORE-02 CORE-03 CORE-04 CORE-05 · Dependencies K04

- Modify `internal/policy/policy.go`, `internal/policy/rego.go`, `internal/policy/sql.go`, `internal/policy/policy_test.go`, `internal/policy/rego_test.go`, `internal/policy/policy_bench_test.go`
- [ ] Deny malformed decisions. Respect explicit visibility and tool kinds. Classify nested SQL comments and reject batches.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K08 · Redact nested data, credentials and reviewer input

Proxy · M · SEC-01 AUDIT-01 · Dependencies K02

- Modify `internal/redact/redact.go`, `internal/redact/redact_test.go`, `internal/httpapi/server.go`, `internal/store/calls.go`, `internal/store/audit.go`
- [ ] Synthetic bearer, task and admin values stay out of stored arguments, comments and error logs.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K09 · Recheck held calls and persist outcomes within their tenant

Store · L · CORE-01 APPROVE-01 APPROVE-02 APPROVE-03 API-07 · Dependencies K03, K04, K07, K08

- Modify `internal/store/calls.go`, `internal/approval/wait.go`, `internal/proxy/proxy.go`, `internal/store/store.go`, `internal/httpapi/flow_boundary_test.go`
- Create `internal/httpapi/governance_test.go`
- [ ] Approval only releases the original call. Cancellation, timeout, revocation, changed registration or policy prevents dispatch. HTTP failures retain a status.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K10 · Page audit records, filter by agent and identify the verified organization

Store · M · API-08 AUDIT-02 · Dependencies K09

- Modify `internal/store/audit.go`, `internal/store/types.go`, `internal/httpapi/server.go`
- Create `internal/httpapi/governance_test.go`
- [ ] Newest and older pages are disjoint. Ascending export works. Verification covers all records in the selected tenant.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

## Phase 3 · Tools and transport

Use narrowly configured providers and keep the credential and session inside the proxy.

### K11 · Validate per-kind configuration, sealed headers and exact demo destinations

Tools · M · API-04 DEMO-01 TOOL-04 TOOL-05 TOOL-06 TOOL-07 · Dependencies K03, K08

- Modify `internal/secret/secret.go`, `internal/secret/aws.go`, `internal/secret/cloud.go`, `internal/secret/secret_test.go`
- [ ] Reject mixed credentials, duplicate reserved headers and different demo credentials.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K12 · Partition MCP sessions and support bounded listing and child cleanup

Tools · L · MCP-01 MCP-04 TOOL-02 TOOL-03 · Dependencies K07, K09, K11

- Modify `internal/mcp/client.go`, `internal/mcp/stdio.go`, `internal/mcp/stdio_test.go`, `internal/upstream/upstream.go`, `internal/proxy/proxy.go`, `internal/httpapi/flow_test.go`
- Create `internal/mcp/client_test.go`, `internal/upstream/dispatcher_test.go`
- [ ] Concurrent tasks use distinct sessions. Streamed replies match their IDs. Repeated cursors fail. Cancelled stdio processes exit.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

### K13 · Constrain HTTP forwarding and preserve failure status

Tools · M · TOOL-04 TOOL-05 TOOL-06 TOOL-07 · Dependencies K09, K11

- Modify `internal/upstream/httpproxy.go`, `internal/upstream/awshttp.go`, `internal/upstream/httpproxy_test.go`, `internal/httpapi/flow_boundary_test.go`
- [ ] Method and path boundaries hold, redirects stop, credentials stay sealed and failed response data stays private.
- [ ] Run `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`

## Phase 4 · Operator experience

Let an operator configure policy, issue access, resolve requests and trace the results from the browser.

### K14 · Pin dashboard packages and add lint, type and unit checks

Dashboard · M · DASH-05 OPS-03 · Dependencies K04

- Modify `dashboard/package.json`, `dashboard/package-lock.json`, `dashboard/Dockerfile`, `dashboard/.dockerignore`
- Create `dashboard/eslint.config.mjs`, `dashboard/tests/forms.test.mjs`, `dashboard/lib/forms.ts`
- [ ] Production assets build with the lockfile and form unit tests exercise invalid scope, TTL, and policy.
- [ ] Run `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`

### K15 · Authorize page data and issue one-time scoped receipts

Dashboard · M · DASH-01 DASH-04 AUTH-04 · Dependencies K04, K14

- Modify `dashboard/lib/session.ts`, `dashboard/lib/cookies.ts`, `dashboard/lib/api.ts`, `dashboard/lib/actions.ts`, `dashboard/app/(console)/tasks/page.tsx`, `dashboard/app/login/page.tsx`, `dashboard/components/proxy-down.tsx`
- Create `dashboard/components/task-issuer.tsx`
- [ ] No admin bearer reaches the browser. A task requires explicit scope and its receipt disappears on refresh. Logout and outage render correctly.
- [ ] Run `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`

### K16 · Connect reviews, activity, audit navigation, tool forms and policy drafts

Dashboard · L · DASH-02 API-05 API-07 API-08 · Dependencies K09, K10, K11, K15

- Modify `dashboard/app/(console)/error.tsx`, `dashboard/app/(console)/layout.tsx`, `dashboard/app/(console)/agents/page.tsx`, `dashboard/app/(console)/tools/page.tsx`, `dashboard/app/(console)/audit/page.tsx`, `dashboard/app/(console)/approvals/page.tsx`, `dashboard/app/(console)/policy/page.tsx`, `dashboard/components/nav.tsx`
- Create `dashboard/components/refresh.tsx`, `dashboard/components/policy-editor.tsx`, `dashboard/components/tool-fields.tsx`
- [ ] Invalid drafts survive validation. Reviewers resolve calls, browse recent decisions, filter events and inspect chain status.
- [ ] Run `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`

### K17 · Align public examples, navigation and responsive states with actual behavior

Dashboard · M · DASH-03 DASH-06 GAP-01 · Dependencies K14

- Modify `dashboard/app/page.tsx`, `dashboard/app/layout.tsx`, `dashboard/app/globals.css`, `dashboard/components/landing/ArchitectureDiagram.tsx`, `dashboard/components/landing/AuditLedgerExplorer.tsx`, `dashboard/components/landing/ComparisonTable.tsx`, `dashboard/components/landing/FaqSection.tsx`, `dashboard/components/landing/Footer.tsx`, `dashboard/components/landing/HeroInterceptor.tsx`, `dashboard/components/landing/Navbar.tsx`, `dashboard/components/landing/PolicyVisualizer.tsx`, `dashboard/components/landing/QuickstartSection.tsx`, `dashboard/components/landing/TriadSection.tsx`
- [ ] Simulator and links work. The landing page, login and console fit at all five tested widths.
- [ ] Run `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`

### K18 · Automate browser decisions, registration, policy recovery, outage and accessibility

Dashboard · M · E2E-01 · Dependencies K12, K13, K16, K17

- Modify `dashboard/e2e/console.spec.ts`
- [ ] Seven journeys pass against loopback services, including the separate unreachable-proxy instance.
- [ ] Run `cd dashboard && npm run test:e2e`

## Final phase · Delivery

Package and exercise private and fictional stacks, then verify the actual public release.

### K19 · Separate private and fictional installations with readiness checks

Delivery · M · DEVOPS-02 DEVOPS-03 DEVOPS-05 OPS-01 · Dependencies K01, K03, K05, K14

- Modify `deploy/Dockerfile`, `deploy/compose/docker-compose.yml`, `deploy/compose/docker-compose.local.yml`, `railway.toml`
- Create `deploy/compose/docker-compose.selfhost.yml`, `deploy/compose/init-selfhost.sql`
- [ ] The proxy builds as nonroot. Demo ports use loopback. Private startup requires fresh credentials. All services become healthy.
- [ ] Run `docker compose -f deploy/compose/docker-compose.yml up --build -d --wait`

### K20 · Correlate demo requests and exercise real cross-tenant rejection

Delivery · M · CLI-03 E2E-02 DEMO-02 · Dependencies K09, K12, K19

- Modify `scripts/quickstart.sh`
- Create `scripts/quickstart.py`
- [ ] Two consecutive runs retain order 1042. Locked mode refuses edits. Each issued task is revoked.
- [ ] Run `./scripts/quickstart.sh && ./scripts/quickstart.sh`

### K21 · Rehearse a fresh unseeded stack with a dedicated tool database

Delivery · M · OPS-01 TEST-01 · Dependencies K05, K07, K19

- Create `scripts/verify-selfhost.py`, `deploy/compose/docker-compose.selfhost.yml`
- [ ] The real CLI applies both examples. A restart preserves the grant, 50 authorized reads succeed, revocation holds and logs omit test credentials.
- [ ] Run `python3 -B scripts/verify-selfhost.py`

### K22 · Gate release builds on integrated checks and artifact verification

Delivery · M · OPS-03 DEVOPS-01 DEVOPS-04 · Dependencies K18, K20, K21

- Modify `go.mod`, `go.sum`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`
- [ ] Both workflows lint. Four checksum files verify. Both Linux image architectures are present. Publishing waits for dependent jobs.
- [ ] Run `actionlint && go mod verify && go mod tidy -diff && govulncheck ./...`

### K23 · Document recovery, scope boundaries, test isolation and promotion

Delivery · S · OPS-01 DEVOPS-04 · Dependencies K22

- Modify `README.md`, `CHANGELOG.md`, `docs/architecture.md`, `docs/deploy.md`, `docs/testing.md`, `docs/limitations.md`, `SHIP_REPORT.md`
- [ ] A restored copy verifies the source chain and opens both tool registrations. Every local release gate has a recorded result.
- [ ] Run `git diff --check`

### K24 · Run approved release commit on main and verify publication

Hosting · M · DEVOPS-01 DEVOPS-04 · Dependencies K23

- Use `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `docs/deploy.md`
- [ ] CI succeeds on the chosen SHA. GitHub exposes all four binaries with matching checksums. Pull the new version anonymously and compare the executable stamp.
- [ ] Run `docker run --rm ghcr.io/rejisterjack/keywarden:$RELEASE_TAG version`

### K25 · Restore the dashboard deployment and verify the locked public demo

Hosting · M · OPS-02 · Dependencies K24

- Use `docs/deploy.md`, `docs/testing.md`
- [ ] Restore service in the hosting account. Confirm HTTPS, expected proxy version, both lock flags, fictional data, sign-in and a permitted approval. No credentials in logs.
- [ ] Run `curl -fsS https://keywarden.rejisterjack.com/login -o /dev/null`

## Master ordered task list

1. **K01** · Proxy · Validate startup flags, demo boundaries and listener health · `internal/config/config.go`, `internal/config/config_test.go`, `cmd/keywarden/main.go` · Requires None · Invalid booleans, numeric limits, deployment defaults and same-database seeding fail before serving. The ready command rejects redirects. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
2. **K02** · Store · Scope identities and commit organization creation, token and audit together · `internal/store/orgs.go`, `internal/store/orgctx.go`, `internal/store/store.go`, `internal/httpapi/server.go`, `internal/httpapi/governance_test.go` · Requires K01 · A tenant administrator has a stable audit identity. Another tenant cannot read or decide its requests. Demo lock blocks bootstrap writes. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
3. **K03** · Store · Check stored credentials before serving or seeding · `internal/store/store.go`, `cmd/keywarden/main.go`, `internal/httpapi/flow_test.go` · Requires K01, K02 · A different key fails on a populated store. Tool responses omit ciphertext and plaintext. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
4. **K04** · Proxy · Validate task duration and tool scope at the API · `internal/httpapi/server.go`, `internal/store/store.go`, `internal/httpapi/governance_test.go` · Requires K02 · An omitted scope remains distinguishable from an invalid empty list. Out-of-range or null durations fail. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
5. **K05** · CLI · Bound admin requests, validate arguments and support policy stdin · `cmd/keywarden/cli.go`, `cmd/keywarden/main.go`, `cmd/keywarden/cli_test.go` · Requires K04 · Invalid slugs, durations and IDs fail. Redirects and empty issuance results fail. Piped policy applies. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
6. **K06** · Proxy · Reclaim idle rate buckets without resetting other callers · `internal/limit/limit.go`, `internal/limit/limit_test.go` · Requires K01 · A full map keeps active budgets intact and accepts a new key after stale buckets refill. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
7. **K07** · Proxy · Apply ordered visibility and strict embedded policy decisions · `internal/policy/policy.go`, `internal/policy/rego.go`, `internal/policy/sql.go`, `internal/policy/policy_test.go`, `internal/policy/rego_test.go`, `internal/policy/policy_bench_test.go` · Requires K04 · Deny malformed decisions. Respect explicit visibility and tool kinds. Classify nested SQL comments and reject batches. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
8. **K08** · Proxy · Redact nested data, credentials and reviewer input · `internal/redact/redact.go`, `internal/redact/redact_test.go`, `internal/httpapi/server.go`, `internal/store/calls.go`, `internal/store/audit.go` · Requires K02 · Synthetic bearer, task and admin values stay out of stored arguments, comments and error logs. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
9. **K09** · Store · Recheck held calls and persist outcomes within their tenant · `internal/store/calls.go`, `internal/approval/wait.go`, `internal/proxy/proxy.go`, `internal/store/store.go`, `internal/httpapi/governance_test.go`, `internal/httpapi/flow_boundary_test.go` · Requires K03, K04, K07, K08 · Approval only releases the original call. Cancellation, timeout, revocation, changed registration or policy prevents dispatch. HTTP failures retain a status. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
10. **K10** · Store · Page audit records, filter by agent and identify the verified organization · `internal/store/audit.go`, `internal/store/types.go`, `internal/httpapi/server.go`, `internal/httpapi/governance_test.go` · Requires K09 · Newest and older pages are disjoint. Ascending export works. Verification covers all records in the selected tenant. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
11. **K11** · Tools · Validate per-kind configuration, sealed headers and exact demo destinations · `internal/secret/secret.go`, `internal/secret/aws.go`, `internal/secret/cloud.go`, `internal/secret/secret_test.go` · Requires K03, K08 · Reject mixed credentials, duplicate reserved headers and different demo credentials. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
12. **K12** · Tools · Partition MCP sessions and support bounded listing and child cleanup · `internal/mcp/client.go`, `internal/mcp/client_test.go`, `internal/mcp/stdio.go`, `internal/mcp/stdio_test.go`, `internal/upstream/upstream.go`, `internal/upstream/dispatcher_test.go`, `internal/proxy/proxy.go`, `internal/httpapi/flow_test.go` · Requires K07, K09, K11 · Concurrent tasks use distinct sessions. Streamed replies match their IDs. Repeated cursors fail. Cancelled stdio processes exit. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
13. **K13** · Tools · Constrain HTTP forwarding and preserve failure status · `internal/upstream/httpproxy.go`, `internal/upstream/awshttp.go`, `internal/upstream/httpproxy_test.go`, `internal/httpapi/flow_boundary_test.go` · Requires K09, K11 · Method and path boundaries hold, redirects stop, credentials stay sealed and failed response data stays private. `go vet ./... && staticcheck ./... && go test -race -count=1 ./...`
14. **K14** · Dashboard · Pin dashboard packages and add lint, type and unit checks · `dashboard/package.json`, `dashboard/package-lock.json`, `dashboard/eslint.config.mjs`, `dashboard/Dockerfile`, `dashboard/.dockerignore`, `dashboard/tests/forms.test.mjs`, `dashboard/lib/forms.ts` · Requires K04 · Production assets build with the lockfile and form unit tests exercise invalid scope, TTL, and policy. `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`
15. **K15** · Dashboard · Authorize page data and issue one-time scoped receipts · `dashboard/lib/session.ts`, `dashboard/lib/cookies.ts`, `dashboard/lib/api.ts`, `dashboard/lib/actions.ts`, `dashboard/app/(console)/tasks/page.tsx`, `dashboard/components/task-issuer.tsx`, `dashboard/app/login/page.tsx`, `dashboard/components/proxy-down.tsx` · Requires K04, K14 · No admin bearer reaches the browser. A task requires explicit scope and its receipt disappears on refresh. Logout and outage render correctly. `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`
16. **K16** · Dashboard · Connect reviews, activity, audit navigation, tool forms and policy drafts · `dashboard/app/(console)/error.tsx`, `dashboard/app/(console)/layout.tsx`, `dashboard/app/(console)/agents/page.tsx`, `dashboard/app/(console)/tools/page.tsx`, `dashboard/app/(console)/audit/page.tsx`, `dashboard/app/(console)/approvals/page.tsx`, `dashboard/app/(console)/policy/page.tsx`, `dashboard/components/refresh.tsx`, `dashboard/components/policy-editor.tsx`, `dashboard/components/tool-fields.tsx`, `dashboard/components/nav.tsx` · Requires K09, K10, K11, K15 · Invalid drafts survive validation. Reviewers resolve calls, browse recent decisions, filter events and inspect chain status. `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`
17. **K17** · Dashboard · Align public examples, navigation and responsive states with actual behavior · `dashboard/app/page.tsx`, `dashboard/app/layout.tsx`, `dashboard/app/globals.css`, `dashboard/components/landing/ArchitectureDiagram.tsx`, `dashboard/components/landing/AuditLedgerExplorer.tsx`, `dashboard/components/landing/ComparisonTable.tsx`, `dashboard/components/landing/FaqSection.tsx`, `dashboard/components/landing/Footer.tsx`, `dashboard/components/landing/HeroInterceptor.tsx`, `dashboard/components/landing/Navbar.tsx`, `dashboard/components/landing/PolicyVisualizer.tsx`, `dashboard/components/landing/QuickstartSection.tsx`, `dashboard/components/landing/TriadSection.tsx` · Requires K14 · Simulator and links work. The landing page, login and console fit at all five tested widths. `cd dashboard && npm ci && npm run lint && npm run typecheck && npm test && npm run build`
18. **K18** · Dashboard · Automate browser decisions, registration, policy recovery, outage and accessibility · `dashboard/e2e/console.spec.ts` · Requires K12, K13, K16, K17 · Seven journeys pass against loopback services, including the separate unreachable-proxy instance. `cd dashboard && npm run test:e2e`
19. **K19** · Delivery · Separate private and fictional installations with readiness checks · `deploy/Dockerfile`, `deploy/compose/docker-compose.yml`, `deploy/compose/docker-compose.selfhost.yml`, `deploy/compose/init-selfhost.sql`, `deploy/compose/docker-compose.local.yml`, `railway.toml` · Requires K01, K03, K05, K14 · The proxy builds as nonroot. Demo ports use loopback. Private startup requires fresh credentials. All services become healthy. `docker compose -f deploy/compose/docker-compose.yml up --build -d --wait`
20. **K20** · Delivery · Correlate demo requests and exercise real cross-tenant rejection · `scripts/quickstart.sh`, `scripts/quickstart.py` · Requires K09, K12, K19 · Two consecutive runs retain order 1042. Locked mode refuses edits. Each issued task is revoked. `./scripts/quickstart.sh && ./scripts/quickstart.sh`
21. **K21** · Delivery · Rehearse a fresh unseeded stack with a dedicated tool database · `scripts/verify-selfhost.py`, `deploy/compose/docker-compose.selfhost.yml` · Requires K05, K07, K19 · The real CLI applies both examples. A restart preserves the grant, 50 authorized reads succeed, revocation holds and logs omit test credentials. `python3 -B scripts/verify-selfhost.py`
22. **K22** · Delivery · Gate release builds on integrated checks and artifact verification · `go.mod`, `go.sum`, `.github/workflows/ci.yml`, `.github/workflows/release.yml` · Requires K18, K20, K21 · Both workflows lint. Four checksum files verify. Both Linux image architectures are present. Publishing waits for dependent jobs. `actionlint && go mod verify && go mod tidy -diff && govulncheck ./...`
23. **K23** · Delivery · Document recovery, scope boundaries, test isolation and promotion · `README.md`, `CHANGELOG.md`, `docs/architecture.md`, `docs/deploy.md`, `docs/testing.md`, `docs/limitations.md`, `SHIP_REPORT.md` · Requires K22 · A restored copy verifies the source chain and opens both tool registrations. Every local release gate has a recorded result. `git diff --check`
24. **K24** · Hosting · Run approved release commit on main and verify publication · `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `docs/deploy.md` · Requires K23 · CI succeeds on the chosen SHA. GitHub exposes all four binaries with matching checksums. Pull the new version anonymously and compare the executable stamp. `docker run --rm ghcr.io/rejisterjack/keywarden:$RELEASE_TAG version`
25. **K25** · Hosting · Restore the dashboard deployment and verify the locked public demo · `docs/deploy.md`, `docs/testing.md` · Requires K24 · Restore service in the hosting account. Confirm HTTPS, expected proxy version, both lock flags, fictional data, sign-in and a permitted approval. No credentials in logs. `curl -fsS https://keywarden.rejisterjack.com/login -o /dev/null`

## Parallel tracks

- After K01, storage, limiter work and deployment preparation can proceed separately.
- After K04, CLI validation, policy evaluation and dashboard form work can proceed in parallel. Keep handler changes coordinated with the store.
- After K11, work on MCP and HTTP transports can run independently. Browser decisions depend on the corresponding API changes.
- After K19, private and demo trials run with separate credentials, ports and volumes. Restore the hosting account independently, then run final browser acceptance on the promoted revision.

## Assumptions and risks

- Size S indicates a contained change, M spans a subsystem and L spans multiple interacting layers. Dependencies encode the integration order.
- Private deployment requires its own credentials, database, TLS termination and a backup with the matching vault key. The test harness only cleans up its own disposable stack.
- Local release rehearsal stamps a test version. Publishing, changing hosted services and writing to production were excluded. The remote checks require a selected release tag and hosting authorization.
