SHELL := /bin/bash

.PHONY: help build check format env backend-run backend-build backend-test backend-lint backend-migrate backend-integration backend-check backend-security api-run api-build api-test api-lint api-migrate api-integration

help:
	@echo 'Connect server: Go backend, canonical API contracts and manual PostgreSQL setup.'
	@echo 'Commands: backend-run, backend-migrate, backend-check, backend-integration, backend-security.'
	@echo 'Mobile and native engine source lives in the separate connect-client repository.'

build: backend-build
check: backend-check

format:
	$(MAKE) -C backend format

env:
	$(MAKE) -C backend env

backend-run backend-build backend-test backend-lint backend-migrate backend-integration backend-check backend-security:
	$(MAKE) -C backend $(patsubst backend-%,%,$@)

api-run: backend-run
api-build: backend-build
api-test: backend-test
api-lint: backend-lint
api-migrate: backend-migrate
api-integration: backend-integration
