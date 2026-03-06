#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${DCN_TEST_ASSET_VERSION:-local-aarch64-v1}"
ASSET_DIR="${DCN_TEST_ASSET_DIR:-$ROOT_DIR/vm-assets/$VERSION}"
SOCKET_PATH="${DCN_TEST_SOCKET_PATH:-$ROOT_DIR/.tmp/dcn-agent.sock}"
CACHE_DIR="${DCN_TEST_CACHE_DIR:-$ROOT_DIR/vm-cache}"
VM_ID="smoke-vm-$(date +%s)"
CMD="${DCN_TEST_CMD:-echo hello from vm}"
MAX_DURATION="${DCN_TEST_MAX_DURATION:-20}"
LOG_PATH="$ROOT_DIR/.tmp/vm-daemon-smoke.log"
DAEMON_PID=""
SMOKE_ERR_LOG="$ROOT_DIR/.tmp/vm-smoke-client.err"

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1" >&2
    exit 1
  fi
}

cleanup() {
  if [[ -n "$DAEMON_PID" ]] && kill -0 "$DAEMON_PID" >/dev/null 2>&1; then
    kill "$DAEMON_PID" >/dev/null 2>&1 || true
    wait "$DAEMON_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

need_cmd jq
need_cmd nc

mkdir -p "$ROOT_DIR/.tmp" "$CACHE_DIR"

echo "[1/5] Preparing local VM assets..."
"$ROOT_DIR/scripts/prepare_local_vm_assets.sh" --version "$VERSION" --out-dir "$ASSET_DIR"

echo "[2/5] Building and signing VM manager..."
(
  cd "$ROOT_DIR/vm-manager-swift"
  swift build --scratch-path .build >/dev/null
)
"$ROOT_DIR/scripts/sign_vm_manager_local.sh" >/dev/null

echo "[3/5] Starting VM daemon..."
"$ROOT_DIR/scripts/vm_daemon_up.sh" \
  --socket-path "$SOCKET_PATH" \
  --assets-manifest-url "$ASSET_DIR/vm-assets-manifest.json" \
  --assets-version "$VERSION" \
  --assets-dir "$CACHE_DIR" \
  --vm-network-mode none >"$LOG_PATH" 2>&1 &
DAEMON_PID="$!"

for _ in {1..80}; do
  if [[ -S "$SOCKET_PATH" ]]; then
    break
  fi
  sleep 0.25
done
if [[ ! -S "$SOCKET_PATH" ]]; then
  echo "Daemon socket not available: $SOCKET_PATH" >&2
  echo "--- daemon log ---" >&2
  tail -n 120 "$LOG_PATH" >&2 || true
  exit 1
fi

for _ in {1..80}; do
  if rg -q "DCN VM Manager running" "$LOG_PATH" 2>/dev/null; then
    break
  fi
  sleep 0.25
done

run_ctl() {
  local output=""
  : >"$SMOKE_ERR_LOG"
  for _ in {1..40}; do
    if output="$("$ROOT_DIR/scripts/vm_socket_ctl.sh" "$@" 2>>"$SMOKE_ERR_LOG")"; then
      printf '%s' "$output"
      return 0
    fi
    sleep 0.25
  done
  return 1
}

echo "[4/5] Running VM create/run/status/destroy sequence..."
rid_base="$(date +%s)-$RANDOM-$RANDOM"

if ! create_json="$(run_ctl create \
  --socket-path "$SOCKET_PATH" \
  --request-id "smoke-create-$rid_base" \
  --vm-id "$VM_ID" \
  --cpu 1 --memory-mb 512)"; then
  echo "create request failed after retries" >&2
  cat "$SMOKE_ERR_LOG" >&2 || true
  tail -n 120 "$LOG_PATH" >&2 || true
  exit 1
fi

if ! run_json="$(run_ctl run \
  --socket-path "$SOCKET_PATH" \
  --request-id "smoke-run-$rid_base" \
  --vm-id "$VM_ID" \
  --cmd "$CMD" \
  --max-duration-seconds "$MAX_DURATION")"; then
  echo "run request failed after retries" >&2
  cat "$SMOKE_ERR_LOG" >&2 || true
  tail -n 120 "$LOG_PATH" >&2 || true
  exit 1
fi

if ! status_json="$(run_ctl status \
  --socket-path "$SOCKET_PATH" \
  --request-id "smoke-status-$rid_base" \
  --vm-id "$VM_ID")"; then
  echo "status request failed after retries" >&2
  cat "$SMOKE_ERR_LOG" >&2 || true
  tail -n 120 "$LOG_PATH" >&2 || true
  exit 1
fi

if ! destroy_json="$(run_ctl destroy \
  --socket-path "$SOCKET_PATH" \
  --request-id "smoke-destroy-$rid_base" \
  --vm-id "$VM_ID")"; then
  echo "destroy request failed after retries" >&2
  cat "$SMOKE_ERR_LOG" >&2 || true
  tail -n 120 "$LOG_PATH" >&2 || true
  exit 1
fi

echo "[5/5] Validating output..."
run_ok="$(printf '%s' "$run_json" | jq -r '.ok')"
run_exit="$(printf '%s' "$run_json" | jq -r '.data.exit_code // empty')"
run_timed_out="$(printf '%s' "$run_json" | jq -r '.data.timed_out // empty')"
run_stdout="$(printf '%s' "$run_json" | jq -r '.data.stdout // empty')"

if [[ "$run_ok" != "true" || "$run_exit" != "0" || "$run_timed_out" != "false" ]]; then
  echo "SMOKE TEST FAILED"
  echo "create:  $create_json"
  echo "run:     $run_json"
  echo "status:  $status_json"
  echo "destroy: $destroy_json"
  echo "--- daemon log tail ---"
  tail -n 120 "$LOG_PATH" || true
  exit 1
fi

echo "SMOKE TEST PASSED"
echo "create:  $create_json"
echo "run:     $run_json"
echo "status:  $status_json"
echo "destroy: $destroy_json"
echo "stdout:  $run_stdout"
