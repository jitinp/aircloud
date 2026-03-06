# node-agent-go

Go node agent for DCN provider machines.

## Run Agent

```bash
cd node-agent-go
go run ./cmd/dcn-node-agent --config ./node-agent.yaml
```

## Agent UI (Provider Config)

This UI is intentionally separate from the coordinator.

```bash
cd node-agent-go
go run ./cmd/dcn-agent-ui
```

Open:

- http://127.0.0.1:7071/

Use it to:

- Set CPU/RAM/concurrency/socket settings and download `node-agent.yaml`.
- View provider billable usage (job seconds, CPU core-seconds, memory MB-seconds) from coordinator.
