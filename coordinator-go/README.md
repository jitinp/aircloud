# coordinator-go

Go coordinator for Aircloud.

## Run

```bash
cd coordinator-go
go run ./cmd/dcn-coordinator
```

Docker deploy:

```bash
cd coordinator-go
docker compose up --build -d
```

Open:

- `http://127.0.0.1:6060/`
- `http://127.0.0.1:6060/docs`

See full deployment details:

- [/Users/jitinpillai/Projects/Eons/Network/docs/DEPLOYMENT_AND_DISTRIBUTION.md](/Users/jitinpillai/Projects/Eons/Network/docs/DEPLOYMENT_AND_DISTRIBUTION.md)

Defaults:

- `PORT=3000`
- `REQUESTER_API_KEY=dev-api-key`
- `REQUESTER_JWT_SECRET=dev-requester-jwt-secret`
- `AUTH_CHALLENGE_TTL_SECONDS=300`
- `AUTH_TOKEN_TTL_SECONDS=86400`
- `WALLET_AUTH_DOMAIN=localhost`
- `WALLET_AUTH_URI=http://localhost`
- `HEARTBEAT_SECONDS=10`
- `NODE_JWT_SECRET=` (empty means node JWT disabled)
- `SQLITE_PATH=./data/coordinator.db`
- `REDIS_URL=` (optional, e.g. `redis://127.0.0.1:6379/0`)

## API

- `GET /` (web UI: requester wallet auth only)
- `GET /docs` (human-readable API docs)
- `GET /openapi.json` (OpenAPI spec)
- `GET /health`
- `POST /auth/challenge`
- `POST /auth/verify`
- `GET /auth/me`
- `GET /usage/me`
- `GET /usage/node/:id`
- `POST /jobs`
- `GET /jobs/:id`
- `GET /nodes/status`
- `GET /capacity/summary`
- `WS /ws/node` (node agent channel)

Persistence:

- Wallet user records are persisted to SQLite (for local testing).
- Requester/provider usage ledger is persisted to SQLite.
- Node liveness/load can be backed by Redis when `REDIS_URL` is set.
- Jobs/queues/challenges are still in-memory.

Requester auth accepted by protected APIs:

- `x-api-key: <REQUESTER_API_KEY>` (legacy/dev)
- `Authorization: Bearer <wallet_token>` (issued by `/auth/verify`, opaque API-key style token)

## Wallet Auth Flow (SIWE-style)

1. Request challenge:

```bash
curl -sS -X POST http://127.0.0.1:6060/auth/challenge \
  -H 'content-type: application/json' \
  -d '{"address":"0xYourWallet","chain_id":8453}'
```

2. Sign returned `message` with wallet `personal_sign`.

3. Verify signature and get bearer token:

```bash
curl -sS -X POST http://127.0.0.1:6060/auth/verify \
  -H 'content-type: application/json' \
  -d '{"address":"0xYourWallet","message":"<exact-message>","signature":"0x..."}'
```

4. Call protected APIs with bearer token:

```bash
curl -sS http://127.0.0.1:6060/nodes/status \
  -H "Authorization: Bearer <access_token>"
```

## Local UI

Open:

- `http://127.0.0.1:6060/` (recommended; Chrome blocks `6000`)

Includes:

- Requester wallet login flow (MetaMask/Coinbase Wallet, Base networks).

Mac agent UI is separate now (provider side):

- `cd node-agent-go && go run ./cmd/dcn-agent-ui`
- Open `http://127.0.0.1:7071/`
