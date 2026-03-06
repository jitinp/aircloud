# Aircloud Deployment And Distribution

This doc answers:

- How to deploy the orchestrator (coordinator web app + APIs).
- Whether the agent CLI is fully deployable now.
- What is still required for true out-of-the-box provider install.

## 1) Current Status

Implemented now:

- Go coordinator API + web dashboard (`coordinator-go`)
- Node websocket registration and heartbeat handling (`/ws/node`)
- Wallet login flow (challenge/verify + session token)
- SQLite persistence for wallet users + usage ledger
- Redis-backed node liveness/capacity snapshots
- Provider agent UI (`node-agent-go/cmd/dcn-agent-ui`)
- Distributable npm package scaffold (`agent-npm`) with:
  - `aircloud-agent install`
  - `aircloud-agent start`
  - `aircloud-agent stop`
  - `aircloud-agent status`

Not fully implemented yet:

- R2 upload/download integration for job artifacts
- Onchain payments and settlement
- Hardened production key management
- VM attestation / confidential compute
- Hosted release pipeline for prebuilt binaries/assets

## 2) Deploy The Orchestrator (Coordinator)

The coordinator serves both API and web UI from the same Go binary.

Important:

- Use port `6060` (browser blocks `6000` as unsafe in Chrome).

### Option A: Docker Compose (fastest)

From `coordinator-go`:

```bash
cd /Users/jitinpillai/Projects/Eons/Network/coordinator-go
docker compose up --build -d
```

Open:

- [http://127.0.0.1:6060](http://127.0.0.1:6060)
- [http://127.0.0.1:6060/docs](http://127.0.0.1:6060/docs)

Health check:

```bash
curl -sS http://127.0.0.1:6060/health
```

### Option B: Run Binary Directly

```bash
cd /Users/jitinpillai/Projects/Eons/Network/coordinator-go
PORT=6060 \
REDIS_URL=redis://127.0.0.1:6379/0 \
SQLITE_PATH=./data/coordinator.db \
REQUESTER_API_KEY=change-me \
REQUESTER_JWT_SECRET=change-me \
go run ./cmd/dcn-coordinator
```

### Required Env Vars (Production)

- `PORT` (recommend `6060`)
- `REQUESTER_API_KEY` (do not use default)
- `REQUESTER_JWT_SECRET` (do not use default)
- `REDIS_URL` (for node liveness/capacity across instances)
- `SQLITE_PATH` (or move to Postgres in next phase)
- `WALLET_AUTH_DOMAIN`
- `WALLET_AUTH_URI` (public base URL)
- `NODE_JWT_SECRET` (enable node JWT auth)

## 3) Is Agent CLI Deployed?

Short answer: not globally published yet.

What exists now:

- Local package tarball: `agent-npm/aircloud-agent-0.1.0.tgz`
- Installer/launcher logic is implemented and working in repo.

What "deployed" means for users:

1. Publish `@aircloud/agent` to npm (or host private registry tarball)
2. Host prebuilt binaries on CDN:
   - `DCNVMManager` (darwin arm64 + amd64)
   - `dcn-agent-ui` (darwin arm64 + amd64)
3. Host VM assets manifest + files (`vmlinuz`, `initramfs`, `base-disk.raw`)
4. Pass URLs into `aircloud-agent install ...`

## 4) Will It Work Out Of The Box For Any Mac User?

Not yet with zero external setup.

Current behavior:

- If you provide release URLs (binaries + manifest), install is close to out-of-box.
- If URLs are missing, `install --dev-root` falls back to local builds and local asset prep (developer mode).

To be truly out-of-box:

1. Publish release artifacts (binaries + VM assets) for both Mac architectures
2. Sign and notarize binaries with Apple Developer ID
3. Publish npm package
4. Make installer default to your hosted URLs (no `--dev-root`)

## 5) What Else Is Required Before Public Distribution

Minimum required:

- Apple signing + notarization pipeline for `DCNVMManager`
- Stable CDN bucket for binaries/assets/manifests
- Release process that updates manifest version
- Node JWT onboarding flow (provider registration)
- Observability (logs/metrics) and crash reporting
- Better durable data store for coordinator jobs/queue (Postgres recommended)

Strongly recommended:

- HTTPS/WSS via reverse proxy (Caddy/Nginx/Cloudflare)
- Replace SQLite with Postgres for multi-instance coordinator
- Keep Redis for ephemeral node liveness/heartbeats
- Add R2 artifact storage and signed URLs

## 6) Publish Flow (Suggested)

1. Build and sign release binaries in CI:
   - `DCNVMManager-darwin-arm64`
   - `DCNVMManager-darwin-amd64`
   - `dcn-agent-ui-darwin-arm64`
   - `dcn-agent-ui-darwin-amd64`
2. Build VM assets and manifest per architecture/version.
3. Upload all artifacts to CDN.
4. Publish npm package.
5. Provider install command:

```bash
  npm i -g @aircloud/agent
  aircloud-agent install \
  --vm-manager-url https://cdn.example.com/DCNVMManager-darwin-arm64 \
  --agent-ui-url https://cdn.example.com/dcn-agent-ui-darwin-arm64 \
  --manifest-url https://cdn.example.com/vm-assets-manifest.json \
  --assets-version alpine-3.23.3-aarch64-v1 \
  --coordinator-api-url https://coordinator.example.com \
  --coordinator-ws-url wss://coordinator.example.com/ws/node
  aircloud-agent start
```

## 7) Cloudflare R2 Credentials You Need

Two credential types are required:

1. Cloudflare API token:
   - Used for account-level API calls (verify token, create/list bucket).
2. R2 S3 credentials:
   - `R2_ACCESS_KEY_ID`
   - `R2_SECRET_ACCESS_KEY`
   - Used for object uploads (`aws s3 cp` to R2 endpoint).

API token alone is not enough for uploading release files.

## 8) Scripts Added For You

Bootstrap bucket using API token:

```bash
CF_API_TOKEN=... \
CF_ACCOUNT_ID=... \
./scripts/cloudflare_r2_bootstrap.sh --bucket aircloud-assets
```

Build + upload release artifacts to R2 and stamp npm defaults:

```bash
RELEASE_VERSION=v0.1.0 \
CF_ACCOUNT_ID=... \
R2_BUCKET=aircloud-assets \
R2_ACCESS_KEY_ID=... \
R2_SECRET_ACCESS_KEY=... \
PUBLIC_BASE_URL=https://<your-public-r2-or-cdn-domain> \
COORDINATOR_API_URL=https://coordinator.example.com \
COORDINATOR_WS_URL=wss://coordinator.example.com/ws/node \
./scripts/release_to_r2.sh
```

After that, providers can install using the uploaded npm tarball URL printed by the script.
