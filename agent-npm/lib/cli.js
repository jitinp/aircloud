"use strict";

const childProcess = require("child_process");
const fs = require("fs");
const http = require("http");
const https = require("https");
const os = require("os");
const path = require("path");

const APP_HOME = path.resolve(
  process.env.AIRCLOUD_HOME ||
    process.env.MAGPIE_HOME ||
    path.join(os.homedir(), ".aircloud-agent")
);
const DIRS = {
  bin: path.join(APP_HOME, "bin"),
  logs: path.join(APP_HOME, "logs"),
  run: path.join(APP_HOME, "run"),
  cache: path.join(APP_HOME, "vm-cache"),
  assets: path.join(APP_HOME, "vm-assets"),
};

const CONFIG_PATH = path.join(APP_HOME, "config.json");
const PID_VM_MANAGER = path.join(DIRS.run, "vm-manager.pid");
const PID_AGENT_UI = path.join(DIRS.run, "agent-ui.pid");
const LOG_VM_MANAGER = path.join(DIRS.logs, "vm-manager.log");
const LOG_AGENT_UI = path.join(DIRS.logs, "agent-ui.log");
const PACKAGE_DEFAULTS_PATH = path.resolve(__dirname, "..", "defaults.json");

function defaults() {
  return {
    version: 1,
    vmManagerBin: path.join(DIRS.bin, "DCNVMManager"),
    agentUIBin: path.join(DIRS.bin, "dcn-agent-ui"),
    socketPath: "/tmp/dcn-agent.sock",
    uiPort: 7071,
    vmNetworkMode: "none",
    assetsManifestUrl: "",
    assetsVersion: "",
    assetsDir: DIRS.cache,
    coordinatorApiUrl: "http://127.0.0.1:6060",
    coordinatorWsUrl: "ws://127.0.0.1:6060/ws/node",
    maxCPUCores: 4,
    maxMemoryGB: 8,
    maxConcurrentJobs: 2,
    heartbeatSeconds: 10,
  };
}

async function main() {
  const argv = process.argv.slice(2);
  const command = (argv[0] || "help").toLowerCase();
  const flags = parseFlags(argv.slice(1));

  switch (command) {
    case "install":
      await cmdInstall(flags);
      return;
    case "start":
      await cmdStart(flags);
      return;
    case "stop":
      await cmdStop();
      return;
    case "status":
      await cmdStatus();
      return;
    case "help":
    case "-h":
    case "--help":
      printHelp();
      return;
    default:
      throw new Error(`unknown command: ${command}`);
  }
}

function printHelp() {
  console.log(`aircloud-agent

Usage:
  aircloud-agent install [options]
  aircloud-agent start
  aircloud-agent stop
  aircloud-agent status

Install options:
  --manifest-url <url-or-path>        VM asset manifest URL/path
  --assets-version <version>          VM asset version id
  --arch <arm64|amd64>                Target artifact arch override
  --vm-manager-url <url>              Prebuilt DCNVMManager binary URL
  --agent-ui-url <url>                Prebuilt dcn-agent-ui binary URL
  --coordinator-api-url <url>         Coordinator API URL (default: http://127.0.0.1:6060)
  --coordinator-ws-url <url>          Coordinator node WS URL (default: ws://127.0.0.1:6060/ws/node)
  --ui-port <port>                    Local provider UI port (default: 7071)
  --cpu <cores>                       Default max CPU cores for provider (default: 4)
  --memory-gb <gb>                    Default max memory GB (default: 8)
  --concurrency <n>                   Default max concurrent jobs (default: 2)
  --heartbeat-seconds <n>             Default heartbeat seconds (default: 10)
  --dev-root <path>                   Local repo root fallback for dev install

Notes:
  - For production distribution, provide prebuilt binary URLs.
  - If URLs are omitted, install falls back to local build from --dev-root or current repo.
  - start launches VM manager + agent UI and prints local URL.
`);
}

