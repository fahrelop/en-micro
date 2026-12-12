# en-micro — Internet Map

A FOFA/Shodan-style internet asset engine, public as **en-micro lens** at
[en-micro.online](https://en-micro.online). Phase 1: fast **CMS fingerprinting of websites (L7)**
(WordPress plus 25 other CMS and site builders, our own fingerprints) across large domain datasets,
scanned by a DigitalOcean fleet, indexed for public search and published to S3. Later: other
technologies, L4 port/service scanning, and paid plans.

| Part | Path | What it does |
|---|---|---|
| Controller | `cmd/controller` | Admin API, agent protocol, dataset import, S3 export, DigitalOcean fleet manager |
| Agent | `cmd/agent` | Runs on each droplet: leases host blocks, scans, uploads results |
| CLI | `cmd/emctl` | `scan` a domain list locally, `bench` the engine offline |
| Admin UI | `web/` | Next.js, built separately against [`docs/api.md`](docs/api.md) (admin.en-micro.online) |
| Public site | `site/` | en-micro lens: search, host pages, docs, accounts, API keys, against [`docs/lens-api.md`](docs/lens-api.md) |

Docs: [architecture](docs/architecture.md) · [admin API contract](docs/api.md) · [public API](docs/lens-api.md) ·
[deployment](docs/deploy.md) · [market research](reports/Internet%20asset%20search%20market.md)

```sh
make test        # unit tests
make test-db     # + PostgreSQL store and end-to-end tests (needs TEST_DB)
make bench       # offline engine benchmark, no internet traffic
make build       # bin/controller, bin/em-agent (linux/amd64), bin/emctl
```
