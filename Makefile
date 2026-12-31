VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build test vet

build:
	go build -ldflags "$(LDFLAGS)" -o bin/conflux ./cmd/conflux

test:
	go test ./...

vet:
	go vet ./...
