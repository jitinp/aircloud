package ui

import "net/http"

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Aircloud Mac Agent</title>
  <style>
    @import url("https://fonts.googleapis.com/css2?family=Sora:wght@400;600;700&family=IBM+Plex+Mono:wght@400;500&display=swap");

    :root {
      --bg: #090c14;
      --panel: #101726;
      --panel2: #141f33;
      --line: #293956;
      --ink: #e9f0ff;
      --muted: #9eb0d0;
      --teal: #2dd4bf;
      --blue: #60a5fa;
      --rose: #fb7185;
    }

    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      overflow-x: hidden;
      font-family: "Sora", system-ui, sans-serif;
      color: var(--ink);
      background:
        radial-gradient(700px 260px at 8% -10%, rgba(45,212,191,0.16), transparent 58%),
        radial-gradient(760px 300px at 94% -16%, rgba(96,165,250,0.2), transparent 58%),
        var(--bg);
    }

    body::before {
      content: "";
      position: fixed;
      inset: 0;
      pointer-events: none;
      opacity: 0.2;
      background-image:
        repeating-linear-gradient(0deg, rgba(255,255,255,0.04) 0px, rgba(255,255,255,0.04) 1px, transparent 1px, transparent 22px),
        repeating-linear-gradient(90deg, rgba(255,255,255,0.03) 0px, rgba(255,255,255,0.03) 1px, transparent 1px, transparent 22px);
      mask-image: radial-gradient(circle at center, black 45%, transparent 95%);
    }

    .app {
      position: relative;
      z-index: 1;
      max-width: 1120px;
      margin: 26px auto 44px;
      padding: 0 16px;
    }

    .header {
      display: flex;
      align-items: flex-end;
      justify-content: space-between;
      gap: 14px;
      margin-bottom: 16px;
      flex-wrap: wrap;
    }

    .header h1 {
      margin: 0;
      font-size: 40px;
      letter-spacing: -0.03em;
      line-height: 1;
    }

    .header p {
      margin: 6px 0 0;
      color: var(--muted);
      font-size: 13px;
    }

    .steps {
      display: grid;
      grid-template-columns: 1fr;
      gap: 12px;
    }

    .card {
      border: 1px solid var(--line);
      border-radius: 16px;
      background: linear-gradient(180deg, rgba(255,255,255,0.02), transparent), var(--panel);
      box-shadow: 0 16px 28px rgba(0,0,0,0.35);
      padding: 14px;
    }

    .head-row {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: 10px;
      flex-wrap: wrap;
      margin-bottom: 10px;
    }

    .head-row h2 {
      margin: 0;
      font-size: 24px;
      letter-spacing: -0.02em;
    }

    .hint {
      color: var(--muted);
      font-size: 12px;
    }

    .grid2, .grid3 {
      display: grid;
      gap: 10px;
      margin-bottom: 10px;
    }
    .grid2 { grid-template-columns: 1fr 1fr; }
    .grid3 { grid-template-columns: 1fr 1fr 1fr; }
    @media (max-width: 840px) {
      .grid2, .grid3 { grid-template-columns: 1fr; }
    }

    label {
      display: block;
      margin-bottom: 6px;
      color: var(--muted);
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: 0.08em;
    }

    input, select {
      width: 100%;
      min-width: 0;
      border: 1px solid var(--line);
      border-radius: 10px;
      background: var(--panel2);
      color: var(--ink);
      padding: 10px 11px;
      font-size: 14px;
      outline: none;
    }

    input:focus, select:focus {
      border-color: var(--blue);
      box-shadow: 0 0 0 3px rgba(96,165,250,0.18);
    }

    .mono { font-family: "IBM Plex Mono", Menlo, monospace; }

    .btns {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      margin-top: 8px;
      margin-bottom: 10px;
    }

    button {
      border: 0;
      border-radius: 10px;
      padding: 10px 13px;
      cursor: pointer;
      font-weight: 700;
      font-family: "Sora", sans-serif;
      background: var(--teal);
      color: #032324;
    }

    button.alt { background: var(--blue); color: #eef5ff; }
    button.ghost {
      background: transparent;
      color: var(--ink);
      border: 1px solid var(--line);
    }

    .status {
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 9px 10px;
      background: rgba(12, 18, 30, 0.78);
      color: var(--muted);
      font-size: 13px;
      min-height: 40px;
      display: flex;
      align-items: center;
    }

    .status.bad {
      color: var(--rose);
      border-color: rgba(251,113,133,0.5);
    }

    .split {
      display: grid;
      grid-template-columns: 1fr auto;
      gap: 8px;
      align-items: center;
    }

    .chips {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      margin-top: 8px;
    }

    .chip {
      border: 1px solid var(--line);
      border-radius: 999px;
      padding: 6px 10px;
      font-size: 12px;
      color: var(--muted);
      background: rgba(10, 15, 25, 0.72);
    }

    .chip.ok { color: #5eead4; }
    .chip.off { color: #fda4af; }

    details {
      margin-top: 8px;
      border: 1px solid var(--line);
      border-radius: 10px;
      padding: 9px 10px;
      background: rgba(10, 15, 25, 0.75);
    }

    summary { cursor: pointer; color: var(--muted); font-size: 12px; }

    .stats {
      display: grid;
      grid-template-columns: repeat(4, minmax(0,1fr));
      gap: 10px;
      margin-top: 10px;
    }
    @media (max-width: 980px) {
      .stats { grid-template-columns: repeat(2, minmax(0,1fr)); }
    }
    @media (max-width: 520px) {
      .stats { grid-template-columns: 1fr; }
    }

    .stat {
      border: 1px solid var(--line);
      border-radius: 12px;
      padding: 10px;
      background: rgba(10, 15, 25, 0.75);
    }

    .stat .k {
      color: var(--muted);
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: 0.08em;
    }

    .stat .v {
      margin-top: 3px;
      font-family: "IBM Plex Mono", Menlo, monospace;
      font-size: 24px;
      line-height: 1;
    }

    .foot {
      margin-top: 8px;
      color: var(--muted);
      font-size: 12px;
    }
  </style>
</head>
<body>
  <div class="app">
    <div class="header">
      <div>
        <h1>Aircloud Mac Agent</h1>
        <p>This page belongs to a provider Mac. Log in, set shared capacity, connect to the Aircloud coordinator, and monitor local usage.</p>
      </div>
    </div>

    <div class="steps">
      <section class="card">
        <div class="head-row">
          <h2>1. Login</h2>
          <div class="hint">Wallet identity for provider session</div>
        </div>

        <div class="grid3">
          <div>
            <label for="coordinatorApiUrl">Coordinator API URL</label>
            <input id="coordinatorApiUrl" value="http://127.0.0.1:6060" />
          </div>
          <div>
            <label for="walletType">Wallet</label>
            <select id="walletType">
              <option value="metamask">MetaMask</option>
              <option value="coinbase">Coinbase Wallet</option>
              <option value="auto">Auto Detect</option>
            </select>
          </div>
          <div>
            <label for="network">Network</label>
            <select id="network">
              <option value="8453">Base Mainnet (8453)</option>
              <option value="84532">Base Sepolia (84532)</option>
            </select>
          </div>
        </div>

        <div class="btns">
          <button id="loginBtn">Connect Wallet</button>
          <button id="sessionBtn" class="ghost">Check Session</button>
          <button id="logoutBtn" class="ghost">Logout</button>
        </div>

        <div id="loginStatus" class="status">Not logged in.</div>

        <div class="grid2" style="margin-top:10px;">
          <div>
            <label for="providerAddress">Provider Address</label>
            <input id="providerAddress" class="mono" readonly />
          </div>
          <div>
            <label for="providerTokenTtl">Token TTL Seconds</label>
            <input id="providerTokenTtl" class="mono" readonly />
          </div>
        </div>

        <label for="providerTokenView">Provider API Key</label>
        <div class="split">
          <input id="providerTokenView" class="mono" readonly />
          <button id="toggleTokenBtn" class="ghost" type="button">Reveal</button>
        </div>
      </section>

      <section class="card">
        <div class="head-row">
          <h2>2. Define Capacity</h2>
          <div class="hint">Set what this machine contributes</div>
        </div>

        <div class="grid3">
          <div>
            <label for="coordinatorWsUrl">Coordinator WS URL</label>
            <input id="coordinatorWsUrl" value="ws://127.0.0.1:6060/ws/node" />
          </div>
          <div>
            <label for="nodeId">Node ID</label>
            <input id="nodeId" value="node-local-1" />
          </div>
          <div>
            <label for="maxCpu">CPU Cores</label>
            <input id="maxCpu" type="number" min="1" value="4" />
          </div>
        </div>

        <div class="grid3">
          <div>
            <label for="maxMem">Memory GB</label>
            <input id="maxMem" type="number" min="1" value="8" />
          </div>
          <div>
            <label for="maxConc">Max Concurrent Jobs</label>
            <input id="maxConc" type="number" min="1" value="2" />
          </div>
          <div>
            <label for="devApiKey">Dev API Key (fallback)</label>
            <input id="devApiKey" value="dev-api-key" />
          </div>
        </div>

        <details>
          <summary>Advanced</summary>
          <div class="grid3" style="margin-top:10px;">
            <div>
              <label for="swiftSocket">Swift Socket Path</label>
              <input id="swiftSocket" value="/tmp/dcn-agent.sock" />
            </div>
            <div>
              <label for="heartbeat">Heartbeat Seconds</label>
              <input id="heartbeat" type="number" min="1" value="10" />
            </div>
            <div>
              <label for="nodeJwt">Node JWT (optional)</label>
              <input id="nodeJwt" value="" />
            </div>
          </div>
        </details>

        <div class="btns">
          <button id="connectAgentBtn">Connect Agent</button>
          <button id="disconnectAgentBtn" class="alt">Disconnect</button>
        </div>

        <div id="agentStatus" class="status">Agent idle.</div>

        <div class="chips">
          <div id="chipConn" class="chip off">Disconnected</div>
          <div id="chipNode" class="chip">Node: -</div>
          <div id="chipCap" class="chip">Capacity: -</div>
        </div>
      </section>

      <section class="card">
        <div class="head-row">
          <h2>3. Live Stats</h2>
          <div class="hint">Registered capacity, jobs, utilization</div>
        </div>

        <div class="stats">
          <div class="stat">
            <div class="k">Running Jobs</div>
            <div class="v" id="sRunningJobs">0</div>
          </div>
          <div class="stat">
            <div class="k">Utilization %</div>
            <div class="v" id="sUtil">0</div>
          </div>
          <div class="stat">
            <div class="k">Jobs Processed</div>
            <div class="v" id="sTotalJobs">0</div>
          </div>
          <div class="stat">
            <div class="k">Job Seconds</div>
            <div class="v" id="sJobSeconds">0</div>
          </div>
          <div class="stat">
            <div class="k">CPU Core-Seconds</div>
            <div class="v" id="sCoreSeconds">0</div>
          </div>
          <div class="stat">
            <div class="k">Failed Jobs</div>
            <div class="v" id="sFailedJobs">0</div>
          </div>
          <div class="stat">
            <div class="k">Online Nodes</div>
            <div class="v" id="sOnlineNodes">0</div>
          </div>
          <div class="stat">
            <div class="k">Available CPU</div>
            <div class="v" id="sAvailCpu">0</div>
          </div>
        </div>

        <div class="foot" id="statsFoot">Last update: -</div>
      </section>
    </div>
  </div>

  <script>
    const $ = (id) => document.getElementById(id);

    let providerToken = "";
    let providerAddress = "";
    let revealToken = false;

    function nowLabel() {
      return new Date().toLocaleTimeString();
    }

    function setText(id, value) {
      const el = $(id);
      if (el) {
        el.textContent = String(value);
      }
    }

    function setStatus(id, msg, bad = false) {
      const el = $(id);
      if (!el) return;
      el.textContent = msg;
      el.className = "status" + (bad ? " bad" : "");
    }

    function maskToken(token) {
      if (!token) return "";
      if (token.length <= 18) return token;
      return token.slice(0, 8) + "..." + token.slice(-6);
    }

    function renderToken() {
      $("providerTokenView").value = revealToken ? providerToken : maskToken(providerToken);
      $("toggleTokenBtn").textContent = revealToken ? "Hide" : "Reveal";
    }

    function coordinatorApi() {
      return $("coordinatorApiUrl").value.trim();
    }

    function authTokenOrApiKey() {
      return {
        auth_token: providerToken || "",
        api_key: providerToken ? "" : $("devApiKey").value.trim(),
      };
    }

    function deriveAPIFromWS(wsUrl) {
      try {
        const u = new URL(wsUrl);
        const scheme = u.protocol === "wss:" ? "https:" : "http:";
        return scheme + "//" + u.host;
      } catch (_) {
        return "http://127.0.0.1:6060";
      }
    }

    function getProvider() {
      const eth = window.ethereum;
      if (!eth) return null;

      const requested = $("walletType").value;
      const providers = eth.providers || [eth];

      if (requested === "metamask") return providers.find((p) => p.isMetaMask) || null;
      if (requested === "coinbase") return providers.find((p) => p.isCoinbaseWallet) || null;
      return providers[0] || null;
    }

    function networkConfig(chainId) {
      if (chainId === 8453) {
        return {
          chainIdHex: "0x2105",
          addParams: {
            chainId: "0x2105",
            chainName: "Base",
            nativeCurrency: { name: "Ether", symbol: "ETH", decimals: 18 },
            rpcUrls: ["https://mainnet.base.org"],
            blockExplorerUrls: ["https://basescan.org"],
          },
        };
      }
      return {
        chainIdHex: "0x14a34",
        addParams: {
          chainId: "0x14a34",
          chainName: "Base Sepolia",
          nativeCurrency: { name: "Ether", symbol: "ETH", decimals: 18 },
          rpcUrls: ["https://sepolia.base.org"],
          blockExplorerUrls: ["https://sepolia.basescan.org"],
        },
      };
    }

    async function switchToBase(provider, chainId) {
      const cfg = networkConfig(chainId);
      try {
        await provider.request({ method: "wallet_switchEthereumChain", params: [{ chainId: cfg.chainIdHex }] });
      } catch (err) {
        if (err && err.code === 4902) {
          await provider.request({ method: "wallet_addEthereumChain", params: [cfg.addParams] });
          return;
        }
        throw err;
      }
    }

    async function loginWallet() {
      try {
        const provider = getProvider();
        if (!provider) {
          setStatus("loginStatus", "Wallet extension not found.", true);
          return;
        }

        const api = coordinatorApi();
        const chainId = Number($("network").value);
        await switchToBase(provider, chainId);

        const accounts = await provider.request({ method: "eth_requestAccounts" });
        const address = accounts && accounts[0];
        if (!address) {
          setStatus("loginStatus", "Wallet did not return an address.", true);
          return;
        }

        const challengeRes = await fetch("/api/auth/challenge", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({
            coordinator_api_url: api,
            address,
            chain_id: chainId,
          }),
        });
        if (!challengeRes.ok) {
          setStatus("loginStatus", "Challenge failed.", true);
          return;
        }
        const challenge = await challengeRes.json();

        const signature = await provider.request({ method: "personal_sign", params: [challenge.message, address] });

        const verifyRes = await fetch("/api/auth/verify", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({
            coordinator_api_url: api,
            address,
            message: challenge.message,
            signature,
          }),
        });
        if (!verifyRes.ok) {
          setStatus("loginStatus", "Verify failed.", true);
          return;
        }

        const verify = await verifyRes.json();
        providerToken = verify.access_token || "";
        providerAddress = verify.address || address;
        revealToken = false;

        localStorage.setItem("aircloud_provider_token", providerToken);
        localStorage.setItem("aircloud_provider_address", providerAddress);

        $("providerAddress").value = providerAddress;
        $("providerTokenTtl").value = String(verify.expires_in || "");
        renderToken();

        setStatus("loginStatus", "Logged in.");
        refreshAll();
      } catch (err) {
        setStatus("loginStatus", "Wallet login error.", true);
      }
    }

    async function checkSession() {
      try {
        const api = coordinatorApi();
        const payload = {
          coordinator_api_url: api,
          auth_token: providerToken || "",
          api_key: providerToken ? "" : $("devApiKey").value.trim(),
        };

        const res = await fetch("/api/auth/me", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify(payload),
        });
        if (!res.ok) {
          setStatus("loginStatus", "Session not active.", true);
          return;
        }
        const me = await res.json();
        if (me && me.address) {
          providerAddress = me.address;
          $("providerAddress").value = me.address;
        }
        setStatus("loginStatus", "Session active.");
      } catch (_) {
        setStatus("loginStatus", "Session check failed.", true);
      }
    }

    function logoutSession() {
      providerToken = "";
      providerAddress = "";
      revealToken = false;
      localStorage.removeItem("aircloud_provider_token");
      localStorage.removeItem("aircloud_provider_address");
      localStorage.removeItem("magpie_provider_token");
      localStorage.removeItem("magpie_provider_address");
      $("providerAddress").value = "";
      $("providerTokenTtl").value = "";
      renderToken();
      setStatus("loginStatus", "Logged out locally.");
      refreshAll();
    }

    async function connectAgent() {
      const payload = {
        coordinator_ws_url: $("coordinatorWsUrl").value.trim(),
        node_id: $("nodeId").value.trim(),
        node_jwt: $("nodeJwt").value.trim(),
        swift_socket_path: $("swiftSocket").value.trim(),
        max_cpu_cores: Number($("maxCpu").value || 1),
        max_memory_gb: Number($("maxMem").value || 1),
        max_concurrent_jobs: Number($("maxConc").value || 1),
        heartbeat_seconds: Number($("heartbeat").value || 10),
      };

      const res = await fetch("/api/connect", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(payload),
      });
      const txt = await res.text();
      if (!res.ok) {
        setStatus("agentStatus", "Connect failed: " + txt, true);
        return;
      }
      setStatus("agentStatus", "Agent connecting...");
      refreshAll();
    }

    async function disconnectAgent() {
      const res = await fetch("/api/disconnect", { method: "POST" });
      const txt = await res.text();
      if (!res.ok) {
        setStatus("agentStatus", "Disconnect failed: " + txt, true);
        return;
      }
      setStatus("agentStatus", "Agent disconnected.");
      refreshAll();
    }

    async function refreshState() {
      try {
        const res = await fetch("/api/state");
        if (!res.ok) return;
        const state = await res.json();

        const running = !!state.running;
        const cfg = state.config || {};

        const cap = String(cfg.max_cpu_cores || 0) + "c / " + String(cfg.max_memory_gb || 0) + "g / " + String(cfg.max_concurrent_jobs || 0) + "q";
        setText("chipCap", "Capacity: " + cap);
        setText("chipNode", "Node: " + (cfg.node_id || "-"));

        const chipConn = $("chipConn");
        chipConn.textContent = running ? "Connected" : "Disconnected";
        chipConn.className = "chip " + (running ? "ok" : "off");

        if (running) {
          setStatus("agentStatus", "Connected to coordinator.");
        } else if (state.last_error) {
          setStatus("agentStatus", "Disconnected: " + state.last_error, true);
        }
      } catch (_) {}
    }

    async function refreshTelemetry() {
      try {
        const payload = {
          coordinator_api_url: coordinatorApi(),
          node_id: $("nodeId").value.trim(),
          ...authTokenOrApiKey(),
        };
        const res = await fetch("/api/telemetry", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify(payload),
        });
        if (!res.ok) return;
        const data = await res.json();

        const node = data.node || {};
        const usage = data.usage || {};
        const cap = data.capacity || {};

        setText("sRunningJobs", node.running_jobs || 0);
        setText("sUtil", (Number(data.utilization_percent || 0)).toFixed(0));
        setText("sTotalJobs", usage.total_jobs || 0);
        setText("sJobSeconds", usage.total_duration_seconds || 0);
        setText("sCoreSeconds", usage.total_cpu_core_seconds || 0);
        setText("sFailedJobs", usage.jobs_failed || 0);
        setText("sOnlineNodes", cap.online_nodes || 0);
        setText("sAvailCpu", cap.online_cpu_cores || 0);

        setText("statsFoot", "Last update: " + nowLabel());
      } catch (_) {}
    }

    async function refreshAll() {
      await refreshState();
      await refreshTelemetry();
    }

    $("loginBtn").addEventListener("click", loginWallet);
    $("sessionBtn").addEventListener("click", checkSession);
    $("logoutBtn").addEventListener("click", logoutSession);
    $("toggleTokenBtn").addEventListener("click", () => {
      revealToken = !revealToken;
      renderToken();
    });

    $("connectAgentBtn").addEventListener("click", connectAgent);
    $("disconnectAgentBtn").addEventListener("click", disconnectAgent);

    $("coordinatorWsUrl").addEventListener("input", () => {
      $("coordinatorApiUrl").value = deriveAPIFromWS($("coordinatorWsUrl").value.trim());
    });

    const savedToken = localStorage.getItem("aircloud_provider_token") || localStorage.getItem("magpie_provider_token") || "";
    const savedAddr = localStorage.getItem("aircloud_provider_address") || localStorage.getItem("magpie_provider_address") || "";
    if (savedToken && !savedToken.startsWith("eyJ")) {
      providerToken = savedToken;
      providerAddress = savedAddr;
      $("providerAddress").value = savedAddr;
      setStatus("loginStatus", "Using saved provider session.");
    } else if (savedToken) {
      localStorage.removeItem("aircloud_provider_token");
      localStorage.removeItem("aircloud_provider_address");
      localStorage.removeItem("magpie_provider_token");
      localStorage.removeItem("magpie_provider_address");
      setStatus("loginStatus", "Legacy token removed. Login again.", true);
    }

    renderToken();
    refreshAll();
    setInterval(refreshAll, 5000);
  </script>
</body>
</html>`

func ServeDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/ui" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(dashboardHTML))
}
