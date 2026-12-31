GO ?= go
PNPM ?= pnpm
SERVER_PORT ?= 3101
CLIENT_PORT ?= 5173
MONITOR_PORT ?= 9901
SSH_ECHO_PORT ?= 8349
export SERVER_PORT CLIENT_PORT MONITOR_PORT SSH_ECHO_PORT

STACK := $(GO) run ./server/cmd/stack
MODULES := ./server/... ./wanproxy/...
CLIENT := $(PNPM) --dir client run
STACK_TARGETS := dev server client start stop restart status logs open install build build-go build-client test test-go test-client clean
.DEFAULT_GOAL := dev

.PHONY: $(STACK_TARGETS) help all setup up down ps backend frontend fmt verify
.PHONY: race test-race fmt-check vet schema e2e lint format format-check check typecheck preview test-unit

help:
	@$(STACK) help
	@echo "  Checks: vet lint typecheck test-unit race (test-race) schema e2e format-check check"
	@echo "  Other: format preview all"
	@echo "  Aliases: setup=install up=start down=stop ps=status backend=server frontend=client fmt=format verify=check"

$(STACK_TARGETS):
	@$(STACK) $@

all: build
setup: install
up: start
down: stop
ps: status
backend: server
frontend: client
fmt: format
fmt-check: format-check
test-race: race
verify: check

race:
	$(GO) test -race $(MODULES)
vet:
	$(GO) vet $(MODULES)
schema:
	$(PNPM) schema
e2e:
	$(GO) test -count=1 -v ./wanproxy/e2e
lint: vet
	$(CLIENT) lint
typecheck:
	$(PNPM) typecheck
preview:
	$(CLIENT) $@
test-unit:
	$(CLIENT) test:unit
format:
	gofmt -w server wanproxy
	$(CLIENT) format
format-check:
	@$(STACK) format-check
check: test schema race format-check
