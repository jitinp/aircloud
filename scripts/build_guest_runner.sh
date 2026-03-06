#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNNER_DIR="$ROOT_DIR/guest-runner"
OUT_DIR="$RUNNER_DIR/bin"

mkdir -p "$OUT_DIR"

cd "$RUNNER_DIR"

echo "Building guest runner binaries..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o "$OUT_DIR/dcn-guest-runner-linux-amd64" ./cmd/dcn-guest-runner
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '-s -w' -o "$OUT_DIR/dcn-guest-runner-linux-arm64" ./cmd/dcn-guest-runner

chmod +x "$OUT_DIR/dcn-guest-runner-linux-amd64" "$OUT_DIR/dcn-guest-runner-linux-arm64"

echo "Done. Binaries:"
ls -lh "$OUT_DIR"/dcn-guest-runner-linux-*
