# en-micro Admin API (v1) — contract for the admin UI

Status: **draft contract**. The backend (Go controller, `cmd/controller`) implements this;
the admin UI (Next.js in `web/`) consumes it. Change this file first when the contract changes.

- Base URL: `http://127.0.0.1:8080/api/v1` (configurable). In dev, Next.js should proxy
  `/api/*` to the controller (`EM_API_URL`), so the browser stays same-origin.
  **Use `rewrites` in `next.config` for this, not a route handler**: rewrites stream the body,
  route handlers buffer it and hit body-size limits on multi-GB dataset uploads.
- Format: JSON, UTF-8, `snake_case`. Timestamps are RFC 3339 UTC strings. IDs are strings.
- Auth: `POST /auth/login` sets an HttpOnly session cookie `em_session`. Scripts may use
  `Authorization: Bearer <admin api key>` instead. Every route except `/health` and
  `/auth/login` returns `401` without auth.
- Errors: non-2xx with `{"error": {"code": "not_found", "message": "human text"}}`.
  Codes: `bad_request`, `unauthorized`, `forbidden`, `not_found`, `conflict`, `rate_limited`, `unavailable`, `internal`.
- Login limits: 5 failed logins per minute per IP and per username → `429 rate_limited` with a
  `Retry-After` header (seconds). Show "too many attempts, wait N s".
- CSRF guard: POST/PUT/DELETE with a body must be `Content-Type: application/json` (or
  `multipart/form-data` for uploads); bodyless actions may omit it. Anything else, or a request the
  browser marks `Sec-Fetch-Site: cross-site`, gets `403 forbidden`.
- `EM_ADMIN_ALLOW_CIDRS` (optional) restricts `/api/v1` to source addresses; others get `403`.
- Lists: `{"items": [...], "next_cursor": "opaque-or-null"}`; pass `?cursor=` for the next page,
  `?limit=` (default 50, max 500).
- Live numbers: poll every 2–5 s (no websockets in v1).

## Health & auth
| Method | Path | Body / query | Response |
|---|---|---|---|
| GET | `/health` | | `{"status":"ok","version":"0.1.0","db":"ok","s3":"ok"}` |
| POST | `/auth/login` | `{"username","password"}` | `{"user":{"username"}}` + cookie |
| POST | `/auth/logout` | | `204` |
| GET | `/auth/me` | | `{"user":{"username"}}` |

## Dashboard
`GET /stats`
```json
{
  "hosts_per_second": 812.4,
  "scanned_total": 18400231,
  "http_responses_total": 6120044,
  "wordpress": {"verified": 1203344, "probable": 90211},
  "campaigns": {"running": 1, "paused": 0},
  "agents": {"online": 6, "total": 7},
  "queue": {"pending": 2300000, "leased": 41000},
  "fleet": {"droplets": 6, "hourly_cost_usd": 0.428, "month_to_date_usd": 92.1},
  "outcomes_last_hour": {"http_response": 1200000, "nxdomain": 2900000, "timeout": 30200}
}
```

## Datasets
Dataset object:
```json
{
  "id": "ds_01J...", "name": "org-zone-2026-12", "source": "upload|s3|commoncrawl|ct|feed",
  "status": "importing|ready|failed", "domains": 12250000, "duplicates_removed": 1023,
  "invalid_rows": 51, "bytes": 81234567, "sha256": "…", "s3_key": "internet-map/datasets/<sha>/name.txt.gz",
  "provenance": {"filename": "org.csv", "column": "domain"}, "error": null,
  "created_at": "2026-12-11T10:00:00Z", "ready_at": "2026-12-11T10:04:10Z"
}
```
| Method | Path | Body / query | Response |
|---|---|---|---|
| GET | `/datasets` | `?status=&q=` | list of datasets |
| GET | `/datasets/{id}` | | dataset |
| POST | `/datasets/preview` | multipart `file` | `{"format":"csv","columns":["rank","domain"],"rows":[["1","a.org"]],"suggested_column":"domain"}` |
| POST | `/datasets/upload` | multipart `file`, `name`, optional `column` (CSV) | `202` dataset (status `importing`) |
| GET | `/datasets/s3` | `?cursor=` | `{"items":[{"key","name","bytes","format","compressed","last_modified","imported_dataset_id":null}],"next_cursor"}` |
| POST | `/datasets/import-s3` | `{"key":"internet-map/datasets/<sha>/x.txt.gz","name":"optional"}` | `202` dataset |
| POST | `/datasets/import-url` | `{"url":"https://…/list.txt.gz","name":"…"}` (third-party feed) | `202` dataset |
| GET | `/datasets/{id}/sample` | `?limit=20` | `{"domains":["a.org","b.org"]}` |
| DELETE | `/datasets/{id}` | | `204` (`409` if used by a running campaign) |

