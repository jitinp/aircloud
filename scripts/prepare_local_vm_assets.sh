#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage:
  $0 [options]

Options:
  --release <alpine-release>   Alpine release tag (default: latest-stable)
  --arch <aarch64|x86_64>      Target guest arch (default: aarch64)
  --version <id>               Asset version id (default: alpine-local-initramfs-v1)
  --out-dir <path>             Output directory (default: ./vm-assets/<version>)
  --runner-bin <path>          Guest runner binary path (default: auto-detect)

What this does:
  1) Downloads a compatible Linux kernel + Alpine initramfs
  2) Injects dcn-guest-runner into initramfs at /dcn-guest-runner
  3) Ensures /sbin/poweroff and /sbin/halt links exist
  4) Creates a placeholder raw disk file (64MB)
  5) Generates vm-assets-manifest.json with relative URLs

After it finishes, start daemon with:
  ./scripts/vm_daemon_up.sh --assets-manifest-url <out-dir>/vm-assets-manifest.json --assets-version <version>
USAGE
}

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RELEASE="latest-stable"
ARCH="aarch64"
VERSION="alpine-local-initramfs-v1"
OUT_DIR=""
RUNNER_BIN=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --release)
      RELEASE="$2"
      shift 2
      ;;
    --arch)
      ARCH="$2"
      shift 2
      ;;
    --version)
      VERSION="$2"
      shift 2
      ;;
    --out-dir)
      OUT_DIR="$2"
      shift 2
      ;;
    --runner-bin)
      RUNNER_BIN="$2"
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

if [[ -z "$OUT_DIR" ]]; then
  OUT_DIR="$ROOT_DIR/vm-assets/$VERSION"
fi

case "$ARCH" in
  aarch64)
    default_runner="$ROOT_DIR/guest-runner/bin/dcn-guest-runner-linux-arm64"
    ;;
  x86_64)
    default_runner="$ROOT_DIR/guest-runner/bin/dcn-guest-runner-linux-amd64"
    ;;
  *)
    echo "Unsupported --arch: $ARCH" >&2
    exit 1
    ;;
esac

if [[ -z "$RUNNER_BIN" ]]; then
  RUNNER_BIN="$default_runner"
fi

if [[ ! -f "$RUNNER_BIN" ]]; then
  echo "Runner binary missing, building guest runner binaries..."
  "$ROOT_DIR/scripts/build_guest_runner.sh"
fi

if [[ ! -f "$RUNNER_BIN" ]]; then
  echo "runner binary not found: $RUNNER_BIN" >&2
  exit 1
fi

if ! command -v cpio >/dev/null 2>&1; then
  echo "cpio is required but not found" >&2
  exit 1
fi
if ! command -v gzip >/dev/null 2>&1; then
  echo "gzip is required but not found" >&2
  exit 1
fi

mkdir -p "$OUT_DIR"
tmp_dir="$(mktemp -d)"
cleanup() {
  rm -rf "$tmp_dir"
}
trap cleanup EXIT

alpine_netboot_url="https://dl-cdn.alpinelinux.org/alpine/$RELEASE/releases/$ARCH/netboot"
kernel_name="kernel-image"
initrd_name="initramfs-virt"

kernel_path="$OUT_DIR/$kernel_name"
initrd_orig_path="$OUT_DIR/$initrd_name.orig"
initrd_patched_name="$initrd_name.dcn"
initrd_patched_path="$OUT_DIR/$initrd_patched_name"
disk_name="base-disk.raw"
disk_path="$OUT_DIR/$disk_name"
manifest_path="$OUT_DIR/vm-assets-manifest.json"

echo "Downloading kernel and initramfs..."
if [[ "$ARCH" == "aarch64" ]]; then
  # VZLinuxBootLoader on Apple Silicon is more reliable with a raw ARM64 Image.
  kernel_source_url="https://deb.debian.org/debian/dists/stable/main/installer-arm64/current/images/netboot/debian-installer/arm64/linux"
  kernel_name="linux-arm64-debian"
  kernel_path="$OUT_DIR/$kernel_name"
  echo "Downloading Debian ARM64 raw kernel Image..."
  curl -fsSL --retry 5 --retry-all-errors --connect-timeout 10 "$kernel_source_url" -o "$kernel_path"
else
  kernel_source_url="$alpine_netboot_url/vmlinuz-virt"
  kernel_name="vmlinuz-virt"
  kernel_path="$OUT_DIR/$kernel_name"
  echo "Downloading Alpine kernel..."
  curl -fsSL --retry 5 --retry-all-errors --connect-timeout 10 "$kernel_source_url" -o "$kernel_path"
fi

echo "Downloading Alpine initramfs..."
curl -fsSL --retry 5 --retry-all-errors --connect-timeout 10 "$alpine_netboot_url/$initrd_name" -o "$initrd_orig_path"

extract_dir="$tmp_dir/initramfs"
mkdir -p "$extract_dir"
(
  cd "$extract_dir"
  gunzip -c "$initrd_orig_path" | cpio -idmu >/dev/null 2>&1
)

install -m 0755 "$RUNNER_BIN" "$extract_dir/dcn-guest-runner"

# Ensure shutdown commands runner relies on exist in initramfs.
mkdir -p "$extract_dir/sbin"
if [[ -e "$extract_dir/bin/busybox" ]]; then
  ln -sf /bin/busybox "$extract_dir/sbin/poweroff"
  ln -sf /bin/busybox "$extract_dir/sbin/halt"
fi

(
  cd "$extract_dir"
  find . -print | cpio -o -H newc 2>/dev/null | gzip -9 > "$initrd_patched_path"
)

# Placeholder writable block device required by VM config.
truncate -s 64M "$disk_path"

"$ROOT_DIR/scripts/generate_vm_asset_manifest.sh" \
  --version "$VERSION" \
  --kernel-url "$kernel_name" \
  --kernel-path "$kernel_path" \
  --initrd-url "$initrd_patched_name" \
  --initrd-path "$initrd_patched_path" \
  --disk-url "$disk_name" \
  --disk-path "$disk_path" \
  --kernel-cmdline "console=hvc0 root=/dev/ram0 rw rdinit=/dcn-guest-runner" \
  --out "$manifest_path"

cat <<DONE
Local VM assets prepared.
  version: $VERSION
  output:  $OUT_DIR
  manifest: $manifest_path

Start daemon:
  ./scripts/vm_daemon_up.sh --assets-manifest-url $manifest_path --assets-version $VERSION
DONE
