#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage:
  $0 <action> [options]

Actions:
  create    Create/register a VM record
  run       Run a command inside VM
  status    Get VM status
  destroy   Destroy VM record

Global options:
  --socket-path <path>            Unix socket path (default: <repo>/.tmp/dcn-agent.sock)
  --vm-id <id>                    VM ID (default: manual-vm)
  --request-id <id>               Optional request ID (auto-generated if not provided)

Action-specific options:
  create:
    --cpu <n>                     CPU cores (default: 1)
    --memory-mb <n>               Memory MB (default: 512)
  run:
    --cmd <string>                Command to execute (required)
    --max-duration-seconds <n>    Timeout seconds (default: 30)
  status:
    (no extra options)
  destroy:
    (no extra options)

Examples:
  $0 create --vm-id test-vm --cpu 1 --memory-mb 512
  $0 run --vm-id test-vm --cmd "echo hello from vm" --max-duration-seconds 20
  $0 status --vm-id test-vm
  $0 destroy --vm-id test-vm
USAGE
}

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if [[ $# -lt 1 ]]; then
  usage
  exit 1
fi

if [[ "$1" == "-h" || "$1" == "--help" ]]; then
  usage
  exit 0
fi

action="$1"
shift

socket_path="${DCN_VM_SOCKET_PATH:-$ROOT_DIR/.tmp/dcn-agent.sock}"
vm_id="manual-vm"
request_id=""
cpu="1"
memory_mb="512"
cmd=""
max_duration_seconds="30"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --socket-path)
      socket_path="$2"
      shift 2
      ;;
    --vm-id)
      vm_id="$2"
      shift 2
      ;;
    --request-id)
      request_id="$2"
      shift 2
      ;;
    --cpu)
      cpu="$2"
      shift 2
      ;;
    --memory-mb)
      memory_mb="$2"
      shift 2
      ;;
    --cmd)
      cmd="$2"
      shift 2
      ;;
    --max-duration-seconds)
      max_duration_seconds="$2"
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

if [[ ! -S "$socket_path" ]]; then
  echo "Socket not found: $socket_path" >&2
  echo "Start the daemon first: ./scripts/vm_daemon_up.sh" >&2
  exit 1
fi

if [[ -z "$request_id" ]]; then
  request_id="${action}-$(date +%s)"
fi

payload=""
case "$action" in
  create)
    payload="$(jq -nc \
      --arg action "create_vm" \
      --arg request_id "$request_id" \
      --arg vm_id "$vm_id" \
      --argjson cpu_cores "$cpu" \
      --argjson memory_mb "$memory_mb" \
      '{action:$action,request_id:$request_id,vm_id:$vm_id,cpu_cores:$cpu_cores,memory_mb:$memory_mb}')"
    ;;
  run)
    if [[ -z "$cmd" ]]; then
      echo "--cmd is required for run action" >&2
      exit 1
    fi
    payload="$(jq -nc \
      --arg action "run_job" \
      --arg request_id "$request_id" \
      --arg vm_id "$vm_id" \
      --arg cmd "$cmd" \
      --argjson max_duration_seconds "$max_duration_seconds" \
      '{action:$action,request_id:$request_id,vm_id:$vm_id,cmd:$cmd,max_duration_seconds:$max_duration_seconds}')"
    ;;
  status)
    payload="$(jq -nc \
      --arg action "get_status" \
      --arg request_id "$request_id" \
      --arg vm_id "$vm_id" \
      '{action:$action,request_id:$request_id,vm_id:$vm_id}')"
    ;;
  destroy)
    payload="$(jq -nc \
      --arg action "destroy_vm" \
      --arg request_id "$request_id" \
      --arg vm_id "$vm_id" \
      '{action:$action,request_id:$request_id,vm_id:$vm_id}')"
    ;;
  *)
    echo "Unknown action: $action" >&2
    usage
    exit 1
    ;;
esac

printf '%s\n' "$payload" | nc -U "$socket_path"
