---
title: Get started
description: Flagr is an open-source Go service for feature flags, A/B tests, and dynamic configuration. Self-hosted evaluation API with sticky variants.
---

# Get started

Flagr is an open-source Go service for feature flags, A/B tests, and dynamic configuration.

Send `POST /api/v1/evaluation` with an `entityID` and optional `entityContext`. You can also send `GET /api/v1/evaluation?json=...` for small browser payloads. Flagr returns a `variantKey` and an optional `variantAttachment` JSON object. Assignment is sticky for a stable `entityID` and needs no per-user state store.

Run Flagr with SQLite, MySQL, PostgreSQL, or a JSON file/URL in eval-only mode. One flag supports kill switches, rollouts, A/B tests, and runtime config without an app redeploy.

- Read hard rules (eval vs exposure, segment stop, blank vs stream, recording gates, cache lag): [Behavioral contracts](flagr_behavioral_contracts.md).
- Copy HTTP examples: [Integration guide](integration.md).

## Quick demo

Run the official Docker image:

```bash
docker pull ghcr.io/openflagr/flagr
docker run --rm -p 18000:18000 ghcr.io/openflagr/flagr

open http://localhost:18000
```

You can also call the hosted demo at [try-flagr.onrender.com](https://try-flagr.onrender.com). It may cold-start.

```bash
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

Set `enableDebug: true` to return a segment evaluation log.

## Capabilities

| Capability | Documentation |
|------------|---------------|
| Feature flags, rollouts, kill switches | [Overview](flagr_overview.md), [Use cases](flagr_use_cases.md) |
| Browser evaluation (`GET ?json=`) | [GET evaluation](integration.md#get-evaluation-browser-friendly) |
| Time and header targeting (`@ts`, `@http_*`) | [Built-in context injection](flagr_injected_context.md) |
| A/B tests and impression counts | [Exposure logging](flagr_exposure.md), [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md) |
| Runtime config on variants | [Dynamic configuration](flagr_use_cases.md#dynamic-configuration) |
| GitOps and eval-only JSON mode | [JSON flag source](flagr_json_flag_spec.md) |
| Deploy, DB, auth, and recorders | [Self-hosting](flagr_self_host.md), [Environment variables](flagr_env.md) |

To clone a flag (segments, variants, tags), call `POST /api/v1/flags/{id}/duplicate` or click **Duplicate Flag** in the UI ([#724](https://github.com/openflagr/flagr/issues/724)).

## Deploy

The demo uses local SQLite. For MySQL, PostgreSQL, Docker Compose, Kubernetes, or TLS, read [Self-hosting](flagr_self_host.md).

All environment variables live in [Environment variables](flagr_env.md#source-pkgconfigenvgo). The struct in `pkg/config/env.go` is the source of truth.

## Develop Flagr

Build, run, and test Flagr locally on Linux, macOS, and Windows: [Local development](flagr_development.md) (Windows setup: [Windows](flagr_development.md#develop-windows)).

- Tests: [Testing](flagr_testing.md)
- Pull requests: [Contributing](CONTRIBUTING.md)
- Code layout and CI: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)

