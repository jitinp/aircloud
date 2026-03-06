#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage:
  $0 --rootfs-dir <mounted-rootfs> --runner-bin <linux-runner-binary>

Example:
  $0 --rootfs-dir /mnt/alpine-root --runner-bin /repo/guest-runner/bin/dcn-guest-runner-linux-amd64
USAGE
}

ROOTFS_DIR=""
RUNNER_BIN=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --rootfs-dir)
      ROOTFS_DIR="$2"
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

if [[ -z "$ROOTFS_DIR" || -z "$RUNNER_BIN" ]]; then
  usage
  exit 1
fi

if [[ ! -d "$ROOTFS_DIR" ]]; then
  echo "rootfs dir not found: $ROOTFS_DIR" >&2
  exit 1
fi

if [[ ! -f "$RUNNER_BIN" ]]; then
  echo "runner binary not found: $RUNNER_BIN" >&2
  exit 1
fi

mkdir -p "$ROOTFS_DIR/usr/local/bin" "$ROOTFS_DIR/etc/init.d" "$ROOTFS_DIR/etc/runlevels/default" "$ROOTFS_DIR/output"
install -m 0755 "$RUNNER_BIN" "$ROOTFS_DIR/usr/local/bin/dcn-guest-runner"
install -m 0755 "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/guest-runner/alpine/dcn-guest-runner.initd" "$ROOTFS_DIR/etc/init.d/dcn-guest-runner"

ln -sf /etc/init.d/dcn-guest-runner "$ROOTFS_DIR/etc/runlevels/default/dcn-guest-runner"

echo "Installed guest runner into $ROOTFS_DIR"
echo "- binary: /usr/local/bin/dcn-guest-runner"
echo "- service: /etc/init.d/dcn-guest-runner (enabled in default runlevel)"
echo "- output dir: /output"
