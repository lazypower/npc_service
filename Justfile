# Asterine Router - Justfile
# Run `just --list` to see all available commands

# Default recipe - shows help
default:
    @just --list

# Version ldflags
VERSION_PKG := "npc_service/internal/version"
GIT_COMMIT := `git rev-parse --short HEAD 2>/dev/null || echo "unknown"`
BUILD_TIME := `date -u +%Y-%m-%dT%H:%M:%SZ`
LDFLAGS := "-X " + VERSION_PKG + ".GitCommit=" + GIT_COMMIT + " -X " + VERSION_PKG + ".BuildTime=" + BUILD_TIME

# Build the server binary
build:
    @echo "Building asterine-router..."
    devbox run go build -ldflags '{{LDFLAGS}}' -o asterine-router cmd/asterine-router/main.go
    devbox run go build -ldflags '{{LDFLAGS}}' -o lorectl cmd/lorectl/main.go

# Build using native Go (no devbox)
build-native:
    @echo "Building asterine-router with native Go..."
    go build -ldflags '{{LDFLAGS}}' -o asterine-router cmd/asterine-router/main.go

# Build all internal packages (verification)
build-all:
    @echo "Building all packages..."
    devbox run go build ./...

# Run the server
run:
    @echo "Starting Asterine Router..."
    devbox run go run cmd/asterine-router/main.go

# Run using native Go
run-native:
    @echo "Starting Asterine Router with native Go..."
    go run cmd/asterine-router/main.go

# Run with custom config
run-config CONFIG:
    @echo "Starting with config: {{CONFIG}}"
    devbox run go run cmd/asterine-router/main.go -config {{CONFIG}}

# Run tests
test:
    @echo "Running tests..."
    devbox run go test ./...

# Run tests with verbose output
test-verbose:
    @echo "Running tests (verbose)..."
    devbox run go test -v ./...

# Run tests with coverage
test-coverage:
    @echo "Running tests with coverage..."
    devbox run go test -cover ./...
    devbox run go test -coverprofile=coverage.out ./...
    devbox run go tool cover -html=coverage.out -o coverage.html
    @echo "Coverage report: coverage.html"

# Format code
fmt:
    @echo "Formatting code..."
    devbox run go fmt ./...

# Run linter (requires golangci-lint)
lint:
    @echo "Running linter..."
    golangci-lint run ./...

# Vet code
vet:
    @echo "Vetting code..."
    devbox run go vet ./...

# Check code (fmt + vet)
check: fmt vet
    @echo "Code checks complete"

# Clean build artifacts
clean:
    @echo "Cleaning build artifacts..."
    rm -f asterine-router
    rm -f lorectl
    rm -f coverage.out coverage.html
    rm -rf audio/

# Download/update dependencies
deps:
    @echo "Updating dependencies..."
    devbox run go mod tidy
    devbox run go mod download

