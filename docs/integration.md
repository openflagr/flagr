---
title: Integration guide
---

# Integration guide

Send one HTTP request to evaluate a flag for an entity. Base URL: `https://<flagr-host>/api/v1` (prepend `FLAGR_WEB_PREFIX` if set).

- Hard guarantees: [Behavioral contracts](flagr_behavioral_contracts.md)
- Concepts and bucketing: [Overview](flagr_overview.md)
- Deployment: [Self-hosting](flagr_self_host.md)
- OpenAPI schema: [API reference](https://openflagr.github.io/flagr/api_docs/). Download the spec from [`swagger.json`](https://openflagr.github.io/flagr/api_docs/swagger.json). It replaces `bundle.yaml`, which Flagr no longer publishes.

### Eval vs exposure {#eval-vs-exposure}

`POST /evaluation` assigns a variant. `POST /exposures` records that the user saw the variant. UI A/B experiments need both. Server-side flags usually need evaluation only. See [Eval vs exposure](flagr_behavioral_contracts.md#eval-vs-exposure).

## Endpoints

| Action | Endpoint | When to use |
|--------|----------|-------------|
| Evaluate one flag | `POST /evaluation` | Default for servers, SDKs, and large `entityContext` |
| Evaluate one flag (browser) | `GET /evaluation?json=...` | Small non-sensitive browser requests. See [GET evaluation](#get-evaluation-browser-friendly) |
| Evaluate many | `POST /evaluation/batch` | Multiple entities, flags, or tags in one round trip |
| Evaluate many (browser) | `GET /evaluation/batch?json=...` | Batch body in query param (same size limits as POST) |
| Log impression | `POST /exposures` | Call after the user sees the variant |
| Health probe | `GET /health` | Liveness and readiness probes |

Eval-only mode (`json_file` or `json_http`) registers evaluation, health, and `GET /api/v1/export/eval_cache/json` only. Writes under `/api/v1/flags` return HTTP `403`. See [Eval-only mode](flagr_behavioral_contracts.md#eval-only).

## Request fields

1. `entityID` identifies the subject (user, device, account). Send a stable ID for sticky assignment. If omitted, Flagr generates a random ID (non-sticky).
2. `entityType` (optional) labels the entity in logs and records. If the flag defines its own `entityType`, the flag value overrides the request value.
3. `entityContext` (optional) holds JSON attributes that constraints evaluate. Use dotted paths for nested fields (for example, `user.tier` for `{"user":{"tier":"pro"}}`). See [Constraint property access](flagr_overview.md#constraint-property-access).

Pass `flagID` or `flagKey` to identify the flag.

When `FLAGR_INJECTED_CONTEXT_ENABLED=true`, Flagr merges `@ts`, `@ts_hour`, `@ts_weekday`, `@ts_month`, and configured `@http_*` headers before constraints run. On `GET /evaluation/batch`, Flagr injects `@ts*` keys only (no `@http_*` headers). See [Built-in context injection](flagr_injected_context.md).

## Single evaluation

```bash
curl -sS -X POST 'http://localhost:18000/api/v1/evaluation' \
  -H 'content-type: application/json' \
  -d '{
    "entityID": "user-42",
    "entityType": "user",
    "entityContext": {
      "region": "us-west",
      "age": 30,
      "tier": "premium"
    },
    "flagID": 1
  }'
```

Example HTTP `200` response:

```json
{
  "flagID": 1,
  "flagKey": "my-feature",
  "flagSnapshotID": 42,
  "segmentID": 3,
  "variantID": 2,
  "variantKey": "treatment",
  "variantAttachment": { "timeout_ms": 500 },
  "evalContext": {
    "entityID": "user-42",
    "entityType": "user",
    "entityContext": { "region": "us-west", "age": 30, "tier": "premium" },
    "flagID": 1
  },
  "timestamp": "2026-06-25T12:00:00Z"
}
```

Nested context with `flagKey`:

```json
{
  "entityID": "user-42",
  "entityType": "user",
  "entityContext": {
    "user": { "name": "Alice", "age": 30 }
  },
  "flagKey": "my-feature"
}
```

### Response fields

| Field | Use |
|-------|-----|
| `variantKey` | Branch in app code. Empty string means no assignment. |
| `variantID` | Stable numeric ID for exposures and analytics. |
| `variantAttachment` | Optional JSON settings for the variant. |
| `flagSnapshotID` | Pass to `POST /exposures` to link impressions to the exact flag version. |
| `evalContext` | Echo of the evaluated entity context and metadata. |
| `evalDebugLog` | Segment trace returned when `enableDebug: true` and `FLAGR_EVAL_DEBUG_ENABLED=true`. See [Debug console](flagr_debugging.md). |

### Safe fallback pattern

Always code a safe default path. Treat both an empty `variantKey` and a Flagr timeout/network error as the default behavior. Never block a user request indefinitely on a flag lookup.

- Set a short HTTP timeout (for example, `100-500ms` on internal networks).
- Branch on explicit variant keys (`if variantKey == "treatment"`) and fall back to the default in `else`.
- An empty `variantKey` is a normal HTTP `200` result (missing flag, disabled flag, unmatched segment, or rollout holdout).

## Batch evaluation

Call `POST /api/v1/evaluation/batch` to evaluate multiple entities or flags in one HTTP round trip.

By flag IDs:

```json
{
  "entities": [
    {
      "entityID": "a",
      "entityType": "user",
      "entityContext": { "region": "us-west", "age": 30 }
    }
  ],
  "flagIDs": [1, 2]
}
```

By tags (`ANY` matches at least one tag. `ALL` matches every tag.):

```json
{
  "entities": [
    {
      "entityID": "a",
      "entityType": "user",
      "entityContext": { "region": "us-west" }
    }
  ],
  "flagTags": ["int_test"],
  "flagTagsOperator": "ANY"
}
```

Batch size limit formula: `len(entities) * (len(flagIDs) + len(flagKeys) + (1 if flagTags non-empty else 0))`. Flagr compares this value against `FLAGR_EVAL_BATCH_SIZE` (`0` means unlimited) after deduplicating `flagIDs` and `flagKeys`.

A newly created or edited flag is not evaluable until EvalCache reloads (default `3s`). In integration tests, poll evaluation directly (like `waitForEvalReady`) until the updated config responds. See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).

## GET evaluation (browser-friendly) {#get-evaluation-browser-friendly}

Use `POST` as the default for servers, SDKs, and large `entityContext` payloads. Use `GET` with a URL-encoded `json=` query parameter when you need CORS-simple browser requests or HTTP caching.

Context: [issue #613](https://github.com/openflagr/flagr/issues/613) and [PR #631](https://github.com/openflagr/flagr/pull/631). The [Debug Console](flagr_debugging.md) uses `POST` only.

| Aspect | POST (default) | GET (optional) |
|--------|----------------|----------------|
| Best for | Servers, SDKs, large context, batch | Browser `fetch` without CORS preflight, preload |
| Payload location | JSON body | `?json=` query param (size-capped) |
| Privacy | Body is not usually in URL logs | Full query string appears in access logs, `Referer`, history |
| Caching | Not cached by default | Cacheable by full URL when non-personalized |

Use `GET` only with small, non-sensitive context and deterministic JSON key order.

### Wire format

| Method | Path | `json` decodes to |
|--------|------|-------------------|
| `GET` | `/api/v1/evaluation` | `evalContext` (same as POST body) |
| `GET` | `/api/v1/evaluation/batch` | `evaluationBatchRequest` |

```javascript
const ctx = {
  entityID: 'user-1',
  entityType: 'user',
  entityContext: { tier: 'premium' },
  flagID: 42,
};

// POST (default)
await fetch('/api/v1/evaluation', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(ctx),
});

// GET (browser-friendly)
const url = `/api/v1/evaluation?json=${encodeURIComponent(JSON.stringify(ctx))}`;
await fetch(url);
```

Batch format: `GET /api/v1/evaluation/batch?json=${encodeURIComponent(JSON.stringify(batchRequest))}`.

### Security and validation

Do not put secrets or PII in `json=`. Do not cache personalized URLs on a CDN or browser. Do not pass `enableDebug: true` on cached URLs.

After decoding `json=`, `GET` runs the same `Validate` and `ContextValidate` checks as `POST`. It also enforces raw query length `<= FLAGR_EVAL_GET_MAX_URL_BYTES` (default `8192`, `0` disables).

- Missing `json` query param returns HTTP `422` (go-swagger required parameter check).
- Invalid JSON, schema mismatch, or query over cap returns HTTP `400` (`json is not valid ...` or `exceeds maximum`).
- Unknown flags and unmatched segments return HTTP `200` with blank or partial results.
- `POST` returns HTTP `422` when the body fails schema validation, such as a `null` item in `entities[]`.

> **Note:** `GET /api/v1/evaluation/batch` injects `@ts*` keys only, not `@http_*` headers. Use `POST /api/v1/evaluation/batch` if your batch rules match HTTP headers. See [Built-in context injection](flagr_injected_context.md).

Before browsers on the internet call Flagr, select one of the three [public access options](flagr_self_host.md#public-access).

### URL length limit (`FLAGR_EVAL_GET_MAX_URL_BYTES`)

Flagr measures only the raw query string (`json=...` after URL encoding), not the full URL. Exceeding `FLAGR_EVAL_GET_MAX_URL_BYTES` (default `8192`) returns HTTP `400`.

Source: `pkg/config/env.go`, `pkg/handler/eval.go`. Run `go test ./pkg/handler -run TestGetEvalQuerySizesDocumentsTypicalPayloads -v` to inspect fixtures.

| Fixture shape | Raw query length | Share of 8192 |
|---------------|------------------|---------------|
| Integration eval (`tier: premium`, `flagID`) | ~155 | ~2% |
| Handler test (`dl_state: CA`) | ~113 | ~1% |
| Nested `entityContext.user` | ~181 | ~2% |
| Batch: 1 entity, 5 `flagIDs` | ~218 | ~3% |
| Batch: 3 entities + `flagTags` | ~483 | ~6% |
| Cap probe (integration test) | 8192 | 100% |

In integration tests, `8033` ASCII bytes in `entityContext.blob` hits `8192` raw query bytes (HTTP `200`). One extra byte returns HTTP `400`.

Reverse proxies and load balancers enforce their own limits (for example, Apache `LimitRequestLine` `8190`, ALB `16 KB`). Go `MaxHeaderBytes` defaults to `1 MiB`. Keep public browser URLs under `2-4 KB` when supporting older proxies.

## UI experiment flow

Count users who saw the variant, not assignments alone.

1. Call `POST /evaluation`. Store `variantKey`, `variantID`, and `flagSnapshotID`.
2. Render the variant only when `variantKey` is non-empty. A rollout miss on a matched segment does not fall through to later segments. See [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).
3. Call `POST /exposures` when the UI becomes visible (on mount, in viewport, or batched on unload).

```bash
curl -sS -X POST 'http://localhost:18000/api/v1/exposures' \
  -H 'content-type: application/json' \
  -d '{
    "exposures": [{
      "flagID": 1,
      "variantID": 2,
      "variantKey": "treatment",
      "entityID": "user-42",
      "entityType": "user",
      "flagSnapshotID": 42,
      "entityContext": { "page": "/checkout" }
    }]
  }'
```

Exposure ingest validates against EvalCache and does not re-run constraints. Pass `flagSnapshotID` from evaluation for warehouse joins. See [Exposure logging](flagr_exposure.md) and [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md).

## Server-side evaluation

Call `POST /evaluation` (or batch), read `variantKey` and `variantAttachment`, and branch. Skip `POST /exposures` unless you need an impression denominator in your warehouse.

## Client libraries

| Language | Package |
|----------|---------|
| Go | [goflagr](https://github.com/openflagr/goflagr) |
| JavaScript | [jsflagr](https://github.com/openflagr/jsflagr) |
| Python | [pyflagr](https://github.com/openflagr/pyflagr) |
| Ruby | [rbflagr](https://github.com/openflagr/rbflagr) |

## Next steps

| Goal | Document |
|------|----------|
| Concepts and bucketing | [Overview](flagr_overview.md), [Use cases](flagr_use_cases.md) |
| Browser GET evaluation | [GET evaluation](#get-evaluation-browser-friendly) |
| Time and header targeting | [Built-in context injection](flagr_injected_context.md) |
| Run Flagr | [Self-hosting](flagr_self_host.md) |
| Environment variables | [Environment variables](flagr_env.md) |
| GitOps JSON flags | [JSON flag source](flagr_json_flag_spec.md) |
| Debug an assignment | [Debug console](flagr_debugging.md) |
| Contribute to Flagr | [Contributing](CONTRIBUTING.md) |
