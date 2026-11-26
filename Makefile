# Development tasks. Needs Go 1.27 and golangci-lint 2.15 (brew install golangci-lint).

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: help build test lint fmt check tidy

## help: list the targets
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## //'

## build: build bin/localspace and its bin/lo link
build:
	go build -ldflags "$(LDFLAGS)" -o bin/localspace ./cmd/localspace
	ln -sf localspace bin/lo

## test: run the tests with the race detector
test:
	go test -race ./...

## lint: run every linter in .golangci.yml
lint:
	golangci-lint run ./...

## fmt: format the code (gofumpt, goimports, golines)
fmt:
	golangci-lint fmt ./...

## check: what CI runs: fails on unformatted code, lint findings or failing tests
check:
	golangci-lint fmt --diff ./...
	golangci-lint run ./...
	go test -race ./...

## tidy: tidy go.mod and go.sum
tidy:
	go mod tidy
