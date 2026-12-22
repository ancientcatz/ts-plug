BUILD_DIR := build
BINDIR ?= $(shell go env GOPATH)/bin

.PHONY: all binaries ts-plug ts-unplug ts-unplug-proxy linux darwin install examples test clean

all: binaries examples

binaries: ts-unplug ts-unplug-proxy

ts-plug:
	go build -o $(BUILD_DIR)/ts-plug ./cmd/ts-plug

ts-unplug ts-unplug-proxy: ts-plug
	ln -sfn ts-plug $(BUILD_DIR)/$@

linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o $(BUILD_DIR)/ts-plug-linux-arm64 ./cmd/ts-plug
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o $(BUILD_DIR)/ts-plug-linux-amd64 ./cmd/ts-plug

darwin:
	GOOS=darwin GOARCH=arm64 go build -o $(BUILD_DIR)/ts-plug-darwin-arm64 ./cmd/ts-plug

install: ts-plug
	install -d "$(BINDIR)"
	install -m 755 $(BUILD_DIR)/ts-plug "$(BINDIR)/ts-plug"
	ln -sfn ts-plug "$(BINDIR)/ts-unplug"
	ln -sfn ts-plug "$(BINDIR)/ts-unplug-proxy"

examples:
	go build -o $(BUILD_DIR)/hello ./cmd/examples/hello
	go build -o $(BUILD_DIR)/resolver ./cmd/examples/resolver

test:
	go test -race ./...
	go vet ./...
	staticcheck ./...

clean:
	rm -rf $(BUILD_DIR)/*
