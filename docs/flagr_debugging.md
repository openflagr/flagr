# Debug console

Use the **Debug Console** on any flag page to see why an evaluation returned a specific variant or no variant.

The console sends `enableDebug: true` and shows `evalDebugLog`. It uses `POST /evaluation` and `POST /evaluation/batch` only (not `GET`). It works in [eval-only mode](flagr_behavioral_contracts.md#eval-only).

Requirements:

- Server: `FLAGR_EVAL_DEBUG_ENABLED=true` (default in `pkg/config/env.go`)
- Request: `enableDebug: true`

Set `FLAGR_EVAL_DEBUG_ENABLED=false` in production if you do not want segment traces returned to clients.

![Debug Console](/images/demo_debugging_console.png)

## Reading `segmentDebugLogs`

Each entry in `evalDebugLog.segmentDebugLogs` contains `segmentID` and `msg`:

- **On mismatch:** the compiled boolean constraint expression and the evaluated `entityContext`.
- **On match:** the variant and rollout buckets, distribution array, and rollout decision.

Example mismatch and match entries:

```json
"evalDebugLog": {
  "msg": "",
  "segmentDebugLogs": [
    {
      "segmentID": 1,
      "msg": "constraint not match. constraint: ({state} == \"CA\"), entity_context: map[state:NY]."
    },
    {
      "segmentID": 2,
      "msg": "matched all constraints. rollout yes. {VariantBucket:342 RolloutBucket:128 DistributionArray:{Hash:sha256 VariantIDs:[1 2] PercentsAccumulated:[500 1000]} VariantID:1 RolloutPercent:100}"
    }
  ]
}
```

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

Inspect these response fields:

- `variantID` and `variantKey`: assigned variant, or empty if unassigned.
- `evalDebugLog.msg`: reason for an early return (flag not found, disabled, or no segments).
- `evalDebugLog.segmentDebugLogs`: per-segment trace.
- `evalContext`: final context after [built-in context injection](flagr_injected_context.md).

## Batch evaluation

Use **Batch Evaluation** (`POST /api/v1/evaluation/batch`) to regression-test multiple entities against one or more flags:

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

## Common issues

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| `segmentDebugLogs` is empty | `enableDebug` is `false` or `FLAGR_EVAL_DEBUG_ENABLED=false` | Set both to `true` |
| `evalDebugLog.msg` says `flagID ... is not enabled` | Flag toggle is off | Enable the flag and wait for cache reload |
| Blank variant right after editing a flag | EvalCache has not reloaded yet | Wait `FLAGR_EVALCACHE_REFRESHINTERVAL` (default `3s`) |
| Constraint fails on a number | JSON type mismatch (for example, `"30"` vs `30`) | Compare `entity_context` in `msg` with the constraint type |
| Entity misses a catch-all segment | A higher-priority segment matched constraints and failed rollout | Check earlier entries in `segmentDebugLogs` and segment ranks |
| `@http_*` key missing in `evalContext` | Injection is off or header is not allowlisted | Verify `FLAGR_INJECTED_CONTEXT_*` and restart Flagr |
