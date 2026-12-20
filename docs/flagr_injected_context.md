# Built-in context injection

Flagr can inject server time and HTTP request headers into `entityContext` before constraints run. Source: `pkg/handler/builtin_context.go`.

## Quick start

Set environment variables and restart Flagr:

```sh
export FLAGR_INJECTED_CONTEXT_ENABLED=true
export FLAGR_INJECTED_CONTEXT_HTTP_HEADERS="X-Environment,X-Tenant-ID"
export FLAGR_INJECTED_CONTEXT_HTTP_HEADER_PREFIXES="CF-"
```

Core time keys injected when enabled:

| Key | Example | Source |
|-----|---------|--------|
| `@ts` | `1751666400` | Unix epoch seconds (server UTC) as `float64` |
| `@ts_hour` | `14` | Hour of day, `0-23` UTC |
| `@ts_weekday` | `1` | Day of week, `0=Sunday` to `6=Saturday` |
| `@ts_month` | `7` | Month, `1-12` |

Example header keys injected with the config above:

| Key | Example | Source |
|-----|---------|--------|
| `@http_x_environment` | `"production"` | `X-Environment` header |
| `@http_x_tenant_id` | `"acme-corp"` | `X-Tenant-ID` header |
| `@http_cf_ipcountry` | `"US"` | `CF-IPCountry` header |

`POST /evaluation`, `GET /evaluation`, and `POST /evaluation/batch` inject both `@ts*` and `@http_*` keys. `GET /evaluation/batch` injects `@ts*` keys only (no `@http_*` headers).

## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `FLAGR_INJECTED_CONTEXT_ENABLED` | `false` | Enables or disables injection. |
| `FLAGR_INJECTED_CONTEXT_HTTP_HEADERS` | `""` | Comma-separated header names to inject as `@http_*` keys (case-insensitive). |
| `FLAGR_INJECTED_CONTEXT_HTTP_HEADER_PREFIXES` | `""` | Comma-separated header prefixes to inject (case-insensitive). |

Header key format: lowercase the header name, replace `-` with `_`, and prepend `@http_`. Example: `X-Environment` becomes `@http_x_environment`.

Header config matching is case-insensitive. `"X-Environment"` and `"x-environment"` are equivalent.

## Examples

### 1. Multiple environments on one instance

Set `X-Environment` at your reverse proxy:

```nginx
location /staging/ {
    proxy_set_header X-Environment staging;
    proxy_pass http://flagr-backend;
}

location / {
    proxy_set_header X-Environment production;
    proxy_pass http://flagr-backend;
}
```

Flag config:

```
Flag: "new-checkout-flow"
Variants:
  - on
  - off

Segment 1 (staging):
  Constraint: {@http_x_environment} EQ "staging"
  Rollout: 100%
  Distribution: on 100%, off 0%

Segment 2 (production canary):
  Constraint: {@http_x_environment} EQ "production"
  Rollout: 10%
  Distribution: on 100%, off 0%

Segment 3 (default):
  Rollout: 100%
  Distribution: on 0%, off 100%
```

### 2. Scheduled feature launch

Use `@ts` (Unix epoch seconds UTC) to activate a flag during a time window:

```
Flag: "black-friday-banner"
Variants:
  - show
  - hide

Segment 1 (active window):
  Constraint: {@ts} GTE 1764038400    # Nov 24, 2025 00:00:00 UTC
  Constraint: {@ts} LT 1764643200     # Dec 1, 2025 00:00:00 UTC
  Rollout: 100%
  Distribution: show 100%, hide 0%

Segment 2 (default):
  Rollout: 100%
  Distribution: show 0%, hide 100%
```

The UI displays a UTC date hint when you enter `@ts` constraints.

### 3. Business hours and seasonal targeting

Combine `@ts_weekday`, `@ts_hour`, and `@ts_month` (all UTC):

```
Flag: "live-chat-support"
Variants:
  - on
  - off

Segment 1 (weekdays 09:00-17:00 UTC):
  Constraint: {@ts_weekday} GTE 1
  Constraint: {@ts_weekday} LTE 5
  Constraint: {@ts_hour} GTE 9
  Constraint: {@ts_hour} LT 17
  Rollout: 100%
  Distribution: on 100%, off 0%

Segment 2 (default):
  Rollout: 100%
  Distribution: on 0%, off 100%
```

