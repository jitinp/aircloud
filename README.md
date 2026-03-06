# Aircloud

Aircloud is a Mac-first distributed compute marketplace. This repo contains the current MVP scaffold for the control plane, the provider-side Mac agent, and the VM runtime.

## What Is What

- `coordinator-go`
  Aircloud coordinator. This is the central server. It handles requester auth, job submission, node heartbeats, scheduling, capacity view, and usage tracking.
- `agent-npm`
  Aircloud Mac agent package. This is what a provider installs on their Mac. It downloads the local runtime, starts the provider UI, and manages the local services.
- `node-agent-go`
  Provider-side job agent. It connects the Mac to the coordinator over WebSocket, receives jobs, and forwards execution requests to the VM manager.
- `vm-manager-swift`
  Local Mac VM runtime. It wraps Apple `Virtualization.framework` and starts short-lived Linux VMs for jobs.
- `sdk-ts`
  Requester SDK and CLI for submitting jobs to the coordinator.
- `coordinator-ts`
  Older TypeScript coordinator reference. Server-side work should target `coordinator-go`.

## Coordinator Vs Mac Agent

The split is simple:

- Coordinator
  One central Aircloud service on the internet. Requesters talk to this. Mac providers also register and heartbeat into this.
- Mac agent
  Runs on each provider Mac. It exposes a local provider UI, lets the Mac owner set CPU and RAM limits, connects to the coordinator, and executes assigned jobs in local VMs.

If you are operating Aircloud, deploy the coordinator.

If you are contributing compute from a Mac, install the Mac agent.

## Mac Agent Package

Provider-side install/start uses the npm package in [`agent-npm`](/Users/jitinpillai/Projects/Eons/Network/agent-npm):

```bash
cd /Users/jitinpillai/Projects/Eons/Network/agent-npm
npm pack
npm i -g ./aircloud-agent-0.1.0.tgz

# Dev fallback (build from local source + prepare local assets)
aircloud-agent install --dev-root /Users/jitinpillai/Projects/Eons/Network

# Start VM manager + provider UI
aircloud-agent start
```

Then open the printed local URL (default `http://127.0.0.1:7071/`), log in with wallet, set capacity, and click Connect.

## Quickstart

1. Start coordinator (Go):
   - `cd coordinator-go`
   - `PORT=6060 SQLITE_PATH=./data/coordinator.db REDIS_URL=redis://127.0.0.1:6379/0 go run ./cmd/dcn-coordinator`
   - Open UI: `http://127.0.0.1:6060/` (or your configured port)
2. Start Swift VM manager (on macOS 12+):
   - Distributable mode (recommended, auto-downloads/validates VM assets from a manifest):
   - `cd vm-manager-swift`
   - `swift run DCNVMManager --socket-path /tmp/dcn-agent.sock --assets-manifest-url https://YOUR-CDN.example.com/dcn/vm-assets-manifest.json --assets-version alpine-3.23.3-aarch64-v1 --vm-network-mode none`
   - Explicit local mode (developer/manual):
   - `cd vm-manager-swift`
   - `swift run DCNVMManager --socket-path /tmp/dcn-agent.sock --vm-kernel-path /ABS/PATH/vmlinuz --vm-initrd-path /ABS/PATH/initrd --vm-base-disk-path /ABS/PATH/alpine-rootfs.raw --vm-network-mode none`
3. Start node agent:
   - `cd node-agent-go`
   - `go run ./cmd/dcn-node-agent --config ./node-agent.yaml`
4. Submit a job:
   - `cd sdk-ts`
   - `npm install`
   - `npm run build`
   - `node dist/cli.js run --cmd "echo hello" --api-url http://localhost:3000 --api-key dev-api-key`

Wallet auth (requester) is available on the Go coordinator:

- `POST /auth/challenge` -> returns signable message + nonce
- `POST /auth/verify` -> verifies wallet signature and returns bearer token
- Protected APIs accept either `x-api-key` or `Authorization: Bearer <token>`

TypeScript coordinator is still present for reference, but server-side development should now target `coordinator-go`.

## Direct VM Test (2 Terminals)

This is the fastest way to validate “run app, then spawn VMs and run commands”.

