---
title: Behavioral contracts
---

# Behavioral contracts

This page defines the runtime guarantees integrators rely on. Other pages link here instead of repeating these rules.

If another doc disagrees with this page, follow this page. If this page disagrees with the code, follow the code and open a docs issue.

## Eval vs exposure {#eval-vs-exposure}

**Rule:** Evaluation returns an assignment. Exposure records that the user saw the rendered surface.

**Why it matters:** Prefetches, background jobs, and unrendered components trigger evaluation calls. Using evaluation volume as an A/B denominator counts users who never saw the change and dilutes measured lift.

| Property | Evaluation | Exposure |
|----------|------------|----------|
| Endpoint | `POST` or `GET /api/v1/evaluation` (and `/batch`) | `POST /api/v1/exposures` |
| Meaning | Assigned variant (if any) now | User saw the experiment surface |
| Typical use | Branch in code. Save `variantKey` and `flagSnapshotID`. | Send after render or viewport entry |
| Stream field | `recordSource: "evaluation"` | `recordSource: "exposure"` |

Use evaluation counts for kill switches, rollouts, server config, and ops dashboards. Use explicit exposures (`evaluate → render → expose`) for A/B experiments. See [Exposure logging](flagr_exposure.md) and [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md).

## Segment evaluation {#segment-evaluation}

**Rule:** Flagr evaluates segments in rank order (lowest rank first). For each segment:

1. If any constraint fails (or `entityContext` is not a valid map when constraints exist), move to the next segment.
2. If all constraints pass (or the segment has no constraints), run distribution and rollout, then **stop**. Later segments never run.

**Why it matters:** A segment matches when its constraints pass, not when it assigns a variant. If a matched segment has `20%` rollout, the remaining `80%` receive an empty `variantKey` as a holdout. They do not fall through to later segments. Put narrow audiences at lower ranks and catch-all segments last.

**Stickiness:** Send a stable `entityID`. If omitted, Flagr injects `randomly_generated_<int>` before bucketing (`pkg/handler/eval.go`), making the request non-sticky.

