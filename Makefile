APP := armed
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/GICS-Coding/armed/internal/buildinfo.Version=$(VERSION) \
	-X github.com/GICS-Coding/armed/internal/buildinfo.Commit=$(COMMIT) \
	-X github.com/GICS-Coding/armed/internal/buildinfo.BuildTime=$(BUILD_TIME)

.PHONY: tidy fmt vet test build build-local run migrate

tidy:
	go mod tidy

fmt:
	go fmt ./...

vet:
	go vet ./...

test:
	go test ./...

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP) ./cmd/armed

build-local:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP) ./cmd/armed

run:
	go run ./cmd/armed serve

migrate:
	go run ./cmd/armed migrate up
