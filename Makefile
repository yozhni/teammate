.PHONY: test unit integration integration-indexer bench spike multi-spike clean build build-cli

test:
	@echo "Running all tests..."
	go test ./... -v -count=1

unit:
	@echo "Running unit tests..."
	go test ./tests/unit/ -v -count=1

integration:
	@echo "Running integration tests..."
	go test ./tests/integration/ -v -count=1

integration-indexer:
	@echo "Running indexer integration tests (requires Ollama)..."
	go test ./internal/index/ -v -count=1 -run TestIndexer

integration-all: integration integration-indexer

bench:
	@echo "Running benchmarks..."
	go test ./internal/parser/ -bench=. -benchmem

spike: build
	@echo "Running spike..."
	./bin/spike cmd/spike/testdata/sample.go
	./bin/spike cmd/spike/testdata/large_sample.go

multi-spike: build
	@echo "Running multi-language spike..."
	./bin/spike cmd/spike/testdata/sample.go
	./bin/spike cmd/spike/testdata/sample.py
	./bin/spike cmd/spike/testdata/sample.js
	./bin/spike cmd/spike/testdata/sample.ts

build:
	@echo "Building..."
	go build -o bin/spike ./cmd/spike/

build-cli:
	@echo "Building teammate..."
	go build -o bin/teammate ./cmd/teammate/

clean:
	@echo "Cleaning..."
	rm -rf bin/ .teammate/

clean-testdata:
	@echo "Cleaning test data cache..."
	rm -rf tests/testdata/cobra tests/testdata/gin
