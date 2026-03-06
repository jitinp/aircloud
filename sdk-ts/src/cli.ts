#!/usr/bin/env node

import { DCNClient } from "./client.js";

function arg(name: string, fallback?: string): string | undefined {
  const idx = process.argv.indexOf(name);
  if (idx === -1 || idx + 1 >= process.argv.length) {
    return fallback;
  }
  return process.argv[idx + 1];
}

async function main(): Promise<void> {
  const command = process.argv[2];
  if (!command || command === "--help" || command === "-h") {
    printUsage();
    process.exit(0);
  }

  const apiUrl = arg("--api-url", "http://localhost:3000")!;
  const apiKey = arg("--api-key", "dev-api-key")!;
  const authToken = arg("--auth-token");
  const client = authToken
    ? new DCNClient(apiUrl, { authToken })
    : new DCNClient(apiUrl, { apiKey });

  if (command === "run") {
    const cmd = arg("--cmd");
    if (!cmd) {
      throw new Error("--cmd is required");
    }

    const cpu = Number(arg("--cpu", "1"));
    const memoryMB = Number(arg("--memory-mb", "512"));
    const maxDurationSeconds = Number(arg("--max-duration", "60"));

    const submit = await client.submitJob({
      cmd,
      resources: { cpu, memory_mb: memoryMB },
      max_duration_seconds: maxDurationSeconds,
    });

    console.log(`job submitted: ${submit.job_id}`);
    const result = await client.waitForResult(submit.job_id, { timeoutMs: maxDurationSeconds * 2000 });

    console.log(`state: ${result.state}`);
    if (result.stdout) {
      console.log("stdout:");
      console.log(result.stdout.trimEnd());
    }
    if (result.stderr) {
      console.log("stderr:");
      console.log(result.stderr.trimEnd());
    }
    if (result.error) {
      console.log(`error: ${result.error}`);
    }
    return;
  }

  throw new Error(`unknown command: ${command}`);
}

function printUsage(): void {
  console.log(`dcn run --cmd "echo hello" [--cpu 1 --memory-mb 512 --max-duration 60 --api-url http://localhost:3000 --api-key dev-api-key | --auth-token <jwt>]`);
}

main().catch((err) => {
  console.error(err instanceof Error ? err.message : String(err));
  process.exit(1);
});
