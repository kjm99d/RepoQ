.PHONY: build test test-race lint vet dev run tidy fmt mod-why

VERSION ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)

build:
	go build -tags embed -ldflags "-X repoq/api.Version=$(VERSION)" -o bin/repoq .

test:
	go test ./...

test-race:
	go test ./... -race

lint:
	golangci-lint run ./...

vet:
	go vet ./...

dev:
	go run ./ -dev -insecure-cookie

run:
	go run ./

tidy:
	go mod tidy

fmt:
	gofmt -s -w .

mod-why:
	go mod why -m all
