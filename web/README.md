# Internet Map admin UI

This is the operator console for the scanner: a Next.js app that consumes the Admin API contract in
[`../docs/api.md`](../docs/api.md). The design and the API it expects are described in [`../docs/ui-plan.md`](../docs/ui-plan.md).

## Run

The UI has no data of its own: it always talks to a real controller (`cmd/controller`).

```bash
npm install
EM_API_URL=http://127.0.0.1:8080 npm run dev     # http://localhost:3000
```

`EM_API_URL` is required (the build fails without it). A `beforeFiles` rewrite sends `/api/*` to the
controller, so the browser stays same-origin and the `em_session` cookie works. Next.js bakes rewrites
in at build time, so set it for `npm run build` too. In production, `deploy/install.sh` builds the UI
and Caddy routes `/api/*` directly to the controller on the same domain (see `docs/deploy.md`).

## Check

```bash
npm run typecheck && npm run lint && npm test
# against a running controller:
EM_LIVE_URL=http://127.0.0.1:8080 EM_LIVE_KEY=$EM_ADMIN_API_KEY npx vitest run lib/api/contract.live.test.ts
BASE_URL=http://localhost:3000 EM_ADMIN_USER=admin EM_ADMIN_PASSWORD=… npm run smoke
```

`lib/api/contract.live.test.ts` validates every endpoint of a real controller against the zod schemas in
`lib/api/schemas.ts`. The smoke test drives every page in a browser and only creates records it deletes
again (safe on production; it never creates droplets). When `docs/api.md` changes, update the schemas in
the same commit.

## Layout

| Path | What |
|---|---|
| `app/(admin)/…` | Pages (dashboard, datasets, campaigns, results, wordpress, exports, fleet, agents, settings, audit) |
| `app/login` | Sign-in |
| `lib/api/` | Contract schemas, fetch client, one function per endpoint, Query hooks with polling |
| `components/` | UI kit (`ui.tsx`), domain pieces (`domain.tsx`), charts (`bars.tsx`, `charts.tsx`), shell |
| `scripts/smoke.mjs` | Playwright smoke test |
