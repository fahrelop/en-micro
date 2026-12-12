# Launch test: the 1–3 hour go-live rehearsal

Goal: prove the MVP works end to end on real infrastructure before real scanning. That means
import → scan with a DO fleet → WordPress inventory → verified S3 export, plus surviving the
usual failures. **Every row must PASS.** Any FAIL: stop, write a failing test (Layer 1), fix,
then run the rehearsal again from the start.

## Test layers (before this rehearsal)

| Layer | What | Where | Time | Gate |
|---|---|---|---|---|
| 0 | Unit tests + fuzz (`Normalize`, analyzer) | CI, every push | < 5 min | green |
| 1 | Integration and failure injection (real PostgreSQL, fake DO, real agent) | CI (`make test-db`) | < 5 min | green |
| 2 | Local system test: controller + 3 agents + UI clicked through every page | laptop/VM | 15 min | no UI errors |
| 3 | Accuracy: ~2,000 labeled domains (1,000 WP, 1,000 not) with `emctl scan` | 1 small droplet | 15 min | precision ≥ 99%, recall ≥ 90% on responding hosts |
| 4 | Load: `emctl loadtest -agents 32 -hosts 5000000 -duration 20m` | controller VM | 20–30 min | ≥ 20k results/s, upload p95 < 2 s, 0 errors, verify PASS |
| 5 | This rehearsal | production setup | 1–3 h | all PASS |

Layer 3 how-to: put known WordPress sites in `wp.txt` and known non-WP sites in `other.txt`.
Run `emctl scan -in wp.txt -out wp.jsonl` (same for `other`). Count verdicts with `jq -r
'.findings[0].verdict // "none"' wp.jsonl | sort | uniq -c`. Turn every miss into a fixture
under `internal/analyze/wordpress/testdata/`.

## Prerequisites (day before)

- [ ] Controller VM up (4 vCPU / 8 GB minimum), PostgreSQL 16 tuned (production-readiness §4.4),
      Caddy (`deploy/Caddyfile`) or an AWS ALB with a certificate; `EM_TRUST_PROXY=1`.
- [ ] `/etc/en-micro/controller.env` complete (`docs/deploy.md`), mode 0600.
- [ ] Public site live at `https://en-micro.online`; `/scanner` shows the right abuse address.
      Settings has Info URL `https://en-micro.online/scanner` and the abuse email, and the abuse
      mailbox is monitored.
- [ ] DO token with droplet read/write, monitoring read and billing read scopes. Droplet limit ≥ 8.
- [ ] Backups: `systemctl enable --now em-backup.timer`; ran once by hand; restore test done.
- [ ] Monitoring: `/api/v1/health` uptime check + `/metrics` scrape or a cron check (alerts A1–A9).
- [ ] Test dataset in S3 (2–5 M real domains, e.g. a zone-file slice) and the UI deployed.
- [ ] Layers 0–4 green.

## Script

Fill the *Result* column as you go. Times are guidance.

