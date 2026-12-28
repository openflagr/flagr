# JSON flag source

Serve flags from a JSON file or HTTP URL instead of a database. Drivers `json_file` and `json_http` automatically enable [eval-only mode](flagr_behavioral_contracts.md#eval-only).

In eval-only mode:

- **Benefits:** PR review for flag changes, instant rollback via `git revert`, zero database infrastructure.
- **Trade-offs:** No UI writes (writes under `/api/v1/flags` return HTTP `403`), no `POST /exposures`, no Datar APIs, and full JSON refetch every poll interval. Do not set `FLAGR_RECORDER_TYPE=datar`. Use `kafka`, `kinesis`, or `pubsub` if you record evaluations.
- **Read-only UI:** The UI stays active using `GET /api/v1/export/eval_cache/json` with the Debug Console enabled.

## Quick start

Minimal valid file:

```json
{ "Flags": [] }
```

Start Flagr with a local JSON file:

```sh
export FLAGR_DB_DBDRIVER=json_file
export FLAGR_DB_DBCONNECTIONSTR=/path/to/flags.json
./flagr
```

To migrate from an existing DB-backed instance, export the current cache:

```sh
curl http://localhost:18000/api/v1/export/eval_cache/json -o flags.json
git add flags.json && git commit -m "update flags"
export FLAGR_DB_DBDRIVER=json_file   # or json_http
export FLAGR_DB_DBCONNECTIONSTR=/path/to/flags.json
```

EvalCache re-fetches the JSON source every `FLAGR_EVALCACHE_REFRESHINTERVAL` (default `3s`). No restart is needed. See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).

## Validation (`flagr-validate`)

Validation errors block reload. Warnings log and still load. Run `flagr-validate` in CI to check files before merge:

```sh
go build -o flagr-validate ./cmd/flagr-validate/
./flagr-validate flags.json
```

`ValidateFlags()` checks:

- JSON syntax and required fields
- Duplicate flag keys and variant keys
- Valid attachment JSON
- Distribution sums (must equal `100` when a segment has at least one distribution)
- Distribution variant references
- Constraint operators and expressions
- Percent ranges (`0-100`)

Exit codes: `0` valid (warnings allowed), `1` errors found, `2` usage error.

Example GitHub Actions step:

```yaml
- name: Validate flags.json
  run: |
    go run ./cmd/flagr-validate flags.json
```

> **Note:** `ValidateFlags` does not enforce non-empty `Tag.Value` or uniqueness of explicit numeric IDs.

## GitOps with GitHub

Workflow: edit JSON in Git, review in a PR, validate in CI with `flagr-validate`, and serve via `json_http`. Roll back with `git revert`.

1. Create a fine-grained GitHub PAT with **Contents: read** permission on the config repo.
2. Point Flagr at the raw file URL (PAT as HTTP Basic username, empty password):

```sh
export FLAGR_DB_DBDRIVER=json_http
export FLAGR_DB_DBCONNECTIONSTR="https://<PAT>@raw.githubusercontent.com/<owner>/<repo>/<ref>/flags.json"
```

Example:

```sh
export FLAGR_DB_DBCONNECTIONSTR="https://github_pat_xxxx@raw.githubusercontent.com/myorg/flagr-config/main/flags.json"
```

Store tokens with narrow read-only scope. Set `chmod 600` on shared env files and rotate tokens regularly.

## Read from another Flagr server

