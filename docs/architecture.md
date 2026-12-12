# Architecture

```
Datasets (upload CSV/TXT, S3 objects, third-party URL, Common Crawl vertices)
   │ normalize (IDNA, strip URL parts) → de-duplicate in PostgreSQL → gzip → S3 (content-addressed + manifest)
   ▼
Controller (Go) ── PostgreSQL ── S3
   │  campaigns split into blocks of 2,000 hosts; agents lease blocks (120 s, renewed by heartbeat)
   ▼
Agents on 5–8 DigitalOcean droplets
   lease → DNS stage → HTTP stage → WordPress + CMS analyzers → batched upload (500 results)
   ▼
results + per-campaign counters + wp_inventory + assets (one row per canonical host each)
   ▼
Export: verified hosts → internet-map/datasets/<sha>/wordpress-all-time.txt.gz (+ JSONL details, latest.json)
```

## Why it is fast

- **Two-stage pipeline** (`internal/pipeline`): many cheap DNS workers (512×CPU) feed fewer
  HTTP workers (192×CPU). Most of any big domain list no longer resolves (90% NXDOMAIN in the
  old benchmark); dead names never occupy an HTTP slot.
- **Local unbound cache on every droplet**, configured by cloud-init, plus an in-process
  single-flight cache (`internal/dnsx`). The systemd-resolved stub is bypassed.
- **Early exit** (`internal/analyze`): the body is tokenized once and shared by analyzers;
  reading stops as soon as every analyzer is done. A verified WordPress site stops at `<body>`
  (the version is in `<head>`); a `Link: rel="https://api.w.org/"` header proves WordPress
  before any body byte. Pages are capped at 64 KiB and never stored.
- **No keep-alive** (every target is a new origin) and HTTP/1.1 only, so there is no idle
  connection bookkeeping; at most one IPv4 + one IPv6 dial per host.
- **Per-IP politeness without stalls**: shared hosting puts thousands of WordPress sites on one
  IP. At most N (default 4) concurrent requests per IP; a worker that hits a busy IP parks the
  host in a small backlog and takes other work instead of blocking.
- Kernel tuning (ports, TIME_WAIT reuse, conntrack, file descriptors) in cloud-init.
- **One CMS per site**: WordPress and the generic CMS analyzer (`internal/analyze/cms`, 26
  CMS/site builders from our own fingerprint table) form an exclusive group. When one verifies,
  the other stops, so adding CMS detection did not remove the WordPress early exit. Asset URLs are
  pre-filtered with a two-byte marker table, so a page with no CMS costs ~0.1 µs per asset.
- Plugin/theme collection (reads whole pages) runs in a separate pipeline only for
  campaigns that ask for it, so the fast path stays fast.

`emctl bench` measures the engine offline against a local TLS server that impersonates
thousands of hosts (WordPress, plain, slow, dead).

## Search index (`assets`)

One row per canonical host (leading `www.` stripped) that answered HTTP: IP, status, final URL,
`Server`/`X-Powered-By`/`Content-Type`, TLS facts, the strongest CMS with its verdict, every detected
technology (`techs`, GIN-indexed) with versions, and WordPress components. Written in the same
transaction as the results, from a staged copy in host order. A newer observation replaces the row; a
retried or late older batch changes nothing. Results retention never prunes it; opt-outs delete from it.
Host substring search uses a `pg_trgm` index. ~800 B per host including indexes.

## Public product: en-micro lens

`site/` (Next.js, `en-micro.online`) → `/api/lens/v1` (`internal/api/lens.go`) → `internal/query`
compiles the FOFA-style query to parameterized SQL → `assets`. Public accounts, sessions and API keys
are separate tables from the admin's (`lens_*`); plan limits are enforced per IP (anonymous, in
memory) and per account (daily results, in `lens_usage`). Contract: `docs/lens-api.md`.

## Correctness rules

- Block leases are **fenced by generation**: a stale agent (expired lease, re-leased block)
  gets HTTP 409 and can never overwrite newer work. Expired leases return to the queue;
  after 5 attempts a block is abandoned.
- Results are idempotent per `(campaign, host)`. Counters are updated in the same transaction.
- WordPress verdicts: `verified` (generator meta, REST API link/header, or wp-content +
  wp-includes on the same origin), `probable` (weaker or cross-host evidence), `no_evidence`,
  `unknown` (not HTML / no response — never a claim of absence). Third-party/CDN assets are ignored.
- Private, reserved and non-public addresses are refused at DNS and dial time (SSRF-safe).
- Opt-outs are enforced when blocks are leased, so they apply to every dataset immediately.

## Agent protocol (`/agent/v1`, bearer agent token)

| Call | Purpose |
|---|---|
| `POST hello` | register version; receive scan config (User-Agent, per-IP limit, timeout, body cap, agent binary checksum) |
| `POST lease {max}` | receive up to 16 blocks `{block_id, generation, campaign_id, options, hosts}` |
| `POST results {block_id, generation, final, results}` | upload a batch; `final` completes the block; 409 = drop the block |
| `POST heartbeat {stats, leases}` | renew leases, report hosts/s, CPU, memory, network; receive blocks to cancel |
| `GET binary`, `GET binary.sha256` | agent self-upgrade (installed by a root pre-start hook) |

## Billing (architecture only)

Tables `billing_plans`, `billing_accounts`, `billing_invoices` (USDT amount, network such as
TRC-20, per-invoice deposit address, confirmations, tx hash) and `billing_ledger` (credits).
Flow: create invoice → chain watcher confirms the deposit after N confirmations → ledger credit.
Not implemented until there is a public search product to sell.
