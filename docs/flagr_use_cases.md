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
| Browser or cacheable GET eval | [GET evaluation](integration.md#get-evaluation-browser-friendly) |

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

For browser-friendly `GET /api/v1/evaluation?json=...` requests, limits, and validation rules, see [GET evaluation](integration.md#get-evaluation-browser-friendly).

## Next steps

| Goal | Document |
|------|----------|
| HTTP examples and batch | [Integration guide](integration.md) |
| Eval vs exposure and cache lag | [Behavioral contracts](flagr_behavioral_contracts.md) |
| Segments and bucketing | [Overview](flagr_overview.md) |
| Environment variables | [Environment variables](flagr_env.md) |
