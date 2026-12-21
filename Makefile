.PHONY: build build-ui build-agent build-go build-server build-plugins build-plugin-weaver get-weaver build-dev test cover clean example storybook testenv testenv-rebuild

VERSION ?= $(shell git describe --tags --always --dirty)
GITCOMMIT := $(shell git rev-parse --short HEAD)

GOLDFLAGS = -X github.com/otelfleet/otelfleet/pkg/version.Version=${VERSION} \
	-X github.com/otelfleet/otelfleet/pkg/version.Commit=${GITCOMMIT}


GO ?= go
# Set any default go test build tags
BUILDTAGS :=
GO_TESTFLAGS := -race

UI_DIST := pkg/services/ui/dist
PLUGINS_DIR := ./plugins
PLUGINS := metrics logs traces weaver

WEAVER_VERSION ?= 0.28.0
WEAVER_DIST := cmd/plugin/weaver/dist
WEAVER_ARCH := $(subst amd64,x86_64,$(subst arm64,aarch64,$(shell go env GOARCH)))
WEAVER_OS := $(subst linux,unknown-linux-musl,$(subst darwin,apple-darwin,$(shell go env GOOS)))
WEAVER_TARGET ?= $(WEAVER_ARCH)-$(WEAVER_OS)
WEAVER_ASSET := weaver-$(WEAVER_TARGET).tar.xz
WEAVER_URL := https://github.com/open-telemetry/weaver/releases/download/v$(WEAVER_VERSION)/$(WEAVER_ASSET)
WEAVER_DOWNLOAD := $(WEAVER_DIST)/.download

build: build-ui build-go

setup-ui:
	cd ui && npm ci --ignore-scripts

build-ui:
	cd ui && npm run build
	touch $(UI_DIST)/.gitkeep

storybook: 
	cd ui && npm run storybook

build-agent:
	CGO_ENABLED=0 go build --ldflags="$(GOLDFLAGS)" -o ./bin/agent ./cmd/agent/main.go

build-go: build-server build-plugins

build-server:
	CGO_ENABLED=0 go build --ldflags="$(GOLDFLAGS)" -o ./bin/otelfleet ./cmd/server/main.go

testenv:
	cd internal/testenv && GOWORK=off go run ./cmd

testenv-rebuild: build
	cd internal/testenv && GOWORK=off go run ./cmd

build-plugins:
	$(foreach p,$(PLUGINS),CGO_ENABLED=0 go build --ldflags="$(GOLDFLAGS)" -o $(PLUGINS_DIR)/plugin_$(p) ./cmd/plugin/$(p) &&) true

get-weaver:
	@set -e; stamp="$(WEAVER_VERSION) $(WEAVER_TARGET)"; \
	if [ -f $(WEAVER_DIST)/weaver ] && [ "$$(cat $(WEAVER_DIST)/.version 2>/dev/null)" = "$$stamp" ]; then exit 0; fi; \
	rm -rf $(WEAVER_DOWNLOAD); mkdir -p $(WEAVER_DOWNLOAD); \
	curl -fsSL -o $(WEAVER_DOWNLOAD)/$(WEAVER_ASSET) $(WEAVER_URL); \
	curl -fsSL -o $(WEAVER_DOWNLOAD)/$(WEAVER_ASSET).sha256 $(WEAVER_URL).sha256; \
	want=$$(cut -d' ' -f1 $(WEAVER_DOWNLOAD)/$(WEAVER_ASSET).sha256); \
	if command -v sha256sum >/dev/null; then got=$$(sha256sum $(WEAVER_DOWNLOAD)/$(WEAVER_ASSET) | cut -d' ' -f1); \
	else got=$$(shasum -a 256 $(WEAVER_DOWNLOAD)/$(WEAVER_ASSET) | cut -d' ' -f1); fi; \
	if [ "$$want" != "$$got" ]; then echo "$(WEAVER_ASSET): sha256 $$got, want $$want" >&2; exit 1; fi; \
	tar -xJf $(WEAVER_DOWNLOAD)/$(WEAVER_ASSET) -C $(WEAVER_DOWNLOAD); \
	bin=$$(find $(WEAVER_DOWNLOAD) -type f -name weaver | head -n1); \
	if [ -z "$$bin" ]; then echo "no weaver binary in $(WEAVER_ASSET)" >&2; exit 1; fi; \
	install -m 0755 "$$bin" $(WEAVER_DIST)/weaver; \
	echo "$$stamp" > $(WEAVER_DIST)/.version; \
	rm -rf $(WEAVER_DOWNLOAD)

build-plugin-weaver: get-weaver
	CGO_ENABLED=0 go build --ldflags="$(GOLDFLAGS)" -o $(PLUGINS_DIR)/plugin_weaver ./cmd/plugin/weaver

build-dev:
	go build -tags insecure -o ./bin/otelfleet ./cmd/server/main.go
	go build -tags insecure -o ./bin/agent ./cmd/agent/
	$(foreach p,$(PLUGINS),go build -tags insecure -o $(PLUGINS_DIR)/plugin_$(p) ./cmd/plugin/$(p) &&) true

test: ## Runs the go tests.
	@echo "==> $@"
	$(GO) tool gotestsum --rerun-fails --packages="./..." -- $(GO_TESTFLAGS) -tags "$(BUILDTAGS)"

cover: ## Runs go test with coverage
	@echo "==> $@"
	@# coverage goes to a directory rather than -coverprofile so that tests
	@# rerun by --rerun-fails add to it instead of overwriting it
	@rm -rf .coverdata && mkdir -p .coverdata
	$(GO) tool gotestsum --rerun-fails --packages="./..." -- \
		$(GO_TESTFLAGS) -tags "$(BUILDTAGS)" -cover -args -test.gocoverdir=$(CURDIR)/.coverdata
	$(GO) tool covdata textfmt -i=.coverdata -o coverage.txt
	@sed -i.bak '/\.pb\.go\:/d' coverage.txt
	@sed -i.bak '/\.connect\.go\:/d' coverage.txt
	@rm -f coverage.txt.bak

clean:
	rm -rf ./otelfleet.kv/ $(PLUGINS_DIR)/
	rm -rf $(WEAVER_DIST)/weaver $(WEAVER_DIST)/.version $(WEAVER_DOWNLOAD)

example:
	./examples/certs/generate.sh