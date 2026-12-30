# Keywarden release verification

30 December 2026 · dev working tree based on `7d26478` · Apple silicon host, Linux containers.

**Local candidate passed. Hold public release.** The documented dashboard returned HTTP 402. The remote proxy answered on its previously hosted version. A new production release was neither authorized nor attempted. See [the feature report](PROJECT_STATUS_REPORT.md) for scope and [the implementation log](IMPLEMENTATION_PROGRESS.md) for tasks.

## Go

The original Go suite passed on an exported copy of the starting commit. It did not assert every condition in the historical report. The current tests include dispatch after changes to an approval, an expired or revoked task, tenant boundaries, cancellation cleanup, mismatched backup keys, credential masking, MCP session separation, HTTP status handling and SQL boundaries.

Use a disposable PostgreSQL 16 instance for `KEYWARDEN_TEST_DATABASE_URL`. Integration tests clear application tables. These commands ran with Go 1.27.5.

| Command | Observed result |
| --- | --- |
| `go mod verify` and `go mod tidy -diff` | All modules verified, no tidy diff |
| `gofmt -l cmd internal`, `go vet ./...`, `staticcheck ./...` | No findings, staticcheck v0.8.2 |
| `govulncheck ./...` | v1.11.0 reported no vulnerabilities. The original scan identified one uncalled module advisory. The updated graph uses x/crypto v0.62.0. |
| `go test -count=1 ./...` | Passed, including the PostgreSQL HTTP suite |
| `go test -race -count=1 -json ./...` | 91 top-level passes, 108 including subtests, zero failed or skipped tests. Twelve packages had tests and twelve reported no test files. |
| `go test -count=1 -run '^$' -bench=. -benchmem -benchtime=1s ./internal/policy` | Rules 62.74 ns/op, prepared Rego 19,447 ns/op in this run. These measure evaluation only. |
| Native binary and local fixture trial | `seed`, `serve`, `ready`, quickstart and `audit verify` passed under required demo mode and lock. Editing was refused. After the journey, 80 list requests at 5 requests/s and burst 25 produced 18 successful replies and 62 HTTP 429s. Final verification counted 20 events. |

Provider tests exercised synthetic inputs, loopback services and child processes. No production AWS role assumption, GCP or Azure credential use was attempted. Review [limitations](../limitations.md) before onboarding any upstream.

## Dashboard

Node 24.24.0, Next 16.5.3, Playwright 1.66.1 and Chromium. In `dashboard/`, `npm ci`, `npm audit`, `npm audit --omit=dev`, `npm run lint`, `npm run typecheck`, `npm test` and `npm run build` all passed. Both audits counted zero vulnerabilities. npm warned that ESLint 9.39.5 is deprecated. The unit suite passed all five tests.

`npm run test:e2e` passed all seven journeys on the standalone dashboard and again on the final Compose images (11.1 seconds in the final run).

- Landing simulator, navigation and missing route.
- Failed and successful login, session flags, logout and protected pages.
- Scoped issuance and one-time receipt, real MCP lookup, approval, denial, revocation and audit.
- Agent and catalog registration, secret omission and deletion.
- Invalid policy draft retention, Rego application and JSON policy restoration.
- Landing, login and all six operator views at 360, 390, 768, 1024 and 1440 CSS pixels. Automated axe checks at 390 pixels covered WCAG 2 A, AA and 2.1 AA tags. Manual assistive-technology review and other browser engines remain unverified.
- Actionable error on a separately started dashboard with an unreachable proxy.

## Packaging and recovery

The exact main workflow is in [ci.yml](../../.github/workflows/ci.yml). Local demo verification used the port override and an isolated project. From the repository root, use an unused project name, no real credentials and a fresh volume.

