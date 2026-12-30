# Contributing to Keywarden

Start with a [bug](https://github.com/rejisterjack/keywarden/issues/new?template=bug_report.yml), [feature proposal](https://github.com/rejisterjack/keywarden/issues/new?template=feature_request.yml) or [documentation correction](https://github.com/rejisterjack/keywarden/issues/new?template=documentation.yml). Small fixes can go straight to a pull request. For a public interface or storage change, discuss the compatibility plan first.

Read the [code of conduct](CODE_OF_CONDUCT.md). Send suspected vulnerabilities through the [private channel](https://github.com/rejisterjack/keywarden/security/advisories/new).

## Find the right code

| Path | Responsibility |
| --- | --- |
| [`internal/policy`](internal/policy) | Policy decisions |
| [`internal/approval`](internal/approval) | Review and dispatch |
| [`internal/vault`](internal/vault) | Credential handling |
| [`dashboard`](dashboard) | Operator console |
| [`deploy`](deploy) | Self-hosted stacks |

[Testing](docs/testing.md) · [Architecture](docs/architecture.md) · [Deployment](docs/deploy.md)

## Work locally

Fork the repository, clone your fork and create a topic branch from the current `dev` branch. Use `git fetch upstream dev` after adding `https://github.com/rejisterjack/keywarden.git` as the upstream remote. Keep generated builds, real data and credentials out of the diff.

Go 1.27.5 and Node 24. Keep KEYWARDEN_TEST_DATABASE_URL unset for the lightweight suite. The database suite truncates its target.

```sh
go vet ./...
go test -race -count=1 ./...
cd dashboard
npm ci
npm run typecheck
npm test
```

See the [verification guide](docs/status/RELEASE_VERIFICATION.md) for integration prerequisites and additional checks. For documentation changes, run the edited examples with synthetic inputs and follow the changed links.

## Test the change

Exercise allowed, denied and held calls. Revoke the task before dispatch and verify that the upstream receives no request and the audit record stays tenant-scoped.

## Submit for review

1. Run `git diff --check` and inspect the staged files with `git diff --cached`.
2. Open a focused pull request against `dev`. Include the previous behavior, the new result and the commands you ran. State which checks still need another environment.
3. Explain how existing users can upgrade and roll back changes to configuration, data or public interfaces. Update the [changelog](CHANGELOG.md) for user-visible behavior.

Keep changes under the existing project license, [MIT](LICENSE). Maintainers handle promotion to `main` and publication.
