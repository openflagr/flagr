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
| Browser evaluation (`GET ?json=`) | [GET evaluation](flagr_use_cases.md#get-evaluation-browser-friendly) |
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

Use the same `make` targets on Linux, macOS, and Windows. The default database is `flagr.sqlite` in the repo root.

Install prerequisites first:

- Go 1.27+ (see `go.mod`)
- Node 26+ (for the UI)
- GNU Make

Clone and run the stack:

```bash
git clone https://github.com/openflagr/flagr.git
cd flagr
make deps            # Installs swagger and golangci-lint into $(go env GOPATH)/bin
make build
make start           # Starts API on :18000 and UI dev server on :8080
make test
```

Add `$(go env GOPATH)/bin` to your `PATH`. Run `make help` for all targets.

- Tests: [Testing](flagr_testing.md)
- Pull requests: [Contributing](CONTRIBUTING.md)
- Code layout and CI: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)
- Docs dev server: run `make serve-docs` and open `http://127.0.0.1:8081/flagr/`

### Windows {#develop-windows}

Windows uses the same Makefile through Git Bash (`sh.exe`).

1. Install [Git for Windows](https://git-scm.com/download/win).
2. Install GNU Make 4.x, Go 1.27+, and Node 26+ with `winget`:

```powershell
winget install --id ezwinports.make -e
winget install --id GoLang.Go -e
winget install --id OpenJS.NodeJS -e # Requires Node 26+ (see Dockerfile and CI)
```

3. Add `C:\Program Files\Git\bin` to your User `PATH` before `WindowsApps`. Keep `%USERPROFILE%\go\bin` on `PATH`.
4. Open a new terminal and verify the tool versions:

```powershell
go version          # go1.27 or newer
node -v             # v26 or newer
make --version      # GNU Make 4.x
where.exe sh        # ...\Git\bin\sh.exe
```

Run `make deps`, `make build`, `make start`, and `make test` from the repo root. The compiled binary is `.\flagr.exe`. Run UI tasks through `make` (`make run-ui`, `make flagr-ui-check`). PowerShell execution policy can block `npm`. Use `npm.cmd` if you run npm directly.

Install Docker Desktop only if you run `make test-integration-compose`. `make build-docs` uses `python` on Windows and `python3` on Unix.
