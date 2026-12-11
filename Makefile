GOCMD=go
GOTEST=$(GOCMD) test
GOVET=$(GOCMD) vet
# Every check runs in one environment, whether a person types the target or a
# gate runs it: no terminal palette inherited from the shell, no executable Git
# fsmonitor hook, and the tool caches under TMPDIR.
HERMETIC_ENV=env -u NO_COLOR GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.fsmonitor GIT_CONFIG_VALUE_0= TMPDIR=$${TMPDIR:-/tmp} XDG_CACHE_HOME=$${TMPDIR:-/tmp}/cairn-cache GOLANGCI_LINT_CACHE=$${TMPDIR:-/tmp}/cairn-golangci-lint
# gofmt ships with the toolchain but is not always on PATH; fall back to GOROOT.
GOFMT ?= $(shell command -v gofmt 2>/dev/null || echo "$$(go env GOROOT)/bin/gofmt")
GOIMPORTS=goimports
GOLANGCI_LINT=golangci-lint
PROJECT_GOFILES=$(shell find . -type f -name '*.go' -not -path "./vendor/*" -not -path "./.*" -not -path "./testdata/*")
# The gate only reads, and what it reads is what a commit would carry, so it
# asks git rather than the filesystem.
TRACKED_GOFILES=$(shell git ls-files '*.go')
PROJECT_PACKAGES=$(shell go list ./...)
SKILLS_SOURCE ?= ../skills
CROSS_OS=linux darwin windows
CROSS_ARCH=amd64 arm64
# go build -o on the null device compiles and links without keeping a binary.
CROSS_OUT=/dev/null

.PHONY: all fmt fmt-check vet lint test check build cross docs docs-check skills-sync skills-check third-party-licenses ci help

all: help

## Check:
fmt: ## Rewrite every Go file with gofmt and goimports
	@$(GOFMT) -e -s -w $(PROJECT_GOFILES)
	@if command -v $(GOIMPORTS) >/dev/null 2>&1; then \
		$(GOIMPORTS) -e -format-only -w -d $(PROJECT_GOFILES); \
	else \
		echo "goimports not found, skipping (install: go install golang.org/x/tools/cmd/goimports@latest)"; \
	fi

# Both checks are hard: this refuses to run when a formatter is missing,
# because a gate that skips itself reports the same green as one that passed.
fmt-check: ## Fail if any tracked Go file is not gofmt- and goimports-clean
	@command -v $(GOFMT) >/dev/null 2>&1 || { echo "gofmt not found at $(GOFMT)"; exit 1; }
	@drift="$$($(GOFMT) -e -s -l $(TRACKED_GOFILES))"; \
	if [ -n "$$drift" ]; then echo "Not gofmt-clean. Run make fmt:"; echo "$$drift"; exit 1; fi
	@command -v $(GOIMPORTS) >/dev/null 2>&1 || { echo "goimports not found (install: go install golang.org/x/tools/cmd/goimports@latest)"; exit 1; }
	@drift="$$($(GOIMPORTS) -e -format-only -l $(TRACKED_GOFILES))"; \
	if [ -n "$$drift" ]; then echo "Imports are not grouped as goimports leaves them. Run make fmt:"; echo "$$drift"; exit 1; fi

vet: ## Run go vet
	@$(HERMETIC_ENV) $(GOVET) -mod=readonly $(PROJECT_PACKAGES)

lint: ## Run golangci-lint
	@$(HERMETIC_ENV) $(GOLANGCI_LINT) run --modules-download-mode=readonly

# The gate an implementer runs: standard tools only, so a worktree without
# golangci-lint or goimports still gates.
check: ## Fast gate with standard tools only: gofmt, go vet, go test
	@drift="$$($(GOFMT) -e -s -l $(PROJECT_GOFILES))"; \
	if [ -n "$$drift" ]; then echo "Not gofmt-clean. Run make fmt:"; echo "$$drift"; exit 1; fi
	@$(MAKE) --no-print-directory vet test

docs-check: ## Verify docs links, citations, paths and make targets exist, and no work-item id leaks
	@$(HERMETIC_ENV) $(GOCMD) run ./scripts/docscheck -skip .plan,.cache,node_modules,vendor,bin,dist,testdata

docs: ## Regenerate docs/reference/ from the key tables (make test fails when a page is stale)
	@$(HERMETIC_ENV) $(GOCMD) run ./scripts/refgen

skills-sync: ## Refresh the shared skills from $(SKILLS_SOURCE); add new ones with SKILLS="a b" (local only)
	@$(SKILLS_SOURCE)/scripts/sync -C . $(SKILLS)

skills-check: ## Fail if a vendored shared skill differs from the copy recorded in .agents/skills/shared.sum
	@$(HERMETIC_ENV) $(GOCMD) run ./scripts/skillscheck

ci: fmt-check vet lint test docs-check skills-check ## Run every check CI runs

## Build:
build: ## Build the cairn binary into bin/
	@$(HERMETIC_ENV) CGO_ENABLED=0 $(GOCMD) build -trimpath -o bin/cairn ./cmd/cairn

cross: ## Build for linux, darwin and windows on amd64 and arm64 (catches path-separator mistakes)
	@set -e; for os in $(CROSS_OS); do for arch in $(CROSS_ARCH); do \
		echo "build $$os/$$arch"; \
		$(HERMETIC_ENV) CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GOCMD) build -trimpath -o $(CROSS_OUT) ./cmd/cairn; \
	done; done

third-party-licenses: ## Write THIRD_PARTY_LICENSES, the licence text of every linked module (a release step)
	@sh scripts/third-party-licenses.sh THIRD_PARTY_LICENSES

## Test:
# Cacheable on purpose: nothing here adds -count=1, and a test must not chdir.
test: ## Run the hermetic tests: no listener, daemon or network
	@$(HERMETIC_ENV) $(GOTEST) -mod=readonly $(PROJECT_PACKAGES)

## Help:
help: ## Show this help
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?##/ {printf "  %-14s%s\n", $$1, $$2}' $(MAKEFILE_LIST)
