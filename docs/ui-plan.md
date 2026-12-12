# en-micro Lens admin UI: plan

The admin UI is the operator console for the scanner. It consumes the Admin API v1 contract in
[`docs/api.md`](api.md) and lives in [`web/`](../web). Until the Go controller (`cmd/controller`)
exists, it runs against a built-in mock API that returns records shaped exactly like the contract's.

Scope: datasets, campaigns, results, WordPress inventory, exports, agents, the DigitalOcean fleet,
scanner settings, opt-out and audit. Billing (`/billing/*`) is reserved by the contract and not built.
A public, Shodan-style search UI is out of scope until the backend defines its API.

## Stack

| Concern | Choice |
|---|---|
| Framework | Next.js 15 (App Router), React 19, TypeScript 5 |
| Styling | Tailwind CSS 3 with a small in-repo kit (`web/components/ui.tsx`); no component library |
| Data | TanStack Query 5. Live views poll with `refetchInterval` (2 s, 3 s or 5 s), and mutations invalidate queries |
| Types | zod schemas per contract object (`web/lib/api/schemas.ts`); TS types are inferred |
| Charts | Recharts for time series; plain HTML bars for breakdowns |
| Tests | Vitest (unit and mock-contract), Playwright smoke (`web/scripts/smoke.mjs`) |

## How the UI talks to the backend

```
browser ──/api/v1/*──► Next.js ──┬─ EM_API_URL set   → rewrite to ${EM_API_URL}/api/v1/*  (real controller)
                                 └─ EM_API_URL unset → app/api/v1/[...path]/route.ts     (mock API)
```

- The browser only calls same-origin `/api/v1/...`, so the `em_session` HttpOnly cookie works without CORS.
- `web/lib/api/client.ts` sends `credentials: include` and turns `{"error":{"code","message"}}` into an `ApiError`.
  A `401` on any non-auth route sends the user to `/login?next=…`.
- Lists use the contract's `{items, next_cursor}` with `?cursor=&limit=`. Tables show a "Load more" button.
- `web/lib/api/endpoints.ts` has one function per contract row. `web/lib/api/hooks.ts` wraps them as Query hooks.

### What the UI expects from the controller (beyond `docs/api.md`)

- `POST /auth/login` sets `em_session` with `Path=/`, so the cookie is sent through the Next.js proxy.
- Pagination cursors are opaque strings; the UI never parses them.
- Campaign action rules match this table. The UI disables invalid buttons, and the controller should answer `409` otherwise:

  | action | allowed from |
  |---|---|
  | pause | running, queued |
  | resume | paused |
  | stop | running, paused, queued (→ `stopping` → `stopped`) |

- `409` error codes the UI shows verbatim: `budget_exceeded`, `droplet_limit`, and `conflict` (dataset in use, already imported, export already running).
- `/wordpress/export.csv` is opened as a plain link with the current filters, so it must accept cookie auth on `GET`.

## Pages

| Route | Contract | Content |
|---|---|---|
| `/login` | `POST /auth/login` | Sign-in form |
| `/` | `/stats`, `/health` | Hosts/s, totals, WordPress counts, queue, agents, cost tiles; outcomes in the last hour; running campaigns |
| `/datasets` | `/datasets`, `/datasets/s3`, `preview`, `upload`, `import-s3`, `import-url` | Table with filters. The "Add dataset" dialog has Upload (preview → pick column → upload), From S3 and From URL tabs |
| `/datasets/[id]` | `get`, `sample`, `delete` | Counts, provenance, sha256/S3 key, sample domains, delete (`409` when in use) |
| `/campaigns` | `list`, `create` | Progress table and a "New campaign" dialog (datasets, `components`, `only_new`) |
| `/campaigns/[id]` | `get`, `pause`/`resume`/`stop`, `timeseries` | Progress, ETA, outcome breakdown, WordPress counts, hosts/s and WordPress/min charts (two charts, never a dual axis) |
| `/results` | `/results` | Filter by campaign, outcome and host. A row drawer shows headers, the WordPress finding and the timing breakdown |
| `/wordpress` | `/wordpress`, `summary`, `export.csv` | Charts by version and top components; filtered table; CSV export of the current filters |
| `/exports` | `/exports` | List and "New all-time WordPress export"; running exports poll |
| `/fleet` | `/fleet/*` | Account, cost vs budget, bandwidth pool, droplet table with actions, create, scale-to-N, autoscale settings, write-only DO token |
| `/agents` | `/agents` | Live table; add a manual agent (token shown once); revoke |
| `/settings` | `/settings`, `/optout` | Scanner politeness settings; opt-out list |
| `/audit` | `/audit` | Paginated audit log |

