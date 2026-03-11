set shell := ["bash", "-euo", "pipefail", "-c"]

# Build the sieve-filter binary into the repo root.
build:
	go build -o sieve-filter ./cmd/sieve-filter

# Run the Go test suite.
test:
	go test ./...

# Install the CLI binary to ~/.local/bin.
install: build
	mkdir -p "$HOME/.local/bin"
	install -m 0755 sieve-filter "$HOME/.local/bin/sieve-filter"
