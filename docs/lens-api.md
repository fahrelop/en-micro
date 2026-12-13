# en-micro lens public API (`/api/lens/v1`)

The contract between the controller and the public site (`site/`), and the API that users call
with their key. It is separate from the admin API (`docs/api.md`): its own accounts
(`lens_users`), sessions (cookie `lens_session`) and keys. Nothing here can reach `/api/v1`, and
`EM_ADMIN_ALLOW_CIDRS` does not apply here.

Rules for changes are the same as for the admin contract: change this file, the Go response
(`internal/api/lens.go`) and the site's zod schemas (`site/lib/api/schemas.ts`) in one commit; add
fields, don't rename or remove them.

## Identity and limits

| Caller | How | Page size | Deepest result | Results/day | Requests/hour |
|---|---|---|---|---|---|
| anonymous | nothing | 10 | 10 (page 1) | — | 30 per IP |
| free account | cookie `lens_session` (browser) or `Authorization: Bearer eml_…` | 100 | 1,000 | 1,000 | 600 |

Requests are searches, stats and host lookups. A presented but invalid key is `401`, never
anonymous access. Totals are counted up to 10,000 (`total_capped: true` beyond). Every search
statement has a 5 s budget.

Errors are `{"error":{"code","message"}}`; query errors add `"pos"` (byte offset in `q`).

| Status | code | When |
|---|---|---|
| 400 | `bad_query` | syntax or field error, with `pos` |
| 400 | `bad_request` | invalid email, short password, bad JSON |
| 401 | `unauthorized` | invalid key, wrong login, not logged in |
| 403 | `plan_limit` | page beyond the plan's deepest result |
| 404 | `not_found` | unknown host |
| 409 | `conflict` | email already registered |
| 422 | `query_too_broad` | the 5 s budget ran out |
| 429 | `rate_limited` / `quota_exceeded` | hourly limit / daily results (resets 00:00 UTC) |

## Query language

`field="value"` contains or matches, `field=="value"` is exact (where the field supports it),
`field!="value"` negates (NULL-safe: a site with no `Server` header is `server!="nginx"`). Combine
with `&&`, `||` and parentheses. A bare `"text"` searches host names. Values are double-quoted;
escape `"` and `\` with a backslash. Limits: 1,024 characters, 20 conditions, 8 levels of
parentheses, 256 characters per value.

| Field | Meaning | Example |
|---|---|---|
| `app`, `tech` | detected technology, slug or name | `app="joomla"`, `app="Open Journal Systems"` |
| `cms` | the site's (strongest) CMS | `cms="drupal"` |
| `version` | version of any detected technology; prefix, `==` exact | `version="6.6"` |
| `host` | host contains; `==` exact | `host="shop"` |
| `domain` | a domain and all its subdomains | `domain="go.id"` |
| `ip` | address or CIDR range | `ip="203.0.113.0/24"` |
| `status_code` | HTTP status | `status_code="200"` |
| `server`, `powered_by`, `content_type` | header contains; `==` exact | `server="nginx"` |
| `cert.subject`, `cert.issuer` | certificate field contains | `cert.issuer="Let's Encrypt"` |
| `cert.valid` | certificate passed our checks | `cert.valid="false"` |
| `wp.plugin`, `wp.theme` | WordPress component slug | `wp.plugin="woocommerce"` |
| `after`, `before` | last seen on/after, before a date | `after="2026-12-01"` |

`GET /fields` returns this list and every technology slug and name.

## Endpoints

| Method | Path | Request | Response |
|---|---|---|---|
| GET | `/overview` | | `{"overview":{"assets","with_cms","top_cms":[facet],"last_seen"},"updated_at"}` (cached 5 min) |
| GET | `/fields` | | `{"fields":[{"name","help","exact"}],"techs":[{"slug","name"}],"limits":{"anonymous":plan,"free":plan,"count_cap","query_max_length"}}` |
| GET | `/search` | `?q=&page=1&size=10` | `{"query","page","size","total","total_capped","items":[asset],"took_ms","plan":plan,"usage"?}` |
| GET | `/stats` | `?q=` | `{"query","facets":{"sampled","techs":[facet],"servers":[facet],"status_codes":[facet]}}` (top 10 each, over the first 10,000 matches) |
| GET | `/host/{host}` | | `{"asset":asset}` (`www.` ignored) |
| POST | `/auth/signup` | `{"email","password"}` (password 10–128) | `201 {"user"}` + session cookie |
| POST | `/auth/login` | `{"email","password"}` | `{"user"}` + session cookie; 5 failures/min per IP and per email → 429 |
| POST | `/auth/logout` | | `204` |
| GET | `/auth/me` | | `{"user":user|null,"plan":plan,"api_key":{"prefix","created_at","last_used_at"}|null,"usage":{"queries","results"},"login_methods":["password"|"google"|"github"]}` |
| GET | `/auth/providers` | | `{"providers":["google","github"]}`: only those configured on the server |
| GET | `/auth/{provider}/start` | `?next=/path` (same-site path; anything else → `/account`) | `302` to Google or GitHub; sets cookie `lens_oauth` (10 min, path `/api/lens/v1/auth/`) |
| GET | `/auth/{provider}/callback` | from the provider: `?code&state` | `303` to `next` with the session cookie, or `303 /login?error=<code>`: `cancelled`, `state`, `provider`, `email` (no verified email), `disabled`, `limit` (sign-up limit), `server` |
| POST | `/auth/apikey` | browser session only | `201 {"api_key":"eml_…","note"}`: shown once; replaces the old key |

State-changing calls must be same-site JSON (the admin CSRF rule). Sign-ups: 5 per IP per hour,
whether by password or by Google/GitHub (existing accounts can always sign in).

**Google and GitHub sign-in.** Google is OpenID Connect: the ID token's RS256 signature is checked
against Google's published keys, plus issuer, audience, expiry, nonce and `email_verified`; we ask
only for `openid email`. GitHub uses its primary verified email (never a `noreply` address). Every
attempt carries a one-time `state` bound to the browser's `lens_oauth` cookie and a PKCE verifier.
An identity signs in to the account it is linked to; otherwise it links to the account with the
same email; otherwise a new account is made. Linking to a password account whose email was never
verified removes its password, sessions and API key first, so whoever registered that address
before its owner loses access.

```
asset = {"host","ip","status","final_url","server","powered_by","content_type",
         "tls":{"valid","problem","version","subject","issuer","not_after","sans"}|null,
         "cms","cms_verdict","techs":[slug],"tech_versions":{slug:version},"components":[...],
         "first_seen","last_seen"}          (ip, status, final_url, server, powered_by,
                                             content_type, cms, cms_verdict may be null)
plan  = {"plan","max_page_size","max_results","daily_results","hourly_requests"}
facet = {"value","count"}
user  = {"id","email","plan","created_at"}
```

Example:

```
curl -H "Authorization: Bearer $LENS_KEY" \
  'https://en-micro.online/api/lens/v1/search?size=100&q=app%3D%22joomla%22%20%26%26%20domain%3D%22ac.id%22'
```
