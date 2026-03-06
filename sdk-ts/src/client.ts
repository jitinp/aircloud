export type JobSpec = {
  image?: string;
  cmd: string;
  env?: Record<string, string>;
  resources: {
    cpu: number;
    memory_mb: number;
  };
  max_duration_seconds: number;
};

export type JobStatus = {
  id: string;
  state: "queued" | "running" | "completed" | "failed";
  stdout?: string;
  stderr?: string;
  resultUrl?: string;
  error?: string;
};

export class DCNClient {
  private readonly apiKey?: string;
  private readonly authToken?: string;

  constructor(
    private readonly apiUrl: string,
    auth: string | { apiKey?: string; authToken?: string }
  ) {
    if (typeof auth === "string") {
      this.apiKey = auth;
      return;
    }
    this.apiKey = auth.apiKey;
    this.authToken = auth.authToken;
  }

  private authHeaders(): Record<string, string> {
    if (this.authToken) {
      return { Authorization: `Bearer ${this.authToken}` };
    }
    if (this.apiKey) {
      return { "x-api-key": this.apiKey };
    }
    return {};
  }

  async submitJob(spec: JobSpec): Promise<{ job_id: string; state: string }> {
    const res = await fetch(`${this.apiUrl}/jobs`, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        ...this.authHeaders(),
      },
      body: JSON.stringify(spec),
    });

    if (!res.ok) {
      throw new Error(`submitJob failed (${res.status}): ${await res.text()}`);
    }

    return (await res.json()) as { job_id: string; state: string };
  }

  async getStatus(jobId: string): Promise<JobStatus> {
    const res = await fetch(`${this.apiUrl}/jobs/${jobId}`, {
      headers: this.authHeaders(),
    });
    if (!res.ok) {
      throw new Error(`getStatus failed (${res.status}): ${await res.text()}`);
    }

    const payload = (await res.json()) as {
      id: string;
      state: JobStatus["state"];
      stdout?: string;
      stderr?: string;
      resultUrl?: string;
      error?: string;
    };

    return {
      id: payload.id,
      state: payload.state,
      stdout: payload.stdout,
      stderr: payload.stderr,
      resultUrl: payload.resultUrl,
      error: payload.error,
    };
  }

  async waitForResult(jobId: string, opts?: { intervalMs?: number; timeoutMs?: number }): Promise<JobStatus> {
    const intervalMs = opts?.intervalMs ?? 1000;
    const timeoutMs = opts?.timeoutMs ?? 5 * 60_000;
    const start = Date.now();

    while (true) {
      const status = await this.getStatus(jobId);
      if (status.state === "completed" || status.state === "failed") {
        return status;
      }
      if (Date.now() - start > timeoutMs) {
        throw new Error("waitForResult timeout exceeded");
      }
      await new Promise((resolve) => setTimeout(resolve, intervalMs));
    }
  }

  async downloadOutput(jobId: string): Promise<Buffer> {
    const status = await this.getStatus(jobId);
    if (!status.resultUrl) {
      throw new Error("result URL not available yet");
    }

    const url = status.resultUrl.replace(/^file:\/\//, "");
    const fs = await import("node:fs/promises");
    return fs.readFile(url);
  }
}
