# en-micro lens: public site

The public search site at en-micro.online: a Next.js app over the public lens API
(`/api/lens/v1`, contract in [`../docs/lens-api.md`](../docs/lens-api.md)). It proxies only that
API to the controller; the admin API is not reachable through it. The admin console is the
separate app in `../web`.

## Run

```bash
npm install
EM_API_URL=http://127.0.0.1:8080 npm run dev     # http://localhost:3001
```

`EM_API_URL` is required for `dev` and `build` (rewrites are baked in at build time).
`LENS_ABUSE_EMAIL` (default `abuse@en-micro.online`) is shown on the scanner page.

## Check

```bash
npm run typecheck && npm run lint && npm test
EM_LIVE_URL=http://127.0.0.1:3001 npx vitest run lib/api/contract.live.test.ts   # against a running site + controller
BASE_URL=http://localhost:3001 npm run smoke                                      # browser; creates one throwaway account
```

## Layout

| Path | What |
|---|---|
| `app/` | Pages: `/` home, `/search`, `/host/[host]`, `/docs`, `/login`, `/signup`, `/account`, `/scanner` |
| `components/query-bar.tsx` | Query input with live syntax colors and server error positions |
| `lib/query/highlight.ts` | Tokenizer mirroring the Go lexer (`internal/query`), plus `andCondition` for facets |
| `lib/api/` | zod schemas (mirror of `docs/lens-api.md`), fetch client, endpoints, React Query hooks |
| `scripts/smoke.mjs` | Playwright smoke test |

Theme: dark by default, light toggle remembered in `localStorage` (`lens-theme`), applied before
paint by an inline script in `app/layout.tsx`. Brand colors are in `tailwind.config.ts` (`ink`,
`beam`); query syntax colors are the `.q-*` classes in `app/globals.css`.