Terminal 1 (daemon):

- `cd /Users/jitinpillai/Projects/Eons/Network`
- `./scripts/vm_daemon_up.sh --assets-manifest-url https://YOUR-CDN/vm-assets-manifest.json --assets-version alpine-3.23.3-aarch64-v1`

Terminal 2 (control):

- `cd /Users/jitinpillai/Projects/Eons/Network`
- `./scripts/vm_socket_ctl.sh create --vm-id test-vm --cpu 1 --memory-mb 512`
- `./scripts/vm_socket_ctl.sh run --vm-id test-vm --cmd "echo hello from vm" --max-duration-seconds 20`
- `./scripts/vm_socket_ctl.sh status --vm-id test-vm`
- `./scripts/vm_socket_ctl.sh destroy --vm-id test-vm`

## Local VM Test CLI (single command flow)

This runs with no manual socket flags and no separate daemon command.

- `cd /Users/jitinpillai/Projects/Eons/Network`
- `./aircloud run 'echo hello'`
- `./aircloud run -w workspace_1 'echo hello > test.txt'`
- `./aircloud run -w workspace_1 'cat test.txt'`

## Direct VM Test Without CDN (local only)

If you just want to test now, this builds a local offline manifest/assets bundle in workspace.

1. Prepare local assets:
   - `cd /Users/jitinpillai/Projects/Eons/Network`
   - `./scripts/prepare_local_vm_assets.sh --version local-aarch64-v1 --out-dir /Users/jitinpillai/Projects/Eons/Network/vm-assets/local-aarch64-v1`
2. Build and sign VM manager for virtualization entitlement:
   - `cd /Users/jitinpillai/Projects/Eons/Network/vm-manager-swift`
   - `swift build --scratch-path .build`
   - `cd /Users/jitinpillai/Projects/Eons/Network`
   - `./scripts/sign_vm_manager_local.sh`
3. Terminal 1 (daemon):
   - `cd /Users/jitinpillai/Projects/Eons/Network`
   - `./scripts/vm_daemon_up.sh --assets-manifest-url /Users/jitinpillai/Projects/Eons/Network/vm-assets/local-aarch64-v1/vm-assets-manifest.json --assets-version local-aarch64-v1 --assets-dir /Users/jitinpillai/Projects/Eons/Network/vm-cache --vm-network-mode none`
4. Terminal 2 (control):
   - `cd /Users/jitinpillai/Projects/Eons/Network`
   - `./scripts/vm_socket_ctl.sh create --vm-id test-vm --cpu 1 --memory-mb 512`
   - `./scripts/vm_socket_ctl.sh run --vm-id test-vm --cmd "echo hello from vm" --max-duration-seconds 20`
   - `./scripts/vm_socket_ctl.sh status --vm-id test-vm`
   - `./scripts/vm_socket_ctl.sh destroy --vm-id test-vm`

## One-Command Smoke Test

If you want the fastest possible test, run:

- `cd /Users/jitinpillai/Projects/Eons/Network`
- `./scripts/test_vm_smoke.sh`

This script automatically:

1. Prepares local assets
2. Builds + signs VM manager
3. Starts daemon
4. Runs `create -> run -> status -> destroy`
5. Prints `SMOKE TEST PASSED` on success

## Status

This is an implementation scaffold for Phase 1-4 milestones. The Swift daemon now uses a VM-only execution path with `Virtualization.framework` and no host-process fallback for `run_job`.

Deployment and distribution guide:

- [docs/DEPLOYMENT_AND_DISTRIBUTION.md](/Users/jitinpillai/Projects/Eons/Network/docs/DEPLOYMENT_AND_DISTRIBUTION.md)

Release helper scripts:

- [/Users/jitinpillai/Projects/Eons/Network/scripts/cloudflare_r2_bootstrap.sh](/Users/jitinpillai/Projects/Eons/Network/scripts/cloudflare_r2_bootstrap.sh)
- [/Users/jitinpillai/Projects/Eons/Network/scripts/release_to_r2.sh](/Users/jitinpillai/Projects/Eons/Network/scripts/release_to_r2.sh)

Credential proxy design notes for provider/API secrets:

