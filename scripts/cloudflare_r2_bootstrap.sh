#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage:
  CF_API_TOKEN=... CF_ACCOUNT_ID=... ./scripts/cloudflare_r2_bootstrap.sh --bucket <name>

What this does:
  1) Verifies Cloudflare API token
  2) Creates R2 bucket if it does not already exist
  3) Prints next steps for S3-compatible credentials (needed for uploads)
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

CF_API_TOKEN="${CF_API_TOKEN:-}"
CF_ACCOUNT_ID="${CF_ACCOUNT_ID:-}"
BUCKET_NAME=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --bucket)
      BUCKET_NAME="$2"
      shift 2
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage
      exit 1
      ;;
  esac
done

if [[ -z "$CF_API_TOKEN" || -z "$CF_ACCOUNT_ID" || -z "$BUCKET_NAME" ]]; then
  echo "CF_API_TOKEN, CF_ACCOUNT_ID, and --bucket are required." >&2
  exit 1
fi

echo "Verifying Cloudflare token..."
verify_json="$(curl -fsSL "https://api.cloudflare.com/client/v4/accounts/${CF_ACCOUNT_ID}/tokens/verify" \
  -H "Authorization: Bearer ${CF_API_TOKEN}")"
echo "$verify_json" | jq .

if [[ "$(echo "$verify_json" | jq -r '.success')" != "true" ]]; then
  echo "Token verification failed." >&2
  exit 1
fi

echo "Checking existing R2 buckets..."
buckets_json="$(curl -fsSL "https://api.cloudflare.com/client/v4/accounts/${CF_ACCOUNT_ID}/r2/buckets" \
  -H "Authorization: Bearer ${CF_API_TOKEN}")"

if echo "$buckets_json" | jq -e --arg b "$BUCKET_NAME" '.result.buckets[]? | select(.name==$b)' >/dev/null; then
  echo "Bucket already exists: ${BUCKET_NAME}"
else
  echo "Creating bucket: ${BUCKET_NAME}"
  create_json="$(curl -fsSL -X POST "https://api.cloudflare.com/client/v4/accounts/${CF_ACCOUNT_ID}/r2/buckets" \
    -H "Authorization: Bearer ${CF_API_TOKEN}" \
    -H "Content-Type: application/json" \
    --data "{\"name\":\"${BUCKET_NAME}\"}")"
  echo "$create_json" | jq .
  if [[ "$(echo "$create_json" | jq -r '.success')" != "true" ]]; then
    echo "Bucket creation failed." >&2
    exit 1
  fi
fi

cat <<EOF

R2 bucket is ready: ${BUCKET_NAME}

Important:
- Cloudflare API token is not enough for object uploads.
- You also need R2 S3 credentials:
  R2_ACCESS_KEY_ID
  R2_SECRET_ACCESS_KEY

Next:
1) Create R2 API token (read/write object) in Cloudflare dashboard
2) Run:
   ./scripts/release_to_r2.sh
EOF
