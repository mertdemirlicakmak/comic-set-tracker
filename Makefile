# Setlist — build/dev targets.
# See CLAUDE.md for conventions and README.md for usage.

# Matches the compose db service (host port 5433 -> container 5432).
# Override by exporting DATABASE_URL before calling make.
DATABASE_URL ?= postgres://setlist:setlist@localhost:5433/setlist?sslmode=disable

.PHONY: generate lint breaking test migrate up dev

## generate: regenerate Go server + TS client from the protos
generate:
	buf generate

## lint: proto lint/format, go vet, frontend typecheck + eslint (data-testid rule)
lint:
	buf lint
	buf format --diff --exit-code
	go vet ./...
	npm --prefix web run typecheck
	npm --prefix web run lint

## breaking: proto breaking-change check against main
breaking:
	buf breaking --against '.git#branch=main'

## test: backend tests
test:
	go test ./...

## migrate: run goose migrations against DATABASE_URL
# Pinned to the goose version in go.mod so the CLI applying migrations cannot
# diverge from the library that auto-runs them at server startup. Bump both
# together.
migrate:
	go run github.com/pressly/goose/v3/cmd/goose@v3.27.3 -dir migrations postgres "$(DATABASE_URL)" up

## up: full stack (db + api + web dev server) via docker compose
up:
	docker compose up

## dev: just the database in compose; run api and web on the host
dev:
	docker compose up -d db
	@echo ""
	@echo "Postgres is up on localhost:5433."
	@echo ""
	@echo "Run the API on the host:"
	@echo "  APP_ENV=dev AUTH_TOKEN=devtoken DATABASE_URL='$(DATABASE_URL)' go run ./cmd/server"
	@echo ""
	@echo "Run the SPA dev server (Vite proxies API calls to :8080):"
	@echo "  npm --prefix web run dev"