function parseFlags(args) {
  const out = { _: [] };
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (!arg.startsWith("--")) {
      out._.push(arg);
      continue;
    }
    const key = arg.slice(2);
    const next = args[i + 1];
    if (!next || next.startsWith("--")) {
      out[key] = "true";
      continue;
    }
    out[key] = next;
    i++;
  }
  return out;
}

async function cmdInstall(flags) {
  ensureDirs();
  const pkgDefaults = loadPackageDefaults();
  const cfg = { ...defaults(), ...readConfig() };
  const targetArch = normalizeTargetArch(
    stringFlag(flags, "arch", process.env.AIRCLOUD_ARCH || process.env.MAGPIE_ARCH || process.arch)
  );
  const archDefaults = currentArchDefaults(pkgDefaults, targetArch);

  cfg.coordinatorApiUrl = stringFlag(flags, "coordinator-api-url", nonEmpty(pkgDefaults.coordinatorApiUrl, cfg.coordinatorApiUrl));
  cfg.coordinatorWsUrl = stringFlag(flags, "coordinator-ws-url", nonEmpty(pkgDefaults.coordinatorWsUrl, cfg.coordinatorWsUrl));
  cfg.uiPort = intFlag(flags, "ui-port", cfg.uiPort);
  cfg.assetsVersion = stringFlag(flags, "assets-version", nonEmpty(archDefaults.assetsVersion, cfg.assetsVersion));
  cfg.maxCPUCores = intFlag(flags, "cpu", cfg.maxCPUCores);
  cfg.maxMemoryGB = intFlag(flags, "memory-gb", cfg.maxMemoryGB);
  cfg.maxConcurrentJobs = intFlag(flags, "concurrency", cfg.maxConcurrentJobs);
  cfg.heartbeatSeconds = intFlag(flags, "heartbeat-seconds", cfg.heartbeatSeconds);

  const vmManagerURL = stringFlag(
    flags,
    "vm-manager-url",
    nonEmpty(process.env.AIRCLOUD_VM_MANAGER_URL || process.env.MAGPIE_VM_MANAGER_URL, archDefaults.vmManagerUrl)
  );
  const agentUiURL = stringFlag(
    flags,
    "agent-ui-url",
    nonEmpty(process.env.AIRCLOUD_AGENT_UI_URL || process.env.MAGPIE_AGENT_UI_URL, archDefaults.agentUiUrl)
  );
  const manifestInput = stringFlag(
    flags,
    "manifest-url",
    nonEmpty(process.env.AIRCLOUD_ASSETS_MANIFEST_URL || process.env.MAGPIE_ASSETS_MANIFEST_URL, archDefaults.manifestUrl)
  );
  const devRoot = resolveDevRoot(
    stringFlag(flags, "dev-root", process.env.AIRCLOUD_DEV_ROOT || process.env.MAGPIE_DEV_ROOT || "")
  );

  if (vmManagerURL) {
    await downloadToFile(vmManagerURL, cfg.vmManagerBin, 0o755);
  } else {
    if (!devRoot) {
      throw new Error("missing --vm-manager-url (or set AIRCLOUD_VM_MANAGER_URL).");
    }
    installVmManagerFromDevRoot(devRoot, cfg.vmManagerBin);
  }

  if (agentUiURL) {
    await downloadToFile(agentUiURL, cfg.agentUIBin, 0o755);
  } else {
    if (!devRoot) {
      throw new Error("missing --agent-ui-url (or set AIRCLOUD_AGENT_UI_URL).");
    }
    installAgentUiFromDevRoot(devRoot, cfg.agentUIBin);
  }

  if (manifestInput) {
    cfg.assetsManifestUrl = normalizeManifestInput(manifestInput);
  } else {
    if (!devRoot) {
      throw new Error("missing --manifest-url (or set AIRCLOUD_ASSETS_MANIFEST_URL).");
    }
    const prepared = prepareAssetsFromDevRoot(devRoot, cfg.assetsVersion || "");
    cfg.assetsManifestUrl = prepared.manifestPath;
    if (!cfg.assetsVersion) {
      cfg.assetsVersion = prepared.version;
    }
  }

  writeConfig(cfg);
  writeAgentHints(cfg);

  console.log("install complete");
  console.log(`config: ${CONFIG_PATH}`);
  console.log(`vm manager: ${cfg.vmManagerBin}`);
  console.log(`agent ui: ${cfg.agentUIBin}`);
  console.log(`asset manifest: ${cfg.assetsManifestUrl}`);
  console.log("");
  console.log("next:");
  console.log("  aircloud-agent start");
}

