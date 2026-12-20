GO ?= go
BIN ?= bin/cairn
GOLANGCI ?= golangci-lint
VERSION ?= dev
LDFLAGS := -X github.com/mojtaba-esk/cairn/internal/version.Version=$(VERSION)
COMPOSE ?= docker compose -f deploy/docker-compose.yml
export PATH := $(HOME)/.local/go1.27.5/bin:$(HOME)/go/bin:$(PATH)
export GOTOOLCHAIN := local

.PHONY: build test test-integration test-e2e eval eval-live lint fmt vuln bench docs docker ci demo tidy pg-up fmt-check helm-template

build:
	mkdir -p bin
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/cairn

test:
	$(GO) test -short -race -count=1 ./...

test-integration:
	$(GO) test -race -count=1 -tags=integration ./internal/store ./internal/app ./internal/eval ./internal/api ./internal/ingest ./internal/retrieve

test-e2e:
	$(GO) test -race -count=1 -tags=e2e ./e2e/...

pg-up:
	$(COMPOSE) up -d postgres
	@for i in $$(seq 1 30); do \
		$(COMPOSE) exec -T postgres pg_isready -U cairn -d cairn && exit 0; \
		sleep 1; \
	done; \
	echo "postgres did not become ready"; exit 1

eval: build pg-up
	mkdir -p eval/runs eval/cassettes
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) migrate up
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) eval run -f eval/set.yaml --mode live -o eval/runs/live.json
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) eval run -f eval/set.yaml --mode replay -o eval/runs/latest.json
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) eval gate eval/runs/latest.json --config eval/cairn.eval.yaml

eval-live: build pg-up
	mkdir -p eval/runs
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) migrate up
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) eval run -f eval/set.yaml --mode live -o eval/runs/live.json

lint:
	$(GOLANGCI) run ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './docs/site/*')
	goimports -w $$(find . -name '*.go' -not -path './docs/site/*')

fmt-check:
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './docs/site/*'))"

vuln:
	govulncheck ./...

bench:
	$(GO) test -bench=. -benchmem -count=1 ./internal/chunk ./internal/retrieve ./internal/eval | tee bench.txt

docs:
	@echo "Docs source is in docs/. Starlight site lives in docs/site when Node is available."
	@test -d docs
	@if [ -f docs/site/package.json ]; then cd docs/site && npm ci && npm run build; fi

docker:
	docker build -t cairn:dev -f deploy/Dockerfile .

helm-template:
	helm template cairn deploy/helm/cairn >/dev/null

ci: fmt-check lint test test-integration test-e2e eval vuln

demo: build pg-up
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) migrate up
	CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable $(BIN) demo

tidy:
	$(GO) mod tidy
