.PHONY: test cover lint tools fmt fuzz bench build golden snapshot

# Local dry run of the release build (no tag, no publish).
snapshot:
	goreleaser release --snapshot --clean --skip=publish


test:
	go test -race -count=1 ./...

cover:
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

# golangci-lint must be built with a Go at least as new as go.mod (Homebrew builds may be older).
GOLANGCI_LINT ?= $(shell go env GOPATH)/bin/golangci-lint

tools:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

lint:
	gofmt -l . | (! grep .)
	go vet ./...
	$(GOLANGCI_LINT) run ./...

fmt:
	gofmt -w .

fuzz:
	go test -run '^$$' -fuzz=FuzzParseHTML -fuzztime=30s .

bench:
	go test -run '^$$' -bench=. -benchmem .

golden:
	go test -run TestCheckGolden -update .

build:
	go build -o urlmetadata ./cmd/urlmetadata
