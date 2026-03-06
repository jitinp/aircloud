import type WebSocket from "ws";

export type JobState = "queued" | "running" | "completed" | "failed";

export interface JobSpec {
  image?: string;
  cmd: string;
  env?: Record<string, string>;
  resources: {
    cpu: number;
    memory_mb: number;
  };
  max_duration_seconds: number;
}

export interface JobRecord {
  id: string;
  state: JobState;
  spec: JobSpec;
  createdAt: number;
  nodeId?: string;
  startedAt?: number;
  completedAt?: number;
  stdout?: string;
  stderr?: string;
  exitCode?: number;
  timedOut?: boolean;
  resultUrl?: string;
  error?: string;
  escrowState: "locked" | "released" | "refunded";
}

export interface NodeRecord {
  id: string;
  ws: WebSocket;
  cpu: number;
  memoryMB: number;
  maxConcurrency: number;
  runningJobs: number;
  lastHeartbeat: number;
  online: boolean;
}

export interface NodeMessageRegister {
  type: "register";
  node_id: string;
  resources: {
    cpu: number;
    memory_mb: number;
    max_concurrency: number;
    os?: string;
  };
}

export interface NodeMessageHeartbeat {
  type: "heartbeat";
  node_id: string;
  load: {
    running_jobs: number;
  };
}

export interface NodeMessageResult {
  type: "job_result";
  node_id: string;
  job_id: string;
  success: boolean;
  stdout?: string;
  stderr?: string;
  exit_code?: number;
  timed_out?: boolean;
  error?: string;
  archivePath?: string;
}

export type NodeInboundMessage =
  | NodeMessageRegister
  | NodeMessageHeartbeat
  | NodeMessageResult;
