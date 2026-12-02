DATABASE_URL ?= postgres://weir:weir@localhost:54329/weir?sslmode=disable
PULSE_MAX_CCN ?= 15
PULSE_MAX_COGNITIVE ?= 20

.PHONY: help up down run migrate build test test-db fmt vet lint lint-all vuln pulse sqllint check spec hooks

help: ## Show this help
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

up: ## Start Postgres and wait until it is ready
	docker compose up -d --wait

run: ## Start Postgres and Weir itself, in containers
	docker compose --profile weir up --build

down: ## Stop Postgres (data is kept)
	docker compose down

migrate: ## Bring the local database up to the latest schema
	WEIR_DATABASE_URL="$(DATABASE_URL)" go run ./cmd/weir migrate

build: ## Build the weir binary into ./bin
	go build -o bin/weir ./cmd/weir

test: ## Run the tests that need no database
	go test ./...

test-db: up ## Run every test, including those that need Postgres
	WEIR_TEST_DATABASE_URL="$(DATABASE_URL)" go test -count=1 ./...

fmt: ## Format the code (gofumpt and gci, as .golangci.yml sets them)
	./scripts/go-tool golangci-lint fmt ./...

vet: ## Run go vet
	go vet ./...

lint: ## Lint the Go: new code only, until the backlog is gone (git fetch first)
	./scripts/go-tool golangci-lint run ./...

lint-all: ## Lint the Go: every finding, not only those in new code
	@mkdir -p bin
	@sed '/new-from-rev/d' .golangci.yml > bin/golangci-all.yml
	./scripts/go-tool golangci-lint run -c bin/golangci-all.yml ./...

vuln: ## Known vulnerabilities reachable from the code (govulncheck, vuln.go.dev)
	./scripts/go-tool govulncheck ./...

pulse: ## Complexity per function: cyclomatic 15, cognitive 20, tests left out
	./scripts/go-tool pulse gate . --no-color --skip console \
		--max-ccn $(PULSE_MAX_CCN) --max-cognitive $(PULSE_MAX_COGNITIVE)

sqllint: ## Lint the SQL: new migrations, and the queries in engine/sql (sqlfluff, in Docker)
	./scripts/sqlfluff lint engine/store/migrations engine/sql

check: ## What CI runs: formatting, vet, lint, vulnerabilities, the SQL and every test
	@./scripts/go-tool golangci-lint fmt --diff ./... || { echo "Formatting needed: run make fmt"; exit 1; }
	go vet ./...
	$(MAKE) lint vuln sqllint
	$(MAKE) test-db

spec: ## Check the specs: their form, and that each requirement names what proves it
	./scripts/openspec validate --all --strict --no-interactive
	go test -count=1 -v ./internal/specproof

hooks: ## Turn on the checks that run before every commit, in this clone
	git config core.hooksPath .githooks
	@echo "Before each commit: a feature must have its spec, and make spec must pass."
