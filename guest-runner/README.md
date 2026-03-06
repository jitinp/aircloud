# DCN Guest Runner

Linux guest binary that executes one host-dispatched command via serial protocol.

## Build

```bash
cd /Users/jitinpillai/Projects/Eons/Network
./scripts/build_guest_runner.sh
```

Output binaries:

- `guest-runner/bin/dcn-guest-runner-linux-amd64`
- `guest-runner/bin/dcn-guest-runner-linux-arm64`

## Runtime Contract

The binary expects host control messages on `--device` (default `/dev/hvc0`):

- request line prefix: `DCN_JOB_JSON_BASE64:`
- result line prefix: `DCN_RESULT_JSON_BASE64:`

See [GUEST_RUNNER_PROTOCOL.md](/Users/jitinpillai/Projects/Eons/Network/docs/GUEST_RUNNER_PROTOCOL.md).

## Install Into Alpine Rootfs (offline mounted)

```bash
cd /Users/jitinpillai/Projects/Eons/Network
./scripts/install_guest_runner_in_alpine_rootfs.sh \
  --rootfs-dir /path/to/mounted/rootfs \
  --runner-bin /Users/jitinpillai/Projects/Eons/Network/guest-runner/bin/dcn-guest-runner-linux-amd64
```

## One-command Image Prep

Mounted rootfs:

```bash
cd /Users/jitinpillai/Projects/Eons/Network
./scripts/prepare_guest_image.sh \
  --rootfs-dir /path/to/mounted/rootfs \
  --runner-bin /Users/jitinpillai/Projects/Eons/Network/guest-runner/bin/dcn-guest-runner-linux-amd64
```

Raw image (`guestfish` required):

```bash
cd /Users/jitinpillai/Projects/Eons/Network
./scripts/prepare_guest_image.sh \
  --disk-image /path/to/alpine-rootfs.raw \
  --runner-bin /Users/jitinpillai/Projects/Eons/Network/guest-runner/bin/dcn-guest-runner-linux-amd64
```

This installs:

- `/usr/local/bin/dcn-guest-runner`
- `/etc/init.d/dcn-guest-runner`
- `/etc/runlevels/default/dcn-guest-runner`
- `/output`

At boot, the service ensures a `dcn` user exists and runs command payloads as that user.