- [docs/CREDENTIAL_PROXY_ARCHITECTURE.md](/Users/jitinpillai/Projects/Eons/Network/docs/CREDENTIAL_PROXY_ARCHITECTURE.md)

The VM manager supports two startup modes:

- Explicit artifact paths (`--vm-kernel-path`, `--vm-initrd-path`, `--vm-base-disk-path`)
- Manifest bootstrap (`--assets-manifest-url`) that downloads and verifies assets into `~/Library/Application Support/DCN/assets/<version>/`

Environment variable equivalents:

- `DCN_VM_KERNEL_PATH`, `DCN_VM_INITRD_PATH`, `DCN_VM_BASE_DISK_PATH`
- `DCN_VM_ASSETS_MANIFEST_URL`, `DCN_VM_ASSETS_VERSION`, `DCN_VM_ASSETS_DIR`
- `DCN_VM_NETWORK_MODE`, `DCN_VM_KERNEL_CMDLINE`

## Guest Contract

The Linux guest image must include a lightweight runner that reads one serial line from host:

- Prefix: `DCN_JOB_JSON_BASE64:`
- Payload: base64 JSON containing `{ protocol_version, vm_id, cmd, env, max_duration_seconds, output_dir }`

The runner must execute the command inside guest and write one serial line back:

- Prefix: `DCN_RESULT_JSON_BASE64:`
- Payload: base64 JSON containing `{ exit_code, stdout, stderr, output_tgz_b64? }`

See [docs/GUEST_RUNNER_PROTOCOL.md](/Users/jitinpillai/Projects/Eons/Network/docs/GUEST_RUNNER_PROTOCOL.md) for details.

## Guest Runner Tooling

Build Linux guest runner binaries:

- `./scripts/build_guest_runner.sh`

Prepare guest image in one command:

- mounted rootfs mode:
  - `./scripts/prepare_guest_image.sh --rootfs-dir <mounted-rootfs> --runner-bin <linux-binary>`
- raw disk mode (requires `guestfish`):
  - `./scripts/prepare_guest_image.sh --disk-image <alpine-rootfs.raw> --runner-bin <linux-binary>`

Low-level install helper (already-mounted rootfs):

- `./scripts/install_guest_runner_in_alpine_rootfs.sh --rootfs-dir <mounted-rootfs> --runner-bin <linux-binary>`

Guest runner source:

- [main.go](/Users/jitinpillai/Projects/Eons/Network/guest-runner/cmd/dcn-guest-runner/main.go)

## Distribution Workflow

For end users, do not require Homebrew or local image build tools. Build/publish VM artifacts in CI once, then let the VM manager download them on first run.

1. Build and patch guest image in CI (your pipeline):
   - produce `vmlinuz`, `initrd`, `alpine-rootfs.raw`
2. Publish files to your CDN/R2/GitHub Releases.
3. Generate manifest with checksums:
   - `./scripts/generate_vm_asset_manifest.sh --version alpine-3.23.3-aarch64-v1 --kernel-url https://YOUR-CDN/vmlinuz-virt --kernel-path /local/path/vmlinuz-virt --initrd-url https://YOUR-CDN/initramfs-virt --initrd-path /local/path/initramfs-virt --disk-url https://YOUR-CDN/alpine-rootfs.raw --disk-path /local/path/alpine-rootfs.raw --out ./vm-assets-manifest.json`
   - Example manifest shape: [docs/vm-assets-manifest.example.json](/Users/jitinpillai/Projects/Eons/Network/docs/vm-assets-manifest.example.json)
4. Ship only your app binaries and configure VM manager with:
   - `--assets-manifest-url https://YOUR-CDN/vm-assets-manifest.json`

Fully offline installer option (no runtime download):

1. Bundle `vm-assets-manifest.json`, `vmlinuz`, `initrd`, and `alpine-rootfs.raw` inside your `.pkg` payload.
2. In manifest, use relative file paths (for example `"url": "vmlinuz-virt"` and `"url": "alpine-rootfs.raw"`).
3. Launch VM manager with:
   - `--assets-manifest-url /ABS/PATH/TO/vm-assets-manifest.json`

Relative asset paths are resolved against the manifest file location.
