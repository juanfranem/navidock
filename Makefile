.DEFAULT_GOAL := help
.PHONY: help web-deps web-build build run dev test test-go test-web e2e lint lint-go lint-web fmt vuln audit docker

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.10.0

help: ## List targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-10s %s\n", $$1, $$2}'

web-deps:
	cd web && npm ci --ignore-scripts

web-build: web-deps
	cd web && npm run build

build: web-build ## Build the UI and the single binary into bin/navidock
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/navidock ./cmd/navidock

run: build ## Build and run on :8080
	./bin/navidock

dev: ## Print how to run backend and UI with hot reload
	@echo "Terminal 1: go run ./cmd/navidock      (API on :8080)"
	@echo "Terminal 2: cd web && npm run dev      (UI on :5173, proxies /api)"

test: test-go test-web ## Unit tests (Go with -race, Vitest)

test-go:
	go test -race ./...

test-web: web-deps
	cd web && npm run test:unit

e2e: web-build ## Playwright smoke tests against the real binary
	cd web && npx playwright install chromium && npm run test:e2e

lint: lint-go lint-web ## golangci-lint, prettier, eslint, svelte-check

lint-go:
	$(GOLANGCI_LINT) run

lint-web: web-deps
	cd web && npm run check && npm run lint

fmt: ## Format Go and frontend code
	gofmt -w cmd internal web/embed.go
	cd web && npm run format

vuln: ## govulncheck on the Go code
	$(GOVULNCHECK) ./...

audit: ## npm audit (high and above)
	cd web && npm audit --audit-level=high

docker: ## Build the Docker image for the local platform
	docker build --build-arg VERSION=$(VERSION) -t navidock:dev .
