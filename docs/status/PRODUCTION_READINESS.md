# Keywarden production readiness

**Local suite passed. Public release on hold.** Local run on macOS arm64, 30 December 2026. Tested commit `361725d13d1bccfa949f82e43195830d81faa21c`.

The homepage returned HTTP 402 with DEPLOYMENT_DISABLED. Verify the project restriction with the hosting provider before promotion.

[Feature matrix](FEATURE_TEST_MATRIX.md) · [Performance](PERFORMANCE_REPORT.md) · [Release checklist](RELEASE_CHECKLIST.md) · [Machine-readable evidence](release-readiness.json)

## Scope

The matrix covers 66 historical features and 25 implementation tasks. 59 rows have local evidence, 0 need additional review and 7 need external verification.

97 Go top-level tests passed under the race detector, with zero test skips. Five dashboard checks, seven production browser journeys, the private stack and two seeded quickstarts. An independent Sieve exercise verified the scoped order lookup, audit receipt and subsequent revocation.

## Reproduce locally

Go 1.27.5, staticcheck, govulncheck, Node 24, npm, Chromium and Docker Compose. Reserve loopback ports 3000 and 8080. Install Git, Bash, Python 3 and actionlint. Ensure the required loopback ports are free and provision disposable services only.

Run `scripts/verify-release.sh all` from the repository root at the intended commit. The runner uses committed sources. Check the printed result location, confirm the commit, require a zero exit and inspect each step for skipped cases. Keep raw logs private and redact credentials before sharing evidence.

Run `python3 scripts/check-release-evidence.py` to check references and summary counts. The workflow runs this consistency check after checkout. It does not retest the product or authorize publication.

Use `quick` for rapid feedback, `full` for integration, `release` for packaging or publication checks, `performance` for measurements and `all` for the combined run. See [`scripts/verify-release.sh`](../../scripts/verify-release.sh) for the exact selection. Keep toolchain caches separate from test data and avoid overlapping runs sharing fixed ports.

## Recorded results

Statements 72.4%. Go race profile across all selected packages using `-coverpkg=./...`. Separate subprocesses and browser runs do not contribute.

Full coverage targets, the 60-minute workload and the complete platform matrix remain unproven. Timings below are individual step durations. Zero seconds can mean a sub-second command.

| Step | Seconds | Exit |
| --- | --- | --- |
| `workflows` | 0 | 0 |
| `ready` | 0 | 0 |
| `modules` | 3 | 0 |
| `tidy` | 1 | 0 |
| `vet` | 2 | 0 |
| `unit` | 16 | 0 |
| `static` | 3 | 0 |
| `race` | 24 | 0 |
| `check-skips` | 0 | 0 |
| `coverage` | 1 | 0 |
| `binary` | 4 | 0 |
| `install` | 16 | 0 |
| `lint` | 6 | 0 |
| `types` | 6 | 0 |
| `dashboard` | 0 | 0 |
| `production` | 11 | 0 |
| `chromium` | 2 | 0 |
| `demo` | 18 | 0 |
| `quickstart` | 1 | 0 |
| `repeat` | 1 | 0 |
| `journeys` | 22 | 0 |
| `selfhost` | 29 | 0 |
| `advisory` | 8 | 0 |
| `checksum` | 0 | 0 |
| `benchmark` | 6 | 0 |

## Local artifact identity

| Local file | SHA-256 |
| --- | --- |
| `keywarden` | `0fe48bda6b9acf8dda28260299bfdc92d99911ee32a3b6cff8f01004c72fcf80` |

## External checks

| UTC | Read-only GET | HTTP | Provider response |
| --- | --- | --- | --- |
| 2026-12-30T13:21:58+00:00 | https://keywarden.rejisterjack.com/ | 402 | x-vercel-error: DEPLOYMENT_DISABLED |

Confirm registry pulls and checksums on each target architecture, the API origin, locked demo, TLS, dashboard authentication and real configured secret-provider contracts.

## Recovery

Restore encrypted records and the matching vault key in isolation. Recheck organization scoping, policy decisions and audit verification before allowing tool requests.

For earlier results and environment-specific limits see [release verification](RELEASE_VERIFICATION.md). The read-only checks above reflect the last observed public deployment. No publication, migration of live data or release approval follows from a local run.
