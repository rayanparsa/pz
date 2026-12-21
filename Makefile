BIN     := bin/pz
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/rayanparsa/pz/internal/cli.Version=$(VERSION)

.PHONY: all build install test e2e e2e-bash e2e-zsh lint clean

all: build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/pz

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/pz

test:
	go test ./...

# The shells are independent: `make -j2 e2e` runs them in parallel.
e2e: e2e-bash e2e-zsh

e2e-bash e2e-zsh: e2e-%: build
	bash test/e2e/run.sh $(BIN) $*

lint:
	golangci-lint run

clean:
	rm -rf bin dist
