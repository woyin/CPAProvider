PLUGIN ?= cpa-provider
GO ?= go
GOOS ?= $(shell $(GO) env GOOS)

ifeq ($(GOOS),darwin)
PLUGIN_EXT ?= dylib
else ifeq ($(GOOS),windows)
PLUGIN_EXT ?= dll
else
PLUGIN_EXT ?= so
endif

.PHONY: test build fmt

test:
	$(GO) test ./...

build:
	$(GO) build -buildmode=c-shared -o $(PLUGIN).$(PLUGIN_EXT) .

fmt:
	gofmt -w *.go
