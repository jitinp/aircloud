#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage:
  $0 [options]

Options:
  --socket-path <path>           Unix socket path (default: <repo>/.tmp/dcn-agent.sock)
  --vm-network-mode <none|nat>   Network mode (default: none)
  --assets-manifest-url <url>    Manifest URL/path for auto asset bootstrap
  --assets-version <version>     Optional manifest version override
  --assets-dir <dir>             Optional local asset cache dir

  Explicit asset mode (alternative to manifest mode):
  --vm-kernel-path <path>
  --vm-initrd-path <path>
  --vm-base-disk-path <path>
  --vm-kernel-cmdline <cmdline>

Examples:
  # Distributable-style mode (recommended)
  $0 --assets-manifest-url https://cdn.example.com/dcn/vm-assets-manifest.json --assets-version alpine-3.23.3-aarch64-v1

  # Fully offline local manifest mode
  $0 --assets-manifest-url /opt/dcn/vm-assets-manifest.json

  # Explicit paths mode
  $0 --vm-kernel-path /opt/dcn/vmlinuz --vm-initrd-path /opt/dcn/initrd --vm-base-disk-path /opt/dcn/alpine-rootfs.raw
USAGE
}

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VM_DIR="$ROOT_DIR/vm-manager-swift"

SOCKET_PATH="${DCN_VM_SOCKET_PATH:-$ROOT_DIR/.tmp/dcn-agent.sock}"
NETWORK_MODE="none"
ASSETS_MANIFEST_URL="${DCN_VM_ASSETS_MANIFEST_URL:-}"
ASSETS_VERSION="${DCN_VM_ASSETS_VERSION:-}"
ASSETS_DIR="${DCN_VM_ASSETS_DIR:-}"
VM_KERNEL_PATH="${DCN_VM_KERNEL_PATH:-}"
VM_INITRD_PATH="${DCN_VM_INITRD_PATH:-}"
VM_BASE_DISK_PATH="${DCN_VM_BASE_DISK_PATH:-}"
VM_KERNEL_CMDLINE="${DCN_VM_KERNEL_CMDLINE:-}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --socket-path)
      SOCKET_PATH="$2"
      shift 2
      ;;
    --vm-network-mode)
      NETWORK_MODE="$2"
      shift 2
      ;;
    --assets-manifest-url)
      ASSETS_MANIFEST_URL="$2"
      shift 2
      ;;
    --assets-version)
      ASSETS_VERSION="$2"
      shift 2
      ;;
    --assets-dir)
      ASSETS_DIR="$2"
      shift 2
      ;;
    --vm-kernel-path)
      VM_KERNEL_PATH="$2"
      shift 2
      ;;
    --vm-initrd-path)
      VM_INITRD_PATH="$2"
      shift 2
      ;;
    --vm-base-disk-path)
      VM_BASE_DISK_PATH="$2"
      shift 2
      ;;
    --vm-kernel-cmdline)
      VM_KERNEL_CMDLINE="$2"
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

mkdir -p "$(dirname "$SOCKET_PATH")"

if [[ -z "$ASSETS_MANIFEST_URL" && ( -z "$VM_KERNEL_PATH" || -z "$VM_BASE_DISK_PATH" ) ]]; then
  cat >&2 <<ERR
You must provide either:
  1) --assets-manifest-url (recommended), or
  2) --vm-kernel-path + --vm-base-disk-path (explicit mode)
ERR
  exit 1
fi

args=(
  "--socket-path" "$SOCKET_PATH"
  "--vm-network-mode" "$NETWORK_MODE"
)

if [[ -n "$ASSETS_MANIFEST_URL" ]]; then
  args+=("--assets-manifest-url" "$ASSETS_MANIFEST_URL")
fi
if [[ -n "$ASSETS_VERSION" ]]; then
  args+=("--assets-version" "$ASSETS_VERSION")
fi
if [[ -n "$ASSETS_DIR" ]]; then
  args+=("--assets-dir" "$ASSETS_DIR")
fi
if [[ -n "$VM_KERNEL_PATH" ]]; then
  args+=("--vm-kernel-path" "$VM_KERNEL_PATH")
fi
if [[ -n "$VM_INITRD_PATH" ]]; then
  args+=("--vm-initrd-path" "$VM_INITRD_PATH")
fi
if [[ -n "$VM_BASE_DISK_PATH" ]]; then
  args+=("--vm-base-disk-path" "$VM_BASE_DISK_PATH")
fi
if [[ -n "$VM_KERNEL_CMDLINE" ]]; then
  args+=("--vm-kernel-cmdline" "$VM_KERNEL_CMDLINE")
fi

echo "Starting VM daemon..."
echo "  socket: $SOCKET_PATH"
echo "  network: $NETWORK_MODE"
if [[ -n "$ASSETS_MANIFEST_URL" ]]; then
  echo "  assets manifest: $ASSETS_MANIFEST_URL"
fi
if [[ -n "$ASSETS_VERSION" ]]; then
  echo "  assets version: $ASSETS_VERSION"
fi
if [[ -n "$ASSETS_DIR" ]]; then
  echo "  assets dir: $ASSETS_DIR"
fi

# Reuse an already built binary when available to reduce rebuild churn.
candidate_bins=(
  "$VM_DIR/.build/debug/DCNVMManager"
  "$VM_DIR/.build/arm64-apple-macosx/debug/DCNVMManager"
  "$VM_DIR/.build/x86_64-apple-macosx/debug/DCNVMManager"
)
for bin in "${candidate_bins[@]}"; do
  if [[ -x "$bin" ]]; then
    echo "Using existing binary: $bin"
    if command -v codesign >/dev/null 2>&1; then
      if ! codesign -d --entitlements :- "$bin" 2>/dev/null | grep -q "com.apple.security.virtualization"; then
        echo "WARNING: binary is missing com.apple.security.virtualization entitlement."
        echo "         create_vm will work, but run_job will fail until the binary is signed with virtualization entitlement."
      fi
    fi
    exec "$bin" "${args[@]}"
  fi
done

echo "No existing binary found, running via swift run..."
cd "$VM_DIR"
exec swift run DCNVMManager "${args[@]}"
