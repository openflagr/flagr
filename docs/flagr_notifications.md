# Notifications

Flagr sends an asynchronous HTTP `POST` webhook when a flag or child entity changes. Delivery runs after the database transaction commits and does not block the API response.

Related invariants: [Behavioral contracts](flagr_behavioral_contracts.md).

## Tracked operations

| `operation` | Fires when |
|-------------|------------|
| `create` | A flag, segment, variant, constraint, or tag is created |
| `update` | A flag, enabled state, segment, variant, constraint, distribution, or tag is modified |
| `delete` | A flag is soft-deleted, or a segment, variant, constraint, or tag is deleted |
| `restore` | A soft-deleted flag is restored |

Duplicating a flag (`POST /api/v1/flags/{flagID}/duplicate`) emits `create` with `component_type: "flag"` for the new flag only. The source flag emits no notification.

Valid `component_type` values: `flag`, `segment`, `variant`, `constraint`, `distribution`, `tag`.

- Toggling enabled state sends `update` with `component_type: "flag"`.
- Reordering segments sends `update` with `component_type: "segment"`.
- Updating distributions sends `update` with `component_type: "distribution"`.

## Configuration

Webhooks are disabled by default.

| Variable | Default | Description |
|----------|---------|-------------|
| `FLAGR_NOTIFICATION_WEBHOOK_ENABLED` | `false` | Enables webhook notifications. |
| `FLAGR_NOTIFICATION_WEBHOOK_URL` | `""` | Destination URL for `POST` requests. |
| `FLAGR_NOTIFICATION_WEBHOOK_HEADERS` | `""` | Comma-separated headers (for example, `Authorization: Bearer token, X-Custom: value`). |
| `FLAGR_NOTIFICATION_TIMEOUT` | `10s` | Total context timeout across the request and all retries. |
| `FLAGR_NOTIFICATION_DETAILED_DIFF_ENABLED` | `false` | Includes `pre_value`, `post_value`, and `diff` in the payload. |
| `FLAGR_NOTIFICATION_MAX_RETRIES` | `3` | Max retry attempts for HTTP `5xx` and transport errors (`0` disables retries). |
| `FLAGR_NOTIFICATION_RETRY_BASE` | `1s` | Initial retry delay. |
| `FLAGR_NOTIFICATION_RETRY_MAX` | `10s` | Cap on exponential delay before jitter (up to +50% jitter added). |

## Delivery behavior

Delivery is best-effort. A process crash before delivery drops the event (at-most-once). Retries on HTTP `5xx` or timeouts can deliver duplicates (at-least-once). Make your receiver idempotent (for example, deduplicate on `flag_id`, `operation`, `component_id`, and `timestamp`).

- **Asynchronous:** Runs in a background goroutine. Errors are logged and do not fail the API call.
- **Concurrency:** A semaphore limits in-flight deliveries to `100`.
- **Retries:** Retries HTTP `5xx` responses and transport errors up to `MAX_RETRIES` times. Delay is `min(2*prevDelay, RETRY_MAX)` plus random jitter up to `50%`. HTTP `4xx` responses are final (no retry).
- **Missing URL:** If enabled without `FLAGR_NOTIFICATION_WEBHOOK_URL`, Flagr logs a startup warning and drops notifications.

## Metrics

Every delivery attempt increments Statsd counter `notification.sent` with tags:

- `provider` (for example, `webhook`)
- `operation` (`create`, `update`, `delete`, `restore`)
- `status` (`success`, `failure`)

## Payload

```json
{
  "operation": "update",
  "flag_id": 123,
  "flag_key": "my-feature-flag",
  "component_type": "segment",
  "component_id": 7,
  "component_key": "power-users",
  "pre_value": "...",
  "post_value": "...",
  "diff": "--- Previous\n+++ Current\n@@ ...",
  "user": "admin@example.com",
  "timestamp": "2026-04-26T18:51:03Z"
}
```

| Field | Type | Description |
|-------|------|-------------|
| `operation` | string | `create`, `update`, `delete`, or `restore` |
| `flag_id` | uint | Parent flag ID |
| `flag_key` | string | Parent flag key |
| `component_type` | string | `flag`, `segment`, `variant`, `constraint`, `distribution`, or `tag` (`omitempty`) |
| `component_id` | uint | Changed component ID (`omitempty`) |
| `component_key` | string | Changed component key or tag value (`omitempty`) |
| `pre_value` | string | Previous snapshot JSON (`omitempty`, requires `FLAGR_NOTIFICATION_DETAILED_DIFF_ENABLED=true`) |
| `post_value` | string | Current snapshot JSON (`omitempty`, requires `FLAGR_NOTIFICATION_DETAILED_DIFF_ENABLED=true`) |
| `diff` | string | Unified diff of snapshots (`omitempty`, requires `FLAGR_NOTIFICATION_DETAILED_DIFF_ENABLED=true`) |
| `user` | string | Actor identity (`omitempty`) |
| `timestamp` | string | UTC RFC 3339 timestamp |
