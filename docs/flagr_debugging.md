# Debug console

Use the **Debug Console** on each flag page to see why an evaluation returned a specific variant or no variant.

The console sends `enableDebug: true` and displays `evalDebugLog`. It uses `POST /evaluation` and `POST /evaluation/batch` only (not `GET`). It works in [eval-only mode](flagr_behavioral_contracts.md#eval-only).

Requirements:

- Server: `FLAGR_EVAL_DEBUG_ENABLED=true` (default in `pkg/config/env.go`)
- Request: `enableDebug: true`

Set `FLAGR_EVAL_DEBUG_ENABLED=false` in production if you do not want debug traces returned to clients.

![Debug Console](/images/demo_debugging_console.png)

## Reading `segmentDebugLogs`

Each entry in `evalDebugLog.segmentDebugLogs` contains `segmentID` and `msg`:

- On mismatch: the compiled boolean constraint expression and the evaluated `entityContext`.
- On match: the bucket number, distribution array, and rollout decision.

Read entries in segment rank order. Evaluation stops at the first segment whose constraints match, even if rollout produces no variant. See [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).

> **Note:** `segmentDebugLogs` is a flat list of `{ segmentID, msg }` entries, not a per-constraint tree.

## Single evaluation

Paste your production request body into the **Evaluation** panel (`POST /api/v1/evaluation`):

```json
{
  "entityID": "a1234",
  "entityType": "report",
  "entityContext": { "state": "CA" },
  "enableDebug": true,
  "flagID": 1
}
```

Check these fields in the response:

- `variantID` and `variantKey`: assigned variant, or empty if unassigned.
- `evalDebugLog.msg`: reason for an early return (flag not found, disabled, or no segments).
- `evalDebugLog.segmentDebugLogs`: per-segment trace.
- `evalContext`: final context after [built-in context injection](flagr_injected_context.md).

On mismatch, compare the compiled expression in `msg` with `evalContext` to spot typos, missing keys, or type mismatches (for example, `"30"` vs `30`).

## Batch evaluation

Use **Batch Evaluation** (`POST /api/v1/evaluation/batch`) to test multiple entities against one or more flags:

```json
{
  "entities": [
    { "entityID": "a1234", "entityType": "report", "entityContext": { "state": "CA" } },
    { "entityID": "a5678", "entityType": "report", "entityContext": { "state": "NY" } }
  ],
  "enableDebug": true,
  "flagIDs": [1]
}
```

## Tips

- Set `enableDebug: true` on every debug request. Without it, Flagr omits `segmentDebugLogs`.
- Use either `flagID` or `flagKey`. The console pre-fills both.
- After editing a flag, wait for EvalCache reload (default `3s`). See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).
