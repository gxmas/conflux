VERSION ?= dev
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build test vet

build:
	go build -ldflags "$(LDFLAGS)" -o bin/conflux ./cmd/conflux

test:
	go test ./...

vet:
	go vet ./...

# test-linux runs `go test ./...` in a Linux container (Dockerfile.test).
# Override GO_IMAGE to use a mirror of the golang image, and pass extra
# `docker build` flags (a proxy, say) in TEST_LINUX_BUILD_FLAGS.
GO_IMAGE ?= golang:1.27
TEST_LINUX_IMAGE ?= conflux-test-linux
TEST_LINUX_BUILD_FLAGS ?=

.PHONY: test-linux

test-linux:
	docker build $(TEST_LINUX_BUILD_FLAGS) -f Dockerfile.test --build-arg GO_IMAGE=$(GO_IMAGE) -t $(TEST_LINUX_IMAGE) .
	docker run --rm $(TEST_LINUX_IMAGE)
