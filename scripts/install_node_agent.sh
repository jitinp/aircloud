#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR/node-agent-go"

echo "Building node agent..."
GOOS=darwin GOARCH=arm64 go build -o ./bin/dcn-node-agent-arm64 ./cmd/dcn-node-agent
GOOS=darwin GOARCH=amd64 go build -o ./bin/dcn-node-agent-amd64 ./cmd/dcn-node-agent

echo "Binaries built in node-agent-go/bin"
echo "Next: install as a launchd service with a plist that runs one of these binaries with --config"
