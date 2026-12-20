---
title: Flagr use cases
---

# Flagr use cases

One Flagr flag supports feature flags, A/B tests, and dynamic configuration. Your app calls `POST /api/v1/evaluation` (or `GET` for small browser payloads) in all cases.

| Goal | Section |
|------|---------|
| On/off switch or gradual rollout | [Feature flagging](#feature-flagging) |
| A/B experiment | [Experimenting](#experimenting-ab-testing) |
| Runtime JSON config | [Dynamic configuration](#dynamic-configuration) |
| Browser or cacheable GET eval | [GET evaluation](#get-evaluation-browser-friendly) |

> **Note:** Examples use the API field names `variantID`, `variantKey`, and `variantAttachment`.

## Feature flagging

Use a flag as a kill switch or a targeted rollout. Turn code paths on or off without redeploying your app.

### Boolean template

Create two variants (`on`, `off`) and one segment:

```
Variants
  - on
  - off

Segment
  - Constraints: none (matches everyone)
  - Rollout Percent: 100%
  - Distribution
    - on: 100%
    - off: 0%
```

Evaluate once per entity and branch on `variantKey`:

```js
const result = await flagr.postEvaluation(entity);

if (result.variantKey === "on") {
  // enabled for this entity
} else {
  // off or empty variantKey
}
```

Extend the same flag without changing app code:

- **Targeting:** Add constraints on `entityContext` (for example, `state == "CA"` or `tier == "beta"`).
- **Gradual rollout:** Lower the segment rollout percent (for example, `10%`, then `50%`, then `100%`).
- **Experiment:** Add variants and split the distribution.
- **Config:** Add JSON to each variant's `Attachment`.

The flag-level `enabled` switch is separate. Set `enabled: false` (`PUT /api/v1/flags/{id}/enabled` or the UI toggle) to return blank before segments run.

![feature flagging setting demo](/images/demo_ff.png)

To clone segments, variants, and tags, call `POST /api/v1/flags/{flagID}/duplicate` or click **Duplicate Flag** in the UI. Unless you pass `key` or `description`, Flagr generates a new key and appends ` (cloned)` to the source description (or sets `"(cloned)"` if empty).

## Experimenting (A/B testing) {#experimenting-ab-testing}

Add variants and split distribution to run a sticky experiment. Same `entityID` and unchanged flag config return the same `variantKey`. Flagr does not calculate statistical significance. Emit events with [data recorders](flagr_eval_exposure_pipeline.md) and analyze them in your warehouse.

### Naming variants

Flagr treats every variant identically. Labels like `control` and `treatment` are conventions only.

```js
const result = await flagr.postEvaluation(entity);

if (result.variantKey === "control") {
  // baseline checkout
} else if (result.variantKey === "treatment1") {
  // single-page checkout
} else if (result.variantKey === "treatment2") {
  // accordion checkout
}
```

> **Warning:** Segments run in rank order. Evaluation stops at the first segment whose constraints match, even if rollout leaves `variantKey` empty. Put narrow rules above catch-alls. See [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).

Example layout:

```
Variants
  - control
  - treatment1
  - treatment2
  - treatment3

Segment                         // state == "CA"
  - Constraints: state == "CA"
  - Rollout Percent: 20%
  - Distribution
    - control:    25%
    - treatment1: 25%
    - treatment2: 25%
    - treatment3: 25%

Segment                         // state == "NY" AND age >= 21
  - Constraints: state == "NY" AND age >= 21
  - Rollout Percent: 100%
  - Distribution
    - control:    50%
    - treatment1:  0%
    - treatment2: 25%
    - treatment3: 25%
```

![ab testing setting demo 1](/images/demo_exp1.png)
![ab testing setting demo 2](/images/demo_exp2.png)

### Measuring outcomes

For assignment volume only, use evaluation logs or [Datar](flagr_datar.md). For A/B denominators based on actual views, call `POST /exposures` after render ([Exposure logging](flagr_exposure.md)) and consume events from a streaming recorder ([Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md)).

## Dynamic configuration {#dynamic-configuration}

Attach arbitrary JSON (`map[string]any`) to a variant to return runtime values such as timeouts, colors, or copy in the same evaluation response.

```js
const result = await flagr.postEvaluation(entity);
const colorHex = result.variantAttachment["color_hex"];
```

Example flag:

```
Variants
  - green
    - attachment: {"color_hex": "#42b983"}
  - red
    - attachment: {"color_hex": "#ff0000"}

Segment
  - Constraints: none
  - Rollout Percent: 100%
  - Distribution
    - green: 100%
    - red: 0%
```

![dynamic configuration demo](/images/demo_dynamic_configuration.png)

> **Note:** Before [v1.1.3](https://github.com/openflagr/flagr/releases/tag/1.1.3), attachments were `string:string` maps. Current Flagr supports arbitrary JSON objects (`map[string]any`).

## GET evaluation (browser-friendly) {#get-evaluation-browser-friendly}

Use `POST` as the default for servers, SDKs, and large `entityContext` payloads. Use `GET` with a URL-encoded `json=` query parameter when you need CORS-simple requests or HTTP caching.

Context: [issue #613](https://github.com/openflagr/flagr/issues/613) and [PR #631](https://github.com/openflagr/flagr/pull/631). The [Debug Console](flagr_debugging.md) uses `POST` only.

| Aspect | POST (default) | GET (optional) |
|--------|----------------|----------------|
| Best for | Servers, SDKs, large context, batch | Browser `fetch` without preflight, preload |
| Payload location | JSON body | `?json=` query param (size-capped) |
| Privacy | Body is not usually in URL logs | Full query string appears in logs, `Referer`, history |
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
- `POST` may return HTTP `422` from go-swagger on invalid bind.

> **Note:** `GET /api/v1/evaluation/batch` injects `@ts*` keys only, not `@http_*` headers. Use `POST /api/v1/evaluation/batch` if your batch rules match HTTP headers. See [Built-in context injection](flagr_injected_context.md).

Review auth whitelists before exposing evaluation endpoints publicly. See [Environment variables](flagr_env.md).

### URL length limit (`FLAGR_EVAL_GET_MAX_URL_BYTES`)

Flagr measures only the raw query string (`json=...` after URL encoding), not the full URL. If it exceeds `FLAGR_EVAL_GET_MAX_URL_BYTES` (default `8192`), Flagr returns HTTP `400`.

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

## Next steps

| Goal | Document |
|------|----------|
| HTTP examples and batch | [Integration guide](integration.md) |
| Eval vs exposure and cache lag | [Behavioral contracts](flagr_behavioral_contracts.md) |
| Segments and bucketing | [Overview](flagr_overview.md) |
| Environment variables | [Environment variables](flagr_env.md) |
