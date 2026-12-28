---
title: Agent guide
description: Instructions for AI agents that deploy, verify, use, and maintain a Flagr server.
---

# Agent guide

This guide is for AI agents that deploy, use, and maintain a Flagr server. People can also use it as a runbook.

To change the Flagr source code, read [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md) instead.

## Safety rules {#safety-rules}

1. **Enable authentication.** It is off by default. Do not give other people or apps access to a server without it.
2. **Do not make Flagr public by default.** If apps on the internet need Flagr, let the user select one of the [public access options](#public-access).
3. **Protect secrets.** Do not write passwords or tokens in Git, logs, or chat. Do not put secrets in a variant attachment, because Flagr sends attachments to apps.
4. **Get approval from a person** before you do these tasks in production:
   - Delete a flag, or set it to on or off.
   - Change a distribution or a rollout percentage.
   - Upgrade Flagr, or restore a database.
   - Make a path or a port available on the internet.
5. **Make a backup** before you upgrade Flagr.
6. **Verify each change.** Send an evaluation request and read the result.

## Select a mode {#select-a-mode}

| Condition | Mode | `FLAGR_DB_DBDRIVER` |
|-----------|------|---------------------|
| You do a short test | SQLite in the container | `sqlite3` |
| Teams change flags in the web UI or the API | SQL database | `postgres` or `mysql` |
| Teams change flags with Git pull requests | [JSON source](flagr_json_flag_spec.md), read-only server | `json_file` or `json_http` |

If the user does not specify a mode, use a SQL database for production.

## Deploy {#deploy}

### Test server

```sh
docker run --rm -p 127.0.0.1:18000:18000 ghcr.io/openflagr/flagr
```

Docker deletes the data when this container stops. The image contains one example flag.

### Production server

This example uses Docker Compose and PostgreSQL. For MySQL, Kubernetes, and TLS, refer to [Self-hosting](flagr_self_host.md).

1. Find the number of the [latest release](https://github.com/openflagr/flagr/releases/latest). Do not use the `latest` tag in production.
2. Make a file with the name `.env`. Do not add this file to Git.

   ```sh
   FLAGR_VERSION=<release number>
   FLAGR_USER=admin
   FLAGR_PASSWORD=<random value>
   POSTGRES_PASSWORD=<different random value>
   ```

   To make a random value, use `openssl rand -hex 24`. Then run `chmod 600 .env`.

3. Make a file with the name `compose.yaml`:

   ```yaml
   services:
     postgres:
       image: postgres:17
       restart: unless-stopped
       environment:
         POSTGRES_USER: flagr
         POSTGRES_DB: flagr
         POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?}
       volumes:
         - postgres-data:/var/lib/postgresql/data
       healthcheck:
         test: ["CMD-SHELL", "pg_isready -U flagr"]
         interval: 5s
         retries: 12

     flagr:
       image: ghcr.io/openflagr/flagr:${FLAGR_VERSION:?}
       restart: unless-stopped
       depends_on:
         postgres:
           condition: service_healthy
       ports:
         - "127.0.0.1:18000:18000"  # Only the proxy on this computer can connect.
       environment:
         FLAGR_DB_DBDRIVER: postgres
         FLAGR_DB_DBCONNECTIONSTR: "host=postgres user=flagr password=${POSTGRES_PASSWORD:?} dbname=flagr sslmode=disable"
         FLAGR_DB_DBCONNECTION_DEBUG: "false"
         FLAGR_BASIC_AUTH_ENABLED: "true"
         FLAGR_BASIC_AUTH_USERNAME: ${FLAGR_USER:?}
         FLAGR_BASIC_AUTH_PASSWORD: ${FLAGR_PASSWORD:?}
         FLAGR_PPROF_ENABLED: "false"
         FLAGR_LOGRUS_FORMAT: json

   volumes:
     postgres-data:
   ```

4. Start the server with `docker compose up -d`.
5. Use TLS, in a proxy or in Flagr. Basic auth does not encrypt the password.
6. Do the [production checklist](flagr_self_host.md#production-checklist).

> **Warning:** These paths stay open when authentication is on: `/api/v1/health`, `/api/v1/evaluation`, `/api/v1/exposures`, and `/metrics` (if Prometheus is enabled). Use your network rules to control access to them.

### Public access {#public-access}

Ask the user this question: do web pages or mobile apps on the internet call Flagr directly? Then give the user these options. All three can work.

| Option | Suggest it when |
|--------|-----------------|
| [1. Authentication only](flagr_self_host.md#public-auth-only) | All clients are in a private network, or the user accepts the sign-in as the only protection |
| [2. Two proxies, full servers](flagr_self_host.md#public-full-servers) | Apps on the internet call Flagr |
| [3. Two proxies, evaluation-only and admin servers](flagr_self_host.md#public-evaluator) | Some flags must stay private, or the public server must not have database access |

1. Tell the user the differences in the [comparison table](flagr_self_host.md#public-access). Let the user select.
2. Do the steps for that option.
3. Do the checks in [Verify the separation](flagr_self_host.md#verify-public-access), and show the results to the user.

The Compose example above listens only on the local computer. For option 1, use one of these methods to add TLS:

- Put a proxy with TLS on the same computer, and send all paths to `127.0.0.1:18000`.
- Use TLS in Flagr. Mount the certificate and the key so that the container user can read them. Set `TLS_CERTIFICATE` and `TLS_PRIVATE_KEY`. Set `command` to `["./flagr", "--scheme=https", "--tls-host=0.0.0.0", "--tls-port=18443"]`, and set `ports` to `"18443:18443"`. Without `--scheme=https`, Flagr continues to use HTTP.

## Verify the server {#verify}

Set these variables for all the commands in this guide:

```sh
export FLAGR_URL=http://localhost:18000
export FLAGR_USER=admin
export FLAGR_PASSWORD='<password>'

api() {
  curl -sS --fail-with-body -u "$FLAGR_USER:$FLAGR_PASSWORD" \
    -H 'content-type: application/json' "$@"
}
```

If your tool starts a new shell for each command, set them again each time.

| Check | Command | Correct result |
|-------|---------|----------------|
| Flagr operates | `curl -sS $FLAGR_URL/api/v1/health` | `"status":"OK"` |
| Authentication is on | `curl -sS -o /dev/null -w '%{http_code}' $FLAGR_URL/api/v1/flags` | `401` |
| Your password is correct | `api "$FLAGR_URL/api/v1/flags?limit=1"` | A JSON list |

The health check does not examine the database. The third check does.

## Make a flag {#make-a-flag}

This example makes a flag with two variants. Users in New York get `green` or `blue`. Read the `id` in each response, and use it in the subsequent commands.

```sh
# 1. Make the flag. A new flag is off.
api "$FLAGR_URL/api/v1/flags" \
  -d '{"key":"button-color","description":"Color of the Buy now button"}'
FLAG_ID=1   # Use the id from the response.

# 2. Add the variants.
api "$FLAGR_URL/api/v1/flags/$FLAG_ID/variants" \
  -d '{"key":"green","attachment":{"color":"#0d7d5a"}}'
api "$FLAGR_URL/api/v1/flags/$FLAG_ID/variants" \
  -d '{"key":"blue","attachment":{"color":"#2f6fb5"}}'
GREEN_ID=1  # Use the ids from the responses.
BLUE_ID=2

# 3. Add a segment.
api "$FLAGR_URL/api/v1/flags/$FLAG_ID/segments" \
  -d '{"description":"Users in New York","rolloutPercent":100}'
SEGMENT_ID=1  # Use the id from the response.

# 4. Add a constraint. A text value must have its own quotation marks.
api "$FLAGR_URL/api/v1/flags/$FLAG_ID/segments/$SEGMENT_ID/constraints" \
  -d '{"property":"state","operator":"EQ","value":"\"NY\""}'

# 5. Set the distribution. The sum must be 100.
api -X PUT "$FLAGR_URL/api/v1/flags/$FLAG_ID/segments/$SEGMENT_ID/distributions" \
  -d '{"distributions":[
        {"variantID":'$GREEN_ID',"variantKey":"green","percent":50},
        {"variantID":'$BLUE_ID',"variantKey":"blue","percent":50}]}'

# 6. Set the flag to on.
api -X PUT "$FLAGR_URL/api/v1/flags/$FLAG_ID/enabled" -d '{"enabled":true}'

# 7. Wait for the refresh (default: 3 seconds). Then do a test.
sleep 4
api "$FLAGR_URL/api/v1/evaluation" \
  -d '{"flagKey":"button-color","entityID":"127","entityContext":{"state":"NY"},"enableDebug":true}'
```

The result is correct if `variantKey` is `green` or `blue`. If it is not there, read `evalDebugLog`.

For a simple on/off flag, add `"template":"simple_boolean_flag"` to the request in step 1. Flagr then makes the variant `on` and a segment for all users. The flag is still off.

## Change a flag {#change-a-flag}

| Task | Request | Notes |
|------|---------|-------|
| Find a flag | `GET /api/v1/flags?key=<key>` | The list does not include segments and variants |
| Read a full flag | `GET /api/v1/flags/{flagID}` | Read it before each change |
| Set to on or off | `PUT /api/v1/flags/{flagID}/enabled` | Off is the fastest way to stop a feature |
| Change the rollout | `PUT /api/v1/flags/{flagID}/segments/{segmentID}` | Send `description` and `rolloutPercent` |
| Change the split | `PUT /api/v1/flags/{flagID}/segments/{segmentID}/distributions` | This can move users to a different variant |
| Read the history | `GET /api/v1/flags/{flagID}/snapshots?limit=5` | Each snapshot contains the full flag |
| Delete | `DELETE /api/v1/flags/{flagID}` | You can restore the flag |
| Restore | `PUT /api/v1/flags/{flagID}/restore` | Restores a deleted flag |

There is no single request to go back to an old version of a flag. Read the old snapshot, and set the values again.

Before you change segments, read [Segment evaluation](flagr_behavioral_contracts.md#segment-evaluation). Evaluation stops at the first segment that matches, even if the rollout gives no variant.

For all endpoints, use the [OpenAPI file](https://openflagr.github.io/flagr/api_docs/swagger.json).

## Maintain the server {#maintain}

### Monitor

- Send `GET /api/v1/health` at regular intervals.
- Look for `reload evaluation cache error` in the logs. It shows that Flagr cannot read new flags. Flagr continues to use the flags in its memory.
- For metrics, set `FLAGR_PROMETHEUS_ENABLED=true` and read `/metrics`.

> **Warning:** Do not restart Flagr during a database failure. Flagr cannot start without its database, and the restart deletes the flags in its memory.

### Make a backup

```sh
# Full database backup (Docker Compose example).
docker compose exec -T postgres pg_dump --clean --if-exists -U flagr flagr > flagr-backup.sql

# Flags only, as JSON.
api "$FLAGR_URL/api/v1/export/eval_cache/json" -o flags.json
```

### Upgrade

1. Read the [release notes](https://github.com/openflagr/flagr/releases).
2. Make a database backup. Flagr changes the database tables automatically when it starts.
3. Set the new `FLAGR_VERSION` in `.env`.
4. Run `docker compose up -d flagr`. If you have more than one server, upgrade all of them before you create or duplicate flags. See [Flag hash](flagr_behavioral_contracts.md#flag-hash).
5. Do the checks in [Verify the server](#verify). Then evaluate a flag that you know.

### Go back to the old version

1. Set the old `FLAGR_VERSION` in `.env`, and run `docker compose up -d flagr`.
2. Do the checks again. If they are correct, stop here.
3. If the database is the cause of the problem, restore the backup. You lose all changes that are newer than the backup.

   ```sh
   docker compose stop flagr
   docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U flagr flagr < flagr-backup.sql
   docker compose start flagr
   ```

## Find a problem {#troubleshoot}

| Symptom | Probable cause | Solution |
|---------|----------------|----------|
| The container stops after about 30 seconds with `failed to connect to db` | The database is not available, or the connection string is incorrect | Examine the database and `FLAGR_DB_DBCONNECTIONSTR` |
| The container stops with `refusing to start` | The authentication settings are not complete | Read the log message and set the missing value |
| HTTP `401` | The password or token is not correct | Examine the credentials |
| HTTP `403` on a change | The server uses a JSON source and is read-only | Change the JSON source |
| The container stops with `failed to create evaluation cache fetcher` | `FLAGR_EVAL_ONLY_MODE=true` with a SQL driver | Remove the variable, or use a [public evaluator](flagr_self_host.md#public-evaluator) |
| The public evaluator does not find a flag | The flag does not have the `public` tag | Add the tag to the flag on the admin server |
| HTTP `400` on a distribution | The sum is not 100, or a variant is not correct | Read `message` in the response |
| No `variantKey` after a change | Flagr did not refresh its memory | Wait 4 seconds (7 seconds for a public evaluator) and try again |
| No `variantKey` | The flag is off, no segment matches, or the user is not in the rollout | Set `enableDebug` to `true` and read `evalDebugLog` |

For more help, refer to [Debug console](flagr_debugging.md).

## Related docs

- [Self-hosting](flagr_self_host.md)
- [Environment variables](flagr_env.md)
- [Integration guide](integration.md)
- [Behavioral contracts](flagr_behavioral_contracts.md)
