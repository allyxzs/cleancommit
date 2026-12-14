BIN     := cleancommit
VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build install test vet fmt fmt-check verify clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) .

install:
	go install -ldflags "$(LDFLAGS)" .

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "rode make fmt"; exit 1; }

verify: fmt-check vet test build
	./$(BIN) version
	./$(BIN) rules --json > /dev/null

clean:
	rm -f $(BIN) $(BIN).exe
