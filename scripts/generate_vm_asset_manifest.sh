#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage:
  $0 \
    --version <version-id> \
    --kernel-url <https-url> --kernel-path <local-kernel-file> \
    [--initrd-url <https-url> --initrd-path <local-initrd-file>] \
    --disk-url <https-url> --disk-path <local-disk-file> \
    [--kernel-cmdline <cmdline>] \
    [--out <output-json-path>]

Example:
  $0 \
    --version alpine-3.23.3-aarch64-v1 \
    --kernel-url https://cdn.example.com/dcn/vmlinuz-virt \
    --kernel-path ./artifacts/vmlinuz-virt \
    --initrd-url https://cdn.example.com/dcn/initramfs-virt \
    --initrd-path ./artifacts/initramfs-virt \
    --disk-url https://cdn.example.com/dcn/alpine-rootfs.raw \
    --disk-path ./artifacts/alpine-rootfs.raw \
    --out ./vm-assets-manifest.json
USAGE
}

VERSION=""
KERNEL_URL=""
KERNEL_PATH=""
INITRD_URL=""
INITRD_PATH=""
DISK_URL=""
DISK_PATH=""
KERNEL_CMDLINE="console=hvc0 root=/dev/vda rw"
OUT_PATH="./vm-assets-manifest.json"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      VERSION="$2"
      shift 2
      ;;
    --kernel-url)
      KERNEL_URL="$2"
      shift 2
      ;;
    --kernel-path)
      KERNEL_PATH="$2"
      shift 2
      ;;
    --initrd-url)
      INITRD_URL="$2"
      shift 2
      ;;
    --initrd-path)
      INITRD_PATH="$2"
      shift 2
      ;;
    --disk-url)
      DISK_URL="$2"
      shift 2
      ;;
    --disk-path)
      DISK_PATH="$2"
      shift 2
      ;;
    --kernel-cmdline)
      KERNEL_CMDLINE="$2"
      shift 2
      ;;
    --out)
      OUT_PATH="$2"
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

if [[ -z "$VERSION" || -z "$KERNEL_URL" || -z "$KERNEL_PATH" || -z "$DISK_URL" || -z "$DISK_PATH" ]]; then
  echo "Missing required args" >&2
  usage
  exit 1
fi

if [[ ! -f "$KERNEL_PATH" ]]; then
  echo "Kernel file not found: $KERNEL_PATH" >&2
  exit 1
fi
if [[ ! -f "$DISK_PATH" ]]; then
  echo "Disk file not found: $DISK_PATH" >&2
  exit 1
fi
if [[ -n "$INITRD_URL" || -n "$INITRD_PATH" ]]; then
  if [[ -z "$INITRD_URL" || -z "$INITRD_PATH" ]]; then
    echo "Provide both --initrd-url and --initrd-path, or neither." >&2
    exit 1
  fi
  if [[ ! -f "$INITRD_PATH" ]]; then
    echo "Initrd file not found: $INITRD_PATH" >&2
    exit 1
  fi
fi

sha256_file() {
  local path="$1"
  LC_ALL=C shasum -a 256 "$path" | awk '{print $1}'
}

kernel_sha="$(sha256_file "$KERNEL_PATH")"
disk_sha="$(sha256_file "$DISK_PATH")"
kernel_name="$(basename "$KERNEL_PATH")"
disk_name="$(basename "$DISK_PATH")"

tmp="$(mktemp)"
cleanup() {
  rm -f "$tmp"
}
trap cleanup EXIT

if [[ -n "$INITRD_PATH" ]]; then
  initrd_sha="$(sha256_file "$INITRD_PATH")"
  initrd_name="$(basename "$INITRD_PATH")"
  cat >"$tmp" <<JSON
{
  "schema_version": 1,
  "default_version": "$VERSION",
  "versions": {
    "$VERSION": {
      "kernel": {
        "url": "$KERNEL_URL",
        "sha256": "$kernel_sha",
        "filename": "$kernel_name"
      },
      "initrd": {
        "url": "$INITRD_URL",
        "sha256": "$initrd_sha",
        "filename": "$initrd_name"
      },
      "base_disk": {
        "url": "$DISK_URL",
        "sha256": "$disk_sha",
        "filename": "$disk_name"
      },
      "kernel_cmdline": "$KERNEL_CMDLINE"
    }
  }
}
JSON
else
  cat >"$tmp" <<JSON
{
  "schema_version": 1,
  "default_version": "$VERSION",
  "versions": {
    "$VERSION": {
      "kernel": {
        "url": "$KERNEL_URL",
        "sha256": "$kernel_sha",
        "filename": "$kernel_name"
      },
      "base_disk": {
        "url": "$DISK_URL",
        "sha256": "$disk_sha",
        "filename": "$disk_name"
      },
      "kernel_cmdline": "$KERNEL_CMDLINE"
    }
  }
}
JSON
fi

mv "$tmp" "$OUT_PATH"
echo "Manifest written: $OUT_PATH"
