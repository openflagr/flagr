---
title: Get started
description: Flagr is an open-source Go service for feature flags, A/B tests, and dynamic configuration. Self-hosted with a web UI and HTTP API.
---

# Get started

Flagr is an open-source tool for feature flags, A/B tests, and app configuration.

Use it to turn features on or off, release changes to specific users, run experiments, and update settings without redeploying your app.

Your app asks Flagr what a user should see. Flagr returns the same answer every time for that user, plus optional JSON settings. Run it with a database (SQLite, MySQL, or PostgreSQL) or from a JSON file in Git.

- Learn the building blocks: [Overview](flagr_overview.md)
- Connect your app: [Integration guide](integration.md)
- Read key guarantees: [Behavioral contracts](flagr_behavioral_contracts.md)

## Quick demo

Run Flagr with Docker and open the web UI:

```bash
docker pull ghcr.io/openflagr/flagr
docker run --rm -p 18000:18000 ghcr.io/openflagr/flagr

open http://localhost:18000
```

You can also try the hosted demo at [try-flagr.onrender.com](https://try-flagr.onrender.com). It may take a few seconds to wake up.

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

Example response:

```json
{
  "flagID": 1,
  "flagKey": "my-flag",
  "flagSnapshotID": 12,
  "segmentID": 3,
  "variantID": 2,
  "variantKey": "treatment",
  "variantAttachment": { "color": "green" }
}
```

Your app branches on `variantKey` and reads optional settings from `variantAttachment`. Set `enableDebug: true` to see why Flagr picked that result.

## What you can do

| Goal | Read next |
|------|-----------|
| Turn features on/off or roll them out | [Overview](flagr_overview.md), [Use cases](flagr_use_cases.md) |
| Run A/B tests and track who saw each version | [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md), [Exposure logging](flagr_exposure.md) |
| Change app settings without a redeploy | [Dynamic configuration](flagr_use_cases.md#dynamic-configuration) |
| Call Flagr from a browser | [GET evaluation](integration.md#get-evaluation-browser-friendly) |
| Let web and mobile apps on the internet call Flagr | [Public access](flagr_self_host.md#public-access) |
| Target by time or request headers | [Built-in context injection](flagr_injected_context.md) |
| Manage flags in Git as JSON | [JSON flag source](flagr_json_flag_spec.md) |
| Deploy and maintain Flagr with an AI agent | [Agent guide](flagr_agents.md) |
| Host Flagr in production | [Self-hosting](flagr_self_host.md), [Environment variables](flagr_env.md) |

## Deploy

The demo uses local SQLite. For MySQL, PostgreSQL, Docker Compose, Kubernetes, or TLS, read [Self-hosting](flagr_self_host.md).

All configuration uses environment variables. See [Environment variables](flagr_env.md#source-pkgconfigenvgo) (`pkg/config/env.go`).

## Develop Flagr

Build, run, and test Flagr on Linux, macOS, or Windows: [Local development](flagr_development.md).

- Tests: [Testing](flagr_testing.md)
- Pull requests: [Contributing](CONTRIBUTING.md)
- Repo layout and CI: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)
