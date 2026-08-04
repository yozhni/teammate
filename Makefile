.PHONY: test unit integration integration-indexer bench bench-baseline spike multi-spike clean build build-cli install mcp-inspector mcp-config re-index lint fmt check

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

BENCH_THRESHOLD ?= 10  # max allowed regression % vs baseline (benchstat -alpha flag); 
# overrid default threshold: make bench BENCH_THRESHOLD=20

bench:
	@echo "Running benchmarks..."
	@go test ./internal/parser/ -run=^$$ -bench=. -benchtime=1s -count=6 -benchmem 2>/dev/null | grep -E "^Benchmark|^(ok|FAIL)" > /tmp/bench_output.txt
	@cat /tmp/bench_output.txt
	@echo ""
	@echo "--- Comparison with baseline (threshold: $(BENCH_THRESHOLD)%) ---"
	@benchstat benchmarks/baseline.txt /tmp/bench_output.txt 2>/dev/null || echo "benchstat not found (run: go install golang.org/x/perf/cmd/benchstat@latest)"

bench-baseline:  # regenerate baseline after intentional perf changes (new parser, refactors, etc.)
	@echo "Capturing baseline benchmarks (count=6)..."
	@go test ./internal/parser/ -run=^$$ -bench=. -benchtime=1s -count=6 -benchmem 2>/dev/null | grep -E "^Benchmark|^(ok|FAIL)" > benchmarks/baseline.txt
	@echo "Baseline saved to benchmarks/baseline.txt"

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

install:
	@echo "Installing teammate..."
	go install ./cmd/teammate/
	@GOPATH_BIN=$$(go env GOPATH)/bin; \
	if ! echo "$$PATH" | tr ':' '\n' | grep -qx "$$GOPATH_BIN"; then \
		SHELL_RC=""; \
		if [ -f "$$HOME/.zshrc" ]; then SHELL_RC="$$HOME/.zshrc"; \
		elif [ -f "$$HOME/.bashrc" ]; then SHELL_RC="$$HOME/.bashrc"; \
		elif [ -f "$$HOME/.bash_profile" ]; then SHELL_RC="$$HOME/.bash_profile"; fi; \
		if [ -n "$$SHELL_RC" ]; then \
			if ! grep -q 'go env GOPATH' "$$SHELL_RC" 2>/dev/null; then \
				echo '' >> "$$SHELL_RC"; \
				echo '# Go GOPATH bin' >> "$$SHELL_RC"; \
				echo 'export PATH=$$PATH:$$(go env GOPATH)/bin' >> "$$SHELL_RC"; \
				echo "Added $$GOPATH_BIN to PATH in $$SHELL_RC"; \
				echo "Run: source $$SHELL_RC"; \
			else \
				echo "Add to PATH: export PATH=\$$PATH:$$GOPATH_BIN"; \
			fi; \
		else \
			echo "Add to PATH: export PATH=\$$PATH:$$GOPATH_BIN"; \
		fi; \
	fi

clean:
	@echo "Cleaning..."
	rm -rf bin/ .teammate/

re-index: build-cli
	@echo "Re-indexing..."
	rm -rf .teammate/index
	./bin/teammate index .

clean-testdata:
	@echo "Cleaning test data cache..."
	rm -rf tests/testdata/cobra tests/testdata/gin

mcp-inspector: build-cli
	@NODE_VERSION=$$(node --version 2>/dev/null | sed 's/v//'); \
	if [ -z "$$NODE_VERSION" ]; then \
		echo "Node.js is not installed."; \
		echo "Install it from: https://nodejs.org/"; \
		exit 1; \
	fi; \
	MAJOR=$$(echo "$$NODE_VERSION" | cut -d. -f1); \
	MINOR=$$(echo "$$NODE_VERSION" | cut -d. -f2); \
	if [ "$$MAJOR" -lt 22 ] || { [ "$$MAJOR" -eq 22 ] && [ "$$MINOR" -lt 7 ]; }; then \
		echo "Node.js $$NODE_VERSION detected. MCP Inspector requires >= 22.7.5."; \
		read -p "Upgrade Node.js to v22+? (y/n) " REPLY; \
		if [ "$$REPLY" = "y" ] || [ "$$REPLY" = "Y" ]; then \
			if command -v nvm >/dev/null 2>&1; then \
				nvm install 22; \
				nvm alias default 22; \
				nvm use 22; \
			elif command -v brew >/dev/null 2>&1; then \
				brew upgrade node; \
			else \
				echo "No nvm or brew found. Install Node.js 22+ manually from: https://nodejs.org/"; \
				exit 1; \
			fi; \
		else \
			echo "Aborted."; \
			exit 1; \
		fi; \
	fi; \
	echo "Starting MCP Inspector..."; \
	echo "Open http://localhost:6274 in your browser"; \
	npx @modelcontextprotocol/inspector ./bin/teammate serve

# Generate MCP config files (.cursor/mcp.json, .codex/config.json, .windsurf/config.json)
# Reads host/port from config.yaml; override with --addr flag.
mcp-config:
	@go run ./cmd/teammate mcp-config

lint:
	@echo "Running golangci-lint..."
	golangci-lint run

fmt:
	@echo "Formatting code..."
	gofmt -s -w .
	@if command -v goimports >/dev/null 2>&1; then goimports -w .; fi

check: fmt lint test
