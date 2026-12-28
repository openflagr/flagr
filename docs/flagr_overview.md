---
title: Flagr overview
---

# Flagr overview

Flagr evaluates every request through one pipeline in memory. It never queries the database on the evaluation path.

```text
Request (flag + entity)
  -> Flag exists and enabled? (if no, return blank)
  -> Walk segments in rank order (lowest rank first)
  -> First segment whose constraints all pass wins (stop here)
  -> Hash (flagID + entityID) into buckets 0..999
  -> Pick variant from distribution and apply rollout percent
```

- OpenAPI schemas: [API reference](https://openflagr.github.io/flagr/api_docs/)
- Hard guarantees: [Behavioral contracts](flagr_behavioral_contracts.md)
- Code layout: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)

## Building blocks

Flagr uses five objects to model any release, rollout, experiment, or runtime config:

| Object | Role | Example |
|--------|------|---------|
| **Flag** | One decision point with a unique `key` and an `enabled` switch. | `checkout-flow` |
| **Variant** | One possible outcome, with an optional JSON `Attachment`. | `control`, `treatment` (`{"color": "#42b983"}`) |
| **Segment** | An audience slice ordered by `rank` (lowest first). | Rank 0: beta users. Rank 1: everyone else. |
| **Constraint** | One condition on `entityContext`. Constraints in a segment combine with `AND`. | `state == "CA"` and `age >= 21` |
| **Distribution & Rollout** | Splits matched users across variants and caps how many get an assignment. | 50% `control` / 50% `treatment` at 20% rollout |

Key rules:

- Set `enabled: false` on a flag to return a blank result before segments run.
- Attach **tags** (`frontend`, `ops`) to filter flags in batch requests or exports. Tags do not affect evaluation math.
- In the domain model, `Attachment` is a JSON map (`map[string]any`) on `Variant`. Evaluation responses return it as `variantAttachment`.
- Send a stable `entityID` (user, device, account) for sticky assignment. If omitted, Flagr generates a random ID per request (non-sticky).
- Set `entityType` (`user`, `device`) to label logs and records. A flag-level `entityType` overrides the request value.
- A segment with no constraints matches every entity. Put narrow segments at lower ranks and catch-all segments last.

Full stop and holdout rules: [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).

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

When enabled, server-injected keys (`@ts*`, `@http_*`) merge into `entityContext` before constraints run. See [Built-in context injection](flagr_injected_context.md).

## Running example

These screenshots follow one flag from a regional rollout to a full launch.

**Setup:** Three button-color variants (`green`, `blue`, `pink`).

![Flag variants for the running example](/images/flagr_running_example_1.png)
![Flag detail with segments and distributions](/images/flagr_running_example_4.png)

**Step 1:** Targeted rollout for California (`state == "CA"`).

![California segment with constraints](/images/flagr_running_example_2.png)

**Step 2:** State-specific segments with combined constraints (`state == "NY" AND age >= 21`).

![Multiple state-based segments](/images/flagr_running_example_3.png)
![Per-segment distribution and rollout](/images/flagr_running_example_5.png)

**Step 3:** Run an experiment inside a segment, then raise rollout to 100% for the winning variant.

![Raised rollout on a segment](/images/flagr_running_example_7.png)
![Full launch distribution](/images/flagr_running_example_6.png)

## Rollout and deterministic bucketing {#rollout-and-deterministic-bucketing}

Sticky assignment needs no per-user database table. Flagr hashes the flag ID and `entityID` into 1,000 buckets (`TotalBucketNum = 1000` in `pkg/entity/distribution.go`).

A flag's `hash` field selects the method: `sha256` for new flags, `crc32` for older ones. See [Flag hash](flagr_behavioral_contracts.md#flag-hash) for the rules and the upgrade order.

### sha256 {#hash-sha256}

![How the sha256 hash assigns an entity](/images/flag_hash.svg)

After a segment's constraints match:

1. **Hash:** `SHA-256("<flagID>:<entityID>")`. Bytes `0..7` and `8..15`, as big-endian integers `% 1000`, give a rollout bucket and a variant bucket.
2. **Rollout:** The entity is enrolled if its rollout bucket is below `rolloutPercent * 10`. If not, Flagr returns an empty `variantKey` and **stops** (later segments do not run).
3. **Distribution:** Variants occupy contiguous ranges of variant buckets (`percent * 10` each).

Raising rollout only adds entities. Changing the distribution moves some entities to another variant, but never changes who is enrolled.

### crc32 {#hash-crc32}

After a segment's constraints match:

1. **Hash:** `crc32.ChecksumIEEE(flagIDStr)` → `crc32.Update(..., entityID)` → `sum % 1000`. Result is in `0..999`.
2. **Distribution:** Variants occupy contiguous ranges (`percent * 10` buckets each).
3. **Rollout:** Flagr checks `100 * (bucketNum - min) <= (max - min - 1) * rolloutPercent` inside the chosen variant's range.

**Worked example:** A segment has 50% `control` (buckets `0..499`), 50% `treatment` (buckets `500..999`), and `20%` rollout.

- An entity hashing to bucket `540` lands in `treatment` (`min = 500`, `max = 1000`). Its offset is `40`, which falls inside the first 20% of `500..999`, so it gets `treatment`.
- An entity hashing to bucket `750` also lands in `treatment`, but fails the 20% rollout check. Flagr returns an empty `variantKey` and **stops** (later segments do not run).

Raising rollout from `20%` to `50%` keeps already-assigned users in the same variant because their bucket number does not change. Changing distribution percentages or variant order shifts bucket boundaries and can reassign users.

## Architecture {#architecture}

Flagr separates reads, writes, and analytics so slow databases or message brokers never slow down flag evaluation.

| Path | Endpoints | Consistency | Why it is separated |
|------|-----------|-------------|---------------------|
| Read (evaluation) | `POST` or `GET /evaluation` (and `/batch`) | Eventual (EvalCache poll, default `3s`) | Sub-ms latency and tolerance to brief DB outages |
| Write (config) | CRUD APIs and UI | Strong (database transaction) | Infrequent writes stay off the hot path |
| Record (analytics) | `AsyncRecord` fan-out | Best-effort async | Broker slowness never blocks responses |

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

- **Evaluation (`pkg/handler/eval.go`, `eval_cache.go`):** Reads EvalCache only. Emits `AsyncRecord` (`recordSource: "evaluation"`) when recording gates pass. See [Blank assignment vs stream rows](flagr_behavioral_contracts.md#blank-vs-stream).
- **Configuration (`pkg/handler/crud.go`):** Writes changes and a `flag_snapshot` row in one transaction. Sends webhooks after commit. EvalCache polls the snapshot IDs and reloads only when a change has committed.
- **Exposure (`pkg/handler/exposure.go`):** Validates against EvalCache without running constraints. Emits `AsyncRecord` (`recordSource: "exposure"`) when recording gates pass.
- **Eval-only (`json_file`, `json_http`):** Registers health, evaluation, and eval-cache export only. The UI runs read-only from the export endpoint. Writes under `/api/v1/flags` return HTTP `403`. See [Eval-only mode](flagr_behavioral_contracts.md#eval-only).

## Related docs

- [Use cases](flagr_use_cases.md)
- [Integration guide](integration.md)
- [Behavioral contracts](flagr_behavioral_contracts.md)
- [Exposure logging](flagr_exposure.md)
- [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md)
- [Datar analytics](flagr_datar.md)
- [Environment variables](flagr_env.md)
