.DEFAULT_GOAL := help
.PHONY: help web-deps web-build build run dev test test-go test-web e2e screenshots lint lint-go lint-web lint-actions fmt vuln audit docker docs docs-serve docs-lint docs-check docs-links docs-media docs-validate dist release-prepare release-tag

# Embedded version (ADR 0051): the exact vX.Y.Z[-pre] tag at HEAD without the
# "v" on a clean tree (a stable tag wins over a pre-release on the same
# commit), else dev-<short sha>[-dirty]. Override: make dist VERSION=1.2.3
VERSION ?= $(shell \
	dirty=$$(git status --porcelain 2>/dev/null); \
	tag=$$(git -c versionsort.suffix=- tag --points-at HEAD --list 'v[0-9]*' --sort=-v:refname 2>/dev/null | head -n 1); \
	if [ -n "$$tag" ] && [ -z "$$dirty" ]; then echo "$$tag" | cut -c2-; \
	else echo "dev-$$(git rev-parse --short HEAD 2>/dev/null || echo unknown)$${dirty:+-dirty}"; fi)
LDFLAGS := -s -w -X main.version=$(VERSION)
# golangci-lint is installed once per version into bin/tools (git-ignored):
# `go run pkg@version` relinks it on every call, which adds up when agents lint often.
GOLANGCI_LINT_VERSION := v2.15.0
GOLANGCI_LINT_BIN := bin/tools/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint$(shell go env GOEXE)
GOLANGCI_LINT ?= $(GOLANGCI_LINT_BIN)
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.10.0
ACTIONLINT ?= go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
# Release binaries (ADR 0053), named as published: navidock-<version>-<target>[.exe].
DIST_TARGETS := linux-amd64 linux-arm64 linux-armv7 darwin-amd64 darwin-arm64 windows-amd64

help: ## List targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-16s %s\n", $$1, $$2}'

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

screenshots: web-build ## Regenerate docs/images from canned data (NAVIDOCK_SHOTS_DIR=dir writes elsewhere)
	cd web && npx playwright install chromium && npm run screenshots

lint: lint-go lint-web lint-actions ## golangci-lint, prettier, eslint, svelte-check, actionlint

$(GOLANGCI_LINT_BIN):
	GOBIN="$(CURDIR)/$(dir $(GOLANGCI_LINT_BIN))" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint-go: $(GOLANGCI_LINT_BIN)
	$(GOLANGCI_LINT) run

lint-web: web-deps
	cd web && npm run check && npm run lint

lint-actions: ## actionlint on .github/workflows (also shellcheck when installed)
	$(ACTIONLINT)

fmt: ## Format Go and frontend code
	gofmt -w cmd internal web/embed.go
	cd web && npm run format

vuln: ## govulncheck on the Go code
	$(GOVULNCHECK) ./...

audit: ## npm audit (high and above)
	cd web && npm audit --audit-level=high

# Docs site (ADR 0055): Zensical in its own virtualenv, hash-pinned.
DOCS_VENV ?= .venv-docs

$(DOCS_VENV)/.installed: .github/docs/requirements.txt
	python3 -m venv $(DOCS_VENV)
	$(DOCS_VENV)/bin/pip install --require-hashes --only-binary :all: -r .github/docs/requirements.txt
	touch $@

docs: $(DOCS_VENV)/.installed ## Build the docs site into site/ (fails on broken links)
	$(DOCS_VENV)/bin/zensical build --clean --strict

docs-serve: $(DOCS_VENV)/.installed ## Preview the docs site on http://127.0.0.1:8000
	$(DOCS_VENV)/bin/zensical serve

# Docs media and checks (ADR 0056).
LYCHEE_IMAGE ?= lycheeverse/lychee:0.24.2@sha256:e2d19e57cf6ab037026f20b8e449a1f30d9d7f81eef4194763aab2eab20bd28d

docs-media: web-build ## Re-record the GIFs and tour video of docs/images (needs ffmpeg; FFMPEG=path overrides)
	cd web && npx playwright install chromium && npm run demos

docs-lint: web-deps ## markdownlint on the README, docs and agent skills
	cd web && npm run lint:docs

docs-check: web-deps ## Open the built site in a browser: pages, images, video, diagrams (after make docs; needs the network)
	cd web && npx playwright install chromium && npm run docs:check

docs-links: ## Check the docs' links to other sites with lychee (needs Docker and the network)
	docker run --rm -v "$(CURDIR)":/input:ro -w /input $(LYCHEE_IMAGE) --config .lychee.toml --no-progress README.md CONTRIBUTING.md SECURITY.md 'docs/**/*.md'

docs-validate: docs-lint ## Every docs check that needs no other site's links: lint, Go doc tests, strict build, site check
	go test ./internal/docscheck/ ./internal/plugin/ ./cmd/navidock/
	$(MAKE) docs docs-check

docker: ## Build the Docker image for the local platform
	docker build --build-arg VERSION=$(VERSION) -t navidock:dev .

dist: web-build ## Release binaries for every platform + SHA256SUMS into dist/ (VERSION=X.Y.Z)
	rm -rf dist
	mkdir -p dist
	@set -e; for t in $(DIST_TARGETS); do \
		os=$${t%%-*}; arch=$${t#*-}; goarm=; ext=; \
		if [ "$$arch" = armv7 ]; then arch=arm; goarm=7; fi; \
		if [ "$$os" = windows ]; then ext=.exe; fi; \
		echo "  dist/navidock-$(VERSION)-$$t$$ext"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch GOARM=$$goarm \
			go build -trimpath -ldflags "$(LDFLAGS)" -o "dist/navidock-$(VERSION)-$$t$$ext" ./cmd/navidock; \
	done
	cd dist && (sha256sum navidock-* 2>/dev/null || shasum -a 256 navidock-*) > SHA256SUMS

release-prepare: ## Add the next version's section to CHANGELOG.md (RELEASE_VERSION=X.Y.Z to force)
	go run ./cmd/release changelog $(if $(RELEASE_VERSION),-version $(RELEASE_VERSION))

release-tag: ## Tag origin/main with CHANGELOG.md's newest version (or RELEASE_VERSION) and push it
	@set -e; \
	git fetch -q origin main; \
	if [ -n "$$(git status --porcelain)" ]; then echo "release-tag: the working tree is not clean"; exit 1; fi; \
	if [ "$$(git rev-parse HEAD)" != "$$(git rev-parse origin/main)" ]; then echo "release-tag: HEAD is not origin/main"; exit 1; fi; \
	v="$(RELEASE_VERSION)"; \
	if [ -z "$$v" ]; then v=$$(sed -n 's/^## \[\([^]]*\)\].*/\1/p' CHANGELOG.md | head -n 1); fi; \
	go run ./cmd/release check-tag "v$$v"; \
	git tag -a "v$$v" -m "NaviDock $$v"; \
	git push origin "v$$v"
