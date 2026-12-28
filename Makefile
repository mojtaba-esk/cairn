GO ?= go
BIN ?= bin/cairn
GOLANGCI ?= golangci-lint
VERSION ?= dev
LDFLAGS := -X github.com/mojtaba-esk/cairn/internal/version.Version=$(VERSION)
COMPOSE ?= docker compose -f deploy/docker-compose.yml
CI_CONFIG ?= eval/ci.yaml
EVAL_DATABASE_URL ?= postgres://cairn:cairn@localhost:5433/cairn_ci?sslmode=disable
export PATH := $(HOME)/.local/go1.27.5/bin:$(HOME)/go/bin:$(PATH)
export GOTOOLCHAIN := local

.PHONY: build test cover cover-merge test-integration test-e2e eval eval-live lint fmt vuln bench docs docker ci demo tidy pg-up ci-reset fmt-check helm-template repro badges

build:
	mkdir -p bin
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/cairn

test:
	$(GO) test -short -race -count=1 ./cmd/cairn ./internal/...

cover:
	$(GO) test -short -race -count=1 -coverprofile=coverage-unit.out -covermode=atomic ./cmd/cairn ./internal/...

cover-merge:
	$(GO) run scripts/merge-cover.go coverage.out coverage-unit.out coverage-int.out

badges: build
	mkdir -p eval
	$(BIN) eval badge eval/runs/latest.json -o eval/badge.json
	sh scripts/coverage-badge.sh coverage.out eval/coverage.json

test-integration:
	$(GO) test -race -count=1 -tags=integration -coverprofile=coverage-int.out -covermode=atomic ./internal/store ./internal/app ./internal/eval ./internal/api ./internal/ingest ./internal/retrieve ./internal/capture ./internal/doctor ./internal/cairnmcp ./internal/console

test-e2e:
	$(GO) test -race -count=1 -tags=e2e ./e2e/...

pg-up:
	$(COMPOSE) up -d postgres
	@ready=0; for i in $$(seq 1 30); do \
		if $(COMPOSE) exec -T postgres pg_isready -U cairn -d cairn; then ready=1; break; fi; \
		sleep 1; \
	done; \
	if [ "$$ready" != 1 ]; then echo "postgres did not become ready"; exit 1; fi
	@$(COMPOSE) exec -T postgres psql -U cairn -d cairn -tc "SELECT 1 FROM pg_database WHERE datname='cairn_ci'" | grep -q 1 || \
		$(COMPOSE) exec -T postgres psql -U cairn -d cairn -c "CREATE DATABASE cairn_ci OWNER cairn;"
	@$(COMPOSE) exec -T postgres psql -U cairn -d cairn_ci -c "CREATE EXTENSION IF NOT EXISTS vector;" >/dev/null

# Recreate the isolated eval database so leftover sources cannot change gate metrics.
ci-reset: pg-up
	@$(COMPOSE) exec -T postgres psql -U cairn -d cairn -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='cairn_ci' AND pid <> pg_backend_pid();" >/dev/null
	@$(COMPOSE) exec -T postgres psql -U cairn -d cairn -c "DROP DATABASE IF EXISTS cairn_ci;"
	@$(COMPOSE) exec -T postgres psql -U cairn -d cairn -c "CREATE DATABASE cairn_ci OWNER cairn;"
	@$(COMPOSE) exec -T postgres psql -U cairn -d cairn_ci -c "CREATE EXTENSION IF NOT EXISTS vector;" >/dev/null

eval: build ci-reset
	mkdir -p eval/runs eval/cassettes
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) migrate up
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) eval run -f eval/set.yaml --mode live -o eval/runs/live.json
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) eval run -f eval/set.yaml --mode replay -o eval/runs/latest.json
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) eval gate eval/runs/latest.json --config eval/cairn.eval.yaml

eval-live: build ci-reset
	mkdir -p eval/runs
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) migrate up
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) eval run -f eval/set.yaml --mode live -o eval/runs/live.json

lint:
	$(GOLANGCI) run ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './local/*')
	goimports -w $$(find . -name '*.go' -not -path './local/*')

fmt-check:
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './local/*'))"

vuln:
	govulncheck ./...

repro:
	sh scripts/repro-build.sh

bench:
	$(GO) test -bench=. -benchmem -count=1 ./internal/chunk ./internal/retrieve ./internal/eval | tee bench.txt

docs:
	@echo "Docs are Markdown in docs/."
	@test -d docs
	@if [ -f local/docs/build.sh ]; then sh local/docs/build.sh; fi

docker:
	docker build -t cairn:dev -f deploy/Dockerfile .

helm-template:
	helm template cairn deploy/helm/cairn >/dev/null

ci: fmt-check lint cover test-integration cover-merge test-e2e eval vuln

demo: build ci-reset
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) migrate up
	CAIRN_DATABASE_URL=$(EVAL_DATABASE_URL) $(BIN) --config $(CI_CONFIG) demo

tidy:
	$(GO) mod tidy