| # | Time | Step | Pass criteria | Result |
|---|---|---|---|---|
| 1 | 0:00 | `emctl preflight` on the controller | 0 FAIL; WARNs understood | |
| 2 | 0:05 | Datasets → import the test dataset from S3 | `ready`; domain/duplicate/invalid counts plausible; manifest verified | |
| 3 | 0:15 | Fleet → create **1** droplet | agent online < 5 min; rDNS = droplet FQDN; UA has the info URL (check a test site log) | |
| 4 | 0:20 | Campaign on a 100k slice (or a small dataset) | completes; `emctl verify-campaign <id>` PASS; record hosts/s for 1 droplet | |
| 5 | 0:35 | Scale to 5–8 droplets; campaign on the full dataset | all agents online < 5 min; CPU 60–90%; fleet hosts/s ≈ N × single | |
| 6 | 0:45 | **Chaos 1**: reboot one droplet (Fleet → reboot) | agent back < 5 min; no blocks stuck after 3 min; 409s only briefly | |
| 7 | 0:50 | **Chaos 2**: replace one droplet | old one deleted; new one online < 5 min; new IP | |
| 8 | 0:57 | **Chaos 3**: `ssh` to a droplet, `kill -9 $(pidof em-agent)` | systemd restarts it; leases re-leased within ~2 min | |
| 9 | 1:02 | **Chaos 4**: `systemctl restart em-controller` | agents continue < 1 min; no 5xx after restart; counters keep rising | |
| 10 | 1:07 | **Chaos 5**: pause the campaign for 2 min, then resume | hosts/s → 0 while paused, back after; no expiries | |
| 11 | 1:12 | **Chaos 6**: add an opt-out for a domain in the dataset | that domain gets no new results (search results) | |
| 12 | 1:15 | **Chaos 7**: Agents → revoke one droplet's agent; Fleet → replace it | revoked agent gets 401 and stops; replacement online | |
| 13 | 1:20 | **Chaos 8**: wrong login 6× from one IP | 429 + `auth.lockout` in the audit log; the right password works after 1 min | |
| 14 | 1:25–2:30 | Let it run | stable rate; agent RSS flat; controller RSS flat; DB growth ≈ 500 B × results; Fleet cost/bandwidth ≈ DO dashboard | |
| 15 | end | Stop or finish the campaign; `emctl verify-campaign` | all PASS | |
| 16 | end | Exports → WordPress all-time | `verified`; download the `.txt.gz`; `sha256sum` = manifest; line count = verified inventory | |
| 17 | end | Import that export as a dataset | `ready`; domains = export count | |
| 18 | end | Fleet → scale to 0 | all droplets gone in the DO dashboard; agents revoked; no orphan droplets | |
| 19 | end | Run backup now: `systemctl start em-backup` | object in `internet-map/backups/`, verified | |
| 20 | end | Public site: search `app="wordpress"` and a CMS seen in the campaign; open a host; sign up; create an API key; search with it (`site` contract + smoke tests against `https://en-micro.online`) | results match the campaign; host page complete; key works; `https://en-micro.online/api/v1/health` is 404 | |
| 21 | end | Opt-out a domain from the campaign (step 11 domain) and search it on the public site | not found | |

## Abort rules (stop campaign, scale to 0, investigate)

- Error outcomes (timeout + transport) > 20% of hosts for 5 min while normal is ~10–15%. This
  can mean the network or droplet is being blocked.
- Any abuse complaint before step 14 ends.
- Projected month cost > budget, or bandwidth projection > pool.
- Any 5xx burst > 1 min, any deadlock in the PostgreSQL log, or verify-campaign FAIL.

## Results

### Load test (Layer 4) on the development container, 2026-12-11

Controller, PostgreSQL 16 and the load generator ran together on one 4-vCPU / 15 GB container
(pessimistic: they compete for CPU). Dataset uploaded through the API, campaign created, simulated
agents leased blocks and uploaded gzipped batches of 500 results (45% DNS failures, 10% timeouts,
45% HTTP, 5% WordPress).

| Run | Agents | Hosts | Results/s | Upload p95 | 409s | Errors | verify-campaign |
|---|---|---|---|---|---|---|---|
| short | 16 | 400,000 | 19,995 | ≤ 743 ms | 0 | 0 | PASS |
| soak | 32 | 5,000,000 | 41,664 avg (≈45k steady) | 0.9–1.2 s | 0 | 0 | PASS |

The 5 M run took 2 min. A 20-minute run at that rate would write ~50 M rows (~30 GB), more than
this container's disk, so the full-length soak is Layer 4 on the controller VM. Database size
after 5.4 M results plus their domains: 3.7 GB (~600 B per host).
The ceiling is the per-campaign counter row: batches queue on its row lock at commit
(`pg_stat_activity` shows `Lock/transactionid` on `campaign_outcomes`). That is acceptable at
2× the target. If it ever binds, aggregate counters in memory and flush every 2 s (plan item A2).

For scale: an 8-droplet c-4 fleet at ~2,000 hosts/s each produces ~16k results/s. The control
plane handled more than that with the load generator on the same 4 vCPUs.

### Live rehearsal

| Date | Fleet | Dataset | hosts/s | Errors | Cost | Verdict |
|---|---|---|---|---|---|---|
| | | | | | | |
