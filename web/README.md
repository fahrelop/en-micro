# en-micro Lens admin UI

This is the operator console for the scanner: a Next.js app that consumes the Admin API contract in
[`../docs/api.md`](../docs/api.md). The design and the API it expects are described in [`../docs/ui-plan.md`](../docs/ui-plan.md).

## Run

```bash
npm install
npm run dev                                   # http://localhost:3000, built-in mock API (admin / admin)
EM_API_URL=http://127.0.0.1:8080 npm run dev  # proxy /api/* to the real controller instead
```

With `EM_API_URL` unset, `/api/v1/*` is served by the mock in `mock/`. It holds deterministic data shaped exactly like
the contract and advances live state on every request. The header shows a **mock data** badge. With `EM_API_URL` set, a
`beforeFiles` rewrite sends `/api/*` to the controller, so the browser stays same-origin and the `em_session` cookie works.

Next.js reads rewrites at build time, so for production set `EM_API_URL` when you run `npm run build`
(`EM_API_URL=http://127.0.0.1:8080 npm run build && npm start`). A build without it always serves the mock.

Mock settings: `EM_MOCK_SPEED` (scan progress speed-up, default 20), `EM_MOCK_USER` and `EM_MOCK_PASS` (default
`admin`/`admin`), `EM_MOCK_API_KEY` (bearer key, default `em_mock_admin_key`) and `EM_MOCK_VALIDATE=0` (skip response
validation). Mock state lives in server memory and resets when the server restarts.

## Check

```bash
npm run typecheck && npm run lint && npm test   # unit tests and mock-contract tests (Vitest)
npm run build && npm start &                    # production server in mock mode
npm run smoke                                   # Playwright end-to-end smoke (BASE_URL, SHOT_DIR optional)
```

`mock/handler.test.ts` checks every route against the zod schemas in `lib/api/schemas.ts`. When `docs/api.md` changes,
update the schemas first; the tests then show what else has to change.

## Layout

| Path | What |
|---|---|
| `app/(admin)/…` | Pages (dashboard, datasets, campaigns, results, wordpress, exports, fleet, agents, settings, audit) |
| `app/login` | Sign-in |
| `app/api/v1/[...path]` | Mock API route (only used without `EM_API_URL`) |
| `lib/api/` | Contract schemas, fetch client, one function per endpoint, Query hooks with polling |
| `components/` | UI kit (`ui.tsx`), domain pieces (`domain.tsx`), charts (`bars.tsx`, `charts.tsx`), shell |
| `mock/` | Seed data, in-memory store, request handler |
| `scripts/smoke.mjs` | Playwright smoke test |
