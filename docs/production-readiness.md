# Production readiness: risk register, monitoring, runbook

Rule: every production incident gets (1) a failing test, (2) the fix, (3) a row here and in
`CLAUDE.md` → "Pitfalls". Go-live needs `emctl preflight` all green and a fully passing rehearsal
(`docs/launch-test.md`).

## 1. Risk register

Status: **fixed** = code and test exist; **mitigated** = partly handled, watch it; **open** = known gap.

| # | Risk | Impact | Status / mitigation | Test or check |
|---|---|---|---|---|
| R1 | Retried or duplicate result batches double-count | Wrong dashboard and campaign numbers | fixed: idempotent upsert + deltas | `TestCountersIdempotent`, `emctl verify-campaign` |
| R2 | Agent dies holding leases | Blocks stuck | fixed: 120 s lease, renewed by heartbeat; expiry loop every 15 s; max 5 attempts | `TestLeaseExpiryAndStop`, `TestFailureAgentDiesControllerRestarts` |
| R3 | Stale agent overwrites a re-leased block | Corrupted results | fixed: generation fencing → 409 | `TestCountersIdempotent`, e2e |
| R4 | Counter rows contend at fleet scale | Slow ingest, lease expiries | mitigated: sorted batch upserts. Load test: ~45k results/s with 32 simulated agents on a 4-vCPU box (see §5). The counter row lock is the ceiling. | `emctl loadtest` |
| R5 | Results table fills the disk (~600 B/host incl. domains, ~7 GB per 12 M-host campaign) | DB down | mitigated: `EM_RESULTS_RETENTION_DAYS` (default 30) prunes hourly; inventory, counters and the `assets` search index are kept (~800 B per live host, ~4 GB for 5 M live hosts, grows only with new hosts); disk alert at 80% | alert A5 |
| R6 | Small droplet OOM (unbound caches) | Agent restarts | fixed: caches sized to ~10% of RAM | `TestUserDataIsValidBash` |
| R7 | cloud-init fails (apt mirror, controller unreachable, checksum mismatch) | Droplet billed but idle | fixed: fleet flags `agent_stuck` after 10 min → "replace" | Fleet page |
| R8 | DO API errors or limits (429, droplet limit, 401) | Autoscale spam, partial creates | fixed: exponential backoff 1→30 min, error shown in the fleet view; budget and limit checked before create | `TestAutoscaleBackoff`, e2e fleet |
| R9 | DO token leak | Account takeover and costs | fixed: AES-GCM at rest, write-only API, never logged; least-scope token | preflight |
| R10 | Admin brute force | Takeover | fixed: 5 failures/min per IP and per user → 429 + audit `auth.lockout`; bcrypt | `TestLoginLimiter` |
| R11 | CSRF on the admin API | Unwanted actions | fixed: SameSite=Lax cookie + JSON/multipart-only + `Sec-Fetch-Site` check | `TestCSRF`, e2e |
| R12 | Admin API exposed to the internet | Attack surface | mitigated: `EM_ADMIN_ALLOW_CIDRS`, or the Caddy `remote_ip` rule | `TestAdminAllowAndClientIP` |
| R13 | Spoofed X-Forwarded-For | Bypassed IP limits | fixed: last hop only, and only with `EM_TRUST_PROXY=1` | same |
| R14 | Abuse complaints from scanned networks | DO suspends the account | mitigated: identifiable UA + rDNS + info/opt-out page, per-IP limit 4, opt-out applied at lease time, droplet "replace" | launch checklist |
| R15 | Scanning private or metadata IPs (SSRF via DNS) | Abuse / cloud metadata access | fixed: public-IP filter after resolution and on every redirect; all IANA special-purpose ranges refused, including IPv6 transition ranges that embed IPv4 (6to4, Teredo, NAT64) | `dnsx.TestPublicIP`, `fetch.TestRedirectToNonPublicIsBlocked`, `pipeline.TestBlocksPrivateAddresses` |
| R16 | Controller restart mid-campaign | Lost work | fixed: state is in PostgreSQL; leases expire and are re-leased; imports and exports marked failed and retried | launch chaos step |
| R17 | S3 outage during import or export | Partial data | fixed: verified uploads (head + manifest read-back); status `failed`, retry | export/import tests |
| R18 | Bandwidth overage | Cost | mitigated: uploads gzipped; Fleet page shows pool, used and projected (outbound only) | Fleet page vs DO dashboard |
| R19 | Clock skew between controller and DB | Premature lease expiry | mitigated: lease times use DB `now()`; preflight checks skew | preflight |
| R20 | Detection false positives or negatives | Bad product data | mitigated: evidence-based verdicts; accuracy test (Layer 3) before launch | launch test step 3 |
| R21 | Dashboard polling load (`count(*)` over wp_inventory) | DB CPU | mitigated: 3 s shared stats cache | — |
| R22 | Lost database | Lost inventory | mitigated: nightly `pg_dump` (without raw results) to S3; restore test | `deploy/em-backup.*` |
| R23 | Agent binary rollout breaks every droplet | Fleet down | mitigated: checksum-verified download; roll back by restoring the old binary (agents follow the checksum) | runbook §4.7 |
| R24 | Load test was run on one box (controller, DB and load generator share 4 vCPUs) | Real ceiling unknown | open: re-run on the production VM during the rehearsal | launch test |
| R26 | Operator-fixable errors shown as "internal error" | Slow incident response | fixed: fleet errors wrapped (`ErrInvalid` 400 / `ErrSetup` 409), DO errors 502 with DO's message | `TestFailureDigitalOceanErrors` |
| R27 | Dataset format quirks (`;` CSV, BOM, CRLF, gzip) | Silent empty imports | fixed; empty or all-invalid files fail with "no valid domains found" | `TestFailureImportEdgeCases` |
| R28 | Public search abused (scraping, expensive queries) | DB CPU, data resold | mitigated: anonymous 10 results and 30 requests/hour per IP; free accounts 1,000 results/day; totals capped at 10,000; 5 s statement timeout → 422; facets over the first 10,000 matches | `api.TestLensSearchAnonymous`, `TestLensAccounts` |
| R29 | SQL injection through the query language | Data loss or leak | fixed: `internal/query` emits fixed fragments + bind parameters only; read-only transaction | `query.FuzzQuery`, `api.TestLensEveryFieldRunsInPostgres` |
| R30 | Public account takeover / admin reach | Abuse under someone's account | mitigated: bcrypt, 5 failed logins/min per IP and email, hashed sessions and keys, separate tables and cookie from admin; Google/GitHub sign-in gives verified emails; no email reset for password accounts yet (operator: `emctl lens-user reset-password`) | `api.TestLensAccounts` |
| R31 | Sign-in with Google/GitHub abused: login CSRF, forged or replayed tokens, open redirect, an address registered by a squatter before its owner | Wrong person in an account | fixed: one-time state bound to a cookie, PKCE, ID token signature/issuer/audience/expiry/nonce checks, verified emails only, same-site `next` only; linking to an unverified password account removes its password, sessions and API key | `api.TestOAuth*` (each check also proven by removing it) |
| R25 | Single controller VM | Downtime stops scanning (agents retry) | accepted for MVP; agents back off and resume | — |

