# Deployment

Self-hosting is the product. The public instance is a fictional demo and must stay that way.

## Local Compose

From the repository root:

```bash
docker compose -f deploy/compose/docker-compose.yml up --build -d --wait
```

The proxy listens on port 8080 and the dashboard on port 3000. The Compose file turns on demo mode and seeds the fictional support agent, orders database, and catalog fixture. The dashboard password in that file is `local-demo-password`. Ports are bound to loopback. The local override maps 18080 and 13000 while the fixture stays on the container’s own port 8080. The demo includes published secrets. Never reuse its volume for real data.

Back up the Postgres volume. The vault key is not in the volume. A backup without the key cannot be opened.

```bash
docker compose -f deploy/compose/docker-compose.yml exec postgres \
  pg_dump -U keywarden keywarden > keywarden.sql
```

## Hosted demo

Use three services, and only fictional data.

| Piece | Where | Notes |
| --- | --- | --- |
| Proxy | Render | Free web service from `deploy/Dockerfile`. Health check is `/healthz`. `railway.toml` remains for an account that can provision another Railway project. |
| Database | Neon | One database for Keywarden. A second database, or a restricted role, for the orders tool. |
| Dashboard | Vercel | Project root is `dashboard/`. |

Set these on the proxy and refuse to boot any other way:

```
KEYWARDEN_DEMO=1
KEYWARDEN_SINGLE_TENANT=1
KEYWARDEN_REQUIRE_DEMO=1
KEYWARDEN_DEMO_LOCK=1
KEYWARDEN_SEED=1
KEYWARDEN_DATABASE_URL=...        # Neon connection string, sslmode=require
KEYWARDEN_ORDERS_DSN=...          # fictional orders database only
KEYWARDEN_VAULT_KEY=...           # openssl rand -base64 32
KEYWARDEN_ADMIN_TOKEN=...         # at least 16 characters, not the example
KEYWARDEN_PUBLIC_URL=https://...  # the proxy URL
KEYWARDEN_TRUST_PROXY=1

# Omit KEYWARDEN_FIXTURE_URL when the hosting service assigns PORT.
# Otherwise use the loopback URL with the actual in-container port.
```

`KEYWARDEN_REQUIRE_DEMO` stops the process if demo mode is off. Demo mode rejects secrets that are not marked `kw_demo=fake`, rejects MCP servers other than the fixture, and rejects any Postgres DSN that is not the orders database. `KEYWARDEN_DEMO_LOCK` rejects agent, tool, and policy edits after seed. Approvals and task tokens still work, which is the point of the demo.

On Vercel, set the root directory to `dashboard/` and:

```
KEYWARDEN_API_URL=https://<proxy-host>
KEYWARDEN_ADMIN_TOKEN=<same admin token>
KEYWARDEN_DASHBOARD_PASSWORD=<a password you are willing to publish>
KEYWARDEN_SESSION_SECRET=<openssl rand -base64 32>
KEYWARDEN_COOKIE_SECURE=1
```

Share only the fictional dashboard password after verifying the lock and hostname. Do not publish the admin token or the vault key. The browser only receives a session cookie.

Do not point `KEYWARDEN_ORDERS_DSN` at the Keywarden database. The orders role should own only the fictional `orders` table.

## Go-live checklist for the hosted demo

Work through this once the three services exist. The target hostname is `keywarden.rejisterjack.com`.

1. Neon: one project, two databases. `neondb` is the Keywarden control plane; a separate `orders` database owned by a restricted `orders_owner` role holds only the fictional `orders` table.
2. Proxy: deploy `deploy/Dockerfile` as a Render web service (or Railway, when that account can provision a project). The process listens on `PORT` when `KEYWARDEN_HTTP_ADDR` is unset, which is what Render injects. Set every variable in the hosted-demo block above, with `KEYWARDEN_DATABASE_URL` pointing at `neondb` and `KEYWARDEN_ORDERS_DSN` at the orders database, both with `sslmode=require`. On this account the Railway free plan cannot provision a second project, and the existing `tock` project stays untouched.
3. Verify the proxy before going further: `https://<proxy-host>/healthz` returns `ok`, and `/v1/meta` reports `"demo": true` and `"demo_lock": true`. If either is false, stop and fix the environment.
4. Vercel: project root `dashboard/`, with the four dashboard variables and `KEYWARDEN_API_URL` set to the proxy URL. Confirm the login screen renders.
5. DNS: add the domain `keywarden.rejisterjack.com` to the Vercel project and create the CNAME or A record the Vercel domain page asks for. Wait for the certificate to issue.
6. Acceptance: `https://keywarden.rejisterjack.com` returns 200 with the login screen, a mutation such as creating an agent is refused with the demo-lock message, and `scripts/quickstart.sh` against the proxy URL completes with `audit chain ok`. A free Render service sleeps after 15 minutes without traffic and takes about a minute to wake.