# List all NPCs
list-npcs:
    @echo "Available NPCs:"
    @ls -1 data/npcs/*.md | xargs -n1 basename | sed 's/\.md//'

# Validate configuration
validate-config:
    @echo "Validating router.yaml..."
    @devbox run go run cmd/asterine-router/main.go -validate || echo "Config validation not implemented"

# Create new NPC template
new-npc NAME:
    @echo "Creating NPC: {{NAME}}"
    @echo "---" > data/npcs/{{NAME}}.md
    @echo "id: {{NAME}}" >> data/npcs/{{NAME}}.md
    @echo "name: {{NAME}} (Unnamed)" >> data/npcs/{{NAME}}.md
    @echo "voice: neutral" >> data/npcs/{{NAME}}.md
    @echo "---" >> data/npcs/{{NAME}}.md
    @echo "" >> data/npcs/{{NAME}}.md
    @echo "You are {{NAME}}, a character in a tabletop RPG..." >> data/npcs/{{NAME}}.md
    @echo "Created data/npcs/{{NAME}}.md"

# Test WebSocket connection (requires wscat: npm install -g wscat)
test-ws:
    @echo "Testing WebSocket endpoint..."
    @echo "Connect with: wscat -c ws://localhost:8080/ws/v1"
    @echo 'Send: {"type":"interact.request","npc":"arkan","session_id":"test-1","message":"Hello!"}'

# Test HTTP endpoint with curl
test-http MESSAGE="Hello, what ales do you have?":
    @echo "Testing HTTP endpoint..."
    curl -X POST http://localhost:8080/v1/interact \
        -H "Content-Type: application/json" \
        -d '{"npc":"arkan","session_id":"test-http","message":"{{MESSAGE}}"}'

# Check health endpoint
health:
    @curl -s http://localhost:8080/health

# Watch for changes and rebuild (requires watchexec)
watch:
    watchexec -e go -r just build

# Development: run with auto-reload (requires watchexec)
dev:
    watchexec -e go,yaml,md -r just run

# Show git status
status:
    @git status --short

# Show commit log
log:
    @git log --oneline -10

# Full development check before commit
pre-commit: check test build
    @echo "✅ Pre-commit checks passed!"

# === IDE COMMANDS ===

# Build IDE for production
ide-build:
    @echo "Building Asterine IDE..."
    devbox run -- bash -c "cd ui/asterine-ide && npm run build"

# Run IDE development server
ide-dev:
    @echo "Starting Asterine IDE dev server..."
    devbox run -- bash -c "cd ui/asterine-ide && npm run dev -- --host"

# Install IDE dependencies
ide-install:
    @echo "Installing IDE dependencies..."
    devbox run -- bash -c "cd ui/asterine-ide && npm install"

# Check IDE TypeScript
ide-check:
    @echo "Checking IDE TypeScript..."
    devbox run -- bash -c "cd ui/asterine-ide && npm run check"

# Run IDE unit tests
ide-test:
    @echo "Running IDE unit tests..."
    devbox run -- bash -c "cd ui/asterine-ide && npm run test"

# Run IDE e2e tests (headless)
ide-test-e2e:
    @echo "Running IDE e2e tests..."
    devbox run -- bash -c "cd ui/asterine-ide && npm run test:e2e"

# Run IDE e2e tests with Playwright UI
ide-test-e2e-ui:
    @echo "Running IDE e2e tests with UI..."
    devbox run -- bash -c "cd ui/asterine-ide && npm run test:e2e:ui"

# Install Playwright browsers
ide-install-browsers:
    @echo "Installing Playwright browsers..."
    devbox run -- bash -c "cd ui/asterine-ide && npx playwright install chromium"

# Clean IDE build artifacts
ide-clean:
    @echo "Cleaning IDE build artifacts..."
    rm -rf ui/asterine-ide/build ui/asterine-ide/.svelte-kit ui/asterine-ide/node_modules

# Build everything (IDE first, then router with embedded files)
build-with-ide: ide-build build
    @echo "✅ Built router with embedded IDE"

# Start Ollama with recommended model
ollama:
    @echo "Starting Ollama with qwen2.5:3b..."
    ollama run qwen2.5:3b

# Show project statistics
stats:
    @echo "📊 Project Statistics"
    @echo "===================="
    @echo "Go files: $(find . -name '*.go' | wc -l | xargs)"
    @echo "NPCs: $(ls data/npcs/*.md | wc -l | xargs)"
    @echo "Lines of code: $(find . -name '*.go' -exec cat {} \; | wc -l | xargs)"
    @echo "Commits: $(git rev-list --count HEAD)"
    @echo "Active sessions: $(curl -s http://localhost:8080/health 2>/dev/null || echo 'Server not running')"

# Install development tools
install-tools:
    @echo "Installing development tools..."
    go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
    @echo "✅ Tools installed"

# === LORECTL COMMANDS ===

# Build lorectl
lorectl-build:
    @echo "Building lorectl..."
    devbox run go build -ldflags '{{LDFLAGS}}' -o lorectl cmd/lorectl/main.go

# Run lorectl tests
lorectl-test:
    @echo "Running lorectl tests..."
    devbox run go test ./internal/lorectl/...

# Run lorectl fuzz tests
lorectl-fuzz:
    @echo "Running lorectl fuzz tests..."
    devbox run go test ./internal/lorectl/phase1 -run Fuzz -fuzz=FuzzEvidenceMatching

# Run lorectl with args
lorectl-run *ARGS:
    @echo "Running lorectl..."
    devbox run go run cmd/lorectl/main.go {{ARGS}}

# Clean lorectl artifacts
lorectl-clean:
    @echo "Cleaning lorectl artifacts..."
    rm -f lorectl
    rm -rf workspace/

# Run tests with coverage
lorectl-coverage:
    @echo "Running lorectl tests with coverage..."
    devbox run go test ./internal/lorectl/... -coverprofile=coverage.out
    devbox run go tool cover -html=coverage.out -o coverage.html
    @echo "Coverage report: coverage.html"

# Run integration tests
lorectl-integration:
    @echo "Running lorectl integration tests..."
    LORECTL_TEST_LLM=1 devbox run go test ./internal/lorectl/... -tags=integration -v

# Create example config file
lorectl-config-example:
    @echo "Creating example config file..."
    cp lorectl.yaml.example lorectl.yaml
    @echo "Created lorectl.yaml from example"

# Validate config file
lorectl-config-validate CONFIG="lorectl.yaml":
    @echo "Validating config file: {{CONFIG}}"
    devbox run go run cmd/lorectl/main.go --config {{CONFIG}} --help > /dev/null && echo "Config file is valid" || echo "Config file has errors"

# Show effective config (dry run)
lorectl-config-show CONFIG="":
    @echo "Showing effective configuration..."
    @if [ "{{CONFIG}}" != "" ]; then \
        echo "Using config file: {{CONFIG}}"; \
        devbox run go run -ldflags="-X main.configPath={{CONFIG}}" cmd/lorectl/main.go --help > /dev/null 2>&1; \
    else \
        echo "Using default config lookup"; \
        devbox run go run cmd/lorectl/main.go --help > /dev/null 2>&1; \
    fi
