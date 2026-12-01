#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

GO_BIN="/opt/homebrew/bin/go"
if ! command -v "$GO_BIN" >/dev/null 2>&1; then
  GO_BIN="go"
fi

echo "Resolving Go dependencies..."
GOOS=windows GOARCH=amd64 "$GO_BIN" mod tidy

echo "Building HermesBrowserBridge.exe (windows/amd64)..."
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "$GO_BIN" build -ldflags="-H=windowsgui -s -w" -o "$SCRIPT_DIR/../HermesBrowserBridge.exe" .

ls -lh "$SCRIPT_DIR/../HermesBrowserBridge.exe"
