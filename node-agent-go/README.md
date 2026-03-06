# node-agent-go

Go Mac agent for Aircloud provider machines.

## Run Agent

```bash
cd node-agent-go
go run ./cmd/dcn-node-agent --config ./node-agent.yaml
```

## Mac Agent UI

This UI is intentionally separate from the coordinator. The coordinator is the central server. This UI runs locally on each provider Mac.

```bash
cd node-agent-go
go run ./cmd/dcn-agent-ui
```

Open:

- http://127.0.0.1:7071/

Use it to:

- Set CPU/RAM/concurrency/socket settings and download `node-agent.yaml`.
- View provider billable usage (job seconds, CPU core-seconds, memory MB-seconds) from coordinator.
