# Deployment

## Controller host

One small VM (e.g. DigitalOcean 4 GB) runs PostgreSQL 16 and the controller behind a TLS
reverse proxy. Droplets reach the controller over the internet, so **use HTTPS**
(e.g. Caddy: `ctl.example.com { reverse_proxy 127.0.0.1:8080 }`) and set `EM_TRUST_PROXY=1`.
The admin UI (Next.js) proxies `/api/*` to the controller.

```sh
make build
install -d /opt/en-micro/bin /var/lib/en-micro /etc/en-micro
install bin/controller bin/em-agent /opt/en-micro/bin/
install -m 0644 deploy/em-controller.service /etc/systemd/system/
install bin/emctl deploy/em-backup.sh /opt/en-micro/bin/
install -m 0644 deploy/em-controller.service deploy/em-backup.service deploy/em-backup.timer /etc/systemd/system/
# write /etc/en-micro/controller.env (mode 0600), then:
systemctl enable --now em-controller em-backup.timer
# HTTPS: install Caddy and use deploy/Caddyfile (or an AWS ALB + ACM certificate)
set -a; . /etc/en-micro/controller.env; set +a; /opt/en-micro/bin/emctl preflight   # must have 0 FAIL
```

Monitoring: `GET /metrics` (Prometheus text, `Authorization: Bearer $EM_ADMIN_API_KEY`) and
`GET /api/v1/health`. Alert thresholds and the runbook are in `docs/production-readiness.md`;
the go-live rehearsal is `docs/launch-test.md`.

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
