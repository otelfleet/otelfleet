.PHONY: build build-ui build-go build-server build-plugins get-weaver setup-ui test cover clean example storybook testenv testenv-rebuild

VERSION ?= $(shell git describe --tags --always --dirty)
GITCOMMIT := $(shell git rev-parse --short HEAD)

GO ?= go
# Set any default go test build tags
BUILDTAGS :=
GO_TESTFLAGS := -race

UI_DIST := pkg/services/ui/dist
PLUGINS_DIR := ./plugins
# Each plugin is its own Go module, which ./... from the root skips.
PLUGIN_MODULES := cmd/plugin/metrics cmd/plugin/logs cmd/plugin/traces cmd/plugin/weaver
GOTESTSUM = $(GO) tool -modfile=$(CURDIR)/go.mod gotestsum --rerun-fails --packages="./..." --
WEAVER_DIST := cmd/plugin/weaver/dist

# Builds run in the Dagger module at .dagger/modules/build.
DAGGER ?= dagger
DAGGER_BUILD := $(DAGGER) api call build
DAGGER_GOTARGET := --goos=$(shell $(GO) env GOOS) --goarch=$(shell $(GO) env GOARCH)
DAGGER_BINARIES := $(DAGGER_BUILD) binaries --version=$(VERSION) --commit=$(GITCOMMIT) $(DAGGER_GOTARGET)

build: build-ui build-go

# Local node_modules for the IDE and storybook; reinstalls only when the
# lockfile changes. Dagger builds the UI with its own copy.
UI_DEPS := ui/node_modules/.package-lock.json

$(UI_DEPS): ui/package.json ui/package-lock.json
	cd ui && npm ci --ignore-scripts

setup-ui: $(UI_DEPS)

# --output merges, so export beside dist and swap to drop stale assets.
build-ui: setup-ui
	rm -rf $(UI_DIST).new
	$(DAGGER_BUILD) ui --output=$(UI_DIST).new
	rm -rf $(UI_DIST) && mv $(UI_DIST).new $(UI_DIST)

storybook: setup-ui
	cd ui && npm run storybook

build-go:
	$(DAGGER_BINARIES) --output=.

build-server:
	$(DAGGER_BINARIES) --targets=server --output=.

build-plugins:
	$(DAGGER_BINARIES) --targets=metrics,logs,traces,weaver --output=.

# Places weaver where cmd/plugin/weaver embeds it, for builds outside Dagger.
get-weaver:
	$(DAGGER_BUILD) weaver $(DAGGER_GOTARGET) --output=$(WEAVER_DIST)/weaver

testenv:
	cd internal/testenv && GOWORK=off go run ./cmd

testenv-rebuild: build
	cd internal/testenv && GOWORK=off go run ./cmd

test: ## Runs the go tests.
	@echo "==> $@"
	@set -e; for m in . $(PLUGIN_MODULES); do \
		echo "==> $@ $$m"; \
		(cd $$m && $(GOTESTSUM) $(GO_TESTFLAGS) -tags "$(BUILDTAGS)"); \
	done

cover: ## Runs go test with coverage
	@echo "==> $@"
	@# coverage goes to a directory rather than -coverprofile so that tests
	@# rerun by --rerun-fails add to it instead of overwriting it
	@rm -rf .coverdata && mkdir -p .coverdata
	@set -e; for m in . $(PLUGIN_MODULES); do \
		echo "==> $@ $$m"; \
		(cd $$m && $(GOTESTSUM) $(GO_TESTFLAGS) -tags "$(BUILDTAGS)" -cover -args -test.gocoverdir=$(CURDIR)/.coverdata); \
	done
	$(GO) tool covdata textfmt -i=.coverdata -o coverage.txt
	@sed -i.bak '/\.pb\.go\:/d' coverage.txt
	@sed -i.bak '/\.connect\.go\:/d' coverage.txt
	@rm -f coverage.txt.bak

clean:
	rm -rf ./otelfleet.kv/ $(PLUGINS_DIR)/
	rm -f $(WEAVER_DIST)/weaver

example:
	./examples/certs/generate.sh