function loadPackageDefaults() {
  if (!fs.existsSync(PACKAGE_DEFAULTS_PATH)) {
    return {};
  }
  try {
    const parsed = JSON.parse(fs.readFileSync(PACKAGE_DEFAULTS_PATH, "utf8"));
    if (!parsed || typeof parsed !== "object") {
      return {};
    }
    return parsed;
  } catch {
    return {};
  }
}

function currentArchDefaults(pkgDefaults, arch) {
  if (arch === "arm64") {
    return normalizeDefaultBlock(pkgDefaults.arm64);
  }
  if (arch === "amd64") {
    return normalizeDefaultBlock(pkgDefaults.amd64);
  }
  return {};
}

function normalizeTargetArch(raw) {
  const v = String(raw || "").trim().toLowerCase();
  if (v === "arm64" || v === "aarch64") {
    return "arm64";
  }
  if (v === "x64" || v === "amd64" || v === "x86_64") {
    return "amd64";
  }
  return "arm64";
}

function normalizeDefaultBlock(v) {
  if (!v || typeof v !== "object") {
    return {};
  }
  return {
    vmManagerUrl: nonEmpty(v.vmManagerUrl, ""),
    agentUiUrl: nonEmpty(v.agentUiUrl, ""),
    manifestUrl: nonEmpty(v.manifestUrl, ""),
    assetsVersion: nonEmpty(v.assetsVersion, ""),
  };
}

function nonEmpty(first, fallback) {
  if (typeof first === "string" && first.trim()) {
    return first.trim();
  }
  return fallback;
}

async function cmdStart() {
  ensureDirs();
  const cfg = { ...defaults(), ...readConfig() };
  if (!cfg.assetsManifestUrl) {
    throw new Error(`missing assetsManifestUrl in ${CONFIG_PATH}. Run: aircloud-agent install`);
  }
  if (!isExecutable(cfg.vmManagerBin)) {
    throw new Error(`vm manager binary missing: ${cfg.vmManagerBin}. Run: aircloud-agent install`);
  }
  if (!isExecutable(cfg.agentUIBin)) {
    throw new Error(`agent ui binary missing: ${cfg.agentUIBin}. Run: aircloud-agent install`);
  }

  startProcess({
    name: "vm-manager",
    pidFile: PID_VM_MANAGER,
    logFile: LOG_VM_MANAGER,
    command: cfg.vmManagerBin,
    args: buildVmManagerArgs(cfg),
    env: {},
  });

  startProcess({
    name: "agent-ui",
    pidFile: PID_AGENT_UI,
    logFile: LOG_AGENT_UI,
    command: cfg.agentUIBin,
    args: [],
    env: {
      PORT: String(cfg.uiPort),
    },
  });

  console.log("aircloud Mac agent started");
  console.log(`provider ui: http://127.0.0.1:${cfg.uiPort}/`);
  console.log(`socket path: ${cfg.socketPath}`);
  console.log(`logs: ${DIRS.logs}`);
  console.log("");
  console.log("provider flow:");
  console.log("  1) Open the local Provider UI");
  console.log("  2) Login with wallet");
  console.log("  3) Set capacity");
  console.log("  4) Click Connect");
}

async function cmdStop() {
  stopProcess("agent-ui", PID_AGENT_UI);
  stopProcess("vm-manager", PID_VM_MANAGER);
}

