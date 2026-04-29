VERSION ?= 0.1.0
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD   := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -X main.Version=$(VERSION) -X main.Commit=$(COMMIT) -X main.BuildTime=$(BUILD)

.PHONY: build install test fmt lint tidy run

build:
	go build -ldflags "$(LDFLAGS)" -o bin/bujigraph ./cmd/bujigraph

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/bujigraph

run:
	go run ./cmd/bujigraph $(ARGS)

test:
	go test ./... -race

fmt:
	gofmt -w .
	goimports -w . 2>/dev/null || true

lint:
	golangci-lint run

tidy:
	go mod tidy
