# Exposure logging

Call `POST /api/v1/exposures` after the user sees an experiment variant. Evaluation assigns a variant. Exposure records the impression. See [Eval vs exposure](flagr_behavioral_contracts.md#eval-vs-exposure).

- Stream format and warehouse SQL: [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md)
- Architecture: [Overview](flagr_overview.md#architecture)

## Endpoint

`POST /api/v1/exposures`

```json
{
  "exposures": [
    {
      "flagKey": "my-feature",
      "variantKey": "treatment",
      "entityID": "user-123",
      "entityType": "user",
      "entityContext": { "country": "US", "page": "/checkout" },
      "flagSnapshotID": 42,
      "timestamp": "2026-06-25T12:00:00Z"
    }
  ]
}
```

Each row also accepts `flagID` and `variantID` instead of (or with) key fields.

### `entityContext`

Same JSON map as evaluation, stored as `evalContext.entityContext`. There is no separate `metadata` field.

> **Warning:** Exposure ingest does not re-run segment constraints. It copies `entityContext` as sent.

Maximum rows per request: `FLAGR_EXPOSURE_BATCH_SIZE` (default `100`, `pkg/config/env.go`).

Integration test: `TestIntegration_Exposures` ([`integration_tests/README.md`](https://github.com/openflagr/flagr/blob/main/integration_tests/README.md)).

## Response

- HTTP `200`: returns `loggedCount`, `message`, and optional per-row `errors[]` (`index`, `message`). Valid rows in a batch still succeed when another row fails validation.
- HTTP `400`: empty body or batch size over `FLAGR_EXPOSURE_BATCH_SIZE`.
- HTTP `422`: request body fails schema validation, for example a `null` entry in `exposures[]`. The whole batch is rejected and no row is logged.

Example partial-success HTTP `200` response:

```json
{
  "loggedCount": 1,
  "message": "Exposures logged successfully",
  "errors": [
    { "index": 1, "message": "flag not found" }
  ]
}
```

When recording gates are off, valid rows return HTTP `200` with `loggedCount: 0`. `loggedCount` increments whenever `FLAGR_RECORDER_ENABLED=true` and `dataRecordsEnabled: true`, even if `FLAGR_RECORDER_TYPE` lists only `datar` (which drops exposure rows). See [Recording gates](flagr_behavioral_contracts.md#recording-gates).

## Recording and metrics

Exposures use the same streaming pipeline as evaluations, with `recordSource: "exposure"`. Datar ignores exposures.

Statsd metrics: `exposure.ingest` and `exposure.recorded` (tags: `status`, `FlagID`, `FlagKey`).

Eval-only mode does not register `POST /api/v1/exposures`. See [Eval-only mode](flagr_behavioral_contracts.md#eval-only).

## Validation rules

| Field | Rule |
|-------|------|
| `entityID` | Required |
| `entityType` | Optional. Overridden by the flag's `entityType` if set. |
| `flagID` / `flagKey` | At least one is required. If both resolve, they must match the same flag. If `flagID` resolves and `flagKey` is missing from cache, `flagID` wins. |
| `variantID` / `variantKey` | Optional. If provided, must exist on the flag. If both are provided, they must match. |
| `flagSnapshotID` | Optional. If omitted or `<= 0`, uses the current EvalCache snapshot ID. |
| Disabled flags | Allowed |

## Authentication

`/api/v1/exposures` is on the default auth whitelist (`FLAGR_JWT_AUTH_WHITELIST_PATHS` and `FLAGR_BASIC_AUTH_WHITELIST_PATHS` in `pkg/config/env.go`). Remove it if impressions require authentication.

> **Warning:** An unauthenticated `/api/v1/exposures` endpoint accepts forged impressions. Flagr has no in-process rate limiter for this route. Require auth or rate-limit at your edge. To publish this path without the admin APIs, see [Public access](flagr_self_host.md#public-access).

Design notes: [`docs/plans/2026-06-25-001-exposure-logging-plan.md`](https://github.com/openflagr/flagr/blob/main/docs/plans/2026-06-25-001-exposure-logging-plan.md).