async function cmdStatus() {
  const cfg = { ...defaults(), ...readConfig() };
  const vm = readRunningPid(PID_VM_MANAGER);
  const ui = readRunningPid(PID_AGENT_UI);
  console.log(`config: ${CONFIG_PATH}`);
  console.log(`vm-manager: ${vm ? `running (pid ${vm})` : "stopped"}`);
  console.log(`agent-ui: ${ui ? `running (pid ${ui})` : "stopped"}`);
  if (ui) {
    console.log(`provider ui: http://127.0.0.1:${cfg.uiPort}/`);
  }
}

function buildVmManagerArgs(cfg) {
  const args = [
    "--socket-path",
    cfg.socketPath,
    "--vm-network-mode",
    cfg.vmNetworkMode || "none",
    "--assets-manifest-url",
    cfg.assetsManifestUrl,
    "--assets-dir",
    cfg.assetsDir,
  ];
  if (cfg.assetsVersion) {
    args.push("--assets-version", cfg.assetsVersion);
  }
  return args;
}

function stringFlag(flags, name, fallback) {
  const v = flags[name];
  if (typeof v !== "string" || !v.trim()) {
    return fallback;
  }
  return v.trim();
}

function intFlag(flags, name, fallback) {
  const raw = flags[name];
  if (typeof raw !== "string" || !raw.trim()) {
    return fallback;
  }
  const n = Number(raw);
  if (!Number.isFinite(n) || n <= 0) {
    throw new Error(`invalid --${name}: ${raw}`);
  }
  return Math.floor(n);
}

function ensureDirs() {
  fs.mkdirSync(APP_HOME, { recursive: true, mode: 0o700 });
  for (const d of Object.values(DIRS)) {
    fs.mkdirSync(d, { recursive: true, mode: 0o700 });
  }
}

function readConfig() {
  if (!fs.existsSync(CONFIG_PATH)) {
    return {};
  }
  try {
    const parsed = JSON.parse(fs.readFileSync(CONFIG_PATH, "utf8"));
    if (!parsed || typeof parsed !== "object") {
      return {};
    }
    return parsed;
  } catch {
    return {};
  }
}

function writeConfig(cfg) {
  fs.writeFileSync(CONFIG_PATH, JSON.stringify(cfg, null, 2), { mode: 0o600 });
  try {
    fs.chmodSync(CONFIG_PATH, 0o600);
  } catch {
    // ignore
  }
}

function writeAgentHints(cfg) {
  const hints = [
    `coordinator_api_url: ${cfg.coordinatorApiUrl}`,
    `coordinator_ws_url: ${cfg.coordinatorWsUrl}`,
    `swift_socket_path: ${cfg.socketPath}`,
    `max_cpu_cores: ${cfg.maxCPUCores}`,
    `max_memory_gb: ${cfg.maxMemoryGB}`,
    `max_concurrent_jobs: ${cfg.maxConcurrentJobs}`,
    `heartbeat_seconds: ${cfg.heartbeatSeconds}`,
  ].join("\n");
  fs.writeFileSync(path.join(APP_HOME, "provider-defaults.yaml"), hints + "\n", { mode: 0o600 });
}

function resolveDevRoot(explicit) {
  if (explicit) {
    return validateDevRoot(explicit);
  }
  const fromCwd = findDevRoot(process.cwd());
  if (fromCwd) {
    return fromCwd;
  }
  return "";
}

function findDevRoot(startDir) {
  let current = path.resolve(startDir);
  while (true) {
    const candidate = validateDevRoot(current);
    if (candidate) {
      return candidate;
    }
    const parent = path.dirname(current);
    if (parent === current) {
      return "";
    }
    current = parent;
  }
}

function validateDevRoot(root) {
  const required = [
    path.join(root, "vm-manager-swift"),
    path.join(root, "node-agent-go"),
    path.join(root, "scripts", "prepare_local_vm_assets.sh"),
  ];
  for (const p of required) {
    if (!fs.existsSync(p)) {
      return "";
    }
  }
  return path.resolve(root);
}

