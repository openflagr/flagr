---
title: Integration guide
---

# Integration guide

Send one HTTP request to evaluate a flag for an entity. Base URL: `https://<flagr-host>/api/v1` (prepend `FLAGR_WEB_PREFIX` if configured).

- Hard rules: [Behavioral contracts](flagr_behavioral_contracts.md)
- Concepts and bucketing: [Overview](flagr_overview.md)
- Deployment: [Self-hosting](flagr_self_host.md)
- OpenAPI schema: [API reference](https://openflagr.github.io/flagr/api_docs/)

### Eval vs exposure {#eval-vs-exposure}

`POST /evaluation` assigns a variant. `POST /exposures` records that the user saw the variant. UI experiments need both. Server-side branching usually needs only evaluation. See [Eval vs exposure](flagr_behavioral_contracts.md#eval-vs-exposure).

## Endpoints

| Action | Endpoint | When to use |
|--------|----------|-------------|
| Evaluate one flag | `POST /evaluation` | Primary endpoint for servers, SDKs, and large `entityContext` |
| Evaluate one flag (browser) | `GET /evaluation?json=...` | Small JSON body in query param. See [GET evaluation](flagr_use_cases.md#get-evaluation-browser-friendly) |
| Evaluate many | `POST /evaluation/batch` | Multiple entities, flags, or tags in one request |
| Evaluate many (browser) | `GET /evaluation/batch?json=...` | Same body in query param. Same limits as POST |
| Log impression | `POST /exposures` | Call after the user sees the variant |
| Health probe | `GET /health` | Liveness checks |

Eval-only mode (`json_file` or `json_http`) registers evaluation, health, and `GET /api/v1/export/eval_cache/json` only. Writes under `/api/v1/flags` return HTTP `403`. See [Eval-only mode](flagr_behavioral_contracts.md#eval-only).

## Request fields

1. `entityID` identifies the subject (user, device, account). Send a stable ID for sticky assignment. If omitted, Flagr generates a random ID (non-sticky).
2. `entityType` (optional) labels the entity in logs and records. If the flag sets its own `entityType`, the flag value overrides the request value.
3. `entityContext` (optional) holds JSON fields that constraints match. Use dotted paths for nested keys (for example, `user.tier` for `{"user":{"tier":"pro"}}`). See [Constraint property access](flagr_overview.md#constraint-property-access).

Pass either `flagID` or `flagKey` to select a flag.

When `FLAGR_INJECTED_CONTEXT_ENABLED=true`, Flagr injects `@ts`, `@ts_hour`, `@ts_weekday`, `@ts_month`, and configured `@http_*` headers before constraints run. On `GET /evaluation/batch`, Flagr injects `@ts*` keys only (no `@http_*` headers). See [Built-in context injection](flagr_injected_context.md).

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
| `variantID` | Stable ID for exposures and analytics. |
| `variantAttachment` | Optional JSON configuration for the variant. |
| `flagSnapshotID` | Pass to `POST /exposures` to link impressions to the flag version. |
| `evalContext` | Echo of the evaluated entity context and metadata. |
| `evalDebugLog` | Segment trace returned when `enableDebug: true` and `FLAGR_EVAL_DEBUG_ENABLED=true`. See [Debug console](flagr_debugging.md). |

Branch on `variantKey`. An empty `variantKey` is a normal HTTP `200` result (missing flag, disabled flag, or no assignment).

## Batch evaluation

Call `POST /api/v1/evaluation/batch` to evaluate multiple entities or flags in one request.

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

Batch size limit formula: `len(entities) * (len(flagIDs) + len(flagKeys) + (1 if flagTags non-empty else 0))`. Flagr compares this value to `FLAGR_EVAL_BATCH_SIZE` (`0` means unlimited). Flagr deduplicates `flagIDs` and `flagKeys` first.

A newly created flag is not evaluable until EvalCache reloads (default `3s`). In tests, poll evaluation (like `waitForEvalReady`) until the flag responds. See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).

## UI experiment flow

Count users who saw the treatment, not assignments alone.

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
| Browser GET evaluation | [GET evaluation](flagr_use_cases.md#get-evaluation-browser-friendly) |
| Time and header targeting | [Built-in context injection](flagr_injected_context.md) |
| Run Flagr | [Self-hosting](flagr_self_host.md) |
| Environment variables | [Environment variables](flagr_env.md) |
| GitOps JSON flags | [JSON flag source](flagr_json_flag_spec.md) |
| Debug an assignment | [Debug console](flagr_debugging.md) |
| Contribute to Flagr | [Contributing](CONTRIBUTING.md) |
