#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage:
  $0 --runner-bin <linux-runner-binary> [--rootfs-dir <mounted-rootfs> | --disk-image <raw-image>]

Modes:
  1) --rootfs-dir: installs into an already-mounted rootfs directory.
  2) --disk-image: patches a raw image directly using guestfish (requires guestfish installed).

Examples:
  $0 --rootfs-dir /mnt/alpine-root --runner-bin /repo/guest-runner/bin/dcn-guest-runner-linux-amd64
  $0 --disk-image /repo/images/alpine-rootfs.raw --runner-bin /repo/guest-runner/bin/dcn-guest-runner-linux-amd64
USAGE
}

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOTFS_DIR=""
DISK_IMAGE=""
RUNNER_BIN=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --rootfs-dir)
      ROOTFS_DIR="$2"
      shift 2
      ;;
    --disk-image)
      DISK_IMAGE="$2"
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

if [[ -z "$RUNNER_BIN" ]]; then
  echo "--runner-bin is required" >&2
  usage
  exit 1
fi
if [[ ! -f "$RUNNER_BIN" ]]; then
  echo "runner binary not found: $RUNNER_BIN" >&2
  exit 1
fi
if [[ -n "$ROOTFS_DIR" && -n "$DISK_IMAGE" ]]; then
  echo "Use either --rootfs-dir or --disk-image, not both" >&2
  exit 1
fi
if [[ -z "$ROOTFS_DIR" && -z "$DISK_IMAGE" ]]; then
  echo "Either --rootfs-dir or --disk-image is required" >&2
  usage
  exit 1
fi

INITD_SRC="$ROOT_DIR/guest-runner/alpine/dcn-guest-runner.initd"
if [[ ! -f "$INITD_SRC" ]]; then
  echo "missing service script: $INITD_SRC" >&2
  exit 1
fi

if [[ -n "$ROOTFS_DIR" ]]; then
  "$ROOT_DIR/scripts/install_guest_runner_in_alpine_rootfs.sh" \
    --rootfs-dir "$ROOTFS_DIR" \
    --runner-bin "$RUNNER_BIN"
  echo "Guest image preparation complete (rootfs-dir mode)."
  exit 0
fi

if [[ ! -f "$DISK_IMAGE" ]]; then
  echo "disk image not found: $DISK_IMAGE" >&2
  exit 1
fi

if ! command -v guestfish >/dev/null 2>&1; then
  cat >&2 <<MSG
guestfish is required for --disk-image mode but was not found.

Install libguestfs/guestfish and retry, or mount the rootfs manually and use --rootfs-dir mode.
MSG
  exit 1
fi

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

cp "$RUNNER_BIN" "$TMP_DIR/dcn-guest-runner"
cp "$INITD_SRC" "$TMP_DIR/dcn-guest-runner.initd"
chmod 0755 "$TMP_DIR/dcn-guest-runner" "$TMP_DIR/dcn-guest-runner.initd"

echo "Patching disk image with guestfish..."
guestfish --rw -a "$DISK_IMAGE" -i <<GF
mkdir-p /usr/local/bin
mkdir-p /etc/init.d
mkdir-p /etc/runlevels/default
mkdir-p /output
upload $TMP_DIR/dcn-guest-runner /usr/local/bin/dcn-guest-runner
chmod 0755 /usr/local/bin/dcn-guest-runner
upload $TMP_DIR/dcn-guest-runner.initd /etc/init.d/dcn-guest-runner
chmod 0755 /etc/init.d/dcn-guest-runner
rm-f /etc/runlevels/default/dcn-guest-runner
ln-s /etc/init.d/dcn-guest-runner /etc/runlevels/default/dcn-guest-runner
sync
GF

echo "Guest image preparation complete (disk-image mode)."
echo "Patched image: $DISK_IMAGE"