## Campaigns (scans)
Campaign object:
```json
{
  "id": "cp_01J...", "name": "org WP pass 1", "status": "queued|running|paused|stopping|stopped|completed|failed",
  "dataset_ids": ["ds_..."], "options": {"components": true, "only_new": false},
  "total": 12250000, "done": 3100000, "pending": 9100000, "leased": 41000,
  "outcomes": {"http_response": 1100000, "nxdomain": 1900000, "timeout": 52000},
  "wordpress": {"verified": 210000, "probable": 15000},
  "hosts_per_second": 790.2, "eta_seconds": 11520,
  "created_at": "…", "started_at": "…", "finished_at": null
}
```
| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/campaigns` | `?status=` | list |
| POST | `/campaigns` | `{"name","dataset_ids":[…],"options":{"components":true,"only_new":false}}` | `201` campaign |
| GET | `/campaigns/{id}` | | campaign |
| POST | `/campaigns/{id}/pause` | | campaign |
| POST | `/campaigns/{id}/resume` | | campaign |
| POST | `/campaigns/{id}/stop` | | campaign |
| GET | `/campaigns/{id}/timeseries` | `?minutes=60` | `{"points":[{"t":"…","hosts_per_second":800,"wordpress_per_minute":120}]}` |

## Results & WordPress inventory
Scan result:
```json
{"host":"a.org","campaign_id":"cp_…","outcome":"http_response","status":200,"final_url":"https://a.org/",
 "ip":"203.0.113.7","headers":{"Server":"nginx"},"wordpress":{"verdict":"verified","version":"6.6.1",
 "evidence":["generator meta"],"components":["plugin:woocommerce"]},"timing":{"total_ms":412},
 "tls":{"valid":false,"problem":"expired|not_yet_valid|hostname_mismatch|self_signed","version":"TLS 1.3",
        "subject":"a.org","issuer":"R11","not_after":"…","sans":2},"fetched_at":"…"}
```
TLS certificates are not verified while scanning (so broken sites are still fingerprinted);
`tls` records the facts instead. `tls` is null for plain-HTTP results, `problem` is omitted when valid, `sans` counts the
certificate's DNS names. `timing` is always an object (`{}` for DNS failures).
WordPress inventory row (one per canonical host, latest observation):
```json
{"host":"a.org","verdict":"verified","version":"6.6.1","components":["plugin:woocommerce","theme:astra"],
 "ip":"203.0.113.7","server":"nginx","first_seen":"…","last_seen":"…","campaign_id":"cp_…"}
```
| Method | Path | Query | Response |
|---|---|---|---|
| GET | `/results` | `campaign_id, outcome, q (host substring), cursor, limit` | list of results |
| GET | `/wordpress` | `verdict, version (prefix), component, q, cursor, limit` | list of inventory rows |
| GET | `/wordpress/summary` | | `{"total":…,"by_version":[{"version":"6.6","count":…}],"top_components":[{"name":"plugin:woocommerce","count":…}]}` |
| GET | `/wordpress/export.csv` | same filters as `/wordpress` | CSV download (streamed) |

## S3 exports
Export object: `{"id","kind":"wordpress-all-time","status":"running|verified|failed","domains","bytes","sha256","s3_key","error","created_at","finished_at"}`
| Method | Path | Response |
|---|---|---|
| GET | `/exports` | list |
| POST | `/exports` | `{"kind":"wordpress-all-time"}` → `202` export |
| GET | `/exports/{id}` | export |

## Agents (scan processes)
Agent: `{"id","name","droplet_id":123|null,"ip","version","online":true,"last_heartbeat":"…","hosts_per_second":130.5,"concurrency":{"dns":2048,"http":768},"cpu_percent":71.2,"mem_percent":40.1,"net_mbps":{"rx":120.4,"tx":8.1},"leased":4096}`
| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/agents` | | list |
| POST | `/agents` | `{"name"}` (manual, non-DO server) | `201 {"agent":…, "token":"shown once"}` |
| DELETE | `/agents/{id}` | | `204` (revokes token) |

