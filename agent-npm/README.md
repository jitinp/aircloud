# `@aircloud/agent`

Distributable provider-side installer/launcher for Aircloud on macOS.

## What it does

- Installs required binaries (VM manager + provider UI).
- Pulls/prepares VM assets automatically.
- Starts local services and prints provider UI URL.
- Hides socket/process details from end users.

Status:

- CLI workflow is implemented.
- Global npm publish and hosted production binaries/assets are not completed yet.

## Commands

```bash
aircloud-agent install [options]
aircloud-agent start
aircloud-agent stop
aircloud-agent status
```

If package defaults are stamped during release, users only run:

```bash
aircloud-agent install
aircloud-agent start
```

## Production install (recommended)

Use prebuilt binary URLs and a VM manifest URL:

```bash
aircloud-agent install \
  --vm-manager-url https://YOUR-CDN/DCNVMManager-darwin-arm64 \
  --agent-ui-url https://YOUR-CDN/dcn-agent-ui-darwin-arm64 \
  --manifest-url https://YOUR-CDN/vm-assets-manifest.json \
  --assets-version alpine-3.23.3-aarch64-v1 \
  --coordinator-api-url https://coordinator.aircloud.run \
  --coordinator-ws-url wss://coordinator.aircloud.run/ws/node
```

Then:

```bash
aircloud-agent start
```

Open the printed local URL and complete:

1. Login with wallet
2. Set capacity
3. Connect

See rollout requirements and production checklist:

- [/Users/jitinpillai/Projects/Eons/Network/docs/DEPLOYMENT_AND_DISTRIBUTION.md](/Users/jitinpillai/Projects/Eons/Network/docs/DEPLOYMENT_AND_DISTRIBUTION.md)

## Dev fallback install

If URLs are not provided, `install` falls back to local source build from this repo:

```bash
aircloud-agent install --dev-root /Users/jitinpillai/Projects/Eons/Network
```

This mode builds local binaries and prepares local VM assets.

For sandboxed/local testing, you can override the install directory:

```bash
AIRCLOUD_HOME=/tmp/aircloud-agent-home aircloud-agent install --dev-root /path/to/repo
AIRCLOUD_HOME=/tmp/aircloud-agent-home aircloud-agent start
```

## Files created

Under `~/.aircloud-agent/` by default:

- `config.json` (local agent config)
- `bin/` (installed binaries)
- `vm-assets/`, `vm-cache/` (VM assets and cache)
- `run/` (pid files)
- `logs/` (service logs)
