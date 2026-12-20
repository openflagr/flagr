<p align="center">
    <img src="./docs/public/images/logo.png" width="280" alt="Flagr">
</p>

<p align="center">
    <a href="https://github.com/openflagr/flagr/actions/workflows/ci.yml?query=branch%3Amain+" target="_blank">
        <img src="https://github.com/openflagr/flagr/actions/workflows/ci.yml/badge.svg?branch=main">
    </a>
    <a href="https://goreportcard.com/report/github.com/openflagr/flagr" target="_blank">
        <img src="https://goreportcard.com/badge/github.com/openflagr/flagr">
    </a>
    <a href="https://pkg.go.dev/github.com/openflagr/flagr" target="_blank">
        <img src="https://img.shields.io/badge/pkg.go.dev-reference-green.svg" alt="Go Reference">
    </a>
    <a href="https://github.com/openflagr/flagr/releases" target="_blank">
        <img src="https://img.shields.io/github/release/openflagr/flagr.svg?style=flat&color=green">
    </a>
    <a href="https://codecov.io/gh/openflagr/flagr">
        <img src="https://codecov.io/gh/openflagr/flagr/branch/main/graph/badge.svg?token=iwjv26grrN">
    </a>
    <a href="https://deepwiki.com/openflagr/flagr">
        <img src="https://deepwiki.com/badge.svg" alt="Ask DeepWiki">
    </a>
</p>

## What is Flagr?

Flagr is an open-source Go service for feature flags, A/B tests, and dynamic configuration.

Send `POST /api/v1/evaluation` with an `entityID` and optional `entityContext`. You can also use `GET /api/v1/evaluation?json=...` for small browser requests. Flagr returns a `variantKey` and an optional `variantAttachment` JSON object.

Use Flagr to turn features on or off, roll them out to target audiences, run sticky experiments, and change runtime config without a redeploy. Run it with SQLite, MySQL, PostgreSQL, or a JSON file/URL in eval-only mode. It includes a Vue 3 UI and an official Docker image.

[`openflagr/flagr`](https://github.com/openflagr/flagr) continues development from [`checkr/flagr`](https://github.com/checkr/flagr).

## Quick start

Run the Docker image:

```sh
docker pull ghcr.io/openflagr/flagr
docker run --rm -p 18000:18000 ghcr.io/openflagr/flagr

open http://localhost:18000
```

You can test the hosted demo at [try-flagr.onrender.com](https://try-flagr.onrender.com). It may cold-start.

```sh
curl -sS -X POST https://try-flagr.onrender.com/api/v1/evaluation \
  -H 'content-type: application/json' \
  -d '{
    "entityID": "127",
    "entityType": "user",
    "entityContext": { "state": "NY" },
    "flagID": 1,
    "enableDebug": true
  }'
```

<p align="center">
    <img src="./docs/public/images/demo_readme.png" width="900" alt="Flagr UI">
</p>

## Documentation

Read the [documentation site](https://openflagr.github.io/flagr) for:

- [Integration guide](https://openflagr.github.io/flagr/integration)
- [Behavioral contracts](https://openflagr.github.io/flagr/flagr_behavioral_contracts)
- [Self-hosting](https://openflagr.github.io/flagr/flagr_self_host)
- [Environment variables](https://openflagr.github.io/flagr/flagr_env)
- [API reference](https://openflagr.github.io/flagr/api_docs/)

## Performance

Published [`vegeta`](./benchmark) load test output (2,000 req/s, 328 µs median latency):

```
Requests      [total, rate]            56521, 2000.04
Duration      [total, attack, wait]    28.26s, 28.26s, 365.53µs
Latencies     [mean, 50, 95, 99, max]  371.63µs, 327.99µs, 614.92µs, 1.39ms, 12.50ms
Success       [ratio]                  100.00%
Status Codes  [code:count]             200:56521
```

## Clients

| Language | Client |
| -------- | ------ |
| Go | [goflagr](https://github.com/openflagr/goflagr) |
| JavaScript | [jsflagr](https://github.com/openflagr/jsflagr) |
| Python | [pyflagr](https://github.com/openflagr/pyflagr) |
| Ruby | [rbflagr](https://github.com/openflagr/rbflagr) |

## Contribute

Open issues and pull requests according to [Contributing](https://openflagr.github.io/flagr/CONTRIBUTING). Check local commands and code layout in [AGENTS.md](./AGENTS.md) or run `make help`.

## License

Apache 2.0 ([`openflagr/flagr`](https://github.com/openflagr/flagr), originally [`checkr/flagr`](https://github.com/checkr/flagr)).
