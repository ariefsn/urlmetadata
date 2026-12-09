.PHONY: test cover lint fmt fuzz bench build golden snapshot

# Local dry run of the release build (no tag, no publish).
snapshot:
	goreleaser release --snapshot --clean --skip=publish


test:
	go test -race -count=1 ./...

cover:
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

lint:
	gofmt -l . | (! grep .)
	go vet ./...
	golangci-lint run ./...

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
