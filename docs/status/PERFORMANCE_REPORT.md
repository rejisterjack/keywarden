# Keywarden performance report

Local run on macOS arm64, 30 December 2026. Tested commit `361725d13d1bccfa949f82e43195830d81faa21c`.

Rule and Rego policy evaluation with the checked-in benchmarks.

| Operation | Samples in ns per operation | Median in ns |
| --- | --- | --- |
| `BenchmarkEvaluateRules` | 85.0, 68.68, 70.22 | 70.22 |
| `BenchmarkEvaluateRego` | 14756.0, 15310.0, 16672.0 | 15310.0 |

## Repeat and extend

Run `scripts/verify-release.sh performance` from a clean checkout. Archive the machine details and raw output. Repeat three times on an otherwise idle host using the same inputs and a known good revision. These local measurements include shared-machine effects. They do not establish production capacity.

## Sustained workload still required

Interleave two organizations, pending approvals and explicit revocations. Restart one proxy with pending requests. Compare tool invocations with audit entries. Fail on cross-organization data, stale approvals, duplicate dispatch or leaked credentials.

Use disposable data. Record a cold baseline, warm up for five minutes and run for 60 minutes at the expected peak rate. Then ramp to twice that rate in a controlled environment and drain. Capture throughput, error counts, p50, p95 and p99 latency, CPU, memory and queue depth where applicable every minute. Compare steady state and recovery with the baseline. Stop on an integrity failure, growing backlog that fails to drain or a breached service objective. Record the workload, threshold, decision and raw trace for each supported platform.

[Release checklist](RELEASE_CHECKLIST.md) · [Production readiness](PRODUCTION_READINESS.md)
