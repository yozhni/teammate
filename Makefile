# TeamMate Makefile
# =================
# Usage: make <target>
#
# LLM Client Options:
#   TeamMate supports two Ollama client implementations:
#   - Custom HTTP client (default): zero dependencies, no CVEs
#   - Official SDK (opt-in): full features, 60+ modules, 8 CVEs
#
#   Enable SDK:     make enable-sdk
#   Build with SDK: make build-sdk
#   Test with SDK:  make test-sdk
#   Disable SDK:    make disable-sdk
#   Test both:      make test-all

.PHONY: test test-sdk test-all unit integration integration-indexer integration-all \
        bench bench-baseline spike multi-spike build build-cli build-sdk install \
        clean re-index clean-testdata mcp-inspector mcp-config lint fmt commit-check \
        enable-sdk disable-sdk sdk-status

# =============================================================================
# SDK Management
# =============================================================================

## enable-sdk: Copy SDK adapter into source tree and add ollama dependency
enable-sdk:
	@echo "Enabling SDK adapter..."
	@test -d templates || { echo "Error: templates/ directory not found."; exit 1; }
	@cp templates/ollama_sdk.go.txt internal/llm/ollama_sdk.go
	@cp templates/ollama_sdk_test.go.txt internal/llm/ollama_sdk_test.go
	@go get github.com/ollama/ollama/api
	@go mod tidy
	@echo "SDK enabled. Build with: make build-sdk"

## disable-sdk: Remove SDK adapter and clean go.mod
disable-sdk:
	@echo "Disabling SDK adapter..."
	@rm -f internal/llm/ollama_sdk.go internal/llm/ollama_sdk_test.go
	@go mod tidy
	@echo "SDK disabled. Default build has zero SDK dependencies."

## sdk-status: Check if SDK adapter is enabled
sdk-status:
	@if [ -f internal/llm/ollama_sdk.go ]; then \
		echo "SDK: enabled (internal/llm/ollama_sdk.go exists)"; \
	else \
		echo "SDK: disabled (no ollama_sdk.go in source tree)"; \
	fi

# =============================================================================
# Testing
# =============================================================================

## test: Run all tests with default client (custom HTTP, zero dependencies)
test:
	@echo "Running all tests (custom client)..."
	go test ./... -v -count=1

## test-sdk: Run all tests with official SDK (requires: make enable-sdk first)
test-sdk:
	@if [ ! -f internal/llm/ollama_sdk.go ]; then \
		echo "Error: SDK adapter not enabled. Run 'make enable-sdk' first."; \
		exit 1; \
	fi
	@echo "Running all tests (SDK client)..."
	go test -tags ollama_sdk ./... -count=1

## test-all: Run tests with both clients (auto-enables/disables SDK)
test-all:
	@echo "Running all tests (both clients)..."
	go test ./... -count=1
	@$(MAKE) enable-sdk
	go test -tags ollama_sdk ./... -count=1
	@$(MAKE) disable-sdk
	@echo "Both clients tested."

## unit: Run unit tests only
unit:
	@echo "Running unit tests..."
	go test ./tests/unit/ -v -count=1

## integration: Run integration tests (real projects)
integration:
	@echo "Running integration tests..."
	go test ./tests/integration/ -v -count=1

## integration-indexer: Run indexer integration tests (requires Ollama running)
integration-indexer:
	@echo "Running indexer integration tests (requires Ollama)..."
	go test ./internal/index/ -v -count=1 -run TestIndexer

## integration-all: Run all integration tests
integration-all: integration integration-indexer

# =============================================================================
# Benchmarks
# =============================================================================

BENCH_THRESHOLD ?= 10  # max allowed regression % vs baseline (benchstat -alpha flag)
                        # override: make bench BENCH_THRESHOLD=20

