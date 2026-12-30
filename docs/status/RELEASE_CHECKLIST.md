# Keywarden release checklist

**Hold public release.** Local run on macOS arm64, 30 December 2026. Tested commit `361725d13d1bccfa949f82e43195830d81faa21c`.

## Local evidence

- [x] Run the local all-mode suite at the recorded revision and check all 25 step results.
- [x] Check malformed task-token refusal, typed nil errors, slug limits, request and organization isolation, and MCP transport responses. Repeat the demo and run separate private-installation checks.
- [x] Record local measurements and link the feature and task evidence.

## Before promotion

- [ ] Run `scripts/verify-release.sh all` from the repository root at the intended commit. The runner uses committed sources. Check the printed result location, confirm the commit, require a zero exit and inspect each step for skipped cases. Keep raw logs private and redact credentials before sharing evidence.
- [ ] Require 85% line coverage overall, 95% for critical modules and 90% branch coverage. Review uncovered error and recovery paths separately.
- [ ] Complete the [performance exercise](PERFORMANCE_REPORT.md) and supported-platform matrix. Record manual accessibility and device results for any user interface.
- [ ] Review every outstanding [feature gate](FEATURE_TEST_MATRIX.md). Confirm dependency and secret checks, restricted permissions and log redaction.
- [ ] Rehearse recovery with synthetic data. Restore encrypted records and the matching vault key in isolation. Recheck organization scoping, policy decisions and audit verification before allowing tool requests.

## Hosted acceptance

- [ ] The homepage returned HTTP 402 with DEPLOYMENT_DISABLED. Verify the project restriction with the hosting provider before promotion.
- [ ] Confirm registry pulls and checksums on each target architecture, the API origin, locked demo, TLS, dashboard authentication and real configured secret-provider contracts.
- [ ] Confirm the approved commit, migration state and artifact hashes against protected CI evidence. Verify public TLS, expected response bodies, unauthenticated rejection and a reversible synthetic journey.
- [ ] Trigger an alert in the test environment and verify receipt and ownership. Record dashboard links, previous deployment ID, backup time and measured recovery time.
- [ ] Require release-owner approval before switching traffic. Monitor errors, latency and integrity against baseline. Roll back on new authorization failures, missing writes or sustained service objective breaches. Repeat smoke tests after rollback.

## Sign-off record

Record the release owner, timestamp, reviewed SHA, build URL, artifact digests, rollback target, probe results and decision. Keep the gate closed while any required evidence is missing.

[Production readiness](PRODUCTION_READINESS.md)
