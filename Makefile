GO ?= go
GOFMT ?= gofmt
GOEXE := $(shell $(GO) env GOEXE)
VERSION ?= dev

.PHONY: build test lint fmt clean

build:
	mkdir -p "bin"
	$(GO) build -ldflags "-X main.version=$(VERSION)" -o "bin/ticket$(GOEXE)" ./cmd/ticket

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...
	@unformatted="$$( $(GOFMT) -l "cmd" "internal" )"; if [ -n "$$unformatted" ]; then printf '%s\n' "$$unformatted"; exit 1; fi

fmt:
	$(GO) fmt ./...

clean:
	rm -rf "bin"
