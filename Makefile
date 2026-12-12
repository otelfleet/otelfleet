.PHONY: build build-ui build-agent build-go build-server build-plugins build-dev clean example

VERSION ?= $(shell git describe --tags --always --dirty)
GITCOMMIT := $(shell git rev-parse --short HEAD)

GOLDFLAGS = -X github.com/otelfleet/otelfleet/pkg/version.Version=${VERSION} \
	-X github.com/otelfleet/otelfleet/pkg/version.Commit=${GITCOMMIT}


UI_DIST := pkg/services/ui/dist
PLUGINS_DIR := ./plugins
PLUGINS := metrics logs traces

build: build-ui build-go

build-ui:
	cd ui && npm ci --ignore-scripts && npm run build
	touch $(UI_DIST)/.gitkeep

build-agent:
	CGO_ENABLED=0 go build --ldflags="$(GOLDFLAGS)" -o ./bin/agent ./cmd/agent/main.go
build-go: build-server build-plugins

build-server:
	CGO_ENABLED=0 go build --ldflags="$(GOLDFLAGS)" -o ./bin/otelfleet ./cmd/server/main.go

build-plugins:
	$(foreach p,$(PLUGINS),CGO_ENABLED=0 go build --ldflags="$(GOLDFLAGS)" -o $(PLUGINS_DIR)/plugin_$(p) ./cmd/plugin/$(p) &&) true

build-dev:
	go build -tags insecure -o ./bin/otelfleet ./cmd/server/main.go
	go build -tags insecure -o ./bin/agent ./cmd/agent/
	$(foreach p,$(PLUGINS),go build -tags insecure -o $(PLUGINS_DIR)/plugin_$(p) ./cmd/plugin/$(p) &&) true

clean:
	rm -rf ./otelfleet.kv/ $(PLUGINS_DIR)/

example:
	./examples/certs/generate.sh