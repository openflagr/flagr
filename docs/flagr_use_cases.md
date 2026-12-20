---
title: Flagr use cases
---

# Flagr use cases

One Flagr flag covers release toggles, gradual rollouts, A/B experiments, and dynamic configuration. Your app calls `POST /api/v1/evaluation` (or `GET` for small browser requests) for all of them.

| Need | Pattern | What to configure |
|------|---------|-------------------|
| Kill switch or gradual rollout | [Feature flagging](#feature-flagging) | `on`/`off` variants, constraints, rollout percent |
| Compare two or more versions | [Experimenting](#experimenting-ab-testing) | Multiple variants, split distribution, exposure logging |
| Change runtime values without redeploy | [Dynamic configuration](#dynamic-configuration) | JSON `Attachment` on each variant |
| Browser or HTTP-cached evaluation | [GET evaluation](integration.md#get-evaluation-browser-friendly) | `GET /api/v1/evaluation?json=...` |

> **Note:** Examples use the evaluation API field names `variantID`, `variantKey`, and `variantAttachment`.

## Feature flagging

Use a flag to decouple deployment from release. Ship code off, enable it for staff or one region, then ramp to 100%.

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

Evaluate once per entity and always treat an empty `variantKey` as the safe fallback:

```js
const result = await flagr.postEvaluation(entity);

if (result.variantKey === "on") {
  // run new path
} else {
  // run default path ("off" or empty variantKey)
}
```

Grow the same flag without changing app code:

- **Target an audience:** Add constraints on `entityContext` (for example, `state == "CA"` or `tier == "beta"`).
- **Ramp gradually:** Raise the segment rollout percent (`10%` → `50%` → `100%`). Already-enrolled users stay enrolled.
- **Emergency stop:** Set `enabled: false` (`PUT /api/v1/flags/{id}/enabled` or the UI toggle). Evaluation returns blank before segments run.

![feature flagging setting demo](/images/demo_ff.png)

To copy a flag's segments, variants, and tags as a starting point, call `POST /api/v1/flags/{flagID}/duplicate` or click **Duplicate Flag** in the UI. Unless you pass `key` or `description`, Flagr generates a new key and appends ` (cloned)` to the source description (or sets `"(cloned)"` if empty).

## Experimenting (A/B testing) {#experimenting-ab-testing}

Add variants and split the segment distribution to test competing experiences. A stable `entityID` and unchanged flag config always return the same `variantKey`.

Flagr handles assignment and event emission. Your data warehouse computes conversion rates and statistical significance.

### Naming variants

Flagr treats every variant key identically. Naming the baseline `control` is a convention that keeps warehouse SQL readable.

```js
const result = await flagr.postEvaluation(entity);

if (result.variantKey === "control") {
  // baseline checkout
} else if (result.variantKey === "treatment1") {
  // single-page checkout
} else if (result.variantKey === "treatment2") {
  // accordion checkout
} else {
  // holdout or unassigned: fall back to baseline
}
```

> **Warning:** Segments run in rank order. Evaluation stops at the first segment whose constraints match, even if rollout leaves `variantKey` empty. Put narrow segments above catch-all segments. See [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).

Example layout with regional holdout (20% rollout in CA) and full launch in NY:

```
Variants
  - control
  - treatment1
  - treatment2
  - treatment3

Segment (rank 0)                // state == "CA"
  - Constraints: state == "CA"
  - Rollout Percent: 20%
  - Distribution
    - control:    25%
    - treatment1: 25%
    - treatment2: 25%
    - treatment3: 25%

Segment (rank 1)                // state == "NY" AND age >= 21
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

Choose the tracking path that fits your precision needs:

- **Quick traffic counts:** Use evaluation logs or [Datar](flagr_datar.md).
- **Accurate A/B denominators:** Call `POST /exposures` only after the user sees the variant ([Exposure logging](flagr_exposure.md)) and stream records to your warehouse ([Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md)). Counting raw evaluations dilutes lift with prefetches and unrendered views.

## Dynamic configuration {#dynamic-configuration}

Attach a JSON object (`map[string]any`) to a variant to deliver runtime values (timeouts, UI colors, copy, rate limits) in the same evaluation response.

```js
const result = await flagr.postEvaluation(entity);
const colorHex = result.variantAttachment?.["color_hex"] ?? "#42b983";
```

Always read `variantAttachment` with a fallback default in case the flag is disabled or returns blank.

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

For browser-friendly `GET /api/v1/evaluation?json=...` requests, limits, and validation rules, see [GET evaluation](integration.md#get-evaluation-browser-friendly).

## Next steps

| Goal | Document |
|------|----------|
| HTTP examples, batch, and GET eval | [Integration guide](integration.md) |
| Eval vs exposure and cache lag | [Behavioral contracts](flagr_behavioral_contracts.md) |
| Bucketing math and architecture | [Overview](flagr_overview.md) |
| Environment variables | [Environment variables](flagr_env.md) |