## Fleet — DigitalOcean (core feature)
`GET /fleet`
```json
{
  "configured": true,
  "account": {"status": "active", "droplet_limit": 25, "email_verified": true},
  "droplets": [{
    "id": 4123456, "name": "em-agent-sgp1-01.scan.example.com", "region": "sgp1", "size": "c-4",
    "status": "new|active|off|archive", "ip": "203.0.113.10", "created_at": "…",
    "price_hourly_usd": 0.125, "transfer_tb": 5,
    "agent": {"id": "ag_…", "online": true, "hosts_per_second": 140.2, "cpu_percent": 75, "net_mbps": {"rx": 140, "tx": 9}},
    "agent_stuck": false
  }],
  "cost": {"hourly_usd": 0.75, "month_to_date_usd": 92.1, "projected_month_usd": 540, "budget_monthly_usd": 600},
  "bandwidth": {"pool_tb": 30, "used_tb": 4.2, "projected_tb": 18.0},
  "autoscale": {"last_error": "droplet limit reached", "last_error_at": "…", "next_attempt_at": "…"},
  "settings": {"autoscale": false, "min": 5, "max": 8, "default_region": "sgp1", "default_size": "c-4", "budget_monthly_usd": 600, "hostname_domain": "scan.example.com"}
}
```
`agent_stuck: true` = the droplet is older than 10 min and its agent is not online (cloud-init
failed, or the agent died): highlight the row and offer the "replace" action. `autoscale` fields are
omitted when the last autoscale attempt succeeded; failures retry with backoff 1→30 min.

| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/fleet/options` | | `{"regions":[{"slug":"sgp1","name":"Singapore 1","available":true}],"sizes":[{"slug":"c-4","vcpus":4,"memory_mb":8192,"price_hourly_usd":0.125,"price_monthly_usd":84,"transfer_tb":5,"regions":["sgp1"]}]}` |
| POST | `/fleet/droplets` | `{"count":2,"region":"sgp1","size":"c-4"}` | `202 {"droplets":[…]}` (`409 budget_exceeded` / `409 droplet_limit`; `409 conflict` = controller setup incomplete, show the message; `400` bad count/size; `502 unavailable` = DigitalOcean API error, message from DO) |
| DELETE | `/fleet/droplets/{id}` | | `202` |
| POST | `/fleet/droplets/{id}/actions` | `{"type":"reboot"|"replace"|"upgrade_agent"}` | `202` |
| POST | `/fleet/scale` | `{"count":8}` | `202 {"creating":2,"deleting":0}` |
| PUT | `/fleet/settings` | partial `settings` object | settings |
| PUT | `/fleet/token` | `{"token":"dop_v1_…"}` (write-only; never returned) | `204` |

## Settings, opt-out, audit
| Method | Path | Body | Response |
|---|---|---|---|
| GET/PUT | `/settings` | `{"user_agent","info_url","abuse_email","per_ip_limit":4,"timeout_ms":8000,"max_body_kb":64}` | settings |
| GET | `/optout` | `?q=` | list `{"id","pattern":"example.com","reason","created_at"}` |
| POST | `/optout` | `{"pattern":"example.com","reason"}` | `201` |
| DELETE | `/optout/{id}` | | `204` |
| GET | `/audit` | `?cursor=` | list `{"id","actor","action":"campaign.start","target","details","created_at"}` |

## Billing (architecture only — not implemented yet)
Reserved prefix `/billing/*` (plans, invoices in USDT, credit ledger). UI should not build these pages yet.