## 2. Metrics (`GET /metrics`, Prometheus text, admin auth)

Scrape with `Authorization: Bearer $EM_ADMIN_API_KEY`. Key series:

| Metric | Meaning |
|---|---|
| `em_results_ingested_total`, `em_result_batches_total` | throughput (rate it) |
| `em_results_ingest_seconds` (histogram) | DB time per batch |
| `em_result_conflicts_total` | 409s: leases lost (expected only after a kill, restart or stop) |
| `em_result_errors_total`, `em_http_5xx_total` | failures |
| `em_blocks_leased_total`, `em_lease_requests_total`, `em_heartbeats_total` | agent activity |
| `em_agents_online`, `em_agents_total`, `em_campaigns_running`, `em_queue_blocks{state}` | fleet/queue state |
| `em_hosts_per_second` | scan rate (5 min window) |
| `em_db_pool_acquired`, `em_db_pool_max`, `em_db_pool_wait_seconds_total` | DB pool saturation |
| `em_login_failures_total`, `em_login_lockouts_total` | auth attacks |

No Prometheus? A cron `curl` + `grep` works, as does any uptime monitor on `/api/v1/health`.

## 3. Alerts (thresholds)

| ID | Condition | Action |
|---|---|---|
| A1 | `/api/v1/health` not `ok` for 2 min | §4.1 |
| A2 | `em_agents_online` < expected fleet size for 5 min | §4.2 |
| A3 | 409 rate > 5% of batches for 10 min, or `em_queue_blocks{state="leased"}` not shrinking | §4.3 |
| A4 | ingest p95 > 2 s for 5 min, or pool acquired = max | §4.4 |
| A5 | disk > 80% on the controller | §4.5 |
| A6 | export `failed` | §4.6 |
| A7 | fleet view `autoscale.last_error` set, or `agent_stuck` true | §4.2 |
| A8 | `em_login_lockouts_total` increasing | check the audit log; consider `EM_ADMIN_ALLOW_CIDRS` |
| A9 | projected month cost > budget, or projected bandwidth > pool | scale down |

## 4. Runbook (symptom → cause → fix)

### 4.1 Controller unhealthy
- `db: error`: `systemctl status postgresql`, check disk (`df -h`), check the connection limit.
  The controller reconnects by itself.
- `s3: error`: check credentials and bucket region (`emctl preflight`). Imports and exports fail
  cleanly; retry them after the fix.
