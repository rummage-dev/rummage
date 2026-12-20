.PHONY: build test clean run lint fmt fmt-check vet ci build-all demos

# Output directory
BIN_DIR := bin
APP     := rummage

# Build all examples for the current platform
build:
	@mkdir -p $(BIN_DIR)
	@for dir in examples/*/; do \
		name=$$(basename $$dir); \
		go build -o $(BIN_DIR)/$$name ./$$dir; \
	done

# Cross-compile for all supported platforms
build-all: build-linux build-darwin build-windows build-freebsd
	@echo "All builds complete. Binaries in $(BIN_DIR)/"

# Linux
build-linux: build-linux-amd64 build-linux-arm64
build-linux-amd64:
	@mkdir -p $(BIN_DIR)
	GOOS=linux GOARCH=amd64 go build -o $(BIN_DIR)/$(APP)-linux-amd64 ./examples/basic
build-linux-arm64:
	@mkdir -p $(BIN_DIR)
	GOOS=linux GOARCH=arm64 go build -o $(BIN_DIR)/$(APP)-linux-arm64 ./examples/basic

# macOS
build-darwin: build-darwin-amd64 build-darwin-arm64
build-darwin-amd64:
	@mkdir -p $(BIN_DIR)
	GOOS=darwin GOARCH=amd64 go build -o $(BIN_DIR)/$(APP)-darwin-amd64 ./examples/basic
build-darwin-arm64:
	@mkdir -p $(BIN_DIR)
	GOOS=darwin GOARCH=arm64 go build -o $(BIN_DIR)/$(APP)-darwin-arm64 ./examples/basic

# Windows
build-windows: build-windows-amd64 build-windows-arm64
build-windows-amd64:
	@mkdir -p $(BIN_DIR)
	GOOS=windows GOARCH=amd64 go build -o $(BIN_DIR)/$(APP)-windows-amd64.exe ./examples/basic
build-windows-arm64:
	@mkdir -p $(BIN_DIR)
	GOOS=windows GOARCH=arm64 go build -o $(BIN_DIR)/$(APP)-windows-arm64.exe ./examples/basic

# FreeBSD
build-freebsd: build-freebsd-amd64 build-freebsd-arm64
build-freebsd-amd64:
	@mkdir -p $(BIN_DIR)
	GOOS=freebsd GOARCH=amd64 go build -o $(BIN_DIR)/$(APP)-freebsd-amd64 ./examples/basic
build-freebsd-arm64:
	@mkdir -p $(BIN_DIR)
	GOOS=freebsd GOARCH=arm64 go build -o $(BIN_DIR)/$(APP)-freebsd-arm64 ./examples/basic

# Run all tests
test:
	go test -race -count=1 ./...

# Run tests with coverage
cover:
	@mkdir -p $(BIN_DIR)
	go test -coverprofile=$(BIN_DIR)/coverage.out -count=1 ./...
	go tool cover -html=$(BIN_DIR)/coverage.out -o $(BIN_DIR)/coverage.html
	@echo "Coverage report: $(BIN_DIR)/coverage.html"

# Run the basic example
run: build
	./$(BIN_DIR)/$(APP)

# Format code
fmt:
	gofmt -w .

# Fail if any file needs gofmt
fmt-check:
	@out=$$(gofmt -l .); [ -z "$$out" ] || { echo "$$out"; exit 1; }

# Vet code
vet:
	go vet ./...

# Lint (requires golangci-lint)
lint:
	golangci-lint run ./...

# Same checks as CI
ci: fmt-check vet lint test

# Regenerate the README demo GIFs (and PNG stills) with VHS.
# Requires vhs (https://github.com/charmbracelet/vhs), which needs ffmpeg + ttyd.
#   go install github.com/charmbracelet/vhs@latest
# Builds the `basic` example, generates a deterministic sandbox to browse, runs
# every docs/demo/*.tape, then removes the sandbox. Outputs land in docs/demo/.
demos:
	@set -e; \
	vhs_bin="$$(command -v vhs 2>/dev/null || true)"; \
	if [ -z "$$vhs_bin" ]; then \
		gobin="$$(go env GOBIN)"; [ -z "$$gobin" ] && gobin="$$(go env GOPATH)/bin"; \
		[ -x "$$gobin/vhs" ] && vhs_bin="$$gobin/vhs"; \
	fi; \
	if [ -z "$$vhs_bin" ]; then \
		echo "vhs not found. Install it (needs ffmpeg + ttyd):"; \
		echo "  go install github.com/charmbracelet/vhs@latest"; \
		echo "  (then ensure \"\$$(go env GOPATH)/bin\" is on your PATH)"; \
		echo "  https://github.com/charmbracelet/vhs#installation"; \
		exit 1; \
	fi; \
	echo "using vhs: $$vhs_bin"; \
	mkdir -p $(BIN_DIR); \
	go build -o $(BIN_DIR)/basic ./examples/basic; \
	for tape in docs/demo/*.tape; do \
		echo "==> $$tape"; \
		bash docs/demo/fixture.sh >/dev/null; \
		"$$vhs_bin" "$$tape"; \
	done; \
	rm -rf /tmp/rummage-demo; \
	echo "Demos written to docs/demo/ (*.gif and *.png)"

# Clean build artifacts
clean:
	rm -rf $(BIN_DIR)

# Build, vet, and test
all: fmt vet build test