function installVmManagerFromDevRoot(devRoot, targetBin) {
  const vmRoot = path.join(devRoot, "vm-manager-swift");
  const candidates = [
    path.join(vmRoot, ".build", "debug", "DCNVMManager"),
    path.join(vmRoot, ".build", "arm64-apple-macosx", "debug", "DCNVMManager"),
    path.join(vmRoot, ".build", "x86_64-apple-macosx", "debug", "DCNVMManager"),
  ];
  let built = candidates.find((p) => fs.existsSync(p));
  if (!built) {
    const swiftCacheRoot = path.join(APP_HOME, "swift-cache");
    const swiftTmp = path.join(APP_HOME, "tmp");
    fs.mkdirSync(swiftCacheRoot, { recursive: true, mode: 0o700 });
    fs.mkdirSync(swiftTmp, { recursive: true, mode: 0o700 });
    runChecked("swift", ["build", "--scratch-path", ".build"], {
      cwd: vmRoot,
      env: {
        ...process.env,
        HOME: APP_HOME,
        TMPDIR: swiftTmp,
        XDG_CACHE_HOME: swiftCacheRoot,
        CLANG_MODULE_CACHE_PATH: path.join(swiftCacheRoot, "clang-module-cache"),
        SWIFTPM_MODULECACHE_OVERRIDE: path.join(swiftCacheRoot, "swiftpm-module-cache"),
        SWIFT_DRIVER_SWIFT_SCAN_CACHE_PATH: path.join(swiftCacheRoot, "swift-scan-cache"),
      },
    });
    built = path.join(vmRoot, ".build", "debug", "DCNVMManager");
  }
  if (!fs.existsSync(built)) {
    throw new Error(`build did not produce ${built}`);
  }
  fs.copyFileSync(built, targetBin);
  fs.chmodSync(targetBin, 0o755);

  const entitlements = path.join(vmRoot, "virtualization.entitlements.plist");
  if (fs.existsSync(entitlements)) {
    runChecked("codesign", ["--force", "--sign", "-", "--entitlements", entitlements, targetBin], {});
  }
}

function installAgentUiFromDevRoot(devRoot, targetBin) {
  const agentRoot = path.join(devRoot, "node-agent-go");
  const localModCache = path.join(agentRoot, ".gomodcache");
  const goCacheRoot = path.join(APP_HOME, "go-cache");
  const goModRoot = fs.existsSync(localModCache) ? localModCache : path.join(APP_HOME, "go-modcache");
  fs.mkdirSync(goCacheRoot, { recursive: true, mode: 0o700 });
  fs.mkdirSync(goModRoot, { recursive: true, mode: 0o700 });
  runChecked("go", ["build", "-o", targetBin, "./cmd/dcn-agent-ui"], {
    cwd: agentRoot,
    env: {
      ...process.env,
      HOME: APP_HOME,
      GOCACHE: goCacheRoot,
      GOMODCACHE: goModRoot,
      GOPROXY: "off",
      GOSUMDB: "off",
    },
  });
  fs.chmodSync(targetBin, 0o755);
}

function prepareAssetsFromDevRoot(devRoot, version) {
  const chosenVersion = version || `local-${process.arch === "arm64" ? "aarch64" : "x86_64"}-v1`;
  const localManifest = path.join(devRoot, "vm-assets", chosenVersion, "vm-assets-manifest.json");
  const outDir = path.join(DIRS.assets, chosenVersion);
  if (fs.existsSync(localManifest)) {
    fs.mkdirSync(path.dirname(outDir), { recursive: true, mode: 0o700 });
    fs.rmSync(outDir, { recursive: true, force: true });
    fs.cpSync(path.join(devRoot, "vm-assets", chosenVersion), outDir, { recursive: true });
    return {
      version: chosenVersion,
      manifestPath: path.join(outDir, "vm-assets-manifest.json"),
    };
  }

  const script = path.join(devRoot, "scripts", "prepare_local_vm_assets.sh");
  const args = ["--version", chosenVersion, "--out-dir", outDir];
  if (process.arch === "x64") {
    args.push("--arch", "x86_64");
  } else {
    args.push("--arch", "aarch64");
  }
  runChecked(script, args, { cwd: devRoot });
  return {
    version: chosenVersion,
    manifestPath: path.join(outDir, "vm-assets-manifest.json"),
  };
}

