# AGENTS.md

Flagr is a Go feature flag service with a Vue 3 UI.

This file is for changes to the source code. To deploy, use, or maintain a Flagr server, read [`docs/flagr_agents.md`](docs/flagr_agents.md).

## Setup and commands

Run `make help` from the repo root for all targets. Setup (Go 1.27+, Node 26+, GNU Make, Windows Git Bash): [`docs/flagr_development.md`](docs/flagr_development.md).

## Checks before commit / push

Match [`.github/workflows/ci.yml`](.github/workflows/ci.yml):

| Changed area | Before commit | Before push |
|--------------|---------------|-------------|
| `browser/flagr-ui/` | `make flagr-ui-check` | `make test-e2e` |
| `docs/` | `make build-docs` | `make build-docs` |
| `pkg/` or Go tests | `make test` | `make test` (+ `make test-integration` for API behavior) |
| `swagger/` or API models | `make gen` | `make ci-swagger` |
| Mixed or unsure | `make test` + `make flagr-ui-check` | `make test` + `make test-e2e` |

Do not rely on `make run-ui` alone. It does not lint.

## Key pointers

- **Env vars (source of truth):** [`pkg/config/env.go`](pkg/config/env.go) (embedded in `docs/flagr_env.md` via `make docs-sync-snippets`)
- **Middleware / auth / eval-only deny:** [`pkg/config/middleware.go`](pkg/config/middleware.go)
- **Evaluation, exposure, recorders, CRUD:** `pkg/handler/` (`eval.go`, `exposure.go`, `builtin_context.go`, `data_recorder*.go`, `crud*.go`)
- **Domain models:** `pkg/entity/`
- **UI architecture and plans:** `browser/flagr-ui/src/`, [`docs/plans/2026-06-26-001-migrate-flagr-ui-js-to-ts-plan.md`](docs/plans/2026-06-26-001-migrate-flagr-ui-js-to-ts-plan.md), [`docs/plans/2026-06-30-001-duplicate-flag-plan.md`](docs/plans/2026-06-30-001-duplicate-flag-plan.md), [`docs/plans/2026-07-30-001-feat-eval-only-readonly-ui-plan.md`](docs/plans/2026-07-30-001-feat-eval-only-readonly-ui-plan.md)
- **Docs sidebar and rules:** [`docs/.vitepress/config.mts`](docs/.vitepress/config.mts), [`docs/flagr_behavioral_contracts.md`](docs/flagr_behavioral_contracts.md), [`docs/public/llms.txt`](docs/public/llms.txt)
- **Testing rules (`t.Parallel()`, `require.Eventually`):** [`docs/flagr_testing.md`](docs/flagr_testing.md)
- **Contributing and PR template:** [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md), [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md)

## Constraints

- **Swagger:** Edit `swagger/index.yaml` and referenced files only. Run `make gen`. Never hand-edit `swagger_gen/` (except `configure_flagr.go`).
- **Ports / processes:** Free `:18000` and `:8080` with `make stop-ui` (`scripts/kill-port.mjs`). E2E runs use their own free ports. Never use `pkill` by process name.
- **Docs:** Code wins when docs and code disagree. Keep cross-cutting rules in `docs/flagr_behavioral_contracts.md` and link there. Preserve `{#slug}` anchors. Update in-repo links and `docs/public/llms.txt` when adding, moving, or renaming pages.
- **Code layout:** Use medium-sized files grouped by responsibility. Extend existing cohesive files before adding new ones.
- **No magic numbers:** Use named constants in Go (`http.StatusOK`, test values, durations, percents) and design tokens in CSS/SCSS. Exceptions: `0`, `1`, `-1`, and `:root` declarations.
- **Git:** Never push directly to `main`. Always open a pull request.
