---
title: Self-hosting Flagr
---

# Self-hosting Flagr

Run Flagr with the official Docker image and environment variables. No config file is used.

- Full variable list: [Environment variables](flagr_env.md) (source of truth: `pkg/config/env.go`)
- API base path: `/api/v1` (prepend `FLAGR_WEB_PREFIX` if set)

## Container image

Image: `ghcr.io/openflagr/flagr` (`linux/amd64` and `linux/arm64`). Tags: `latest` and release semver tags. Pin a semver tag in production.

```bash
docker pull ghcr.io/openflagr/flagr
docker run --rm -p 18000:18000 ghcr.io/openflagr/flagr
```

The image contains the `./flagr` binary and UI bundle. It runs as non-root user `appuser`.

Common overrides past local demos:

| Variable | Default | Production guidance |
|----------|---------|---------------------|
| `HOST` | Binary: `localhost`. Docker image: `0.0.0.0`. | Keep `0.0.0.0` in containers |
| `PORT` | `18000` | Change as needed |
| `FLAGR_DB_DBDRIVER` | `sqlite3` | Use `mysql`, `postgres`, `json_file`, or `json_http` |
| `FLAGR_DB_DBCONNECTIONSTR` | Binary: `flagr.sqlite`. Docker image: `/data/demo_sqlite3.db`. | Set your DSN or file/URL path |
| `FLAGR_RECORDER_ENABLED` | `false` | Set `true` only when using recorders |

> **Note:** The Go default for `HOST` is `localhost` (`pkg/config/env.go`). Only the official `Dockerfile` sets `HOST=0.0.0.0`.

## Build from source

Build the binary directly when developing Flagr or running without Docker:

```bash
git clone https://github.com/openflagr/flagr.git && cd flagr
make build && ./flagr --port 18000
```

For TLS, pass `--scheme=https` and the certificate flags. Local full stack: `make start` (see [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)).

## Deployment modes

`FLAGR_DB_DBDRIVER` determines available features. JSON drivers enable [eval-only mode](flagr_behavioral_contracts.md#eval-only).

| Mode | `FLAGR_DB_DBDRIVER` | Notes |
|------|---------------------|-------|
| Demo | `sqlite3` (default) | Ephemeral unless you mount the DB path |
| Production CRUD + UI | `mysql` or `postgres` | Shared DB with GORM auto-migrate on startup |
| Eval-only (GitOps) | `json_file` or `json_http` | Read-only UI. See [JSON flag source](flagr_json_flag_spec.md) |
| Headless API | SQL driver + `FLAGR_UI_ENABLED=false` | Serves API routes only |

## Database setup

On startup, Flagr retries the DB connection `FLAGR_DB_DBCONNECTION_RETRY_ATTEMPTS` times (default `9`) with `FLAGR_DB_DBCONNECTION_RETRY_DELAY` (default `100ms`). It then runs GORM auto-migrate.

**SQLite:** Mount a volume to persist data.

```bash
docker run --rm -p 18000:18000 \
  -e HOST=0.0.0.0 \
  -e FLAGR_DB_DBDRIVER=sqlite3 \
  -e FLAGR_DB_DBCONNECTIONSTR=/data/flagr.sqlite \
  -v flagr-data:/data \
  ghcr.io/openflagr/flagr
```

**MySQL:** Include `parseTime=true` in the DSN (required for GORM timestamps). Example: `user:password@tcp(host:3306)/flagr?parseTime=true`.

**PostgreSQL:** Use a URL or libpq string. Example: `sslmode=require host=db.example.com user=flagr password=secret dbname=flagr`.

**JSON HTTP:** Set `FLAGR_DB_DBDRIVER=json_http` and set `FLAGR_DB_DBCONNECTIONSTR` to the JSON URL. Reload timing follows [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness). Format: [JSON flag source](flagr_json_flag_spec.md).

## Docker Compose example (MySQL)

This example is a starting point. Replace credentials before shared use.

```yaml
services:
  mysql:
    image: mysql:8
    environment:
      MYSQL_DATABASE: flagr
      MYSQL_USER: flagr
      MYSQL_PASSWORD: changeme
      MYSQL_ROOT_PASSWORD: changeme
    volumes:
      - mysql-data:/var/lib/mysql

  flagr:
    image: ghcr.io/openflagr/flagr:latest
    ports:
      - "18000:18000"
    environment:
      HOST: "0.0.0.0"
      FLAGR_DB_DBDRIVER: mysql
      FLAGR_DB_DBCONNECTIONSTR: "flagr:changeme@tcp(mysql:3306)/flagr?parseTime=true"
      FLAGR_LOGRUS_FORMAT: json
    depends_on:
      - mysql

volumes:
  mysql-data:
```

## Kubernetes and VMs

No Helm chart is maintained in this repo. Deploy the Docker image or binary under systemd with these settings:

- Inject DB, JWT, and recorder credentials through secrets.
- Bind `0.0.0.0:18000`.
- Configure liveness/readiness probes on `GET /api/v1/health`.

Each replica maintains its own in-memory EvalCache. Expect brief lag between replicas after edits. See [EvalCache freshness](flagr_behavioral_contracts.md#evalcache-freshness).

## Path prefix

Serve Flagr under a sub-path with `FLAGR_WEB_PREFIX`:

```bash
export FLAGR_WEB_PREFIX=/flagr
```

The UI is served at `/flagr/`. The API is served at `/flagr/api/v1/...`.

## Production checklist

| Area | Action |
|------|--------|
| Network | Set `HOST=0.0.0.0` in containers |
| Logs | Set `FLAGR_LOGRUS_FORMAT=json` |
| Security and ops | Review auth, CORS, recorders, and pprof in [Environment variables](flagr_env.md#guide) |
| Recording | Verify all three gates in [Recording gates](flagr_behavioral_contracts.md#recording-gates) |
| Backups | Back up the SQL database, dump `GET /api/v1/export/eval_cache/json`, or track JSON in Git |

## Verify the server

```bash
curl -sS http://localhost:18000/api/v1/health
curl -sS -X POST http://localhost:18000/api/v1/evaluation \
  -H 'content-type: application/json' \
  -d '{"entityID":"smoke-1","flagID":1}'
```

`/api/v1/health` returns `{"status":"OK","evalOnlyMode":false}` (or `true` in eval-only mode). Evaluation returns a variant or a blank result if flag `1` does not exist.
