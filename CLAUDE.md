# CLAUDE.md — notes for AI assistants (and humans) working on en-micro

en-micro is the backend of **Internet Map**, a Shodan/FOFA-style search engine for internet
assets. Phase 1 fingerprints websites at L7, WordPress first. A Go controller (PostgreSQL +
S3) hands domain blocks to a fleet of Go agents running on DigitalOcean droplets. The admin UI
(Next.js in `web/`, admin only) talks only to the real controller: there is no mock. The public
product is **en-micro lens** (en-micro.online): a FOFA-style search over the `assets` index, served by
`/api/lens/v1` (contract `docs/lens-api.md`) and the public site in `site/`. Next.js proxies
`/api/*` to `EM_API_URL`; in production Caddy routes `/api/*`, `/agent/*` and `/metrics` straight
to the controller on the same domain. The UI contract is `docs/api.md`, mirrored by the zod
schemas in `web/lib/api/schemas.ts`.

Read before changing anything: `docs/architecture.md`, `docs/api.md`,
`docs/production-readiness.md` (risks and runbook), `docs/launch-test.md` (go-live rehearsal).

## Package map and data flow

```
dataset file/S3/URL ──► dataset.Importer ──► normalized .txt.gz in S3 (blob.UploadVerified)
                                         └─► store.LoadDomains (domains table)
campaign create ──► store.CreateCampaign ──► blocks of 2,000 hosts
agent ──lease──► store.LeaseBlocks (opt-out filtered) ──► agent pipeline:
      dnsx (cached, single-flight) ► fetch (1 GET, HTTPS→HTTP, ≤3 redirects, TLS unverified)
      ► analyze.Run (+ wordpress and cms analyzers, early exit) ──results (gzip)──► store.SubmitResults
store.SubmitResults ──► results, wp_inventory, assets (search index), counters (campaign_outcomes, campaign_minutes)
export.Exporter ──► wordpress-all-time.txt.gz + JSONL details in S3, verified by read-back
fleet.Manager ──► DigitalOcean API (create/delete/act on droplets tagged en-micro-agent)
```

| Path | What |
|---|---|
| `cmd/controller` | HTTP server and background loops (lease expiry 15 s, autoscale 1 min, retention 1 h) |
| `cmd/agent` | agent binary (env `EM_CONTROLLER_URL`, `EM_AGENT_TOKEN`) |
| `cmd/emctl` | operator CLI: `scan`, `bench`, `preflight`, `verify-campaign`, `loadtest`, `backup-upload` |
| `internal/analyze` (+`/wordpress`, `/cms`) | streaming HTML analyzers; verdicts verified/probable/no_evidence/unknown. `cms` = our own fingerprint table (`rules.go`) for 26 other CMS/site builders; WordPress and cms are one exclusive group (a site runs one CMS), so a verified site still stops reading at `<body>` |
| `internal/fetch` | one bounded HTTP fetch per host; outcome classes; TLS facts |
| `internal/dnsx` | resolver with cache, single-flight, public-IP filter |
| `internal/pipeline` | DNS stage → HTTP stage, per-IP limiter |
| `internal/agent` | lease/feed/collect/upload/heartbeat loops |
| `internal/dataset` | `Normalize`, format detection, importer |
| `internal/blob` | S3 and local-dir object store, content-addressed verified uploads |
| `internal/export` | WordPress snapshot export to S3 |
| `internal/store` | PostgreSQL: migrations, datasets, campaigns, leasing, results, settings, auth, agents |
| `internal/fleet` (+`/do`) | DigitalOcean client, cloud-init, fleet manager (budget, autoscale) |
| `internal/query` | lens search language → parameterized SQL over `assets` (`FuzzQuery` proves values never reach the SQL text) |
| `internal/api` | `/api/v1` admin API, `/agent/v1` agent protocol, `/metrics`, security middleware; `lens.go` = public `/api/lens/v1` (search, stats, host, accounts, API keys, plan limits); `oauth.go` = Google (OIDC) and GitHub sign-in |
| `web/` | admin UI: pages in `app/(admin)`, API client + zod schemas in `lib/api`, smoke test in `scripts/smoke.mjs` |
| `site/` | public site **en-micro lens**: search, host, docs, accounts, scanner page; proxies only `/api/lens/*`; zod mirror of `docs/lens-api.md` in `lib/api/schemas.ts` |
| `deploy/` | `install.sh` (one-command install/upgrade), systemd units, Caddyfile, backup script |