## Mock API (`web/mock/`)

- It's deterministic seed data: 6 datasets, 5 campaigns in every interesting state, 6 droplets and 7 agents (one offline), a
  2,000-row WordPress inventory sample and 5,000 scan results.
- Outcome names come from `internal/fetch/fetch.go`, and verdicts from `internal/analyze/analyze.go`.
- State advances on each request. Running campaigns progress (mock time runs `EM_MOCK_SPEED`×, default 20), and imports,
  new droplets, exports, queued and stopping campaigns finish after a few seconds.
- It implements every route in `docs/api.md`, including auth, filters, pagination, CSV export, multipart preview/upload and the `409`s.
- Every mock response is validated against the zod schemas (`EM_MOCK_VALIDATE=0` turns this off), so contract drift
  shows up in tests.
- Dev credentials: `admin` / `admin` (`EM_MOCK_USER`, `EM_MOCK_PASS`). The bearer key is `em_mock_admin_key`.

## Contract notes for the backend session

1. **Result `timing`.** `docs/api.md` shows `{"total_ms": 412}`, but `fetch.Result.Timing` serialises
   `dns_ms`, `connect_ms`, `tls_ms`, `ttfb_ms` and `total_ms`. The UI accepts any subset and shows a breakdown when present.
   Please confirm the full set is sent.
2. **Nullable fields.** The UI treats these as nullable: `dataset.ready_at` and `error`; `campaign.eta_seconds`,
   `started_at` and `finished_at`; result `status`, `final_url`, `ip`, `headers` and `wordpress` (absent for non-HTTP
   outcomes); inventory `version`, `ip` and `server`; export `domains`, `bytes`, `sha256` and `s3_key` until verified;
   `agent.last_heartbeat`; `fleet.account` when not configured; `droplet.ip` while `new`; `droplet.agent`.
3. **Fleet when no token is set.** The UI expects `GET /fleet` to return `configured: false` with an empty `droplets`, and shows
   token setup first. Fleet mutations should answer `409 not_configured`.
4. **`/wordpress/summary` versions.** The UI groups by whatever `version` strings arrive. The mock buckets by
   major.minor (`6.6`) and uses `unknown` for rows without a version.

Found while running the UI against the real controller (the UI already copes with all of these):

5. **Numeric ids.** Opt-out and audit entries return `id` as a JSON number; the contract says IDs are strings. The UI
   accepts both and converts to string.
6. **`null` instead of empty.** Go nil slices and maps serialise as `null`: agent `concurrency` and `net_mbps`, finding
   `evidence`/`components`, inventory `components`, `fleet.droplets`, `settings.ssh_keys`, preview rows, timeseries
   points, page `items`. Also nullable in practice: dataset `sha256`/`s3_key` (before upload), agent `ip`/`version`,
   inventory `campaign_id`, result `headers`/`wordpress`/`timing`/`tls`, `month_to_date_usd`. The UI treats `null`
   as empty. Emitting `[]`/`{}` would be friendlier to other clients.
7. **WordPress CSV columns.** `export.csv` sends `host,verdict,version,components,ip,server,first_seen,last_seen`
   (no `campaign_id`). The mock matches this.
8. **`GET /fleet/options` without a token** answers `409 not_configured`; the UI only asks for options once
   `configured` is true.

## Verified against the real controller

Run on the merged branch (Postgres 16, `EM_STORAGE=local`, one local agent) with the UI built with
`EM_API_URL=http://127.0.0.1:8080`. Passed: login (wrong password message, 429 handling), settings save, opt-out
add/remove, CSV preview with column suggestion, upload, campaign create from "Scan this dataset" → detail page,
40/40 hosts scanned to `completed`, results list and drawer (TLS section), stop of a second campaign, WordPress CSV
download, export error message ("inventory has no verified WordPress hosts yet"), fleet "Connect DigitalOcean" state,
audit log. No unexpected 4xx/5xx responses or page errors.

## Running

```bash
cd web
npm install
npm run dev                                   # mock API, http://localhost:3000 (admin / admin)
EM_API_URL=http://127.0.0.1:8080 npm run dev  # real controller
npm run typecheck && npm run lint && npm test && npm run build
npm run smoke                                 # Playwright smoke against a running server (BASE_URL, default :3000)
```

Rewrites are read at build time: a production build that should talk to the controller needs `EM_API_URL` set during
`npm run build`.