## bench: Run parser benchmarks and compare with baseline
bench:
	@echo "Running benchmarks..."
	@go test ./internal/parser/ -run=^$$ -bench=. -benchtime=1s -count=6 -benchmem 2>/dev/null | grep -E "^Benchmark|^(ok|FAIL)" > /tmp/bench_output.txt
	@cat /tmp/bench_output.txt
	@echo ""
	@echo "--- Comparison with baseline (threshold: $(BENCH_THRESHOLD)%) ---"
	@benchstat benchmarks/baseline.txt /tmp/bench_output.txt 2>/dev/null || echo "benchstat not found (run: go install golang.org/x/perf/cmd/benchstat@latest)"

## bench-baseline: Regenerate baseline after intentional perf changes
bench-baseline:
	@echo "Capturing baseline benchmarks (count=6)..."
	@go test ./internal/parser/ -run=^$$ -bench=. -benchtime=1s -count=6 -benchmem 2>/dev/null | grep -E "^Benchmark|^(ok|FAIL)" > benchmarks/baseline.txt
	@echo "Baseline saved to benchmarks/baseline.txt"

# =============================================================================
# Build
# =============================================================================

## build: Build the spike test binary
build:
	@echo "Building..."
	go build -o bin/spike ./cmd/spike/

## build-cli: Build teammate with default client (custom HTTP, zero deps, no CVEs)
build-cli:
	@echo "Building teammate (custom HTTP client)..."
	go build -o bin/teammate ./cmd/teammate/

## build-sdk: Build teammate with official Ollama SDK (requires: make enable-sdk first)
##   Pros: Full API surface (Chat, Generate, Embed, Pull, List, Show, Delete)
##   Cons: 60+ modules, 8 known CVEs, slower builds
build-sdk:
	@if [ ! -f internal/llm/ollama_sdk.go ]; then \
		echo "Error: SDK adapter not enabled. Run 'make enable-sdk' first."; \
		exit 1; \
	fi
	@echo "Building teammate (official SDK)..."
	go build -tags ollama_sdk -o bin/teammate ./cmd/teammate/

## install: Install teammate to $GOPATH/bin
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

# =============================================================================
# Development
# =============================================================================

## spike: Run spike test (single file parsing)
spike: build
	@echo "Running spike..."
	./bin/spike cmd/spike/testdata/sample.go
	./bin/spike cmd/spike/testdata/large_sample.go

## multi-spike: Run multi-language spike test
multi-spike: build
	@echo "Running multi-language spike..."
	./bin/spike cmd/spike/testdata/sample.go
	./bin/spike cmd/spike/testdata/sample.py
	./bin/spike cmd/spike/testdata/sample.js
	./bin/spike cmd/spike/testdata/sample.ts

## clean: Remove build artifacts and index
clean:
	@echo "Cleaning..."
	rm -rf bin/ .teammate/

## re-index: Clean index and rebuild
re-index: build-cli
	@echo "Re-indexing..."
	rm -rf .teammate/index
	./bin/teammate index .

## clean-testdata: Remove cached test data (cobra, gin repos)
clean-testdata:
	@echo "Cleaning test data cache..."
	rm -rf tests/testdata/cobra tests/testdata/gin

# =============================================================================
# MCP Server
# =============================================================================

## mcp-inspector: Start MCP Inspector for debugging (requires Node.js 22+)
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

## mcp-config: Generate MCP config files for AI assistants
##   Creates: .cursor/mcp.json, .codex/config.json, .windsurf/config.json
##   Reads host/port from config.yaml; override with --addr flag.
mcp-config:
	@go run ./cmd/teammate mcp-config

# =============================================================================
# Code Quality
# =============================================================================

## lint: Run golangci-lint
lint:
	@echo "Running golangci-lint..."
	golangci-lint run

## fmt: Format code with gofmt and goimports
fmt:
	@echo "Formatting code..."
	gofmt -s -w .
	@if command -v goimports >/dev/null 2>&1; then goimports -w .; fi

## commit-check: Run fmt, lint, and test (pre-commit checks)
commit-check: fmt lint test
