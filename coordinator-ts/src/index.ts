import Fastify from "fastify";
import { WebSocketServer } from "ws";
import { v4 as uuidv4 } from "uuid";
import { z } from "zod";
import { requireRequesterApiKey, validateNodeJWT } from "./auth.js";
import { CoordinatorStore } from "./store.js";
import type { JobRecord, NodeInboundMessage, NodeRecord } from "./types.js";

const port = Number(process.env.PORT ?? 3000);
const heartbeatSeconds = Number(process.env.HEARTBEAT_SECONDS ?? 10);
const offlineAfterMs = heartbeatSeconds * 3 * 1000;

const jobSchema = z.object({
  image: z.string().optional(),
  cmd: z.string().min(1),
  env: z.record(z.string()).optional(),
  resources: z.object({
    cpu: z.number().int().positive(),
    memory_mb: z.number().int().positive(),
  }),
  max_duration_seconds: z.number().int().positive(),
});

const app = Fastify({ logger: true });
const store = new CoordinatorStore();

const wss = new WebSocketServer({ noServer: true });
app.server.on("upgrade", (req, socket, head) => {
  if (req.url !== "/ws/node") {
    socket.destroy();
    return;
  }

  const authHeader = req.headers.authorization;
  if (!validateNodeJWT(typeof authHeader === "string" ? authHeader : undefined)) {
    socket.destroy();
    return;
  }

  wss.handleUpgrade(req, socket, head, (ws) => {
    wss.emit("connection", ws, req);
  });
});

wss.on("connection", (ws) => {
  let nodeId = "";

  ws.on("message", (raw) => {
    let msg: NodeInboundMessage;
    try {
      msg = JSON.parse(raw.toString()) as NodeInboundMessage;
    } catch {
      return;
    }

    if (msg.type === "register") {
      nodeId = msg.node_id;
      const node: NodeRecord = {
        id: msg.node_id,
        ws,
        cpu: msg.resources.cpu,
        memoryMB: msg.resources.memory_mb,
        maxConcurrency: msg.resources.max_concurrency,
        runningJobs: 0,
        lastHeartbeat: Date.now(),
        online: true,
      };
      store.upsertNode(node);
      dispatchJobs();
      return;
    }

    if (msg.type === "heartbeat") {
      const node = store.getNode(msg.node_id);
      if (!node) {
        return;
      }
      node.lastHeartbeat = Date.now();
      node.online = true;
      node.runningJobs = msg.load.running_jobs;
      return;
    }

    if (msg.type === "job_result") {
      store.decrementNodeLoad(msg.node_id);
      if (msg.success) {
        store.markJobCompleted(msg.job_id, {
          stdout: msg.stdout,
          stderr: msg.stderr,
          exitCode: msg.exit_code,
          timedOut: msg.timed_out,
          resultUrl: msg.archivePath ? `file://${msg.archivePath}` : undefined,
        });
      } else {
        store.markJobFailed(msg.job_id, msg.error ?? "job failed on node");
      }
      dispatchJobs();
    }
  });

  ws.on("close", () => {
    if (nodeId) {
      store.removeNode(nodeId);
    }
  });
});

function dispatchJobs(): void {
  while (true) {
    const job = store.selectNextDispatchableJob();
    if (!job || !job.nodeId) {
      return;
    }

    const node = store.getNode(job.nodeId);
    if (!node || node.ws.readyState !== node.ws.OPEN) {
      store.markJobFailed(job.id, "node disconnected before dispatch");
      continue;
    }

    node.ws.send(
      JSON.stringify({
        type: "job_assignment",
        job_id: job.id,
        cmd: job.spec.cmd,
        max_duration_seconds: job.spec.max_duration_seconds,
        env: job.spec.env ?? {},
        cpu: job.spec.resources.cpu,
        memory_mb: job.spec.resources.memory_mb,
      })
    );
  }
}

app.get("/health", async () => ({ status: "ok", ts: new Date().toISOString() }));

app.post("/jobs", async (req, reply) => {
  requireRequesterApiKey(req, reply);
  if (reply.sent) {
    return;
  }

  const parsed = jobSchema.safeParse(req.body);
  if (!parsed.success) {
    return reply.code(400).send({ error: parsed.error.flatten() });
  }

  const id = uuidv4();
  const job: JobRecord = {
    id,
    state: "queued",
    spec: parsed.data,
    createdAt: Date.now(),
    escrowState: "locked",
  };

  store.enqueueJob(job);
  dispatchJobs();

  return reply.code(202).send({
    job_id: job.id,
    state: job.state,
    escrow_state: job.escrowState,
  });
});

app.get("/jobs/:id", async (req, reply) => {
  requireRequesterApiKey(req, reply);
  if (reply.sent) {
    return;
  }

  const { id } = req.params as { id: string };
  const job = store.getJob(id);
  if (!job) {
    return reply.code(404).send({ error: "job not found" });
  }
  return job;
});

app.get("/nodes/status", async (req, reply) => {
  requireRequesterApiKey(req, reply);
  if (reply.sent) {
    return;
  }

  return store.listNodes().map((node) => ({
    node_id: node.id,
    online: node.online,
    cpu: node.cpu,
    memory_mb: node.memoryMB,
    running_jobs: node.runningJobs,
    max_concurrency: node.maxConcurrency,
    last_heartbeat: node.lastHeartbeat,
  }));
});

setInterval(() => {
  store.markNodeOffline(offlineAfterMs);
}, 5_000);

setInterval(() => {
  dispatchJobs();
}, 1_000);

app.listen({ port, host: "0.0.0.0" }).catch((err) => {
  app.log.error(err);
  process.exit(1);
});
