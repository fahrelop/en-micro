# en-micro — Internet Map

A FOFA/Shodan-style internet asset engine. Phase 1: **fast WordPress fingerprinting
of websites (L7)** across large domain datasets, scanned by a DigitalOcean fleet
and published to S3. Later: other technologies, L4 port/service scanning, a public
search API, and USDT billing.

| Part | Path | What it does |
|---|---|---|
| Controller | `cmd/controller` | Admin API, agent protocol, dataset import, S3 export, DigitalOcean fleet manager |
| Agent | `cmd/agent` | Runs on each droplet: leases host blocks, scans, uploads results |
| CLI | `cmd/emctl` | `scan` a domain list locally, `bench` the engine offline |
| Admin UI | `web/` | Next.js, built separately against [`docs/api.md`](docs/api.md) |

Docs: [architecture](docs/architecture.md) · [admin API contract](docs/api.md) ·
[deployment](docs/deploy.md) · [market research](reports/Internet%20asset%20search%20market.md)

```sh
make test        # unit tests
make test-db     # + PostgreSQL store and end-to-end tests (needs TEST_DB)
make bench       # offline engine benchmark, no internet traffic
make build       # bin/controller, bin/em-agent (linux/amd64), bin/emctl
```