### 4. Multi-tenant gating

Set `X-Tenant-ID` at your API gateway and match with a JSON array:

```
Flag: "advanced-analytics-dashboard"
Variants:
  - premium
  - basic

Segment 1 (premium tenants):
  Constraint: {@http_x_tenant_id} IN ["acme-corp", "globex-inc", "initech"]
  Rollout: 100%
  Distribution: premium 100%, basic 0%

Segment 2 (default):
  Rollout: 100%
  Distribution: premium 0%, basic 100%
```

### 5. Country targeting with Cloudflare headers

Set `FLAGR_INJECTED_CONTEXT_HTTP_HEADER_PREFIXES="CF-"` and match `@http_cf_ipcountry`:

```
Flag: "eu-cookie-consent-banner"
Variants:
  - show
  - hide

Segment 1 (EU countries):
  Constraint: {@http_cf_ipcountry} IN ["AT", "BE", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "FR", "DE", "GR", "HU", "IE", "IT", "LV", "LT", "LU", "MT", "NL", "PL", "PT", "RO", "SK", "SI", "ES", "SE"]
  Rollout: 100%
  Distribution: show 100%, hide 0%

Segment 2 (default):
  Rollout: 100%
  Distribution: show 0%, hide 100%
```

### 6. Canary header routing

Match a custom header set by your proxy or service mesh:

```
Flag: "redesigned-homepage"
Variants:
  - new
  - old

Segment 1 (canary traffic):
  Constraint: {@http_x_canary} EQ "true"
  Rollout: 100%
  Distribution: new 100%, old 0%

Segment 2 (default):
  Rollout: 100%
  Distribution: new 0%, old 100%
```

## Runtime behavior

> **Warning:** Strip or overwrite trusted headers (`X-Environment`, `X-Tenant-ID`, `X-Canary`) at your reverse proxy or API gateway. If Flagr is reachable directly, callers can send arbitrary header values.

```
Client sends:   {"country": "US", "tier": "premium"}
                      ↓
Flagr injects:  {"country": "US", "tier": "premium",
                 "@ts": 1751666400,
                 "@ts_hour": 14,
                 "@ts_weekday": 1,
                 "@ts_month": 7,
                 "@http_x_environment": "production"}
                      ↓
Constraints run against the merged map
```

- When `FLAGR_INJECTED_CONTEXT_ENABLED=false`, `InjectBuiltInContext` returns `entityContext` unchanged.
- Server-injected keys overwrite client keys with the same name. A client cannot spoof `@ts` or `@http_*`.
- Empty headers and missing headers are skipped.
- `Host` is read from `r.Host` (not `r.Header`).
- Multi-value headers are joined with `", "`.
- Numeric time values are stored as `float64` for JSON round-trip compatibility.
- Header match sets are cached once per process (`sync.Once`). Restart Flagr after changing header config.

### Performance

Benchmarks live in `pkg/handler/builtin_context_bench_test.go`. An earlier run on Linux arm64 with ~15 headers measured injection at a few microseconds (about 1% of the 328 µs median eval latency in the published vegeta run). Core time keys alone took under 1 µs. Re-run the benchmarks on your hardware for exact numbers.

## FAQ

**Can I inspect injected keys in the Debug Console?**
Yes. Send `entityContext: {}` with `enableDebug: true`. Injected keys appear in `evalContext` and `evalDebugLog`.

**Can the client override a built-in key?**
No. Flagr overwrites any client-supplied `@ts*` or configured `@http_*` key.

**Does injection work with batch evaluation?**
Yes. Each entity receives injected keys. `POST /api/v1/evaluation/batch` injects `@ts*` and `@http_*`. `GET /api/v1/evaluation/batch` injects `@ts*` only.

## Related docs

- [Environment variables](flagr_env.md)
- [Integration guide](integration.md)
- [Constraint property access](flagr_overview.md#constraint-property-access)
- [Debug console](flagr_debugging.md)
