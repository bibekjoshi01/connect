SHELL := /bin/bash
.DEFAULT_GOAL := help
GO ?= go
PYTHON ?= python3
RELEASE_ARCH ?= amd64
CLIENT_DIR ?= ../connect-client
GOVULNCHECK_VERSION := v1.10.0
ROOT_DIR := $(CURDIR)
BUILD_DIR := $(ROOT_DIR)/.build
export GOCACHE := $(ROOT_DIR)/.cache/go-build
export GOMODCACHE := $(ROOT_DIR)/.cache/go-mod
export CONNECT_API_TEST_BINARY := $(BUILD_DIR)/connect-api

.PHONY: help env run migrate build release test lint check format integration security signaling-interop

help:
	@echo 'Run these commands from the connect-server root:'
	@echo '  make env          Create .env if missing'
	@echo '  make migrate      Apply database migrations (ARGS=status or ARGS=down optional)'
	@echo '  make run          Start the API using .env'
	@echo '  make build        Build API and migration executables in .build/'
	@echo '  make release      Build a Linux deployment archive (RELEASE_ARCH=arm64 optional)'
	@echo '  make test         Run Python and Go unit tests'
	@echo '  make lint         Check Go formatting and run go vet'
	@echo '  make check        Run lint, unit tests and builds'
	@echo '  make format       Format Go source'
	@echo '  make integration  Test against a separate empty local connect_test database'
	@echo '  make signaling-interop  Test two Dart calling clients against the Go service (CLIENT_DIR optional)'
	@echo '  make security     Scan Go dependencies for vulnerabilities'

env:
	$(PYTHON) scripts/dev.py env

run:
	$(PYTHON) scripts/dev.py run

migrate:
	$(PYTHON) scripts/dev.py migrate $(or $(ARGS),up)

build:
	mkdir -p "$(BUILD_DIR)"
	$(GO) build -trimpath -o "$(BUILD_DIR)/connect-api" ./src/api
	$(GO) build -trimpath -o "$(BUILD_DIR)/connect-migrate" ./src/migrate

release:
	CGO_ENABLED=0 GOOS=linux GOARCH=$(RELEASE_ARCH) $(MAKE) build
	$(PYTHON) scripts/package_release.py --arch $(RELEASE_ARCH)

test:
	$(PYTHON) -m unittest discover -s scripts -p 'test_*.py'
	$(GO) test -race -count=1 ./...

lint:
	@test -z "$$(gofmt -l src tests contracts)" || (echo 'Run make format'; exit 1)
	$(GO) vet ./...

check: lint test build

format:
	gofmt -w src tests contracts

integration: build
	$(PYTHON) scripts/dev.py integration

security:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

signaling-interop:
	CONNECT_CLIENT_DIR="$(abspath $(CLIENT_DIR))" $(GO) test -race -count=1 -run '^TestMobileSignalingInterop$$' -timeout=90s ./src/signaling
