---
title: Flagr overview
---

# Flagr overview

Flagr evaluates flags against an entity using an in-memory **EvalCache**. Evaluation does not query the database on the hot path.

- REST schemas: [API reference](https://openflagr.github.io/flagr/api_docs/)
- Package map: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)
- Integrator invariants: [Behavioral contracts](flagr_behavioral_contracts.md)

## Concepts

A **flag** is a decision point with a unique `key`. It supports kill switches, rollouts, experiments, and dynamic config through the same evaluation call.

- Set `enabled: false` to return blank before segments run.
- Attach **tags** (`frontend`, `experiment`, `ops`) for lookup and batch filters. Tags do not affect evaluation math.

A **variant** is one possible outcome (`control`, `treatment`, `on`, `off`). Each variant has an optional `Attachment` JSON map (`map[string]any`). Evaluation returns it as `variantAttachment`.

> **Note:** In the domain model, `Attachment` is a field on `Variant`. There is no separate `VariantAttachment` type.

An **entity** represents who or what you evaluate:

| Field | Purpose |
|-------|---------|
| `entityID` | Sticky identity. Same ID and flag config yield the same bucket. |
| `entityType` | Label for logs and records (`user`, `device`). Flag-level `entityType` overrides this value. |
| `entityContext` | JSON map matched by constraints. |

If `entityID` is omitted, Flagr generates a random ID before bucketing (non-sticky).

A **segment** groups constraints (joined by `AND`), a rollout percentage, and a variant distribution. Flagr evaluates segments in rank order and stops at the first segment whose constraints match. A segment with no constraints matches every entity. See [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).

A **constraint** compares one `entityContext` field (for example, `state == "CA"` or `age >= 21`). If any constraint fails, evaluation tries the next segment.

**Distribution** splits a matched segment across variants (for example, 50/50 for an experiment or 100/0 for a rollout). **Rollout** sets the percentage of each variant's bucket range that receives that variant.

### Constraint property access {#constraint-property-access}

Constraint `Property` supports dotted and bracketed paths into `entityContext`:

| Syntax | Resolves to |
|--------|-------------|
| `state` | `entityContext["state"]` |
| `user.name` | `entityContext["user"]["name"]` |
| `users[0]` | `entityContext["users"][0]` |
| `users[0].role` | `entityContext["users"][0]["role"]` |
| `users[-1]` | Last element of `entityContext["users"]` |

Missing keys, out-of-bounds indices, and type mismatches fail the constraint and move evaluation to the next segment. They do not return an HTTP error. Negative indices are supported by `github.com/zhouzhuojie/conditions@v0.2.6` (`parser.go`, `resolve.go`).

When enabled, server-injected keys (`@ts*`, `@http_*`) are merged into `entityContext` before constraints run. See [Built-in context injection](flagr_injected_context.md).

## Running example

These screenshots show one flag moving from a targeted rollout to geo-based segments and a full launch.

**Setup:** Three button-color variants (`green`, `blue`, `pink`).

![Flag variants for the running example](/images/flagr_running_example_1.png)
![Flag detail with segments and distributions](/images/flagr_running_example_4.png)

**Step 1:** Targeted rollout for California (`state == "CA"`).

![California segment with constraints](/images/flagr_running_example_2.png)

**Step 2:** Multiple state segments with combined constraints (`state == "NY" AND age >= 21`).

![Multiple state-based segments](/images/flagr_running_example_3.png)
![Per-segment distribution and rollout](/images/flagr_running_example_5.png)

**Step 3:** Experiment inside a segment, then raise rollout to 100% for the winning variant.

![Raised rollout on a segment](/images/flagr_running_example_7.png)
![Full launch distribution](/images/flagr_running_example_6.png)

## Rollout and deterministic bucketing {#rollout-and-deterministic-bucketing}

Flagr computes buckets deterministically with no per-user database table. Source: `pkg/entity/distribution.go` (`TotalBucketNum = 1000`). The salt is the flag ID string (`SegmentEvaluation.FlagIDStr`).

