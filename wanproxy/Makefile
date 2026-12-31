GO ?= go
PNPM ?= pnpm
GOFMT ?= gofmt
.DEFAULT_GOAL := help

.PHONY: all build test race vet fmt clean e2e schema

.PHONY: help check verify format format-check fmt-check lint test-race
help:
	@echo "build test race vet schema e2e fmt format-check check clean"
fmt-check: format-check
test-race: race
all: build test
check: vet test race schema format-check
verify: check
lint: vet
format: fmt
format-check:
	@files=$$( $(GOFMT) -l .) && { test -z "$$files" || { echo "$$files"; exit 1; }; }

build:
	$(GO) build -o bin/ ./cmd/...

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

fmt:
	$(GOFMT) -l -w .

e2e:
	$(GO) test -count=1 -v ./e2e/

clean:
	rm -rf bin

schema:
	$(PNPM) --dir .. run schema
