# Implementation Notes

## Current Scope

- Phase 1 core interfaces implemented in `vm-manager-swift`:
  - Unix socket JSON API: `create_vm`, `run_job`, `get_status`, `destroy_vm`
  - VM-only execution path (`Virtualization.framework`) for `run_job`
  - Linux VM boot via `VZLinuxBootLoader` + generic platform
  - Per-job ephemeral writable root disk clone from base disk
  - No host directory sharing / mounts configured
  - Timeout enforcement via VM stop operations
  - Serial-only control/result channel with guest runner protocol
  - Result packaging to temp directory with `stdout.txt`, `stderr.txt`, and optional `output/` extraction from `output_tgz_b64`
  - Runtime flags for VM assets:
    - `--vm-kernel-path`
    - `--vm-initrd-path` (optional)
    - `--vm-base-disk-path`
    - `--vm-network-mode` (`none` or `nat`)
    - `--assets-manifest-url` (auto-install mode)
    - `--assets-version` (optional manifest version override)
    - `--assets-dir` (optional install dir, defaults to `~/Library/Application Support/DCN/assets`)
  - Asset bootstrap behavior:
    - If explicit `--vm-kernel-path` and `--vm-base-disk-path` are provided, those are used.
    - Otherwise manager reads manifest, downloads kernel/initrd/disk, verifies SHA256, and caches per-version.

- Phase 2 coordinator MVP in `coordinator-ts`:
  - Node registry with heartbeats and offline detection
  - FIFO queue + resource matching + random node selection
  - REST API (`POST /jobs`, `GET /jobs/:id`, `GET /nodes/status`, `GET /health`)
  - Node WebSocket endpoint for register/heartbeat/result messages

- Phase 3 node agent MVP in `node-agent-go`:
  - Configurable resource advertisement
  - Coordinator websocket loop with reconnect backoff
  - Heartbeats with load metrics
  - Swift daemon socket client calls for job execution

- Phase 4 SDK/CLI in `sdk-ts`:
  - `submitJob`, `getStatus`, `waitForResult`, `downloadOutput`
  - `dcn run` command for quick job submission

- Guest runner implementation in `guest-runner`:
  - Linux binary `dcn-guest-runner` that consumes serial request envelope and emits serial result envelope
  - Executes command as non-root `dcn` user (if present) and supports timeout-aware execution
  - Optional `/output` tar.gz base64 return channel (`output_tgz_b64`)
  - Alpine install service script under `guest-runner/alpine/dcn-guest-runner.initd`

## Next Integrations

- Provide a production guest runner image (boot assets + serial protocol implementation)
- Add strict guest hardening (non-root, seccomp/AppArmor profiles, immutable base image pipeline)
- Add R2 upload + signed URL flow
- Add escrow smart contract calls in coordinator submit/completion flow
- Add OpenTelemetry metrics/traces
