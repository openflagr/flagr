# Data recorders & A/B analysis

Flagr emits evaluation and exposure events in one JSON wire format to Kafka, Kinesis, Pub/Sub, or Datar. Your data pipeline consumes the events and runs statistical analysis.

## Choosing an analytics option

| Need | Best option | Infrastructure required |
|------|-------------|-------------------------|
| Quick eval counts and segment totals | [Datar](flagr_datar.md) (`FLAGR_RECORDER_TYPE=datar`) | Existing Flagr SQL DB only |
| Assignment volume and debugging gaps | Streaming recorder (`recordSource: "evaluation"`) | Kafka, Kinesis, or Pub/Sub |
| Accurate A/B conversion experiments | Streaming recorder + `POST /exposures` (`recordSource: "exposure"`) | Broker + data warehouse |

| Topic | Document |
|-------|----------|
| Eval vs exposure rules | [Behavioral contracts](flagr_behavioral_contracts.md#eval-vs-exposure) |
| Segment stop rules | [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation) |
| Blank assignment vs stream row | [Blank vs stream](flagr_behavioral_contracts.md#blank-vs-stream) |
| HTTP integration examples | [Integration guide](integration.md) |
| Exposure API details | [Exposure logging](flagr_exposure.md) |
| In-process eval counts | [Datar analytics](flagr_datar.md) |
| Recorder env vars | [Environment variables](flagr_env.md#data-record-destinations) |

## Event lifecycle

1. Your app calls `POST /evaluation`. Flagr reads EvalCache and returns `variantKey` and `flagSnapshotID`.
2. Your app renders the variant only when `variantKey` is non-empty.
3. Your app calls `POST /exposures` after the user sees the surface. Flagr checks the flag exists (disabled flags are allowed) and resolves any supplied variant. It does not re-run constraints.
4. Flagr calls `AsyncRecord` and fans out to every recorder in `FLAGR_RECORDER_TYPE`. Slow sinks do not block evaluation.
5. Your consumer reads `recordSource` (`"evaluation"` or `"exposure"`), writes exposures to your warehouse, and joins them to outcome events.

```mermaid
sequenceDiagram
  participant App
  participant Flagr
  participant Stream as Kafka / Kinesis / Pub/Sub
  participant WH as Your warehouse

  App->>Flagr: POST /evaluation
  Flagr-->>App: variantKey, flagSnapshotID
  Note over Flagr: async: recordSource "evaluation"
  App->>App: render the experiment
  App->>Flagr: POST /exposures
  Note over Flagr: async: recordSource "exposure"
  Flagr->>Stream: same wire shape
  Stream->>WH: consumer splits on recordSource
```

## What gets recorded

Records emit only when all three [recording gates](flagr_behavioral_contracts.md#recording-gates) pass.

| Event | `recordSource` | Recorded? | Notes |
|-------|----------------|-----------|-------|
| Eval: flag missing, disabled, or no segments | none | No | Early return before `logEvalResult` |
| Eval: no segment matched | `evaluation` | Yes | `segmentID` is `0` |
| Eval: matched segment, rollout miss | `evaluation` | Yes | `segmentID` is `0`. Later segments do not run. |
| Eval: variant assigned | `evaluation` | Yes | `segmentID` is the matched segment ID |
| Exposure: valid row, gates on | `exposure` | Yes | `segmentID` is always `0` |
| Exposure: valid row, gates off | none | No | HTTP `200` with `loggedCount: 0` |
| Exposure: invalid row | none | No | Row error returned in `errors[]` |

Datar drops `exposure` rows and counts evaluations only. `POST /exposures` still increments `loggedCount` when `FLAGR_RECORDER_ENABLED=true` and `dataRecordsEnabled: true`.

After toggling `dataRecordsEnabled`, wait for EvalCache reload (default `3s`). See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).

## Wire format

Each message wraps an `evalResult`. Set `FLAGR_RECORDER_FRAME_OUTPUT_MODE` to choose the wrapper format.

`payload_string` (default) serializes `evalResult` as a JSON string:

```json
{
  "payload": "{\"evalContext\":{\"entityID\":\"user-123\",...},\"recordSource\":\"evaluation\",...}",
  "encrypted": false
}
```

`payload_raw_json` embeds `evalResult` as a JSON object (no `encrypted` field):

```json
{
  "payload": {
    "evalContext": { "entityID": "user-123", "entityType": "user", "entityContext": { "country": "US" } },
    "flagID": 1,
    "flagKey": "checkout-button",
    "flagSnapshotID": 42,
    "segmentID": 10,
    "variantID": 2,
    "variantKey": "treatment",
    "timestamp": "2026-06-25T12:00:00Z",
    "recordSource": "evaluation"
  }
}
```

**Kafka encryption:** Set `FLAGR_RECORDER_KAFKA_ENCRYPTED=true` and `FLAGR_RECORDER_KAFKA_ENCRYPTION_KEY`. In `payload_string` mode, Flagr encrypts `payload` with simplebox (base64 output) and sets `encrypted: true`. Encryption is ignored in `payload_raw_json` mode. Kinesis and Pub/Sub do not implement encryption.

**Partition key:** `evalContext.entityID` (used by Kafka and Kinesis). Pub/Sub publishes the same JSON bytes without a partition key.

### Fields for analytics

| Field | Evaluation | Exposure |
|-------|------------|----------|
| `recordSource` | `"evaluation"` | `"exposure"` |
| `evalContext.entityID` | From request | From request |
| `evalContext.entityType` | Flag `entityType` if set, else request | Flag `entityType` if set, else request |
| `evalContext.entityContext` | Constraint input | Client context (not re-validated) |
| `flagID` / `flagKey` | Flag identifier | Flag identifier |
| `flagSnapshotID` | Current snapshot ID | From client (pass through from eval) |
| `segmentID` | Matched segment ID, or `0` | Always `0` |
| `variantID` / `variantKey` | Assigned variant, if any | Optional. Validated against cache if set. |
| `timestamp` | UTC RFC 3339 | Client timestamp or server UTC now |

Exposure payload example:

```json
{
  "payload": {
    "evalContext": {
      "entityID": "user-123",
      "entityType": "user",
      "entityContext": { "country": "US", "page": "/checkout" }
    },
    "flagID": 1,
    "flagKey": "checkout-button",
    "flagSnapshotID": 42,
    "segmentID": 0,
    "variantID": 2,
    "variantKey": "treatment",
    "timestamp": "2026-06-25T12:05:00Z",
    "recordSource": "exposure"
  }
}
```

## Configure recorders

`FLAGR_RECORDER_TYPE` accepts a comma-separated list. `AsyncRecord` sends every record to all listed recorders.

| Recorder | `FLAGR_RECORDER_TYPE` | Events recorded | Typical use |
|----------|-----------------------|-----------------|-------------|
| Kafka | `kafka` | Evaluation and exposure | Streaming to warehouse |
| Kinesis | `kinesis` | Evaluation and exposure | AWS stacks |
| Pub/Sub | `pubsub` | Evaluation and exposure | GCP stacks |
| Datar | `datar` | Evaluation only | In-process counts with no pipeline |

### Kafka

```bash
export FLAGR_RECORDER_ENABLED=true
export FLAGR_RECORDER_TYPE=kafka
export FLAGR_RECORDER_KAFKA_BROKERS=kafka1:9092,kafka2:9092
export FLAGR_RECORDER_KAFKA_TOPIC=flagr-records
export FLAGR_RECORDER_KAFKA_PARTITION_KEY_ENABLED=true   # default
```

Enable recording per flag:

```bash
curl -X PUT "http://flagr:18000/api/v1/flags/1" \
  -H 'Content-Type: application/json' \
  -d '{"dataRecordsEnabled": true}'
```

### Kafka + Datar

```bash
export FLAGR_RECORDER_TYPE=kafka,datar
export FLAGR_RECORDER_DATAR_FLUSH_INTERVAL=60s
```

Kafka receives evaluations and exposures. `GET /api/v1/datar/flags/{flagID}/summary` serves evaluation counts only.

### Kinesis

```bash
export FLAGR_RECORDER_ENABLED=true
export FLAGR_RECORDER_TYPE=kinesis
export FLAGR_RECORDER_KINESIS_STREAM_NAME=flagr-records
```

### Pub/Sub

```bash
export FLAGR_RECORDER_ENABLED=true
export FLAGR_RECORDER_TYPE=pubsub
export FLAGR_RECORDER_PUBSUB_PROJECT_ID=my-project
export FLAGR_RECORDER_PUBSUB_TOPIC_NAME=flagr-records
```

Set `FLAGR_RECORDER_PUBSUB_KEYFILE` for a service account key file. Otherwise Flagr uses Application Default Credentials.

See [Environment variables](flagr_env.md#data-record-destinations) for TLS, SASL, and batching options.

## Example consumer (Python)

Kinesis and Pub/Sub emit the same JSON frame. Parse `payload` and branch on `recordSource`:

```python
#!/usr/bin/env python3
"""Minimal Flagr consumer: split evaluation vs exposure."""
import json
import sys
from kafka import KafkaConsumer

TOPIC = "flagr-records"
BOOTSTRAP = ["localhost:9092"]


def parse_record(message_value: bytes) -> dict | None:
    outer = json.loads(message_value)
    payload = outer.get("payload")
    if isinstance(payload, str):
        return json.loads(payload)
    if isinstance(payload, dict):
        return payload
    return None


def main():
    consumer = KafkaConsumer(
        TOPIC,
        bootstrap_servers=BOOTSTRAP,
        auto_offset_reset="earliest",
        group_id="flagr-example-consumer",
    )
    for msg in consumer:
        record = parse_record(msg.value)
        if not record:
            continue
        source = record.get("recordSource") or "evaluation"
        ctx = record.get("evalContext") or {}
        entity_id = ctx.get("entityID")
        if source == "exposure":
            print("EXPOSURE", entity_id, record.get("flagKey"),
                  record.get("variantKey"), record.get("flagSnapshotID"), file=sys.stderr)
        elif source == "evaluation":
            print("EVAL", entity_id, record.get("flagKey"),
                  "segment=", record.get("segmentID"), file=sys.stderr)


if __name__ == "__main__":
    main()
```

## Warehouse SQL for A/B analysis

Join exposure rows to outcome events in your warehouse.

```mermaid
flowchart LR
  A[POST /evaluation] --> B[Render]
  B --> C[POST /exposures]
  C --> D[Stream]
  E[App outcomes] --> F[Warehouse]
  D --> F
  F --> G[Metrics per variant]
```

Exposure counts by variant:

```sql
SELECT variant_key, COUNT(DISTINCT entity_id) AS exposed_users
FROM fact_exposure
WHERE flag_key = 'checkout-button'
  AND event_date BETWEEN '2026-06-01' AND '2026-06-30'
GROUP BY variant_key;
```

An entity that saw more than one variant counts in each of them here, so the rows can add up to more than the number of exposed entities.

Conversion rate, counting each entity once under the first variant it saw:

```sql
WITH exposures AS (
  SELECT
    entity_id,
    variant_key,
    exposed_at,
    ROW_NUMBER() OVER (PARTITION BY entity_id ORDER BY exposed_at, variant_key) AS exposure_rank,
    MIN(variant_key) OVER (PARTITION BY entity_id) AS min_variant_key,
    MAX(variant_key) OVER (PARTITION BY entity_id) AS max_variant_key
  FROM fact_exposure
  WHERE flag_key = 'checkout-button'
    AND variant_key <> ''
),
first_exposure AS (
  SELECT
    entity_id,
    variant_key,
    exposed_at AS first_exposed_at,
    CASE WHEN min_variant_key <> max_variant_key THEN entity_id END AS switched_entity_id
  FROM exposures
  WHERE exposure_rank = 1
)
SELECT
  e.variant_key,
  COUNT(DISTINCT e.entity_id) AS exposed,
  COUNT(DISTINCT e.switched_entity_id) AS switched,
  COUNT(DISTINCT p.user_id) AS converted,
  COUNT(DISTINCT p.user_id) * 1.0 / NULLIF(COUNT(DISTINCT e.entity_id), 0) AS conversion_rate
FROM first_exposure e
LEFT JOIN fact_purchases p
  ON p.user_id = e.entity_id
  AND p.converted_at >= e.first_exposed_at
  AND p.converted_at < e.first_exposed_at + INTERVAL '7 days'
GROUP BY e.variant_key;
```

`switched` counts the entities that later saw a different variant. If it is more than a small share of `exposed`, find the cause before you trust the result. For example, a change to distribution percentages or variant order [can reassign users](flagr_overview.md#rollout-and-deterministic-bucketing).

Use `flagSnapshotID` to associate impressions with the flag version active at render time. Use `recordSource: "evaluation"` rows for volume monitoring and finding assigned-but-never-exposed gaps.

## Troubleshooting

| Symptom | Action |
|---------|--------|
| No records in stream | Check `FLAGR_RECORDER_ENABLED`, `FLAGR_RECORDER_TYPE`, sink config, and per-flag `dataRecordsEnabled` |
| Eval works, no eval rows | Flag is missing, disabled, or has no segments |
| Eval rows appear, no exposure rows | Confirm the client calls `POST /exposures` |
| Exposures in stream, missing in Datar | Expected. Datar counts evaluations only. |
| Duplicate exposures | Dedupe per view/session on the client and use `COUNT(DISTINCT entity_id)` in SQL |
| GDPR deletion | `evalContext.entityID` is stored in every frame. Handle deletion in your retention pipeline. |