After a segment's constraints match:

1. **Hash:** `crc32.ChecksumIEEE(salt)` → `crc32.Update(..., entityID)` → `sum % 1000`. Result is in `[0, 999]`.
2. **Distribution:** Variants occupy contiguous ranges across the 1,000 buckets (`percent * 10` buckets each).
3. **Rollout:** Flagr applies `rolloutPercent` inside the chosen variant's bucket range: `100 * (bucketNum - min) <= (max - min - 1) * rolloutPercent`. At `100%`, every bucket in that range gets the variant. Below `100%`, excluded buckets return an empty `variantKey` and stop evaluation.

See [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).

## Architecture {#architecture}

Flagr separates read, write, and recording paths:

| Path | Endpoints | Consistency | Latency goal |
|------|-----------|-------------|--------------|
| Read (evaluation) | `POST` or `GET /evaluation` (and `/batch`) | Eventual (EvalCache poll) | Sub-ms hot path |
| Write (config) | CRUD APIs and UI | Strong (database) | Off the eval path |
| Record (analytics) | `AsyncRecord` fan-out | Best-effort async | Does not block eval |

If a diagram disagrees with the code, follow the code.

```mermaid
flowchart TB
  subgraph clients [Clients]
    App[App / SDK]
    UI[Flagr UI]
  end

  subgraph evaluator [Evaluator - hot path]
    Eval["POST /evaluation"]
    EvalGet["GET /evaluation"]
    Exp["POST /exposures"]
    EC[(EvalCache)]
    Eval --> EC
    EvalGet --> EC
    Exp --> EC
  end

  subgraph manager [Manager - cold path]
    CRUD[CRUD APIs]
    DB[(Database)]
    FS[flag_snapshots]
    WH[Webhooks]
    UI --> CRUD
    CRUD --> DB
    CRUD --> FS
    CRUD -. webhooks after snapshot commit .-> WH
  end

  subgraph metrics [Metrics - async]
    AR[AsyncRecord fan-out]
    Stream[Kafka / Kinesis / Pub/Sub]
    DT[Datar eval only]
    AR --> Stream
    AR --> DT
  end

  subgraph gitops [Eval-only optional]
    JF[json_file]
    JH[json_http]
  end

  App --> Eval
  App --> EvalGet
  App --> Exp
  Eval --> AR
  Exp --> AR
  FS -. MAX id poll .-> EC
  DB -. reload on change .-> EC
  JF -. every poll .-> EC
  JH -. every poll .-> EC
```

### Request flows

- **Evaluation (`pkg/handler/eval.go`, `eval_cache.go`):** Reads EvalCache only. Walks segments in rank order. Sends `AsyncRecord` with `recordSource: "evaluation"` when recording gates pass. See [Blank assignment vs stream rows](flagr_behavioral_contracts.md#blank-vs-stream).
- **Configuration (`pkg/handler/crud.go`):** Writes changes and a `flag_snapshot` row in one transaction. Sends webhooks after commit. EvalCache reloads when `MAX(flag_snapshot.id)` increases (default poll `3s`).
- **Exposure (`pkg/handler/exposure.go`):** Validates against EvalCache without running constraints. Sends `AsyncRecord` with `recordSource: "exposure"` when recording gates pass.
- **Eval-only (`json_file`, `json_http`):** Serves health, evaluation, and eval-cache export only. The UI runs read-only from the export endpoint. Writes under `/api/v1/flags` return `403`. See [Eval-only mode](flagr_behavioral_contracts.md#eval-only).

## Related docs

- [Behavioral contracts](flagr_behavioral_contracts.md)
- [Use cases](flagr_use_cases.md)
- [Integration guide](integration.md)
- [Exposure logging](flagr_exposure.md)
- [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md)
- [Datar analytics](flagr_datar.md)
- [Environment variables](flagr_env.md)
