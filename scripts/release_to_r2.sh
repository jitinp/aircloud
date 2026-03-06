#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

usage() {
  cat <<'USAGE'
Usage:
  RELEASE_VERSION=v0.1.0 \
  CF_ACCOUNT_ID=... \
  R2_BUCKET=... \
  R2_ACCESS_KEY_ID=... \
  R2_SECRET_ACCESS_KEY=... \
  PUBLIC_BASE_URL=https://pub-xxxx.r2.dev \
  COORDINATOR_API_URL=https://coordinator.example.com \
  COORDINATOR_WS_URL=wss://coordinator.example.com/ws/node \
  ./scripts/release_to_r2.sh

Required env:
  RELEASE_VERSION
  CF_ACCOUNT_ID
  R2_BUCKET
  R2_ACCESS_KEY_ID
  R2_SECRET_ACCESS_KEY
  PUBLIC_BASE_URL
  COORDINATOR_API_URL
  COORDINATOR_WS_URL

Optional env:
  TARGET_ARCHES="arm64 amd64"      # default: arm64
  VM_MANAGER_ARM64_BIN=<path>      # default: vm-manager-swift/.build/debug/DCNVMManager
  VM_MANAGER_AMD64_BIN=<path>      # default: required when amd64 is in TARGET_ARCHES
  VM_ASSETS_ARM64_VERSION=<id>     # default: local-aarch64-v1
  VM_ASSETS_AMD64_VERSION=<id>     # default: local-x86_64-v1
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

require_env() {
  local name="$1"
  if [[ -z "${!name:-}" ]]; then
    echo "Missing required env: ${name}" >&2
    exit 1
  fi
}

require_cmd() {
  local name="$1"
  if ! command -v "$name" >/dev/null 2>&1; then
    echo "Missing required command: ${name}" >&2
    exit 1
  fi
}

require_cmd aws
require_cmd jq
require_cmd npm
require_cmd go

require_env RELEASE_VERSION
require_env CF_ACCOUNT_ID
require_env R2_BUCKET
require_env R2_ACCESS_KEY_ID
require_env R2_SECRET_ACCESS_KEY
require_env PUBLIC_BASE_URL
require_env COORDINATOR_API_URL
require_env COORDINATOR_WS_URL

TARGET_ARCHES="${TARGET_ARCHES:-arm64}"
VM_ASSETS_ARM64_VERSION="${VM_ASSETS_ARM64_VERSION:-local-aarch64-v1}"
VM_ASSETS_AMD64_VERSION="${VM_ASSETS_AMD64_VERSION:-local-x86_64-v1}"

export AWS_ACCESS_KEY_ID="${R2_ACCESS_KEY_ID}"
export AWS_SECRET_ACCESS_KEY="${R2_SECRET_ACCESS_KEY}"
export AWS_EC2_METADATA_DISABLED=true
export AWS_REGION=auto
export AWS_PAGER=""
R2_ENDPOINT="https://${CF_ACCOUNT_ID}.r2.cloudflarestorage.com"

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

dist_dir="${tmp_dir}/release"
mkdir -p "$dist_dir/bin" "$dist_dir/npm"

copy_vm_manager() {
  local arch="$1"
  local src=""
  if [[ "$arch" == "arm64" ]]; then
    src="${VM_MANAGER_ARM64_BIN:-${ROOT_DIR}/vm-manager-swift/.build/debug/DCNVMManager}"
  elif [[ "$arch" == "amd64" ]]; then
    src="${VM_MANAGER_AMD64_BIN:-}"
  else
    echo "Unsupported arch for vm manager: ${arch}" >&2
    exit 1
  fi
  if [[ -z "$src" || ! -f "$src" ]]; then
    echo "VM manager binary missing for ${arch}: ${src}" >&2
    exit 1
  fi
  cp "$src" "${dist_dir}/bin/DCNVMManager-darwin-${arch}"
  chmod +x "${dist_dir}/bin/DCNVMManager-darwin-${arch}"
}

build_agent_ui() {
  local arch="$1"
  local goarch=""
  case "$arch" in
    arm64) goarch="arm64" ;;
    amd64) goarch="amd64" ;;
    *) echo "Unsupported arch for agent ui: ${arch}" >&2; exit 1 ;;
  esac
  (
    cd "${ROOT_DIR}/node-agent-go"
    GOCACHE="${ROOT_DIR}/node-agent-go/.gocache" \
    GOMODCACHE="${ROOT_DIR}/node-agent-go/.gomodcache" \
    GOOS=darwin GOARCH="${goarch}" \
    go build -o "${dist_dir}/bin/dcn-agent-ui-darwin-${arch}" ./cmd/dcn-agent-ui
  )
  chmod +x "${dist_dir}/bin/dcn-agent-ui-darwin-${arch}"
}

