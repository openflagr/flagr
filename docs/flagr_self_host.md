---
title: Self-hosting Flagr
---

# Self-hosting Flagr

Run Flagr with the official Docker image and environment variables. No config file is used.

- Full variable list: [Environment variables](flagr_env.md) (source of truth: `pkg/config/env.go`)
- Runbook for AI agents and operators: [Agent guide](flagr_agents.md)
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
| [Evaluator](#public-evaluator) | `json_http` from a private Flagr server | Yes | No | No | Browsers and mobile apps on the internet |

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

## Public access {#public-access}

Flagr serves all paths on one port: evaluation for your apps, and the web UI and admin API for your teams. There are three options to protect the admin paths. All three can work. Select the one that agrees with your network and your risk.

![Option 1: one Flagr server with authentication. Option 2: a public proxy and a private proxy in front of full Flagr servers. Option 3: a public proxy in front of an evaluation-only server, and a private proxy in front of the admin server.](/images/deployment_options.svg)

| | 1. Authentication only | 2. Two proxies, full servers | 3. Two proxies, evaluation-only and admin servers |
|---|---|---|---|
| **Good for** | Private networks, small teams, bare metal | Apps on the internet, with a simple Flagr setup | Browsers and mobile apps, or strict security rules |
| **You operate** | One Flagr server | One or more equal Flagr servers, and proxy rules | Two types of Flagr server, and proxy rules |
| **Admin paths on the internet** | Yes, if the server is on the internet. The sign-in protects them. | No | No |
| **If a proxy rule is incorrect** | Not applicable | The sign-in still protects the admin API | The public server has no admin API and no database password |
| **Flags that public apps can evaluate** | All | All | Only the flags that you select |
| **`POST /exposures`** | Yes | Yes | Only from the admin server |
| **Time until a change has an effect** | One refresh (3 seconds) | One refresh (3 seconds) | Two refreshes (a maximum of approximately 6 seconds) |

If you are not sure:

- Only your servers call Flagr, in a private network: use option 1.
- Apps on the internet call Flagr: use option 2. Use option 3 if some flags must stay private, or if the public server must not have access to the database.

You can start with option 1 and add the proxies later. Your flags and your apps' requests stay the same, but the address of Flagr can change.

Enable authentication in all three options. For the list of paths that stay open when authentication is on, refer to [Endpoint groups](flagr_behavioral_contracts.md#endpoint-groups).

### Settings for all options {#public-settings}

Set these variables on each server that receives requests from the internet:

| Variable | Why |
|----------|-----|
| `FLAGR_EVAL_DEBUG_ENABLED=false` | If not, a request with `enableDebug: true` shows your segment rules. The Debug Console then shows no traces from this server. |
| `FLAGR_EVAL_BATCH_SIZE=100` | Limits large batch requests. Adjust the number for your apps. |
| `FLAGR_CORS_ALLOWED_ORIGINS=https://www.example.com` | Lists the websites that can call Flagr from a browser. |
| `FLAGR_PPROF_ENABLED=false` | Removes the profiling paths. |

A public user can guess flag IDs and evaluate each flag on the server. Do not put private information in flag keys, tags, or variant attachments.

### Option 1: Authentication only {#public-auth-only}

Apps and teams connect to one Flagr server, on bare metal, a virtual machine, or a container.

1. Set the variables in [Settings for all options](#public-settings).
2. Enable [authentication](flagr_env.md#authentication):

   ```sh
   FLAGR_BASIC_AUTH_ENABLED=true
   FLAGR_BASIC_AUTH_USERNAME=<user>
   FLAGR_BASIC_AUTH_PASSWORD=<long random value>
   ```

3. Enable TLS, because basic auth does not encrypt the password:

   ```sh
   ./flagr --scheme=https --tls-host=0.0.0.0 --tls-port=18443 \
     --tls-certificate=/etc/flagr/tls.crt --tls-key=/etc/flagr/tls.key
   ```

4. Keep Prometheus off, or block `/metrics` with a firewall. Flagr authentication does not cover this path.

This option is a good fit for a private network. It can also work on the internet, but know these limits:

- The sign-in is the only protection for the web UI and the admin API.
- Flagr does not limit the request rate, the request body size, or the number of incorrect passwords.

### Option 2: Two proxies, full servers {#public-full-servers}

A public proxy sends only the evaluation paths to Flagr. A private proxy sends all paths. The two proxies can use the same Flagr server, or different servers with the same SQL database.

1. Set the variables in [Settings for all options](#public-settings), and enable [authentication](flagr_env.md#authentication).
2. Set the [proxy](#public-proxy) or the [gateway](#public-gateway). Send the public paths and the private paths to your full servers.
3. [Verify the separation](#verify-public-access).

To keep the Debug Console for your teams, use different servers for the two proxies. Then set `FLAGR_EVAL_DEBUG_ENABLED=false` only on the public servers.

### Option 3: Two proxies, evaluation-only and admin servers {#public-evaluator}

The public proxy sends requests to a read-only server, the **evaluator**. The private proxy sends requests to a full server, the **admin server**. The evaluator copies its flags from the [export endpoint](flagr_env.md#eval-cache-export) of the admin server.

1. Enable **basic** [authentication](flagr_env.md#authentication) on the admin server. The evaluator cannot send a JWT.
2. Add the tag `public` to each flag that public apps use. To copy all flags, do not add tags, and remove `?tags=public` in the next step.
3. Start the evaluator with these settings:

   ```sh
   HOST=0.0.0.0
   FLAGR_DB_DBDRIVER=json_http
   FLAGR_DB_DBCONNECTIONSTR=http://<user>:<password>@flagr-admin:18000/api/v1/export/eval_cache/json?tags=public
   FLAGR_BASIC_AUTH_ENABLED=true
   FLAGR_BASIC_AUTH_USERNAME=<evaluator user>
   FLAGR_BASIC_AUTH_PASSWORD=<evaluator password>
   FLAGR_UI_ENABLED=false
   FLAGR_PPROF_ENABLED=false
   FLAGR_EVAL_DEBUG_ENABLED=false
   FLAGR_EVAL_BATCH_SIZE=100
   FLAGR_CORS_ALLOWED_ORIGINS=https://www.example.com
   ```

   In the connection string, use URL encoding for special characters in the user name and the password.

4. Set the [proxy](#public-proxy) or the [gateway](#public-gateway).
5. [Verify the separation](#verify-public-access).

Know these limits:

- The evaluator cannot start if the admin server is not available. After it starts, it continues with the flags in its memory if the admin server stops.
- The evaluator does not have `POST /exposures`. If browsers record exposures, publish that one path from the admin server. Refer to the comment in the nginx example.
- The connection string contains the admin password. Flagr basic auth has only one user, and that user can change flags. Keep the connection string in a secret store. Use HTTPS between the servers if other systems use the same network.

### Proxy example: nginx {#public-proxy}

This example is for options 2 and 3. Put it in the `http` block. Replace the addresses, names, and certificates.

```nginx
limit_req_zone $binary_remote_addr zone=flagr_public:10m rate=20r/s;

upstream flagr_public  { server 10.0.0.11:18000; }  # Option 2: a full server. Option 3: the evaluator.
upstream flagr_private { server 10.0.0.10:18000; }  # A full server. In option 2, it can be the same server.

# Public: only the evaluation paths.
server {
    listen 203.0.113.10:443 ssl;
    server_name flags.example.com;
    ssl_certificate     /etc/nginx/tls/public.crt;
    ssl_certificate_key /etc/nginx/tls/public.key;

    client_max_body_size 64k;
    limit_req zone=flagr_public burst=40 nodelay;
    limit_req_status 429;

    # Do not send credentials or identity headers from the internet to Flagr.
    proxy_set_header Authorization "";
    proxy_set_header Cookie "";
    proxy_set_header X-Email "";

    location = /api/v1/evaluation {
        limit_except POST OPTIONS { deny all; }
        proxy_pass http://flagr_public;
    }
    location = /api/v1/evaluation/batch {
        limit_except POST OPTIONS { deny all; }
        proxy_pass http://flagr_public;
    }
    # Optional: exposures from browsers. The evaluator in option 3 does not have this path.
    # location = /api/v1/exposures {
    #     limit_except POST OPTIONS { deny all; }
    #     proxy_pass http://flagr_private;
    # }

    location / { return 404; }
}

# Private: the web UI and all APIs.
server {
    listen 10.0.0.5:443 ssl;
    server_name flagr.internal.example.com;
    ssl_certificate     /etc/nginx/tls/internal.crt;
    ssl_certificate_key /etc/nginx/tls/internal.key;

    allow 10.0.0.0/8;
    deny  all;

    location / { proxy_pass http://flagr_private; }
}
```

- **Allow, do not block.** List the paths that are public and refuse all others. A list of blocked paths becomes incorrect when Flagr adds a path.
- **Use exact paths.** `location =` does not match other paths that start with the same text.
- **Use a private address for the admin site.** A different host name on the same public address is not sufficient, because a client can send any `Host` header.
- **Adjust the limits.** Many users can share one IP address. If you use [GET evaluation](integration.md#get-evaluation-browser-friendly), also allow `GET`. With Prometheus on, Flagr then makes a new metric series for each different URL.
- **Close the direct port.** Port `18000` must accept connections only from the proxy.
- If you set `FLAGR_WEB_PREFIX`, add the prefix to each path.

### Proxy example: Kubernetes Gateway API {#public-gateway}

This example is for options 2 and 3. Use two gateways: one with a public load balancer and one with a private load balancer. A request that matches no rule gets HTTP `404`.

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: flagr-public
spec:
  parentRefs:
    - name: public-gateway
  hostnames: ["flags.example.com"]
  rules:
    - matches:
        - { method: POST, path: { type: Exact, value: /api/v1/evaluation } }
        - { method: OPTIONS, path: { type: Exact, value: /api/v1/evaluation } }
        - { method: POST, path: { type: Exact, value: /api/v1/evaluation/batch } }
        - { method: OPTIONS, path: { type: Exact, value: /api/v1/evaluation/batch } }
      filters:
        - type: RequestHeaderModifier
          requestHeaderModifier:
            remove: ["Authorization", "Cookie", "X-Email"]
      backendRefs:
        - name: flagr-public  # Option 2: a full server. Option 3: the evaluator.
          port: 18000
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: flagr-private
spec:
  parentRefs:
    - name: private-gateway
  hostnames: ["flagr.internal.example.com"]
  rules:
    - backendRefs:
        - name: flagr-private
          port: 18000
```

- Use `ClusterIP` services for the two servers. Use a `NetworkPolicy` so that only the gateways (and the evaluator in option 3) can connect to the private server.
- Set the rate limit and the body size limit with the policies of your gateway. `HTTPRoute` does not set them.
- Make sure that your gateway supports `method` matches. They are an extended feature of the Gateway API.
- With an ingress controller, use `pathType: Exact` for the public paths and a different, private ingress class for the admin site. For a new cluster, do not select the community `ingress-nginx` controller, because [Kubernetes retired it in March 2026](https://kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/).

### Verify the separation {#verify-public-access}

For options 2 and 3, run these commands from a computer that is **not** in your private network:

```sh
PUBLIC=https://flags.example.com

# Correct result: 200
curl -sS -o /dev/null -w '%{http_code}\n' -X POST "$PUBLIC/api/v1/evaluation" \
  -H 'content-type: application/json' -d '{"flagKey":"button-color","entityID":"127"}'

# Correct result: 404 for each path
for path in / /api/v1/flags /api/v1/tags /api/v1/health /api/v1/export/eval_cache/json \
  /api/v1/export/sqlite /swagger.json /metrics /debug/pprof/; do
  curl -sS -o /dev/null -w "%{http_code} $path\n" "$PUBLIC$path"
done
```

Also make sure that you cannot open the admin site or port `18000` from the internet.

For option 1 with basic auth, make sure that `/api/v1/flags`, `/api/v1/export/eval_cache/json`, and `/` return `401` without a password. With JWT auth, the default result is a `307` redirect to your sign-in page. Also make sure that `/metrics` does not return `200`.

## Production checklist

Flagr ships with permissive defaults for local demos. Review these settings before exposing an instance:

| Area | Action |
|------|--------|
| Network | Set `HOST=0.0.0.0` in containers |
| Public access | Select one of the three [public access options](#public-access), and do its checks. |
| Logs | Set `FLAGR_LOGRUS_FORMAT=json` and `FLAGR_DB_DBCONNECTION_DEBUG=false` (avoids logging DB credentials on error) |
| Auth | Enable basic auth or JWT auth. Remove `/api/v1/exposures` from the whitelist if impressions require auth. |
| Attack surface | Restrict `FLAGR_CORS_ALLOWED_ORIGINS` (default `*`) and set `FLAGR_PPROF_ENABLED=false` if not needed. If you enable Prometheus, restrict `/metrics` in your network because Flagr auth does not cover it. |
| Recording | Verify all three gates in [Recording gates](flagr_behavioral_contracts.md#recording-gates) |
| Backups | Back up the SQL database, dump `GET /api/v1/export/eval_cache/json`, or store JSON in Git |

## Verify the server

```bash
curl -sS http://localhost:18000/api/v1/health
curl -sS -X POST http://localhost:18000/api/v1/evaluation \
  -H 'content-type: application/json' \
  -d '{"entityID":"smoke-1","flagID":1}'
```

`/api/v1/health` returns `{"status":"OK"}` (with `"evalOnlyMode":true` in eval-only mode). Evaluation returns a variant or a blank result if flag `1` does not exist.