function normalizeManifestInput(v) {
  if (/^https?:\/\//i.test(v)) {
    return v;
  }
  return path.resolve(v);
}

function runChecked(cmd, args, options) {
  const result = childProcess.spawnSync(cmd, args, {
    stdio: "pipe",
    encoding: "utf8",
    ...options,
  });
  if (result.status === 0) {
    return;
  }
  const stderr = (result.stderr || "").trim();
  const stdout = (result.stdout || "").trim();
  const details = stderr || stdout || `exit code ${result.status}`;
  throw new Error(`${cmd} ${args.join(" ")} failed: ${details}`);
}

function isExecutable(file) {
  try {
    fs.accessSync(file, fs.constants.X_OK);
    return true;
  } catch {
    return false;
  }
}

function startProcess(opts) {
  const existing = readRunningPid(opts.pidFile);
  if (existing) {
    console.log(`${opts.name} already running (pid ${existing})`);
    return;
  }

  const out = fs.openSync(opts.logFile, "a");
  const child = childProcess.spawn(opts.command, opts.args, {
    detached: true,
    stdio: ["ignore", out, out],
    env: { ...process.env, ...opts.env },
  });
  child.unref();
  fs.writeFileSync(opts.pidFile, String(child.pid), { mode: 0o600 });
}

function readRunningPid(pidFile) {
  if (!fs.existsSync(pidFile)) {
    return 0;
  }
  const raw = fs.readFileSync(pidFile, "utf8").trim();
  const pid = Number(raw);
  if (!Number.isInteger(pid) || pid <= 0) {
    return 0;
  }
  try {
    process.kill(pid, 0);
    return pid;
  } catch {
    return 0;
  }
}

function stopProcess(name, pidFile) {
  const pid = readRunningPid(pidFile);
  if (!pid) {
    console.log(`${name} already stopped`);
    try {
      fs.unlinkSync(pidFile);
    } catch {
      // ignore
    }
    return;
  }
  try {
    process.kill(pid, "SIGTERM");
    console.log(`stopped ${name} (pid ${pid})`);
  } catch (err) {
    console.log(`failed stopping ${name} (pid ${pid}): ${err.message}`);
  }
  try {
    fs.unlinkSync(pidFile);
  } catch {
    // ignore
  }
}

async function downloadToFile(url, destPath, mode) {
  if (!/^https?:\/\//i.test(url)) {
    const sourcePath = path.resolve(url);
    if (!fs.existsSync(sourcePath)) {
      throw new Error(`download source does not exist: ${sourcePath}`);
    }
    fs.copyFileSync(sourcePath, destPath);
    if (mode) {
      fs.chmodSync(destPath, mode);
    }
    return;
  }

  await new Promise((resolve, reject) => {
    const client = url.startsWith("https://") ? https : http;
    client
      .get(url, (res) => {
        if (res.statusCode >= 300 && res.statusCode < 400 && res.headers.location) {
          downloadToFile(res.headers.location, destPath, mode).then(resolve, reject);
          return;
        }
        if (res.statusCode !== 200) {
          reject(new Error(`download failed ${url}: HTTP ${res.statusCode}`));
          res.resume();
          return;
        }
        const out = fs.createWriteStream(destPath, { mode: mode || 0o644 });
        res.pipe(out);
        out.on("finish", () => {
          out.close(() => {
            if (mode) {
              try {
                fs.chmodSync(destPath, mode);
              } catch {
                // ignore
              }
            }
            resolve();
          });
        });
        out.on("error", (err) => reject(err));
      })
      .on("error", (err) => reject(err));
  });
}

module.exports = { main };