Bucketing hashes flag ID + `entityID` across 1,000 buckets. See [Rollout and deterministic bucketing](flagr_overview.md#rollout-and-deterministic-bucketing). Source: `pkg/handler/eval.go` (`evalSegment`), `pkg/entity/distribution.go`.

## Flag hash {#flag-hash}

**Rule:** A flag's `hash` is set when the flag is created and never changes. Updates, restores, and other edits keep it, so entities keep their variants.

| `hash` | Flags |
|--------|-------|
| `sha256` (recommended) | New and duplicated flags, automatically |
| `crc32` | Flags created before the `hash` field, and JSON flags without `Hash` |

**Why `sha256` is recommended:** With `crc32`, some pairs of flags share assignments, so one A/B test can distort another. Small variants also get more than their share at low rollout. `sha256` fixes both.

![crc32 and sha256 compared](/images/flag_hash_comparison.svg)

**What to do:**

- **Existing flags:** nothing. Their assignments do not change.
- **New experiment on an old flag:** duplicate the flag. The copy uses `sha256` and assigns entities again.
- **JSON flags:** set `"Hash": "sha256"` on new flags. Do not change it on live flags.
- **Upgrade:** upgrade all servers, including eval-only servers, before you create or duplicate flags. Older servers ignore `hash` and use `crc32`. For the same reason, a downgrade reassigns entities of `sha256` flags.

## Recording gates {#recording-gates}

**Rule:** Recording is off by default. All three gates must pass before Flagr emits a record:

1. `FLAGR_RECORDER_ENABLED=true`
2. Recorder name is listed in `FLAGR_RECORDER_TYPE` (`kafka`, `kinesis`, `pubsub`, `datar`)
3. Per-flag `dataRecordsEnabled: true` (UI toggle or `PUT /api/v1/flags/{id}`)

Streaming recorders and Datar share these gates. Datar counts evaluations only and drops rows with `recordSource: "exposure"`.

When gates are off, valid `POST /exposures` requests return HTTP `200` with `loggedCount: 0`.

> **Note:** `POST /exposures` increments `loggedCount` whenever `FLAGR_RECORDER_ENABLED=true` and `dataRecordsEnabled: true`, even if `FLAGR_RECORDER_TYPE` lists only `datar`. Pair a streaming recorder (`kafka`, `kinesis`, `pubsub`) to persist exposures.

Wire format and setup: [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md). Defaults: `pkg/config/env.go`.

## Blank assignment vs stream rows {#blank-vs-stream}

**Rule:** An empty `variantKey` is a normal HTTP `200` result. Whether Flagr writes a stream row depends on how far evaluation progressed.

With all [recording gates](#recording-gates) open:

| Evaluation outcome | `variantKey` | Stream row (`recordSource: "evaluation"`) |
|--------------------|--------------|-------------------------------------------|
| Flag missing | blank | No (early return before `logEvalResult`) |
| Flag `enabled: false` | blank | No |
| Flag has no segments | blank | No |
| No segment constraints match | blank | Yes (`segmentID: 0`) |
| Constraints match, rollout yields no variant | blank | Yes (`segmentID: 0`) |
| Variant assigned | set | Yes (`segmentID` set to matched segment) |

**Why it matters:** Emitting rows for unmatched or holdout evaluations lets data teams measure traffic volume and "assigned but never exposed" gaps.

Exposure rows are independent of evaluation rows. See [Recording gates](#recording-gates) and [Exposure logging](flagr_exposure.md).

## Endpoint groups {#endpoint-groups}

**Rule:** Flagr serves all endpoints on one port. Authentication protects the admin group. A proxy can also keep the admin group off the internet. Select one of the three [public access options](flagr_self_host.md#public-access).

| Group | Paths | Needs a sign-in when auth is on (default whitelist) | Allow through a public proxy |
|-------|-------|------------------------------------|-------------------------|
| Evaluation | `/api/v1/evaluation`, `/api/v1/evaluation/batch` | No | Yes, if public apps need it |
| Exposure | `/api/v1/exposures` | No | Only if browsers record exposures. Add a rate limit. |
| Admin | `/api/v1/flags` and all paths below it, `/api/v1/tags`, `/api/v1/datar/*` | Yes | No |
| Export | `/api/v1/export/*` | Yes | No. The response contains all targeting rules. |
| Web UI and API description | `/`, `/static`, `/swagger.json` | Yes, but `/static` is open. `/` is also open when JWT auth uses status `401`. | No |
| Health | `/api/v1/health` | No | No. Use it in your private network. |
| Operations | `/metrics` | **No** | No |
| Operations | `/debug/pprof` | Yes | No |

**Why it matters:** Authentication does not cover all paths. In eval-only mode without authentication, `/api/v1/export/eval_cache/json` is open to all clients. Evaluation responses can also show segment rules when a client sends `enableDebug: true`, unless `FLAGR_EVAL_DEBUG_ENABLED=false`.

Options and proxy examples: [Public access](flagr_self_host.md#public-access). Source: `pkg/config/env.go` (whitelists), `pkg/config/middleware.go`.

## Eval-only mode {#eval-only}

**Rule:** Setting `FLAGR_DB_DBDRIVER` to `json_file` or `json_http` enables eval-only mode automatically (`setupEvalOnlyMode` in `pkg/config/config.go`). Do not set `FLAGR_EVAL_ONLY_MODE=true` with a SQL driver. Flagr stops at startup with `failed to create evaluation cache fetcher`. For a read-only server that follows a SQL-backed server, use a [public evaluator](flagr_self_host.md#public-evaluator).

Registered endpoints in eval-only mode:

- `GET /api/v1/health` (returns `evalOnlyMode: true`)
- `POST` and `GET /api/v1/evaluation` (and `/batch`)
- `GET /api/v1/export/eval_cache/json`

**Write enforcement:** CRUD routes are not registered. Unregistered reads return generated `501` responses. Write requests (`POST`, `PUT`, `PATCH`, `DELETE`) under `/api/v1/flags` return HTTP `403` via `evalOnlyDeny` (`pkg/config/middleware.go`).

**Path traversal protection:** Requests containing a `..` segment (`/api/v1/health/../flags`, `%2e%2e`, `%252e%252e`, `..\`) return HTTP `401` from `rejectDotDotPath` before auth whitelists or `evalOnlyDeny`. This stops path-prefix escapes.

**Read-only UI:** The UI stays active as a read-only browser:

- It reads `evalOnlyMode` from `GET /api/v1/health`.
- It loads flags from `GET /api/v1/export/eval_cache/json` via `browser/flagr-ui/src/api/evalOnly.ts`.
- It displays a read-only banner, hides write controls and the History tab, and keeps the Debug Console working.
- Backend HTTP `403` enforces read-only mode. UI hiding is UX only.

**Unavailable features:** CRUD APIs, `POST /exposures`, Datar APIs, SQLite export, and `flag_snapshot` short-circuiting. Do not set `FLAGR_RECORDER_TYPE=datar` in eval-only mode. Use `kafka`, `kinesis`, or `pubsub` if you record evaluations.

JSON format and workflow: [JSON flag source](flagr_json_flag_spec.md). Route setup: `pkg/handler/handler.go`.

## EvalCache freshness {#evalcache-freshness}

**Rule:** Hot-path evaluation reads only from the in-memory EvalCache.

- Poll interval: `FLAGR_EVALCACHE_REFRESHINTERVAL` (default `3s`)
- Fetch timeout: `FLAGR_EVALCACHE_REFRESHTIMEOUT` (default `59s`)

In database mode, every mutating write creates a `flag_snapshot` row. EvalCache sums the newest 100 snapshot IDs and skips reload when the sum is unchanged. Unlike `MAX(id)`, the sum catches concurrent writes that commit out of ID order. External tools can poll `GET /api/v1/flags/snapshots/max_id`.

In eval-only mode, there is no snapshot table. EvalCache fetches the JSON source on every poll interval.

**What breaks if ignored:** Immediately after creating or editing a flag, `variantKey` can stay blank or stale for up to one refresh interval. Automated tests must poll evaluation directly (this repo uses `waitForEvalReady`) instead of asserting right after a write.

Source: `pkg/handler/eval_cache.go`, `pkg/config/env.go`.

## Related docs

| Topic | Document |
|-------|----------|
| HTTP examples | [Integration guide](integration.md) |
| Concepts and bucketing | [Overview](flagr_overview.md) |
| Exposure API and validation | [Exposure logging](flagr_exposure.md) |
| Recorders and A/B SQL | [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md) |
| Deployment | [Self-hosting](flagr_self_host.md) |
| Environment variables | [Environment variables](flagr_env.md) |
