import { randomInt } from "node:crypto";
import type { JobRecord, JobSpec, NodeRecord } from "./types.js";

export class CoordinatorStore {
  private readonly jobs = new Map<string, JobRecord>();
  private readonly queue: string[] = [];
  private readonly nodes = new Map<string, NodeRecord>();

  enqueueJob(job: JobRecord): void {
    this.jobs.set(job.id, job);
    this.queue.push(job.id);
  }

  getJob(jobId: string): JobRecord | undefined {
    return this.jobs.get(jobId);
  }

  getNode(nodeId: string): NodeRecord | undefined {
    return this.nodes.get(nodeId);
  }

  upsertNode(node: NodeRecord): void {
    this.nodes.set(node.id, node);
  }

  removeNode(nodeId: string): void {
    this.nodes.delete(nodeId);
  }

  listNodes(): NodeRecord[] {
    return [...this.nodes.values()];
  }

  markNodeOffline(thresholdMs: number): void {
    const now = Date.now();
    for (const node of this.nodes.values()) {
      if (now - node.lastHeartbeat > thresholdMs) {
        node.online = false;
      }
    }
  }

  markJobRunning(jobId: string, nodeId: string): void {
    const job = this.jobs.get(jobId);
    if (!job) {
      return;
    }
    job.state = "running";
    job.nodeId = nodeId;
    job.startedAt = Date.now();
  }

  markJobCompleted(
    jobId: string,
    payload: { stdout?: string; stderr?: string; exitCode?: number; timedOut?: boolean; resultUrl?: string }
  ): void {
    const job = this.jobs.get(jobId);
    if (!job) {
      return;
    }
    job.state = "completed";
    job.stdout = payload.stdout;
    job.stderr = payload.stderr;
    job.exitCode = payload.exitCode;
    job.timedOut = payload.timedOut;
    job.resultUrl = payload.resultUrl;
    job.completedAt = Date.now();
    job.escrowState = "released";
  }

  markJobFailed(jobId: string, error: string): void {
    const job = this.jobs.get(jobId);
    if (!job) {
      return;
    }
    job.state = "failed";
    job.error = error;
    job.completedAt = Date.now();
    job.escrowState = "refunded";
  }

  selectNextDispatchableJob(): JobRecord | undefined {
    for (let i = 0; i < this.queue.length; i += 1) {
      const jobId = this.queue[i];
      const job = this.jobs.get(jobId);
      if (!job || job.state !== "queued") {
        continue;
      }

      const node = this.pickNode(job.spec);
      if (!node) {
        continue;
      }

      this.queue.splice(i, 1);
      node.runningJobs += 1;
      this.markJobRunning(job.id, node.id);
      return job;
    }

    return undefined;
  }

  pickNode(spec: JobSpec): NodeRecord | undefined {
    const candidates = [...this.nodes.values()].filter((node) => {
      if (!node.online) {
        return false;
      }
      if (node.runningJobs >= node.maxConcurrency) {
        return false;
      }
      if (node.cpu < spec.resources.cpu) {
        return false;
      }
      if (node.memoryMB < spec.resources.memory_mb) {
        return false;
      }
      return true;
    });

    if (candidates.length === 0) {
      return undefined;
    }

    return candidates[randomInt(0, candidates.length)];
  }

  decrementNodeLoad(nodeId: string): void {
    const node = this.nodes.get(nodeId);
    if (!node) {
      return;
    }
    node.runningJobs = Math.max(0, node.runningJobs - 1);
  }
}
