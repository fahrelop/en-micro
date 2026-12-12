# en-micro backend
TEST_DB ?= host=/var/tmp/empg port=5433 user=em dbname=emtest

.PHONY: build test test-db bench fuzz loadtest web web-test contract smoke dev-db dev site site-test site-contract site-smoke
build:
	CGO_ENABLED=0 go build -trimpath -o bin/controller ./cmd/controller
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/em-agent ./cmd/agent
	CGO_ENABLED=0 go build -trimpath -o bin/emctl ./cmd/emctl

test:
	go vet ./...
	go test -race ./...

# Tests that need PostgreSQL (store + end-to-end API test).
test-db:
	EM_TEST_DATABASE_URL="$(TEST_DB)" go test -race -count=1 ./...

bench:
	go run ./cmd/emctl bench -hosts 50000

fuzz:
	go test ./internal/dataset -run '^$$' -fuzz FuzzNormalize -fuzztime 60s
	go test ./internal/analyze/wordpress -run '^$$' -fuzz FuzzAnalyzer -fuzztime 60s
	go test ./internal/analyze/cms -run '^$$' -fuzz FuzzCMS -fuzztime 60s
	go test ./internal/query -run '^$$' -fuzz FuzzQuery -fuzztime 60s

# Needs a running controller: EM_URL and EM_ADMIN_API_KEY.
loadtest:
	go run ./cmd/emctl loadtest -agents 32 -hosts 5000000 -duration 20m

# Admin UI. EM_API_URL is baked in at build time (the controller the UI proxies to).
EM_API_URL ?= http://127.0.0.1:8080
web:
	cd web && npm ci --no-audit --no-fund && EM_API_URL=$(EM_API_URL) npm run build

web-test:
	cd web && npm run typecheck && npm run lint && npm test

# UI <-> controller contract against a running controller: EM_LIVE_URL, EM_LIVE_KEY.
contract:
	cd web && npx vitest run lib/api/contract.live.test.ts

# Browser smoke test: BASE_URL, EM_ADMIN_USER, EM_ADMIN_PASSWORD.
smoke:
	cd web && npm run smoke

# Public site (en-micro lens).
site:
	cd site && npm ci --no-audit --no-fund && EM_API_URL=$(EM_API_URL) npm run build

site-test:
	cd site && npm run typecheck && npm run lint && npm test

# Public API <-> site schemas through a running site: EM_LIVE_URL (e.g. http://127.0.0.1:3001).
site-contract:
	cd site && npx vitest run lib/api/contract.live.test.ts

# Browser smoke test of the public site: BASE_URL (creates one throwaway account).
site-smoke:
	cd site && npm run smoke

# Local Postgres + MinIO for development.
dev-db:
	docker compose -f deploy/docker-compose.dev.yml up -d

dev: build
	EM_DATABASE_URL=postgres://em:em@127.0.0.1:5432/em?sslmode=disable \
	EM_STORAGE=local EM_STORAGE_DIR=./data/objects EM_DATA_DIR=./data \
	EM_ADMIN_USER=admin EM_ADMIN_PASSWORD=change-me-please EM_SECRET_KEY=dev-secret \
	EM_AGENT_BINARY=./bin/em-agent EM_SECURE_COOKIE=0 ./bin/controller