`json_http` can also read the export endpoint of a private Flagr server. The result is a read-only server that follows the private server. Add `?tags=<tag>` to the URL to copy only some flags. Use this pattern for public apps: [Public evaluator](flagr_self_host.md#public-evaluator).

## JSON format

Root object:

```json
{
  "Flags": [ ... ]
}
```

### Optional IDs and `VariantKey`

Leave entity IDs (`flag`, `variant`, `segment`, `constraint`, `distribution`, `tag`) omitted or `0`. Flagr assigns unique sequential IDs on load using global counters per type.

Distributions can reference variants with `VariantKey` instead of `VariantID`. The loader resolves `VariantKey` to the assigned `VariantID`.

> **Note:** The CRUD API sets `SegmentDefaultRank` (`999`) for new segments. The JSON loader does not. Omitted `Rank` stays `0` in JSON.

### Flag

```json
{
  "Key": "my-feature",
  "Description": "Controls the new dashboard rollout",
  "Enabled": true,
  "Segments": [ ... ],
  "Variants": [ ... ],
  "Tags": [ ... ],
  "Notes": "Optional markdown notes",
  "DataRecordsEnabled": true,
  "EntityType": "user",
  "Hash": "sha256"
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Key` | string | yes | Unique flag key |
| `Description` | string | no | Flag description |
| `Enabled` | bool | no | Active flag switch |
| `Segments` | array | no | Audience segments |
| `Variants` | array | no | Possible outcomes |
| `Tags` | array | no | Labels for filtering |
| `Notes` | string | no | Markdown notes (UI renders KaTeX) |
| `DataRecordsEnabled` | bool | no | Emit evaluations to streaming recorders when `FLAGR_RECORDER_ENABLED=true` |
| `EntityType` | string | no | Overrides `entityType` in evaluation responses and logs |
| `Hash` | string | no | [Assignment hash](flagr_behavioral_contracts.md#flag-hash): `sha256` (recommended for new flags) or `crc32` (default). Changing it reassigns entities |

### Variant

```json
{
  "Key": "control",
  "Attachment": { "color": "blue" }
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Key` | string | yes | Unique variant key within the flag |
| `Attachment` | object | no | Arbitrary JSON config returned as `variantAttachment` |

### Segment

Lower `Rank` evaluates first. Evaluation stops at the first matching segment even if rollout returns blank. See [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation).

```json
{
  "Description": "All US users",
  "Rank": 0,
  "RolloutPercent": 100,
  "Constraints": [ ... ],
  "Distributions": [ ... ]
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Description` | string | no | Segment description |
| `Rank` | uint | no | Evaluation priority (lower runs first). Defaults to `0` in JSON. |
| `RolloutPercent` | uint | no | Rollout percent (`0-100`) |
| `Constraints` | array | no | Conditions joined by `AND` |
| `Distributions` | array | no | Variant split |

### Constraint

`Value` is a JSON-encoded string. Escape quotes around string literals.

```json
{
  "Property": "country",
  "Operator": "EQ",
  "Value": "\"US\""
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Property` | string | yes | Context property path (for example, `"country"`, `"user.age"`) |
| `Operator` | string | yes | One of the 12 operators below |
| `Value` | string | yes | JSON-encoded value |

Supported operators:

| Operator | Meaning | Example `Value` |
|----------|---------|-----------------|
| `EQ` | Equal | `"\"US\""` |
| `NEQ` | Not equal | `"\"US\""` |
| `LT` | Less than | `"25"` |
| `LTE` | Less than or equal | `"25"` |
| `GT` | Greater than | `"18"` |
| `GTE` | Greater than or equal | `"18"` |
| `EREG` | Regex match | `"\"^US.*\""` |
| `NEREG` | Regex does not match | `"\"^US.*\""` |
| `IN` | In list | `"[\"US\", \"CA\", \"UK\"]"` |
| `NOTIN` | Not in list | `"[\"US\", \"CA\", \"UK\"]"` |
| `CONTAINS` | Contains | `"\"california\""` |
| `NOTCONTAINS` | Does not contain | `"\"california\""` |

### Distribution

Set either `VariantKey` or `VariantID` (not neither). `Percent` values in a segment must sum to `100` when at least one distribution exists. Zero distributions emits a warning.

```json
{
  "VariantKey": "control",
  "Percent": 50
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `VariantKey` | string | yes* | Target variant key |
| `VariantID` | uint | yes* | Target variant ID |
| `Percent` | uint | yes | Traffic share (`0-100`). Must sum to `100` per segment. |

\* Provide either `VariantKey` or `VariantID`.

### Tag

```json
{
  "Value": "frontend"
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Value` | string | yes* | Tag value |

\* Declared required by the schema, but `ValidateFlags` allows an empty value.

## Complete example

```json
{
  "Flags": [
    {
      "Key": "new-dashboard",
      "Description": "Controls the new dashboard rollout",
      "Enabled": true,
      "EntityType": "user",
      "DataRecordsEnabled": false,
      "Notes": "Rolling out new dashboard to 50% of users",
      "Tags": [
        { "Value": "frontend" },
        { "Value": "experiment" }
      ],
      "Variants": [
        {
          "Key": "control",
          "Attachment": { "color": "blue", "layout": "classic" }
        },
        {
          "Key": "treatment",
          "Attachment": { "color": "green", "layout": "modern" }
        }
      ],
      "Segments": [
        {
          "Description": "All users",
          "Rank": 0,
          "RolloutPercent": 100,
          "Constraints": [],
          "Distributions": [
            { "VariantKey": "control", "Percent": 50 },
            { "VariantKey": "treatment", "Percent": 50 }
          ]
        }
      ]
    },
    {
      "Key": "maintenance-mode",
      "Description": "Enables maintenance mode for the API",
      "Enabled": false,
      "EntityType": "request",
      "DataRecordsEnabled": true,
      "Tags": [
        { "Value": "ops" }
      ],
      "Variants": [
        { "Key": "off", "Attachment": {} },
        {
          "Key": "on",
          "Attachment": { "message": "System maintenance in progress", "retryAfter": 300 }
        }
      ],
      "Segments": [
        {
          "Description": "Beta users get maintenance mode early",
          "Rank": 0,
          "RolloutPercent": 100,
          "Constraints": [
            { "Property": "tier", "Operator": "EQ", "Value": "\"beta\"" }
          ],
          "Distributions": [
            { "VariantKey": "on", "Percent": 100 }
          ]
        },
        {
          "Description": "All other users",
          "Rank": 1,
          "RolloutPercent": 100,
          "Constraints": [],
          "Distributions": [
            { "VariantKey": "off", "Percent": 100 }
          ]
        }
      ]
    }
  ]
}
```
