---
title: Contributing
description: How to contribute to Flagr. Issues, pull requests, and review.
---

# Contributing

Follow this process to file issues and open pull requests.

- Local setup (including Windows): [Local development](flagr_development.md)
- Build, test, and code layout: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md) (or run `make help`)
- Test suite guide: [Testing](flagr_testing.md)
- Community rules: [Code of Conduct](https://github.com/openflagr/flagr/blob/main/CODE_OF_CONDUCT.md)

## Ways to contribute

- **Issues:** File bugs and feature ideas in [GitHub Issues](https://github.com/openflagr/flagr/issues). Search existing issues first. Complete the [issue template](https://github.com/openflagr/flagr/blob/main/.github/ISSUE_TEMPLATE.md) with expected vs actual behavior, repro steps, and `flagr version`.
- **Documentation:** Edit user-facing Markdown files in `docs/`.
- **Code:** Edit the Go server (`pkg/`), Vue UI (`browser/flagr-ui/`), and tests.

Open an issue first before starting a large change.

## Pull requests

1. Fork the repository and create a branch from `main`.
2. Keep one problem per pull request.
3. Fill in the [pull request template](https://github.com/openflagr/flagr/blob/main/.github/PULL_REQUEST_TEMPLATE.md).
4. Run the checks listed under **Before commit / push** in [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md).
5. Open the pull request against `main`.

## License

Flagr uses the Apache 2.0 license. Contributions use the same license.
