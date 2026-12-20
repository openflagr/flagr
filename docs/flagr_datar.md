# Datar aggregate analytics

Datar is an optional in-process recorder that counts evaluations by flag, variant, segment, and UTC hour. It flushes counts to the `datar_hourly_events` table and serves two REST endpoints.

## When to use

Use Datar for evaluation volume and segment breakdowns without operating Kafka or a warehouse. Prometheus does not label by `segment_id` due to cardinality.

Do not use Datar for exposure-based A/B tests. It drops `recordSource: "exposure"` rows. Use [Exposure logging](flagr_exposure.md) and a streaming recorder ([Data recorders & A/B analysis](flagr_eval_exposure_pipeline.md)) instead.

Datar is unavailable in [eval-only mode](flagr_behavioral_contracts.md#eval-only).

## Enable Datar

```bash
export FLAGR_RECORDER_ENABLED=true
export FLAGR_RECORDER_TYPE=kafka,datar
export FLAGR_RECORDER_DATAR_FLUSH_INTERVAL=60s    # default
```

GORM auto-migrate creates `datar_hourly_events` on startup.

## Recording gates

Datar uses the same three gates as streaming recorders ([Recording gates](flagr_behavioral_contracts.md#recording-gates)), except it counts evaluations only.

Enable `dataRecordsEnabled: true` per flag via the UI or `PUT /api/v1/flags/{id}`. Wait for EvalCache reload (default `3s`) before expecting counts. See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).

## Endpoints

Routes are registered only when `FLAGR_RECORDER_ENABLED=true`, `datar` is in `FLAGR_RECORDER_TYPE`, and eval-only mode is off. Handlers return HTTP `503` if the engine is `nil`.

Time filters use the half-open UTC interval `[from, to)` (`bucket_hour >= from AND bucket_hour < to`).

### `GET /api/v1/datar/summary`

Returns flags with evaluation traffic in the time window. Flags with zero traffic are excluded.

| Param | Type | Default | Description |
|-------|------|---------|-------------|
| `from` | RFC 3339 | 7 days ago (UTC) | Start of window (inclusive) |
| `to` | RFC 3339 | now (UTC) | End of window (exclusive) |
| `limit` | int | `100` | Max results |
| `offset` | int | `0` | Result offset |

Response:

```json
{
  "flags": [
    {
      "flagID": 1,
      "flagKey": "my-feature",
      "enabled": true,
      "description": "Controls feature X",
      "totalEvalCount": 45283,
      "lastEvaluatedAt": "2026-05-22T14:30:00Z"
    }
  ]
}
```

### `GET /api/v1/datar/flags/{flagID}/summary`

Returns evaluation counts for one flag grouped by variant, segment, and UTC day. Variant and segment arrays sort descending by count. Day array sorts ascending by date.

| Param | Type | Default | Description |
|-------|------|---------|-------------|
| `from` | RFC 3339 | 7 days ago (UTC) | Start of window (inclusive) |
| `to` | RFC 3339 | now (UTC) | End of window (exclusive) |

Response:

```json
{
  "flagID": 1,
  "trafficByVariant": [
    { "variantID": 1, "count": 30188 },
    { "variantID": 2, "count": 15095 }
  ],
  "trafficBySegment": [
    { "segmentID": 10, "count": 30188 },
    { "segmentID": 20, "count": 15095 }
  ],
  "trafficByDay": [
    { "date": "2026-05-21", "count": 22100 },
    { "date": "2026-05-22", "count": 23183 }
  ]
}
```

> **Note:** `trafficBySegment` excludes rows where `segment_id = 0`. Those rows still count in `trafficByVariant` and `trafficByDay`.

## Data model

Datar stores no entity IDs and no event payloads. Each evaluation increments an in-memory `sync.Map` counter keyed by `(flag_id, variant_id, segment_id, bucket_hour)` where `bucket_hour` is `time.Now().UTC().Truncate(time.Hour)`.

Table `datar_hourly_events` has a unique composite index on `(flag_id, bucket_hour, variant_id, segment_id)` so concurrent instances perform additive UPSERTs.

## Resource usage

Measured with `go test -bench=. -benchmem -run=^$ ./pkg/datar/...` (`pkg/datar/engine_bench_test.go`, `go1.27.0`, `windows/amd64`, AMD Ryzen 5 7500F):

| Benchmark | Time | Bytes allocated | Allocations |
|-----------|------|-----------------|-------------|
| `BenchmarkRecord_ExistingKey` | `61.06 ns/op` | `52 B/op` | `2 allocs/op` |
| `BenchmarkRecord_KeySpace` (10,000 keys) | `76.98 ns/op` | `52 B/op` | `2 allocs/op` |
| `BenchmarkRecord_NewKeys` | `380.2 ns/op` | `157 B/op` | `3 allocs/op` |

`Record` allocates on every call because `sync.Map.LoadOrStore(key, new(int32))` boxes `FlushKey` and allocates a new counter pointer before lookup.

- **DB writes:** One batch transaction per flush interval (default `60s`).
- **Storage:** Up to 720 rows per 30-day month for each active `(flag, variant, segment)` tuple (hourly UTC buckets, no automatic retention).

Re-run the benchmark on your target hardware for capacity planning.

## Limitations

- **Hard-crash data loss:** Counts stay in memory until flush. Graceful shutdown flushes remaining counts. Each flush retries up to 3 times. A hard crash can lose up to one flush interval.
- **No retention policy:** Delete old rows on a schedule (for example, `DELETE FROM datar_hourly_events WHERE bucket_hour < '2026-01-01 00:00:00'`).
- **No unique entity counts:** Every evaluation increments the counter.
- **Evaluations only:** Exposure rows are ignored.