- Process down: `journalctl -u em-controller -n 200`. systemd restarts it within 3 s. Agents
  keep their leases for 120 s and retry with backoff.

### 4.2 Agents offline or stuck
- Droplet `agent_stuck`: use **replace** (new droplet, new IP). To debug instead: `ssh root@ip`,
  then `journalctl -u em-agent -n 100` and `cat /var/log/cloud-init-output.log`. Common causes:
  `EM_PUBLIC_URL` unreachable, checksum mismatch (binary changed while booting), apt mirror down.
- All agents offline at once: the controller URL or certificate is broken (check Caddy and DNS),
  or the binary checksum changed to a broken build (§4.7).
- Agent is online but hosts/s is 0: no running campaign or no pending blocks. Check that opt-out
  did not remove everything.

### 4.3 Leases expiring or many 409s
- Agents are overloaded (CPU 100%): lower concurrency (`EM_DNS_WORKERS`, `EM_HTTP_WORKERS`) or
  use a bigger size.
- The controller is too slow to accept uploads (§4.4). The agent keeps retrying, but the lease
  expires after 120 s without a heartbeat.
- A few 409s after a kill, reboot, restart or stop are normal. They mean the fencing works.

### 4.4 Slow ingest
- `em_db_pool_acquired == em_db_pool_max`: raise `pool_max_conns` in `EM_DATABASE_URL` (default
  16) and PostgreSQL `max_connections`.
- Check `pg_stat_activity` for lock waits. A deadlock is a bug: capture the log and add a test.
- Check the disk: results tables grow at ~500 B/row. Run `VACUUM (ANALYZE) results` after big prunes.
- PostgreSQL tuning for an 8 GB VM: `shared_buffers=2GB`, `effective_cache_size=6GB`,
  `wal_compression=on`, `max_wal_size=8GB`, `checkpoint_timeout=15min`,
  `synchronous_commit=off` (acceptable: losing the last ~0.5 s only means a few batches get re-scanned).

### 4.5 Disk filling
- Lower `EM_RESULTS_RETENTION_DAYS` and restart. The prune runs at startup and then hourly.
- Delete old datasets (the S3 copy remains and can be re-imported from S3).
- `EM_DATA_DIR/tmp` holds import staging files. Interrupted imports are cleaned when retried.

### 4.6 Export failed
- Read `error` on the export. Usually S3 permissions or the network. Retry (`POST /exports`).
  The previous `latest.json` stays valid until a new export is verified.

### 4.7 Bad agent release
- Put the previous `em-agent` binary back at `EM_AGENT_BINARY`. Agents compare the checksum on
  each heartbeat, exit, and systemd's `ExecStartPre` downloads the restored build.
- Agents that crash before their first heartbeat cannot self-update: use **replace** on them.

### 4.8 Abuse complaint
1. Reply within 24 h from the abuse mailbox.
2. Add the domain or network to opt-out (it applies from the next lease).
3. If DO forwards it, answer the DO ticket with the scanner info page URL.
4. If a droplet IP gets blocklisted, **replace** it.

### 4.9 Restore from backup
```sh
aws s3 cp s3://$BUCKET/internet-map/backups/em-YYYYMMDD-HHMM.dump .
sudo -u postgres createdb -O em em_restore
pg_restore -d em_restore -j4 em-YYYYMMDD-HHMM.dump
# point EM_DATABASE_URL at em_restore, restart; results rows are not in backups (by design)
```
Do a restore test once before launch and write down how long it took.

## 5. Recorded measurements

| Date | Test | Setup | Result |
|---|---|---|---|
| 2026-12-11 | `emctl bench` (agent pipeline, local fake TLS sites) | 4 vCPU, 30k hosts, 60% dead | ~2,000 hosts/s per 4 vCPU |
| 2026-12-11 | `emctl loadtest` short run | controller + PostgreSQL 16 + load generator on one 4-vCPU box, 16 agents, 400k hosts | 19,995 results/s, upload p95 ≤ 743 ms, 0 errors, verify PASS |
| 2026-12-11 | `emctl loadtest` 5 M | same box, 32 agents, 5 M hosts | 41,664 results/s avg, upload p95 ≈ 1 s, 0 errors, 0 409s, verify PASS; DB 3.7 GB |
| 2026-12-12 | `emctl bench -hosts 30000`, before and after the CMS analyzer | 4 vCPU, 60% dead | 2,790 → 2,590 hosts/s (−7%); bytes read unchanged (WordPress early exit kept); synthetic pages have 1,500 assets each, real pages ~100 |
| 2026-12-12 | `emctl loadtest -agents 16 -hosts 400000` with the `assets` index upsert | same 4-vCPU box | 19,997 results/s (before: 19,995), upload p95 621 ms, 0 errors, verify PASS; 180k assets, 140 MB |
