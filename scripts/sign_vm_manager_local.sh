#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage:
  $0 [--sign-identity <identity>] [--binary <path>]

Defaults:
  --sign-identity -   (ad-hoc signing)
  --binary /Users/jitinpillai/Projects/Eons/Network/vm-manager-swift/.build/debug/DCNVMManager

This signs the VM manager binary with:
  com.apple.security.virtualization

Example:
  $0
  $0 --sign-identity "Apple Development: Your Name (TEAMID)"
USAGE
}

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SIGN_IDENTITY="-"
BIN_PATH="$ROOT_DIR/vm-manager-swift/.build/debug/DCNVMManager"
ENTITLEMENTS_PATH="$ROOT_DIR/vm-manager-swift/virtualization.entitlements.plist"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --sign-identity)
      SIGN_IDENTITY="$2"
      shift 2
      ;;
    --binary)
      BIN_PATH="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown arg: $1" >&2
      usage
      exit 1
      ;;
  esac
done

if [[ ! -f "$BIN_PATH" ]]; then
  echo "VM manager binary not found at $BIN_PATH" >&2
  echo "Build first: (cd $ROOT_DIR/vm-manager-swift && swift build --scratch-path .build)" >&2
  exit 1
fi

if [[ ! -f "$ENTITLEMENTS_PATH" ]]; then
  echo "Entitlements plist not found: $ENTITLEMENTS_PATH" >&2
  exit 1
fi

echo "Signing binary:"
echo "  binary: $BIN_PATH"
echo "  identity: $SIGN_IDENTITY"
echo "  entitlements: $ENTITLEMENTS_PATH"

codesign --force --sign "$SIGN_IDENTITY" --entitlements "$ENTITLEMENTS_PATH" "$BIN_PATH"

echo "Embedded entitlements:"
codesign -d --entitlements :- "$BIN_PATH" 2>/dev/null
