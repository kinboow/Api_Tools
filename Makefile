.PHONY: run run-mock build build-mock test tidy

run:
	go run ./cmd/gateway

run-mock:
	go run ./cmd/mock-mcp

build:
	go build ./cmd/gateway

build-mock:
	go build ./cmd/mock-mcp

test:
	go test ./...

tidy:
	go mod tidy