```bash
export COMPOSE_PROJECT_NAME=kw-verification
export KEYWARDEN_URL=http://127.0.0.1:18080
export KEYWARDEN_ADMIN_TOKEN=local-dev-admin-token
export PLAYWRIGHT_BASE_URL=http://127.0.0.1:13000
export PLAYWRIGHT_DOWN_URL=http://127.0.0.1:13002
stack() {
  docker compose -f deploy/compose/docker-compose.yml \
    -f deploy/compose/docker-compose.local.yml "$@"
}
stack up -d --build --wait --wait-timeout 150
./scripts/quickstart.sh
./scripts/quickstart.sh
docker run --rm -d --name kw-verification-down \
  -e KEYWARDEN_API_URL=http://127.0.0.1:9 -e KEYWARDEN_ADMIN_TOKEN \
  -e KEYWARDEN_DASHBOARD_PASSWORD=local-demo-password \
  -e KEYWARDEN_SESSION_SECRET=local-demo-session-secret \
  -p 127.0.0.1:13002:3000 kw-verification-dashboard
(cd dashboard && npx playwright install chromium && npm run test:e2e)
stack exec -T keywarden /keywarden ready
stack exec -T keywarden /keywarden audit verify
docker stop kw-verification-down
stack down
python3 -B scripts/verify-selfhost.py
```

- Both demo runs passed on a reused test volume. The audit counts advanced to 61 and 75 events, then 90 after the browser suite. The control database still had five migrations. Exactly one fictional order 1042 remained.
- A custom-format `pg_dump` was restored with `pg_restore --no-owner --exit-on-error` into a different database. A separate proxy with seeding off passed readiness, opened the two tool registrations and verified 90 events. This rehearsal used a local demo backup.
- The private script created fresh credentials and an unseeded, non-demo deployment. Both example policies applied through the CLI, the account boundary and default denial held, 50 concurrent SQL reads passed after restart, and the revoked token returned 401. Verification counted 111 events. The script checked logs for its synthetic credentials and discarded its stack.
- The first private trial reused a stale host port after restart. The script now reads the reassigned port. Both subsequent private rehearsals passed.
- `actionlint` passed. Go cross-builds with `CGO_ENABLED=0` and the version linker flag from [release.yml](../../.github/workflows/release.yml) produced Linux and macOS binaries for amd64 and arm64. `sha256sum -c` verified all four files. The native macOS arm64 executable printed `0.1.1-local`. Other cross-compiled executables were not run individually.
- `docker buildx build -f deploy/Dockerfile --platform linux/amd64,linux/arm64 --build-arg VERSION=v0.1.1-local --output type=oci,dest=/tmp/keywarden-qa.tar .` produced a local OCI archive. Both nested platform configurations used the expected architecture and nonroot user. The normal arm64 demo image returned `0.1.1`. No release tag was assigned.

## Public endpoints

Read-only checks made on 30 December 2026. No hosted credentials or demo writes were used.

| Check | Result |
| --- | --- |
| GET `https://keywarden.rejisterjack.com/` and `/login` | HTTP 402 on both, with `x-vercel-error: DEPLOYMENT_DISABLED` |
| GET `https://keywarden-i062.onrender.com/v1/meta` | HTTP 200, version 0.1.1, demo and demo lock both true |
| GET `https://keywarden-i062.onrender.com/readyz` | HTTP 200, status ok |
| `git ls-remote origin refs/heads/dev refs/heads/main` | Remote dev `7d26478`, main `1ea8855` during review. Neither ref contained this local candidate. |

### Required external sign-off

- [ ] Restore availability of the dashboard in the hosting account. Confirm the intended domains and TLS certificates. The HTTP header alone does not explain why hosting disabled the deployment.
- [ ] Promote an approved release commit with a new stable version to main and retain green CI results for that SHA.
- [ ] Verify the GitHub release assets, published checksums, anonymous registry pull, both Linux architectures and the executable and image version stamps.
- [ ] Deploy the intended proxy and dashboard revisions with the documented isolated fictional data and fresh secrets. Verify the lock before using the public dashboard. Check login, secure cookies, blocked edits, a held call and the audit trail over HTTPS.
- [ ] For a private production installation, validate the real TLS ingress, backup/restore and configured provider accounts within the operator’s environment.

## Latest release evidence

[Production readiness](PRODUCTION_READINESS.md) · [Feature matrix](FEATURE_TEST_MATRIX.md) · [Release checklist](RELEASE_CHECKLIST.md)
