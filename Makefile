BINARY      := baton
PKG         := github.com/codecrafted007/baton
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE        ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -X $(PKG)/internal/version.Version=$(VERSION) \
               -X $(PKG)/internal/version.Commit=$(COMMIT) \
               -X $(PKG)/internal/version.Date=$(DATE)

PLATFORMS   := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: build test test-all lint fmt clean release

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/baton

# Unit tests only.
test:
	go test ./...

# Unit tests plus the build-tagged end-to-end review test.
test-all:
	go test ./...
	go test -tags testbackend ./...

lint:
	gofmt -l . | tee /dev/stderr | (! read)
	go vet ./...
	staticcheck ./...
	golangci-lint run

fmt:
	gofmt -w .

clean:
	rm -rf $(BINARY) dist/

# Cross-compiled, CGO-free release tarballs under dist/.
release: clean
	@mkdir -p dist
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		echo "building $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY) ./cmd/baton; \
		tar -C dist -czf dist/$(BINARY)_$(VERSION)_$${os}_$${arch}.tar.gz $(BINARY); \
		rm dist/$(BINARY); \
	done
	@echo "artifacts:"; ls -1 dist/
