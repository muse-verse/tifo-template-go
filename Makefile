# SPDX-FileCopyrightText: 2026 Kaio Cunha
# SPDX-License-Identifier: MIT-0
SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help
.NOTPARALLEL:

GO ?= go
GO_VERSION := $(shell awk '/^go / {print $$2}' go.mod)
VERSION ?= dev
IMAGE ?= service:local
TOOL_IMAGE_PREFIX ?= tifo-go-tools
TOOL := $(GO) tool -modfile=tools/go.mod
ACTIONLINT := $(GO) tool -modfile=tools/actionlint/go.mod actionlint
export GOTOOLCHAIN := local
export GOFLAGS := -mod=readonly

.PHONY: help setup toolchain-check run build fmt fmt-check lint test test-race coverage security check check-code mod-check workflow-lint docker-lint docker-build docker-test image-scan sbom clean tools-hadolint tools-gitleaks tools-trivy tools-zizmor

help: ## Show the developer commands.
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "%-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

toolchain-check:
	@test "$$($(GO) version | awk '{print $$3}')" = "go$(GO_VERSION)" || { echo "Install Go $(GO_VERSION); automatic toolchain downloads are disabled." >&2; exit 1; }

setup: toolchain-check ## Download the pinned Go tools and prepare the scanner images.
	$(GO) mod download
	$(GO) -C tools mod download
	$(GO) -C tools/actionlint mod download
	$(TOOL) -n golangci-lint >/dev/null
	$(TOOL) -n govulncheck >/dev/null
	$(GO) tool -modfile=tools/actionlint/go.mod -n actionlint >/dev/null
	$(MAKE) tools-hadolint tools-gitleaks tools-trivy tools-zizmor

run: toolchain-check ## Start the service using environment configuration.
	$(GO) run .

build: toolchain-check ## Build build/service with optional VERSION metadata.
	@mkdir -p build
	CGO_ENABLED=0 $(GO) build -mod=readonly -trimpath -ldflags='-X main.version=$(VERSION)' -o build/service .

fmt: toolchain-check ## Apply gofumpt and goimports formatting.
	$(TOOL) golangci-lint fmt

fmt-check: toolchain-check ## Check formatting without modifying files.
	$(TOOL) golangci-lint fmt --diff

lint: toolchain-check ## Validate the linter configuration and run curated static checks.
	$(TOOL) golangci-lint config verify
	$(TOOL) golangci-lint run

mod-check: toolchain-check ## Check tidy consistency and verify application and tool modules.
	$(GO) mod tidy -diff
	$(GO) mod verify
	$(GO) -C tools mod tidy -diff
	$(GO) -C tools mod verify
	$(GO) -C tools/actionlint mod tidy -diff
	$(GO) -C tools/actionlint mod verify

test: toolchain-check ## Run the deterministic unit and integration tests.
	$(GO) test ./...

test-race: toolchain-check ## Run all Go tests with the race detector.
	$(GO) test -race ./...

coverage: toolchain-check ## Run race-enabled tests and write coverage reports without a threshold.
	@mkdir -p build
	$(GO) test -race -covermode=atomic -coverprofile=build/coverage.out ./...
	$(GO) tool cover -func=build/coverage.out
	$(GO) tool cover -html=build/coverage.out -o build/coverage.html

workflow-lint: toolchain-check ## Validate GitHub Actions syntax with actionlint.
	$(ACTIONLINT) -color

tools-hadolint tools-gitleaks tools-trivy tools-zizmor: tools-%:
	docker build --quiet --target $* -f tools/Dockerfile -t $(TOOL_IMAGE_PREFIX)-$* .

docker-lint: tools-hadolint ## Lint both Dockerfiles with the pinned Hadolint image.
	docker run --rm -i --network none --read-only --cap-drop ALL --security-opt no-new-privileges $(TOOL_IMAGE_PREFIX)-hadolint < Dockerfile
	docker run --rm -i --network none --read-only --cap-drop ALL --security-opt no-new-privileges $(TOOL_IMAGE_PREFIX)-hadolint < tools/Dockerfile

security: toolchain-check tools-gitleaks tools-trivy tools-zizmor ## Scan Go vulnerabilities, secrets, configuration, and Actions security.
	$(TOOL) govulncheck ./...
	docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user "$$(id -u):$$(id -g)" -v "$(CURDIR):/src:ro" $(TOOL_IMAGE_PREFIX)-gitleaks dir /src --redact --no-banner
	docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges --user "$$(id -u):$$(id -g)" --tmpfs /tmp -v "$(CURDIR):/src:ro" $(TOOL_IMAGE_PREFIX)-trivy --cache-dir /tmp/trivy fs --scanners misconfig --exit-code 1 --severity HIGH,CRITICAL --skip-dirs /src/.claude,/src/build,/src/.git /src
	docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user "$$(id -u):$$(id -g)" -v "$(CURDIR):/src:ro" $(TOOL_IMAGE_PREFIX)-zizmor --offline --no-progress --persona auditor /src/.github/workflows

docker-build: ## Build the production image using BuildKit and pinned base images.
	docker build --build-arg VERSION="$(VERSION)" -t "$(IMAGE)" .

docker-test: docker-build ## Verify non-root, read-only startup, probes, and SIGTERM shutdown.
	bash scripts/container-test.sh "$(IMAGE)"

image-scan: tools-trivy ## Scan the already-built image for high and critical vulnerabilities.
	@mkdir -p build
	docker save "$(IMAGE)" -o build/image.tar
	docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges --user "$$(id -u):$$(id -g)" --tmpfs /tmp -v "$(CURDIR)/build:/scan:ro" $(TOOL_IMAGE_PREFIX)-trivy --cache-dir /tmp/trivy image --input /scan/image.tar --scanners vuln --exit-code 1 --severity HIGH,CRITICAL

sbom: tools-trivy ## Generate an SPDX JSON SBOM for the already-built image.
	@mkdir -p build
	docker save "$(IMAGE)" -o build/image.tar
	docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges --user "$$(id -u):$$(id -g)" --tmpfs /tmp -v "$(CURDIR)/build:/scan:ro" $(TOOL_IMAGE_PREFIX)-trivy --cache-dir /tmp/trivy image --input /scan/image.tar --format spdx-json > build/sbom.spdx.json

check-code: fmt-check lint mod-check build coverage workflow-lint ## Run the code quality gate, including race tests once.

check: check-code docker-lint security docker-test image-scan ## Run the complete local quality and security gate; requires Docker and network access.

clean: ## Remove only known generated files; preserve source, environment files, and caches.
	rm -f build/service build/coverage.out build/coverage.html build/image.tar build/sbom.spdx.json
