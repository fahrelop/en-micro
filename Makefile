# en-micro backend
TEST_DB ?= host=/var/tmp/empg port=5433 user=em dbname=emtest

.PHONY: build test test-db bench fuzz loadtest dev-db dev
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

# Needs a running controller: EM_URL and EM_ADMIN_API_KEY.
loadtest:
	go run ./cmd/emctl loadtest -agents 32 -hosts 5000000 -duration 20m

# Local Postgres + MinIO for development.
dev-db:
	docker compose -f deploy/docker-compose.dev.yml up -d

dev: build
	EM_DATABASE_URL=postgres://em:em@127.0.0.1:5432/em?sslmode=disable \
	EM_STORAGE=local EM_STORAGE_DIR=./data/objects EM_DATA_DIR=./data \
	EM_ADMIN_USER=admin EM_ADMIN_PASSWORD=change-me-please EM_SECRET_KEY=dev-secret \
	EM_AGENT_BINARY=./bin/em-agent EM_SECURE_COOKIE=0 ./bin/controller
