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

For TLS, pass `--scheme=https`, `--tls-certificate`, and `--tls-key` (or set `TLS_CERTIFICATE` and `TLS_PRIVATE_KEY`). For an encrypted key, also pass `--tls-key-passphrase-file` (`TLS_PRIVATE_KEY_PASSPHRASE_FILE`). Flagr uses Go's default key exchange groups, including hybrid post-quantum `X25519MLKEM768`. Skip these flags when a proxy or ingress terminates TLS. Local full stack: `make start` (see [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)).

## Choosing a deployment mode

`FLAGR_DB_DBDRIVER` determines storage, horizontal scaling, and available APIs. JSON drivers automatically enable [eval-only mode](flagr_behavioral_contracts.md#eval-only).

| Mode | `FLAGR_DB_DBDRIVER` | Multi-replica | UI writes | Exposures & Datar | Best for |
|------|---------------------|---------------|-----------|-------------------|----------|
| Local demo | `sqlite3` (default) | No | Yes | Yes | Trials and single-node dev |
| Production CRUD + UI | `mysql` or `postgres` | Yes | Yes | Yes | Teams managing flags in the UI or API |
| Eval-only (GitOps) | `json_file` or `json_http` | Yes | Read-only | No | Teams managing flags via Git PRs |
| Headless API | SQL + `FLAGR_UI_ENABLED=false` | Yes | API only | Yes | Internal services with no UI |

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

Flagr ships with permissive defaults for local demos. Review these settings before exposing an instance:

| Area | Action |
|------|--------|
| Network | Set `HOST=0.0.0.0` in containers |
| Logs | Set `FLAGR_LOGRUS_FORMAT=json` and `FLAGR_DB_DBCONNECTION_DEBUG=false` (avoids logging DB credentials on error) |
| Auth | Enable basic auth or JWT auth. Remove `/api/v1/exposures` from the whitelist if impressions require auth. |
| Attack surface | Restrict `FLAGR_CORS_ALLOWED_ORIGINS` (default `*`) and set `FLAGR_PPROF_ENABLED=false` if not needed |
| Recording | Verify all three gates in [Recording gates](flagr_behavioral_contracts.md#recording-gates) |
| Backups | Back up the SQL database, dump `GET /api/v1/export/eval_cache/json`, or store JSON in Git |

## Verify the server

```bash
curl -sS http://localhost:18000/api/v1/health
curl -sS -X POST http://localhost:18000/api/v1/evaluation \
  -H 'content-type: application/json' \
  -d '{"entityID":"smoke-1","flagID":1}'
```

`/api/v1/health` returns `{"status":"OK","evalOnlyMode":false}` (or `true` in eval-only mode). Evaluation returns a variant or a blank result if flag `1` does not exist.
