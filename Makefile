.PHONY: test unit integration bench spike multi-spike clean build

test: unit integration

unit:
	@echo "Running unit tests..."
	go test ./tests/unit/ -v -count=1

integration:
	@echo "Running integration tests..."
	go test ./tests/integration/ -v -count=1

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

clean:
	@echo "Cleaning..."
	rm -rf bin/
