# Deployment

## Controller host

One VM (4 vCPU / 8 GB, AWS or DigitalOcean, Ubuntu 24.04) runs PostgreSQL 16, the Go controller,
the admin UI (Next.js) and Caddy. **One HTTPS domain serves everything** (`deploy/Caddyfile`):

| Path | Goes to | Used by |
|---|---|---|
| `/agent/*` | controller `127.0.0.1:8080` | droplet agents |
| `/api/*`, `/metrics` | controller `127.0.0.1:8080` | admin UI (same origin), scripts, monitoring |
| everything else | admin UI `127.0.0.1:3000` | your browser |

Install or upgrade (idempotent; re-run after `git pull`):

```sh
apt-get install -y postgresql caddy           # plus Go (go.mod version) and Node.js 22+
sudo -u postgres createuser em && sudo -u postgres createdb -O em em
sudo -u postgres psql -c "ALTER USER em PASSWORD '…'"
git clone https://github.com/fahrelop/en-micro && cd en-micro
sudo deploy/install.sh ctl.example.com        # 1st run writes /etc/en-micro/controller.env and stops
sudoedit /etc/en-micro/controller.env         # database URL, S3 keys
sudo deploy/install.sh ctl.example.com        # builds, installs, starts, configures HTTPS, runs preflight
```

The script builds the controller, `emctl` and the linux/amd64 agent, builds the UI, installs
`em-controller`, `em-web` and `em-backup.timer`, writes the Caddyfile for your domain and ends with
`emctl preflight` (must show 0 FAIL). The first run generates the admin password, the admin API key
and `EM_SECRET_KEY` into `/etc/en-micro/controller.env`. **Never change `EM_SECRET_KEY` later**:
it decrypts the stored DigitalOcean token.

Before the first live scan: `docs/launch-test.md`. Check UI ↔ API compatibility after every
upgrade:

```sh
cd web && EM_LIVE_URL=https://ctl.example.com EM_LIVE_KEY=$EM_ADMIN_API_KEY npx vitest run lib/api/contract.live.test.ts
BASE_URL=https://ctl.example.com EM_ADMIN_USER=admin EM_ADMIN_PASSWORD=… npm run smoke   # browser, read-mostly
```

Monitoring: `GET /metrics` (Prometheus text, `Authorization: Bearer $EM_ADMIN_API_KEY`) and
`GET /api/v1/health`. Alert thresholds and the runbook are in `docs/production-readiness.md`.

### Environment

| Variable | Required | Meaning |
|---|---|---|
| `EM_DATABASE_URL` | yes | `postgres://em:…@127.0.0.1:5432/em` |
| `EM_LISTEN` | | default `127.0.0.1:8080` |
| `EM_PUBLIC_URL` | for fleet | HTTPS URL droplets use, e.g. `https://ctl.example.com` |
| `EM_ADMIN_USER`, `EM_ADMIN_PASSWORD` | first run | creates/updates the admin login (password ≥ 12 chars) |
| `EM_ADMIN_API_KEY` | | optional bearer key for scripts |
| `EM_SECRET_KEY` | for fleet | encrypts the stored DigitalOcean token (keep it stable) |
| `EM_DO_TOKEN` | | DigitalOcean token from env instead of the admin UI |
| `EM_S3_BUCKET` / `EM_S3_REGION` | | default `remotionlambda-datasets-web` / `us-east-2` (existing bucket) |
| `EM_S3_ACCESS_KEY` / `EM_S3_SECRET_KEY` | | else the AWS credential chain or `REMOTION_AWS_*` |
| `EM_S3_ENDPOINT` | | S3-compatible endpoint (MinIO, DO Spaces) |
| `EM_STORAGE=local`, `EM_STORAGE_DIR` | | development only: objects on local disk |
| `EM_DATA_DIR` | | temp space for imports/exports (needs room for the largest dataset) |
| `EM_AGENT_BINARY` | for fleet | path of the linux/amd64 `em-agent` served to droplets |
| `EM_SECURE_COOKIE=0` | | only for plain-HTTP local development |
| `EM_TRUST_PROXY=1` | behind a proxy | use the last `X-Forwarded-For` hop as the client IP (Caddy/ALB) |
| `EM_ADMIN_ALLOW_CIDRS` | | e.g. `203.0.113.0/24,198.51.100.7`: only these sources may use `/api/v1` and `/metrics` (agents unaffected) |
| `EM_RESULTS_RETENTION_DAYS` | | default `30`: raw results older than this are pruned hourly (counters and the WordPress inventory are kept); `0` keeps everything |

## DigitalOcean

1. Create a token with droplet read/write, monitoring read and billing read scopes.
2. Admin UI → Fleet → paste the token (stored encrypted; never shown again), set region,
   size, budget, min/max (5–8) and an optional `hostname_domain`.
3. **Set `hostname_domain`** to a domain you control (e.g. `scan.example.com`) and serve a page there
   explaining the scanner and the opt-out form: droplets are named with that FQDN, so DigitalOcean
   sets matching reverse DNS. Set `info_url` and `abuse_email` in Settings so the User-Agent
   points to it.
4. Create droplets. Each boots, installs unbound and the agent (checksum-verified), and appears
   online within ~2 minutes. Replacing a droplet gives it a new IP (use after abuse complaints).

Notes:
- DigitalOcean only bills **outbound** transfer against the pooled allowance; scanning is mostly
  inbound, so CPU and DNS are the real limits. The Fleet page shows both.
- Request a droplet-limit increase before going above the account limit.
- Rolling upgrade: replace `EM_AGENT_BINARY` on the controller; agents notice the new checksum
  on their next heartbeat, exit, and systemd installs the new build before restarting.

## Responsible scanning (keeps the accounts alive)

Identifiable User-Agent and reverse DNS, a public info + opt-out page, an abuse mailbox that is
read, per-IP rate limits (Settings), and prompt opt-out handling (Admin → Opt-out applies at once).
