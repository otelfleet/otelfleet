GO ?= go
GO_TESTFLAGS ?= -race

.PHONY: test
test:
	GOWORK=off $(GO) tool gotestsum --rerun-fails --packages="./..." -- $(GO_TESTFLAGS)
