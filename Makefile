# Setlist — build/dev targets.
# See CLAUDE.md for conventions and README.md for usage.

# Matches the compose db service (host port 5433 -> container 5432).
# Override by exporting DATABASE_URL before calling make.
DATABASE_URL ?= postgres://setlist:setlist@localhost:5433/setlist?sslmode=disable

# Pinned like the goose CLI below, so the tool generating the committed code
# cannot drift from the one CI checks it with. CGO_ENABLED=0 is load-bearing:
# with cgo on, `go run` compiles sqlc's vendored C Postgres parser (minutes,
# and it needs a C toolchain); with it off, the pure-Go wazero parser is used.
SQLC_VERSION ?= v1.31.1
SQLC := CGO_ENABLED=0 go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)

# Every Go package except the stray one npm drops in web/node_modules
# (flatted). `./...` makes `make test` locally and CI (which never runs npm ci)
# disagree about what is being tested. Keep in sync when a new top-level Go
# directory appears.
GO_PKGS := ./cmd/... ./gen/... ./internal/... ./migrations/...

.PHONY: generate generate-proto generate-sql sqlc-diff lint breaking test \
        test-unit migrate up dev print-go-pkgs

## generate: regenerate everything derived from a schema (protos and SQL)
generate: generate-proto generate-sql

## generate-proto: regenerate Go server + TS client from the protos
generate-proto:
	buf generate

## generate-sql: regenerate internal/store from internal/store/queries
generate-sql:
	$(SQLC) generate

## sqlc-diff: fail if the committed store is stale relative to the queries
sqlc-diff:
	$(SQLC) diff

## lint: proto lint/format, SQL clock guard, go vet, frontend typecheck + eslint
lint:
	buf lint
	buf format --diff --exit-code
	@# Time comes from the injected clock, never the database's (spec §9).
	@# Comments are stripped first and call syntax is required: a bare word
	@# match would fire on the queries' own "x-test-now" comments.
	@if sed 's/--.*//' internal/store/queries/*.sql | grep -niE \
		'(now[[:space:]]*\(|current_timestamp|current_date|localtimestamp|clock_timestamp|statement_timestamp|transaction_timestamp)'; then \
		echo "internal/store/queries must take time from the injected clock, never the DB clock"; \
		exit 1; \
	fi
	go vet $(GO_PKGS)
	npm --prefix web run typecheck
	npm --prefix web run lint

## breaking: proto breaking-change check against main
breaking:
	buf breaking --against '.git#branch=main'

## test: backend tests, including the Docker-backed integration suite
# -count=1 because go test caches passing runs, and a cached green from a
# database-backed suite is worse than no signal.
test:
	go test -count=1 -timeout=10m $(GO_PKGS)

## test-unit: backend tests that need no Docker
test-unit:
	SETLIST_NO_DOCKER=1 go test -count=1 $(GO_PKGS)

## migrate: run goose migrations against DATABASE_URL
# Pinned to the goose version in go.mod so the CLI applying migrations cannot
# diverge from the library that auto-runs them at server startup. Bump both
# together.
migrate:
	go run github.com/pressly/goose/v3/cmd/goose@v3.27.3 -dir migrations postgres "$(DATABASE_URL)" up

## up: full stack (db + api + web dev server) via docker compose
# --build is load-bearing. The api image BAKES the Go binary and the embedded
# SPA, so a plain `docker compose up` happily reuses whatever was built last —
# and the symptom is not an error, it is the previous milestone's behaviour:
# every RPC answering 501, or a new endpoint falling through to the SPA. Layer
# caching makes the no-change case cheap; a stale image costs an afternoon.
# The web container needs none of this: it bind-mounts ./web and runs Vite.
up:
	docker compose up --build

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

## print-go-pkgs: the package list CI passes to go vet/build/test
print-go-pkgs:
	@echo $(GO_PKGS)
