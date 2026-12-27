# Testing

Run all test suites through `make` from the repo root (`make help`).

| What you changed | Command | What it runs |
|------------------|---------|--------------|
| Go code (`pkg/`) | `make test` | `gofmt`, `golangci-lint`, `swagger flatten` + `swagger validate` on `swagger/index.yaml`, `go test ./pkg/...` |
| API or handler behavior | `make test-integration` | HTTP suite against local SQLite server |
| Multi-DB / legacy compat | `make test-integration-compose` | Same HTTP suite across 6 Docker Compose DBs |
| UI (`browser/flagr-ui/`) | `make flagr-ui-check` | ESLint, `vue-tsc`, Vitest (fast loop) |
| Full UI + server | `make test-e2e` | `make build`, `flagr-ui-check`, Playwright |
| Docs (`docs/`) | `make build-docs` | VitePress build + dead-link check |

- CI gates: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)
- PR process: [Contributing](CONTRIBUTING.md)

## Unit tests

Run lint, OpenAPI validation, and Go unit tests under `pkg/`:

```bash
make test
```

## E2E tests (UI)

Build the Go server, run UI lint, typecheck, and Vitest, then run Playwright:

```bash
make test-e2e
```

Each run uses its own free ports and temporary database, so you can keep `make start` running or test several worktrees at once. Use one run per worktree at a time.

To run one spec again without the checks:

```bash
cd browser/flagr-ui
npx playwright test smoke
```

- **Go changes:** run `make build` first.
- **Slow computer:** use fewer workers, for example `PW_WORKERS=1`.
- **Chromium does not start on Linux:** run `npx playwright install-deps chromium`.

UI architecture: [`docs/plans/2026-06-26-001-migrate-flagr-ui-js-to-ts-plan.md`](https://github.com/openflagr/flagr/blob/main/docs/plans/2026-06-26-001-migrate-flagr-ui-js-to-ts-plan.md).

## Integration tests

`integration_tests/` (`go:build integration`) tests a running Flagr server over HTTP.

Run against one auto-started local SQLite server:

```bash
make test-integration
```

Run against the 6-instance Docker Compose matrix (SQLite, MySQL 5.6/8, PostgreSQL 9/13, and legacy `checkr/flagr:1.1.12`):

```bash
make test-integration-compose
```

Run the Compose tests and benchmarks (same command as CI):

```bash
make ci-integration
```

Run HTTP benchmarks locally:

```bash
make bench-integration
```

Ports `18001-18005` run the current branch image. Port `18006` runs legacy `checkr/flagr:1.1.12`. Missing newer routes fail on current images and skip on `18006`. See [`integration_tests/README.md`](https://github.com/openflagr/flagr/blob/main/integration_tests/README.md).

## Writing parallel-safe tests {#writing-parallel-safe-tests}

Go parallelizes across packages automatically. Add `t.Parallel()` at the start of every new test function unless it touches shared global state.

### Safe cases

Add `t.Parallel()` to pure functions and tests with isolated fixtures (in-memory SQLite, `httptest.Server`, `t.TempDir()`):

```go
func TestWithIsolatedDB(t *testing.T) {
    t.Parallel()
    db := entity.NewTestDB()
    // ...
}
```

### Unsafe cases

Do not call `t.Parallel()` when a test mutates global state:

| Pattern | Reason | Example |
|---------|--------|---------|
| `config.Config.X = ...` | Data race across concurrent tests | `config.Config.RecorderEnabled = true` |
| `gostub.Stub(&config.Config.X, ...)` | Mutates global config | `gostub.Stub(&config.Config.RecorderType, ...)` |
| Package-level singletons | Shared mutable state | `singletonDataRecorderOnce = sync.Once{}` |
| `os.Setenv` / `t.Setenv` | Process-wide mutation | `t.Setenv` panics if the test or any ancestor calls `t.Parallel()` |
| Shared DB or port | Resource conflict | Fixed TCP port or shared file |

### Subtest pattern for global setup

Run global setup serially in the parent test, then call `t.Parallel()` inside read-only subtests:

```go
func TestWithGlobalSetup(t *testing.T) {
    config.Config.FeatureEnabled = true
    defer func() { config.Config.FeatureEnabled = false }()

    t.Run("case A", func(t *testing.T) {
        t.Parallel()
        // read config only
    })
    t.Run("case B", func(t *testing.T) {
        t.Parallel()
        // read config only
    })
}
```

### Async assertions

Use `require.Eventually` to wait for async side effects (goroutines, notifications, caches). Do not use `time.Sleep`. Do not index directly into a concurrently filled slice. Example: `waitForNotification` in `pkg/handler/crud_notification_test.go`.

### Race detection and flake checks

```bash
go test -race ./pkg/...     # requires CGO_ENABLED=1
go test -count=5 ./pkg/...  # checks for ordering flakes
```

## CI caching

- GitHub Actions caches Go modules, npm packages, and Docker BuildKit layers.
- `integration_tests/Dockerfile-Integration-Test` downloads `go.mod`/`go.sum` before copying source code and uses BuildKit cache mounts for `/root/.cache/go-build` and `/go/pkg/mod`.