patch_manifest_and_stage_assets() {
  local arch="$1"
  local assets_version=""
  if [[ "$arch" == "arm64" ]]; then
    assets_version="$VM_ASSETS_ARM64_VERSION"
  else
    assets_version="$VM_ASSETS_AMD64_VERSION"
  fi

  local src_dir="${ROOT_DIR}/vm-assets/${assets_version}"
  local src_manifest="${src_dir}/vm-assets-manifest.json"
  if [[ ! -f "$src_manifest" ]]; then
    echo "VM manifest missing for ${arch}: ${src_manifest}" >&2
    exit 1
  fi

  local dst_dir="${dist_dir}/vm-assets/${arch}"
  mkdir -p "$dst_dir"

  local kernel_rel initrd_rel disk_rel
  kernel_rel="$(jq -r --arg v "$assets_version" '
    if (.versions | type == "object") and (.versions[$v] | type == "object")
    then (.versions[$v].kernel.url // "")
    else (.assets.kernel.url // "")
    end
  ' "$src_manifest")"
  initrd_rel="$(jq -r --arg v "$assets_version" '
    if (.versions | type == "object") and (.versions[$v] | type == "object")
    then (.versions[$v].initrd.url // "")
    else (.assets.initrd.url // "")
    end
  ' "$src_manifest")"
  disk_rel="$(jq -r --arg v "$assets_version" '
    if (.versions | type == "object") and (.versions[$v] | type == "object")
    then (.versions[$v].base_disk.url // "")
    else (.assets.base_disk.url // "")
    end
  ' "$src_manifest")"

  if [[ -z "$kernel_rel" || "$kernel_rel" == "null" ]]; then
    echo "kernel url missing in manifest: ${src_manifest}" >&2
    exit 1
  fi
  if [[ -z "$disk_rel" || "$disk_rel" == "null" ]]; then
    echo "base_disk url missing in manifest: ${src_manifest}" >&2
    exit 1
  fi

  cp "${src_dir}/${kernel_rel}" "${dst_dir}/"
  if [[ -n "$initrd_rel" && "$initrd_rel" != "null" ]]; then
    cp "${src_dir}/${initrd_rel}" "${dst_dir}/"
  fi
  cp "${src_dir}/${disk_rel}" "${dst_dir}/"

  local prefix="${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/vm-assets/${arch}"
  jq \
    --arg version "$assets_version" \
    --arg kurl "${prefix}/${kernel_rel}" \
    --arg iurl "${prefix}/${initrd_rel}" \
    --arg durl "${prefix}/${disk_rel}" \
    '
      if (.versions | type == "object") and (.versions[$version] | type == "object")
      then
        .default_version = $version
        | .versions[$version].kernel.url = $kurl
        | (if (.versions[$version].initrd | type == "object") then .versions[$version].initrd.url = $iurl else . end)
        | .versions[$version].base_disk.url = $durl
      else
        .version = $version
        | .assets.kernel.url = $kurl
        | (if (.assets.initrd | type == "object") then .assets.initrd.url = $iurl else . end)
        | .assets.base_disk.url = $durl
      end
    ' "$src_manifest" > "${dst_dir}/vm-assets-manifest.json"

  echo "$assets_version"
}

upload_dir_to_r2() {
  local src="$1"
  local prefix="$2"
  aws --endpoint-url "${R2_ENDPOINT}" s3 cp "$src" "s3://${R2_BUCKET}/${prefix}" --recursive --no-progress
}

echo "Preparing artifacts for release ${RELEASE_VERSION}..."

arm64_assets_version=""
amd64_assets_version=""
built_arm64=0
built_amd64=0

for arch in ${TARGET_ARCHES}; do
  copy_vm_manager "$arch"
  build_agent_ui "$arch"
  if [[ "$arch" == "arm64" ]]; then
    arm64_assets_version="$(patch_manifest_and_stage_assets "$arch")"
    built_arm64=1
  elif [[ "$arch" == "amd64" ]]; then
    amd64_assets_version="$(patch_manifest_and_stage_assets "$arch")"
    built_amd64=1
  fi
done

echo "Stamping npm defaults..."
defaults_file="${ROOT_DIR}/agent-npm/defaults.json"

arm_vm=""
arm_ui=""
arm_manifest=""
amd_vm=""
amd_ui=""
amd_manifest=""

if [[ "$built_arm64" == "1" ]]; then
  arm_vm="${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/bin/DCNVMManager-darwin-arm64"
  arm_ui="${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/bin/dcn-agent-ui-darwin-arm64"
  arm_manifest="${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/vm-assets/arm64/vm-assets-manifest.json"
fi
if [[ "$built_amd64" == "1" ]]; then
  amd_vm="${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/bin/DCNVMManager-darwin-amd64"
  amd_ui="${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/bin/dcn-agent-ui-darwin-amd64"
  amd_manifest="${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/vm-assets/amd64/vm-assets-manifest.json"
fi

jq -n \
  --arg api "$COORDINATOR_API_URL" \
  --arg ws "$COORDINATOR_WS_URL" \
  --arg arm_vm "${arm_vm}" \
  --arg arm_ui "${arm_ui}" \
  --arg arm_manifest "${arm_manifest}" \
  --arg arm_version "${arm64_assets_version}" \
  --arg amd_vm "${amd_vm}" \
  --arg amd_ui "${amd_ui}" \
  --arg amd_manifest "${amd_manifest}" \
  --arg amd_version "${amd64_assets_version}" \
  '{
    coordinatorApiUrl: $api,
    coordinatorWsUrl: $ws,
    arm64: {
      vmManagerUrl: $arm_vm,
      agentUiUrl: $arm_ui,
      manifestUrl: $arm_manifest,
      assetsVersion: $arm_version
    },
    amd64: {
      vmManagerUrl: $amd_vm,
      agentUiUrl: $amd_ui,
      manifestUrl: $amd_manifest,
      assetsVersion: $amd_version
    }
  }' > "$defaults_file"

echo "Packing npm agent..."
(
  cd "${ROOT_DIR}/agent-npm"
  npm_config_cache="${ROOT_DIR}/agent-npm/.npm-cache" npm pack >/dev/null
)
npm_tgz="$(ls -1t "${ROOT_DIR}/agent-npm"/aircloud-agent-*.tgz "${ROOT_DIR}/agent-npm"/magpie-agent-*.tgz 2>/dev/null | head -n 1)"
cp "$npm_tgz" "${dist_dir}/npm/"

echo "Uploading artifacts to R2 bucket ${R2_BUCKET}..."
upload_dir_to_r2 "${dist_dir}/bin" "releases/${RELEASE_VERSION}/bin"
upload_dir_to_r2 "${dist_dir}/vm-assets" "releases/${RELEASE_VERSION}/vm-assets"
upload_dir_to_r2 "${dist_dir}/npm" "releases/${RELEASE_VERSION}/npm"

cat <<EOF

Release upload completed.

Public URLs:
- Agent npm tarball:
  ${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/npm/$(basename "$npm_tgz")
- Arm64 VM manager:
  ${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/bin/DCNVMManager-darwin-arm64
- Arm64 agent UI:
  ${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/bin/dcn-agent-ui-darwin-arm64
- Arm64 manifest:
  ${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/vm-assets/arm64/vm-assets-manifest.json

Install command (provider):
  npm i -g ${PUBLIC_BASE_URL%/}/releases/${RELEASE_VERSION}/npm/$(basename "$npm_tgz")
  aircloud-agent install
  aircloud-agent start
EOF
