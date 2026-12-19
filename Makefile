BIN     := todo
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/davidwallace80/microsoft-todo-cli/internal/cli.version=$(VERSION)

.PHONY: build install test lint tidy clean

build:
	go build -ldflags '$(LDFLAGS)' -o bin/$(BIN) ./cmd/todo

install:
	go install -ldflags '$(LDFLAGS)' ./cmd/todo

test:
	go test ./...

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

tidy:
	go mod tidy

clean:
	rm -rf bin
