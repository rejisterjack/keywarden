# Getting help with Keywarden

Start with the [setup guide](README.md#run-the-demo). [Testing](docs/testing.md) · [Architecture](docs/architecture.md) · [Deployment](docs/deploy.md)

## Choose a channel

| Situation | Where to go |
| --- | --- |
| Setup question | Search [open and closed issues](https://github.com/rejisterjack/keywarden/issues?q=is%3Aissue) or [ask a question](https://github.com/rejisterjack/keywarden/issues/new?template=question.yml). |
| Missing instructions | [Report a documentation issue](https://github.com/rejisterjack/keywarden/issues/new?template=documentation.yml) with the affected page and step. |
| Reproducible failure | [File a bug report](https://github.com/rejisterjack/keywarden/issues/new?template=bug_report.yml) with a version and a small example. |
| Missing behavior | [Request a feature](https://github.com/rejisterjack/keywarden/issues/new?template=feature_request.yml) and explain how to test it. |
| Possible security issue | [Report it privately](https://github.com/rejisterjack/keywarden/security/advisories/new). See the [security policy](SECURITY.md). |

## Prepare an example

State the upstream type, policy format, expected decision and actual decision. Use a fictional tool and omit credential values.

Use separate test data. Remove task tokens, vault keys, upstream credentials, tenant identifiers and private audit records. Review screenshots, terminal history and file names before posting.

The [verification record](docs/status/RELEASE_VERIFICATION.md) distinguishes local checks from hosted services. For a self-hosted outage, check the installed revision and deployment logs with your operator before sharing a sanitized reproduction.