## How to test

```sh
make test       # vet + unit tests with -race (no database needed; DB tests skip)
make test-db    # everything, including store and the end-to-end API test (needs PostgreSQL)
make bench      # local synthetic scan benchmark (no internet traffic)
make fuzz       # 60 s each: FuzzNormalize, FuzzAnalyzer, FuzzCMS, FuzzQuery (CI runs them too)
make web-test   # UI typecheck, lint, unit tests
make contract   # UI zod schemas vs a running controller (EM_LIVE_URL, EM_LIVE_KEY)
make smoke      # browser test of every page against a running UI + controller
make site-test  # public site typecheck, lint, unit tests
make site-contract  # site zod schemas vs a running site + controller (EM_LIVE_URL)
make site-smoke     # browser test of the public site (BASE_URL)
```
CI's `integration` job runs the real stack (controller, PostgreSQL, built admin UI and public site)
with both contract and browser tests. Any Go response change that breaks a UI schema fails there.
`make test-db` reads `TEST_DB` (default: a local socket at `/var/tmp/empg:5433`, db `emtest`).
In a fresh container, start PostgreSQL 16 first. Each test gets its own schema
(`internal/store/storetest`), so packages can run in parallel.

Load test against a real controller: `emctl loadtest -agents 16 -hosts 2000000 -duration 20m`.
It needs `EM_URL` and `EM_ADMIN_API_KEY`. Never run it against a controller with real agents
online.

## Invariants: never break these

1. **Lease fencing.** Every block lease bumps `generation`. Results, renewals and finals must
   match (block_id, agent_id, generation, state=leased). Otherwise return `ErrConflict` (HTTP 409)
   and the agent drops the block.
2. **Idempotent results; counters move only by deltas.** Results are unique per
   (campaign_id, host). `insertResults` locks existing rows in host order, then upserts, then
   applies deltas: a new row is +1; a changed outcome is −old +new; an unchanged retry is 0.
   Never `count += n` blindly. Verify with `store.VerifyCampaign` (`emctl verify-campaign`).
3. **Deterministic lock order.** Multi-row writes (results, counters, wp_inventory, assets) are sorted
   by key to avoid deadlocks between concurrent agents.
4. **Response bodies are never stored.** Only headers, findings, TLS facts and timing.
5. **Non-public IPs are refused** (dnsx `PublicIP`). Scanning must never reach private,
   loopback or metadata addresses. `AllowPrivate` exists only for tests.
6. **Opt-out applies at lease time** (`LeaseBlocks`), so it covers old datasets immediately, and
   `AddOptOut` deletes the domain and its subdomains from `assets` in the same transaction.
7. **DO actions only touch droplets tagged `en-micro-agent`** (`Manager.owned`).
   Budget and droplet-limit checks run before every create.
8. **Secrets never leave**: DO token (AES-GCM with `EM_SECRET_KEY`), agent tokens and session
   tokens (stored hashed), S3 keys. Never log them, never return them from the API (the agent
   token is shown once on create).
9. **`docs/api.md` is the UI contract.** Change the doc, the Go response and
   `web/lib/api/schemas.ts` in the same commit. Add fields; don't rename or remove them. No
   `null` where the contract shows an object or number (use `{}`/`0`/`""`, or make the schema
   nullable and render "—").
10. **Migrations are append-only** (`internal/store/migrations/NNNN_*.sql`). Never edit an
    applied migration. Migrations run under an advisory lock at startup.
11. **S3 layout is shared with the older Internet Map deployment**: `internet-map/datasets/<sha256>/<name>`
    plus `.manifest.json` (`internet-map-dataset-v1`). Uploads are verified by read-back.
12. **Public and admin never mix.** Lens accounts, sessions (`lens_session`), keys (`eml_…`) and
    Google/GitHub identities live in `lens_*` tables and only work on `/api/lens/v1`; admin sessions
    and the admin key mean nothing there. A lens route never calls admin code paths that change state.
    Linking a provider identity to a password account whose email was never verified must first remove
    that account's password, sessions and API key (`store.LensOAuthLogin`).
13. **Search SQL is built only by `internal/query`**, from fixed fragments with every value as a bind
    parameter, under a 5 s `statement_timeout` (`store.searchTx`). Never format user input into SQL.

## Pitfalls already hit (each has a regression test)

