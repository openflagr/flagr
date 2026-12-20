---
title: Behavioral contracts
---

# Behavioral contracts

This page defines the invariants integrators can rely on. Other docs link here instead of repeating these rules.

If another doc disagrees with this page, follow this page. If this page disagrees with the code, follow the code and open a docs issue.

## Eval vs exposure {#eval-vs-exposure}

Evaluation returns an assignment. Exposure records that the user saw the rendered surface.

Prefetches, disabled flags, and unmatched evaluations still produce eval calls. Do not use eval counts as A/B impression denominators.

| Property | Evaluation | Exposure |
|----------|------------|----------|
| Endpoint | `POST` or `GET /api/v1/evaluation` (and `/batch`) | `POST /api/v1/exposures` |
| Meaning | Assigned variant (if any) now | User saw the experiment surface |
| Typical use | Branch in code. Save `variantKey` and `flagSnapshotID`. | Send after render or viewport entry |
| Stream field | `recordSource: "evaluation"` | `recordSource: "exposure"` |

Use evaluation counts for kill switches, rollouts, server config, and rough traffic splits.

Use explicit exposure events for A/B experiments that need an accurate denominator. Flow: evaluate, render, send exposure. See [Exposure logging](flagr_exposure.md) and [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md).

## Segment evaluation {#segment-evaluation}

Flagr evaluates segments in rank order (lowest rank first). For each segment:

1. If any constraint fails (or `entityContext` is not a valid map when constraints exist), move to the next segment.
2. If all constraints pass (or the segment has no constraints), run distribution and rollout, then stop. Later segments do not run.

A segment matches when its constraints match, even if rollout produces an empty `variantKey`.

A low rollout percent on a matched segment is a holdout. It does not fall through to later segments. Place narrow segments above catch-all segments.

For sticky assignment, send a stable `entityID`. If omitted, Flagr injects `randomly_generated_<int>` before bucketing (`pkg/handler/eval.go`), making the request non-sticky.

Bucketing uses CRC32 over flag ID salt + `entityID` across 1,000 buckets. See [Rollout and deterministic bucketing](flagr_overview.md#rollout-and-deterministic-bucketing). Source: `pkg/handler/eval.go` (`evalSegment`), `pkg/entity/distribution.go`.

## Recording gates {#recording-gates}

Recording is off by default. All three gates must be true to emit a record:

1. `FLAGR_RECORDER_ENABLED=true`
2. Recorder name is listed in `FLAGR_RECORDER_TYPE` (`kafka`, `kinesis`, `pubsub`, `datar`)
3. Per-flag `dataRecordsEnabled: true` (UI toggle or `PUT /api/v1/flags/{id}`)

Streaming recorders and Datar share these gates.

Datar counts evaluations only. It drops rows with `recordSource: "exposure"`.

When gates are off, valid `POST /exposures` requests still return HTTP `200` with `loggedCount: 0`.

> **Note:** `POST /exposures` increments `loggedCount` whenever `FLAGR_RECORDER_ENABLED=true` and `dataRecordsEnabled: true`, even if `FLAGR_RECORDER_TYPE` lists only `datar`. Use a streaming recorder (`kafka`, `kinesis`, `pubsub`) to store exposures.

Wire format and setup: [Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md). Defaults: `pkg/config/env.go`.

## Blank assignment vs stream rows {#blank-vs-stream}

An empty `variantKey` is a normal HTTP `200` result. With all [recording gates](#recording-gates) open:

| Evaluation outcome | `variantKey` | Stream row (`recordSource: "evaluation"`) |
|--------------------|--------------|-------------------------------------------|
| Flag missing | blank | No (early return before `logEvalResult`) |
| Flag `enabled: false` | blank | No |
| Flag has no segments | blank | No |
| No segment constraints match | blank | Yes (`segmentID: 0`) |
| Constraints match, rollout yields no variant | blank | Yes (`segmentID: 0`) |
| Variant assigned | set | Yes (`segmentID` set to matched segment) |

Exposure rows are independent of evaluation rows. See [Recording gates](#recording-gates) and [Exposure logging](flagr_exposure.md).

## Eval-only mode {#eval-only}

Drivers `json_file` and `json_http` automatically enable eval-only mode (`setupEvalOnlyMode` in `pkg/config/config.go`). This is the standard GitOps deployment mode.

You can also set `FLAGR_EVAL_ONLY_MODE=true` on SQL drivers, but JSON drivers are the normal path.

Registered endpoints in eval-only mode:

- `GET /api/v1/health` (returns `evalOnlyMode: true`)
- `POST` and `GET /api/v1/evaluation` (and `/batch`)
- `GET /api/v1/export/eval_cache/json`

CRUD routes are not registered. Read routes return generated `501` responses. Write requests (`POST`, `PUT`, `PATCH`, `DELETE`) under `/api/v1/flags` return HTTP `403` via `evalOnlyDeny` (`pkg/config/middleware.go`). Path matching uses `util.HasSafePrefix`.

Requests containing a `..` segment (`/api/v1/health/../flags`, `%2e%2e`, `%252e%252e`, `..\`) return HTTP `401` from `rejectDotDotPath` before auth whitelists or `evalOnlyDeny`. Extra slashes and `.` segments are cleaned by `util.HasSafePrefix`.

The UI stays active as a read-only browser:

- It reads `evalOnlyMode` from `GET /api/v1/health`.
- It loads flag data from `GET /api/v1/export/eval_cache/json` via `browser/flagr-ui/src/api/evalOnly.ts`.
- It shows a read-only banner, hides write controls and the History tab, and keeps the Debug Console enabled.
- Backend HTTP `403` enforces read-only mode. UI hiding is only for UX.

Unavailable in eval-only mode: CRUD APIs, `POST /exposures`, Datar APIs, SQLite export, and `flag_snapshot` short-circuiting. EvalCache re-fetches the JSON source on every poll interval. Do not set `FLAGR_RECORDER_TYPE=datar` in eval-only mode. Use `kafka`, `kinesis`, or `pubsub` if you record evaluations.

JSON format and workflow: [JSON flag source](flagr_json_flag_spec.md). Route setup: `pkg/handler/handler.go`.

## EvalCache freshness {#evalcache-freshness}

Evaluation reads only from the in-memory EvalCache.

- Poll interval: `FLAGR_EVALCACHE_REFRESHINTERVAL` (default `3s`)
- Fetch timeout: `FLAGR_EVALCACHE_REFRESHTIMEOUT` (default `59s`)

In database mode, every mutating API write creates a `flag_snapshot` row. EvalCache checks `MAX(flag_snapshot.id)` and skips reload when it has not changed. External tools can poll `GET /api/v1/flags/snapshots/max_id`.

In eval-only mode, there is no snapshot table. EvalCache fetches the JSON source on every poll interval.

After a flag update, `variantKey` can stay blank or stale until the next reload. Wait at least one refresh interval in automated tests. This repo's integration tests use `waitForEvalReady` to poll evaluation directly.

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