## Real self-host

The private Compose project starts empty and binds only to loopback. Its application role owns the control database without cluster administrator privileges. The orders database, fixture, automatic seeding and stdio are disabled. The dashboard requires a TLS frontend for secure cookies. Use a trusted reverse proxy in front of the dashboard and restrict the proxy API to approved networks. Terminate TLS on both external endpoints. Allow more than 10 minutes for a held call plus its upstream request.

Provision these variables once in your secret store. Generate a different value for every row. Keep the same values when restarting the project.

| Variable | Generation |
| --- | --- |
| `KEYWARDEN_POSTGRES_PASSWORD` | `openssl rand -hex 32` |
| `KEYWARDEN_DB_PASSWORD` | `openssl rand -hex 32` (hex is safe inside the DSN) |
| `KEYWARDEN_VAULT_KEY` | `openssl rand -base64 32` |
| `KEYWARDEN_ADMIN_TOKEN` | `openssl rand -hex 32` |
| `KEYWARDEN_DASHBOARD_PASSWORD` | Unique operator password, 8 characters minimum |
| `KEYWARDEN_SESSION_SECRET` | `openssl rand -hex 32` |

With these values exported in your shell, run from the project root. The empty env file prevents accidental substitution from the local demo file.

```bash
stack=deploy/compose/docker-compose.selfhost.yml
docker compose --env-file /dev/null -f "$stack" up --build -d --wait
docker compose --env-file /dev/null -f "$stack" exec -T keywarden /keywarden ready
docker compose --env-file /dev/null -f "$stack" exec -T keywarden /keywarden audit verify
```

Keep the default project name separate from any demo project. Use `KEYWARDEN_PROXY_PORT` and `KEYWARDEN_DASHBOARD_PORT` to change host ports. Register an agent and a dedicated least-privilege tool account. Apply rules before issuing a scoped task. Check both an allowed operation and an intentional denial. No rules means no access. The self-host smoke test uses temporary resources and synthetic inputs.

### Operations and recovery

- Run one proxy process per control database. Startup migrates the schema and expires unfinished work across all tenants. Drain the old process before starting a replacement. Check the upstream before retrying any interrupted write.
- Check `/healthz` for process liveness and `/readyz` for database availability. Collect structured logs, monitor 5xx, 429 and pending approvals, and verify the per-org chain regularly. Keep known good chain heads separately.
- For backups, use `umask 077` and `docker compose --env-file /dev/null -f "$stack" exec -T postgres pg_dump -U keywarden -Fc keywarden > control.dump`. Protect the dump and retain the matching vault key separately. Backup files contain sensitive metadata.
- Rehearse restore on a **new, empty** private project. Start only Postgres with the original vault key available to the application. Import with `docker compose --env-file /dev/null -f "$stack" exec -T postgres pg_restore -U keywarden -d keywarden --no-owner --exit-on-error < control.dump`. Start the proxy and dashboard, check readiness, compare the chain and test one authorized read before routing traffic. An incorrect vault key stops startup when encrypted tools exist.
- To roll back, stop writes, retain a recovery copy and restore the previous trusted build with its compatible database. Never delete the data volume as a deployment step. The init script runs once. Updating an environment variable alone cannot rotate an existing database role password.
- For a shared control database use the standalone image with `KEYWARDEN_SINGLE_TENANT=0`. Issue a separate organization token per dashboard. Store the bootstrap token outside those dashboards. Issuing a replacement organization token leaves the original active.

## Releases

Only a push to `main` starts CI. The release workflow is called by CI after the Go, dashboard, image and journey checks pass. Connect Render, Railway, and Vercel to `main` and leave preview and pull-request deploys off.

A `main` commit whose subject starts with `release: v` and a version (`release: v1.2.3`) builds the proxy for Linux and macOS (amd64 and arm64) and publishes a multi-arch image:

```
ghcr.io/rejisterjack/keywarden:<tag>
ghcr.io/rejisterjack/keywarden:latest
```

The binary's version string is the release token without the leading `v`. `latest` tracks the newest release. The dashboard stays a separate image, built from `dashboard/Dockerfile`.