| Pitfall | Test |
|---|---|
| Retried batch or re-leased block double-counted counters | `store.TestCountersIdempotent` |
| `SELECT … FOR UPDATE` in the same statement as the upsert skipped rows (the snapshot does not see the upsert's own changes): lock in a separate statement | `store.TestCountersIdempotent` |
| `GROUP BY 2` grouped by an aggregate in the reconciliation SQL | `store.TestCountersIdempotent` (VerifyCampaign) |
| A test helper named `TestX(*testing.T) *T` is treated as a test by Go | n/a (named `testDB`) |
| Parallel packages sharing one test database made the suite flaky | `storetest` per-test schema |
| TLS verification failures hid WordPress sites behind bad certs | `pipeline` test asserts `hostname_mismatch` is recorded |
| X-Forwarded-For first entry is client-controlled: use the last hop | `api.TestAdminAllowAndClientIP` |
| Unbound cache sized for big droplets would OOM small ones | `fleet.TestUserDataIsValidBash` |
| Autoscale retried a failing create every minute | `fleet.TestAutoscaleBackoff` |
| `;`-separated CSV previewed fine but imported 0 rows (OpenRows re-detected the separator from comma-joined preview rows) | `TestFailureImportEdgeCases` |
| Excel BOM glued to the first header/domain | `TestFailureImportEdgeCases` |
| Fleet misconfiguration (no agent binary, no public URL, bad size) answered `500 internal error`, hiding the cause | `TestFailureDigitalOceanErrors` |
| UI crashed on real data: `null` agent `net_mbps`/`ip` before the first heartbeat, numeric opt-out/audit ids, `null` result timing, `null` month-to-date cost, `null` dataset `s3_key` while importing | `web/lib/api/contract.live.test.ts` (CI integration) |
| The public-IP filter accepted IPv6 transition ranges that embed IPv4 (6to4 `2002::/16`, Teredo, NAT64 local-use) and site-local `fec0::/10`: a redirect to `[2002:a9fe:a9fe::1]` got a response | `dnsx.TestPublicIP`, `fetch.TestRedirectToNonPublicIsBlocked` |
| `host(ip)` in the asset column list made `ORDER BY host` ambiguous: every search failed | `api.TestLensEveryFieldRunsInPostgres` |
| Query text drawn with font ligatures (`!=` as `≠`, `==` as one bar) misled users about what to type | `site/app/globals.css` disables ligatures in mono text |
| Public site header 7 px wider than a 390 px phone with DejaVu fonts (CI); local fonts were narrower and hid it | `site/scripts/smoke.mjs` phone step forces DejaVu fonts |
| Fuzz harness `rebuild` wrapped every `&&` in parentheses, so a valid 10-term query came back nested past the 8-level limit | `query.TestRebuildKeepsStructure` |
| Invalid UTF-8 produced a punycode host that did not normalize to itself (export → re-import lost it) | `FuzzNormalize` corpus `testdata/fuzz/FuzzNormalize/81336eb74822fbd1` |

Failure-injection tests live in `internal/api/failure_test.go` (scripted fake agent, harness
with controller restart, S3 fault injection, fake DO). Add new incident reproductions there.

## Working rules

- **CMS fingerprints are our own** (`internal/analyze/cms/rules.go`). Don't copy third-party rule
  sets. Every rule needs a verifying case in `cms_test.go` (`TestEveryRuleIsTested` enforces it),
  and a weak signal needs a look-alike case that must not verify.

- **Every production bug gets a failing test first**, then the fix, then a row in the table
  above and in `docs/production-readiness.md`.
- Errors the operator can fix must reach the UI with a message: wrap them in a sentinel that
  `api.fail` maps to 4xx (`fleet.ErrInvalid` → 400, `fleet.ErrSetup` → 409). A bare
  `errors.New` becomes `500 internal error`.
- Run `make test-db` before every push. CI runs vet, race tests with PostgreSQL, and fuzzing.
- Keep the agent protocol backward compatible within a release. Old agents get upgraded by
  checksum on heartbeat, but during a rollout both versions talk to the controller.
- Think about scale: a full campaign is about 12 M hosts and a fleet does about 8k hosts/s.
  Every per-result SQL statement runs millions of times, and every agent request is multiplied
  by the fleet size.
- DigitalOcean bills **outbound** transfer. Agent uploads are outbound, so they are gzipped.
- Push to the session's branch only. No PRs unless asked. Never commit `.env` files or keys.
