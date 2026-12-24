# Server configuration

Flagr uses environment variables only. There is no config file.

`pkg/config/env.go` defines every variable and default. If this page disagrees with the code, follow the code.

Deployment recipes: [Self-hosting](flagr_self_host.md).

## Source (`pkg/config/env.go`) {#source-pkgconfigenvgo}

The block below imports `pkg/config/env.go` at docs build time.

[Open on GitHub](https://github.com/openflagr/flagr/blob/main/pkg/config/env.go)

<<< @/snippets/env.go{go}

## Quick start

Minimal MySQL configuration:

```sh
export HOST=0.0.0.0
export PORT=18000
export FLAGR_DB_DBDRIVER=mysql
export FLAGR_DB_DBCONNECTIONSTR='user:pass@tcp(127.0.0.1:3306)/flagr?parseTime=true'
```

For database-free eval-only mode, set `FLAGR_DB_DBDRIVER` to `json_file` or `json_http`. See [Eval-only mode](flagr_behavioral_contracts.md#eval-only) and [JSON flag source](flagr_json_flag_spec.md).

## Guide

### Server and HTTP

| Variable | Default | Notes |
|----------|---------|-------|
| `HOST` / `PORT` | `localhost` / `18000` | Bind address. Official Docker image sets `HOST=0.0.0.0`. |
| `FLAGR_WEB_PREFIX` | `""` | Base path for UI and API. |
| `FLAGR_UI_ENABLED` | `true` | Set `false` for API-only mode. |
| `FLAGR_SNAPSHOTS_DEFAULT_LIMIT` | `0` | Default `limit` for `GET /flags/{flagID}/snapshots` (`0` returns full history). An explicit `limit` query param overrides this value. |
| `FLAGR_LOGRUS_LEVEL` / `FLAGR_LOGRUS_FORMAT` | `info` / `text` | Use `json` in production. |
| `FLAGR_DB_DBCONNECTION_DEBUG` | `true` | Set `false` in production so failed DB connects do not log credentials to stdout. |
| `FLAGR_PPROF_ENABLED` | `true` | Enables Go pprof endpoints. Set `false` if exposed on untrusted networks. |
| `FLAGR_MIDDLEWARE_VERBOSE_LOGGER_*` | enabled | Exclude hot paths with `FLAGR_MIDDLEWARE_VERBOSE_LOGGER_EXCLUDE_URLS`. |
| `FLAGR_MIDDLEWARE_GZIP_ENABLED` | `true` | Enables gzip compression. |

CORS (`FLAGR_CORS_*`) is enabled by default with permissive origins (`*`). Check `env.go` above to restrict it. For browsers on the internet, list your websites in `FLAGR_CORS_ALLOWED_ORIGINS`.

### Evaluation and cache

Evaluation reads from the in-memory EvalCache, not the database.

| Variable | Default | Notes |
|----------|---------|-------|
| `FLAGR_EVALCACHE_REFRESHINTERVAL` | `3s` | EvalCache poll interval. |
| `FLAGR_EVALCACHE_REFRESHTIMEOUT` | `59s` | Timeout for one cache fetch. |
| `FLAGR_EVAL_DEBUG_ENABLED` | `true` | Global switch for `enableDebug` traces. See [Debug console](flagr_debugging.md). |
| `FLAGR_EVAL_BATCH_SIZE` | `0` | Max batch work units (`0` means unlimited). Applies to POST and GET batch. |
| `FLAGR_EVAL_GET_MAX_URL_BYTES` | `8192` | Max raw query length for GET eval (`0` disables). See [GET evaluation](integration.md#get-evaluation-browser-friendly). |
| `FLAGR_EXPOSURE_BATCH_SIZE` | `100` | Max rows per `POST /exposures` request. |

After a flag update, `variantKey` can stay blank or stale until the next reload. See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).

`json_file` and `json_http` drivers force eval-only mode automatically (`setupEvalOnlyMode` in `pkg/config/config.go`). SQL drivers do not support `FLAGR_EVAL_ONLY_MODE=true`: Flagr stops at startup. See [Eval-only mode](flagr_behavioral_contracts.md#eval-only).

#### Built-in context injection

| Variable | Default | Notes |
|----------|---------|-------|
| `FLAGR_INJECTED_CONTEXT_ENABLED` | `false` | Injects `@ts*` and configured `@http_*` keys before constraints run. |
| `FLAGR_INJECTED_CONTEXT_HTTP_HEADERS` | `""` | Comma-separated header names to inject. |
| `FLAGR_INJECTED_CONTEXT_HTTP_HEADER_PREFIXES` | `""` | Comma-separated header prefixes to inject (for example, `CF-`). |

Guide: [Built-in context injection](flagr_injected_context.md).

#### Eval cache export {#eval-cache-export}

`GET /api/v1/export/eval_cache/json` exports the in-memory cache as JSON. Optional query parameters: `enabled`, `ids`, `keys`, `tags`, and `tagsOperator` (`ANY` or `ALL`).

### Database

| Variable | Default |
|----------|---------|
| `FLAGR_DB_DBDRIVER` | `sqlite3` |
| `FLAGR_DB_DBCONNECTIONSTR` | `flagr.sqlite` |

| Driver | Use |
|--------|-----|
| `sqlite3` | Local dev (default) |
| `mysql`, `postgres` | Production shared database |
| `json_file`, `json_http` | Eval-only JSON source. See [JSON flag source](flagr_json_flag_spec.md) |

### Authentication

Authentication is off by default. Basic auth and JWT auth can run independently.

> **Warning:** The whitelisted paths and `/metrics` stay open when authentication is on. If the server is on the internet, compare the three [public access options](flagr_self_host.md#public-access).

Minimal basic auth config:

```sh
FLAGR_BASIC_AUTH_ENABLED=true
FLAGR_BASIC_AUTH_USERNAME=admin
FLAGR_BASIC_AUTH_PASSWORD=password
```

Both auth layers fail closed on invalid configuration and refuse to start:

- Basic auth requires non-empty username and password.
- JWT requires a non-blank `FLAGR_JWT_AUTH_SECRET` for `HS256` or `HS512`.
- JWT requires a valid RSA public key PEM for `RS256`.
- `FLAGR_JWT_AUTH_SIGNING_METHOD` must be exactly `HS256`, `HS512`, or `RS256`.

Whitelist rules match path only (not HTTP method). Write routes share the `/api/v1/flags` prefix with reads, so do not whitelist `/api/v1/flags`.

- Default prefix whitelists open `/api/v1/health`, `/api/v1/evaluation`, `/api/v1/exposures`, and `/static`.
- `FLAGR_JWT_AUTH_EXACT_WHITELIST_PATHS` defaults to `",/"`. It applies only when `FLAGR_JWT_AUTH_NO_TOKEN_STATUS_CODE=401` (not the default `307`).
- `FLAGR_BASIC_AUTH_EXACT_WHITELIST_PATHS` defaults to empty, so basic auth challenges `/`.

JWT token extraction (`pkg/config/middleware.go`): Flagr checks the cookie (`FLAGR_JWT_AUTH_COOKIE_TOKEN_NAME`, default `access_token`) first. It falls back to the `Authorization: Bearer` header.

Prefix whitelist matching uses `util.HasSafePrefix` (`util.HasDotDot`), so paths containing `..` (including `%2e%2e`, `%252e%252e`, and `..\`) never match. `rejectDotDotPath` returns HTTP `401` for those paths before auth or `evalOnlyDeny`.

Audit attribution (no access control):

- `FLAGR_HEADER_AUTH_*` reads the actor from a request header.
- `FLAGR_COOKIE_AUTH_*` reads the actor from a cookie (for example, Cloudflare Zero Trust).

Both populate `created_by` and `updated_by` on mutations.

> **Note:** The default whitelist leaves `POST /api/v1/exposures` unauthenticated. Remove it from the whitelist and rate-limit at your edge if impression integrity matters. See [Exposure logging](flagr_exposure.md).

### Data recorders {#data-record-destinations}

Three gates control recording. See [Recording gates](flagr_behavioral_contracts.md#recording-gates) and [Blank assignment vs stream rows](flagr_behavioral_contracts.md#blank-vs-stream).

`FLAGR_RECORDER_TYPE` accepts a comma-separated list (for example, `kafka,datar`).

| Type | Scope | Documentation |
|------|-------|---------------|
| `kafka`, `kinesis`, `pubsub` | Evaluations and exposures | [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md) |
| `datar` | Evaluations only (stored in DB) | [Datar analytics](flagr_datar.md) |

`FLAGR_RECORDER_FRAME_OUTPUT_MODE`:

- `payload_string` (default): JSON-encodes `evalResult` as a string. Respects Kafka encryption (`FLAGR_RECORDER_KAFKA_ENCRYPTED` and `FLAGR_RECORDER_KAFKA_ENCRYPTION_KEY`).
- `payload_raw_json`: embeds `evalResult` as a JSON object. Ignores encryption.

Minimal Kafka config:

```sh
FLAGR_RECORDER_ENABLED=true
FLAGR_RECORDER_TYPE=kafka
FLAGR_RECORDER_KAFKA_BROKERS=kafka1:9092
FLAGR_RECORDER_KAFKA_TOPIC=flagr-records
```

See the `env.go` source block above for TLS, SASL, compression, Kinesis, and Pub/Sub options.

### Webhooks

Flagr sends asynchronous HTTP `POST` webhooks on flag mutations. See [Notifications](flagr_notifications.md) for variables, payload format, and retry behavior.

### Observability

| Backend | Primary switches |
|---------|------------------|
| Prometheus | `FLAGR_PROMETHEUS_ENABLED`, `FLAGR_PROMETHEUS_PATH` |
| Statsd | `FLAGR_STATSD_ENABLED`, `FLAGR_STATSD_HOST`, `FLAGR_STATSD_PORT`, `FLAGR_STATSD_PREFIX` |
| Sentry | `FLAGR_SENTRY_ENABLED`, `FLAGR_SENTRY_DSN` |
| New Relic | `FLAGR_NEWRELIC_ENABLED`, `FLAGR_NEWRELIC_NAME`, `FLAGR_NEWRELIC_KEY` |

See `env.go` above for histograms, APM ports, and extra settings.

## Maintaining this page

When you change `pkg/config/env.go`, update the guide tables above only if operators need a summary. `make build-docs` and `make serve-docs` copy `pkg/config/env.go` into `docs/snippets/env.go` automatically.
