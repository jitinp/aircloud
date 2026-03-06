package ui

import "net/http"

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Aircloud Coordinator</title>
  <style>
    @import url("https://fonts.googleapis.com/css2?family=Sora:wght@400;600;700&family=IBM+Plex+Mono:wght@400;500&display=swap");

    :root {
      --bg: #0b1020;
      --panel: #111623;
      --panel-soft: #151d31;
      --line: #26314a;
      --ink: #edf2ff;
      --muted: #98a5c2;
      --teal: #2dd4bf;
      --blue: #60a5fa;
      --pink: #f472b6;
      --danger: #ff7f95;
    }

    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      overflow-x: hidden;
      font-family: "Sora", system-ui, sans-serif;
      color: var(--ink);
      background-color: var(--bg);
    }

    .app {
      position: relative;
      z-index: 1;
      max-width: 1080px;
      margin: 28px auto 42px;
      padding: 0 16px;
    }

    .top {
      display: flex;
      align-items: flex-end;
      justify-content: space-between;
      gap: 14px;
      margin-bottom: 18px;
      flex-wrap: wrap;
    }

    .brand h1 {
      margin: 0;
      font-size: 40px;
      letter-spacing: -0.03em;
      line-height: 1;
    }
    .brand p {
      margin: 6px 0 0;
      color: var(--muted);
      font-size: 13px;
    }

    .top-links { display: flex; gap: 8px; flex-wrap: wrap; }
    .top-links a {
      text-decoration: none;
      color: var(--muted);
      border: 1px solid var(--line);
      border-radius: 999px;
      padding: 6px 11px;
      font-size: 12px;
      background: rgba(16, 22, 35, 0.8);
    }

    .layout {
      display: grid;
      grid-template-columns: 1.75fr 1fr;
      gap: 14px;
      align-items: start;
    }

    @media (max-width: 960px) {
      .layout { grid-template-columns: 1fr; }
    }

    .card {
      border: 1px solid var(--line);
      border-radius: 16px;
      background: linear-gradient(180deg, rgba(255,255,255,0.02), transparent), var(--panel);
      box-shadow: 0 16px 28px rgba(0, 0, 0, 0.35);
    }

    .pad { padding: 16px; }

    .title {
      margin: 0 0 10px;
      font-size: 26px;
      letter-spacing: -0.02em;
    }
    .sub {
      color: var(--muted);
      font-size: 13px;
      margin-bottom: 14px;
    }

    .row2, .row3 {
      display: grid;
      gap: 10px;
      margin-bottom: 10px;
    }
    .row2 { grid-template-columns: 1fr 1fr; }
    .row3 { grid-template-columns: 1fr 1fr 1fr; }
    @media (max-width: 760px) {
      .row2, .row3 { grid-template-columns: 1fr; }
    }

    label {
      display: block;
      margin-bottom: 6px;
      font-size: 11px;
      color: var(--muted);
      text-transform: uppercase;
      letter-spacing: 0.08em;
    }

    input, select {
      width: 100%;
      border: 1px solid var(--line);
      border-radius: 10px;
      background: var(--panel-soft);
      color: var(--ink);
      padding: 10px 11px;
      font-size: 14px;
      outline: none;
      min-width: 0;
    }

    input:focus, select:focus {
      border-color: var(--blue);
      box-shadow: 0 0 0 3px rgba(96,165,250,0.18);
    }

    .mono { font-family: "IBM Plex Mono", Menlo, monospace; }

    .btns {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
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
      color: #041c1d;
    }
    button.alt { background: var(--blue); color: #f2f7ff; }
    button.ghost {
      background: transparent;
      color: var(--ink);
      border: 1px solid var(--line);
    }

    .status {
      border: 1px solid var(--line);
      border-radius: 10px;
      background: rgba(13, 19, 31, 0.78);
      color: var(--muted);
      padding: 9px 10px;
      font-size: 13px;
      min-height: 40px;
      display: flex;
      align-items: center;
    }
    .status.warn { color: var(--danger); border-color: rgba(255,127,149,0.48); }

    .split {
      display: grid;
      grid-template-columns: 1fr auto;
      gap: 8px;
      align-items: center;
    }

    .token-view {
      font-family: "IBM Plex Mono", Menlo, monospace;
      font-size: 13px;
      letter-spacing: 0.01em;
    }

    .code-wrap {
      margin-top: 10px;
      border: 1px solid var(--line);
      border-radius: 12px;
      background: rgba(10, 15, 25, 0.8);
      padding: 10px;
      overflow: hidden;
    }

    .code-head {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      margin-bottom: 8px;
    }

    .code-head span {
      font-size: 12px;
      color: var(--muted);
      text-transform: uppercase;
      letter-spacing: 0.08em;
    }

    pre {
      margin: 0;
      font-family: "IBM Plex Mono", Menlo, monospace;
      font-size: 12px;
      line-height: 1.45;
      color: #dbe8ff;
      white-space: pre-wrap;
      word-break: break-word;
      overflow-wrap: anywhere;
      overflow-x: hidden;
      max-width: 100%;
    }

    .side {
      display: grid;
      gap: 10px;
    }

    .metric {
      padding: 14px;
      border: 1px solid var(--line);
      border-radius: 14px;
      background: linear-gradient(180deg, rgba(255,255,255,0.018), transparent), var(--panel);
    }

    .metric h3 {
      margin: 0 0 8px;
      font-size: 18px;
      letter-spacing: -0.02em;
    }

    .mini-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 8px;
    }

    .k { color: var(--muted); font-size: 11px; text-transform: uppercase; letter-spacing: 0.08em; }
    .v {
      margin-top: 2px;
      font-family: "IBM Plex Mono", Menlo, monospace;
      font-size: 20px;
      line-height: 1.1;
    }

    .note {
      margin-top: 8px;
      color: var(--muted);
      font-size: 12px;
    }
  </style>
</head>
<body>
  <div class="app">
    <div class="top">
      <div class="brand">
        <h1>Aircloud</h1>
        <p>Coordinator: central control plane for requesters and provider Macs.</p>
      </div>
      <div class="top-links">
        <a href="/docs" target="_blank">Docs</a>
        <a href="/openapi.json" target="_blank">OpenAPI</a>
        <a href="http://127.0.0.1:7071/" target="_blank">Mac Agent UI</a>
      </div>
    </div>

    <div class="layout">
      <section class="card pad">
        <h2 class="title">Requester Login</h2>
        <div class="sub">This page belongs to the coordinator. Requesters authenticate here, submit jobs here, and inspect global capacity here.</div>

        <div class="row3">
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
          <div>
            <label for="apiBase">API URL</label>
            <input id="apiBase" value="http://127.0.0.1:6060" />
          </div>
        </div>

        <div class="btns">
          <button id="connectBtn">Connect</button>
          <button id="meBtn" class="ghost">Session</button>
          <button id="copyTokenBtn" class="alt">Copy Key</button>
        </div>

        <div class="status" id="walletStatus">Not connected.</div>

        <div class="row2" style="margin-top:10px;">
          <div>
            <label for="walletAddress">Address</label>
            <input id="walletAddress" class="mono" readonly />
          </div>
          <div>
            <label for="tokenTtl">TTL Seconds</label>
            <input id="tokenTtl" class="mono" readonly />
          </div>
        </div>

        <label for="walletToken">API Key</label>
        <div class="split">
          <input id="walletToken" class="token-view" readonly />
          <button id="revealBtn" class="ghost" type="button">Reveal</button>
        </div>

        <div class="code-wrap">
          <div class="code-head">
            <span>CLI</span>
            <button id="copyCmdBtn" class="ghost" type="button">Copy Command</button>
          </div>
          <pre id="cliExample">AIRCLOUD_TOKEN=&lt;token&gt;
node dist/cli.js run --cmd "echo hello" --api-url http://127.0.0.1:6060 --auth-token $AIRCLOUD_TOKEN</pre>
        </div>
      </section>

      <aside class="side">
        <section class="metric">
          <h3>Live Capacity</h3>
          <div class="mini-grid">
            <div>
              <div class="k">Online</div>
              <div class="v" id="capOnlineNodes">0</div>
            </div>
            <div>
              <div class="k">Total</div>
              <div class="v" id="capTotalNodes">0</div>
            </div>
            <div>
              <div class="k">CPU</div>
              <div class="v" id="capCPU">0</div>
            </div>
            <div>
              <div class="k">Memory GB</div>
              <div class="v" id="capMemGB">0.00</div>
            </div>
          </div>
          <div class="note">Auto-updates from connected agents.</div>
        </section>

        <section class="metric">
          <h3>My Usage</h3>
          <div class="mini-grid">
            <div>
              <div class="k">Jobs</div>
              <div class="v" id="uTotalJobs">0</div>
            </div>
            <div>
              <div class="k">Completed</div>
              <div class="v" id="uCompleted">0</div>
            </div>
            <div>
              <div class="k">Job Sec</div>
              <div class="v" id="uJobSeconds">0</div>
            </div>
            <div>
              <div class="k">CPU Core-Sec</div>
              <div class="v" id="uCPUSecs">0</div>
            </div>
          </div>
          <div class="note">Used for second-based billing.</div>
        </section>
      </aside>
    </div>
  </div>

  <script>
    const $ = (id) => document.getElementById(id);
    const walletStatus = $("walletStatus");
    let bearer = "";
    let revealToken = false;

    function maskToken(token) {
      if (!token) return "";
      if (token.length <= 18) return token;
      return token.slice(0, 8) + "..." + token.slice(-6);
    }

    function renderToken() {
      $("walletToken").value = revealToken ? bearer : maskToken(bearer);
      $("revealBtn").textContent = revealToken ? "Hide" : "Reveal";
    }

    function status(msg, isError = false) {
      walletStatus.textContent = msg;
      walletStatus.className = "status" + (isError ? " warn" : "");
    }

    function apiBase() {
      const v = $("apiBase").value.trim();
      return v || window.location.origin;
    }

    function authHeaders() {
      const h = {};
      if (bearer) h.Authorization = "Bearer " + bearer;
      return h;
    }

    function setText(id, value) {
      const el = $(id);
      if (el) el.textContent = String(value);
    }

    function updateCLIExample() {
      const base = apiBase();
      $("cliExample").textContent = "AIRCLOUD_TOKEN=<token>\n" +
        "node dist/cli.js run --cmd \"echo hello\" --api-url " + base + " --auth-token $AIRCLOUD_TOKEN";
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

    async function connectAndSignIn() {
      try {
        const provider = getProvider();
        if (!provider) {
          status("Wallet extension not found.", true);
          return;
        }

        const chainId = Number($("network").value);
        await switchToBase(provider, chainId);

        const accounts = await provider.request({ method: "eth_requestAccounts" });
        const address = accounts && accounts[0];
        if (!address) {
          status("No wallet address returned.", true);
          return;
        }

        const challengeRes = await fetch(apiBase() + "/auth/challenge", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({ address, chain_id: chainId }),
        });
        if (!challengeRes.ok) {
          status("Challenge failed.", true);
          return;
        }
        const challenge = await challengeRes.json();

        const signature = await provider.request({
          method: "personal_sign",
          params: [challenge.message, address],
        });

        const verifyRes = await fetch(apiBase() + "/auth/verify", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({ address, message: challenge.message, signature }),
        });
        if (!verifyRes.ok) {
          status("Verify failed.", true);
          return;
        }

        const verify = await verifyRes.json();
        bearer = verify.access_token || "";
        localStorage.setItem("aircloud_requester_token", bearer);

        $("walletAddress").value = verify.address || address;
        $("tokenTtl").value = String(verify.expires_in || "");
        revealToken = false;
        renderToken();

        updateCLIExample();
        status("Connected.");
        refreshDashStats();
      } catch (_) {
        status("Wallet auth error.", true);
      }
    }

    async function callMe() {
      try {
        const res = await fetch(apiBase() + "/auth/me", { headers: authHeaders() });
        if (!res.ok) {
          status("Session not active.", true);
          return;
        }
        const payload = await res.json();
        if (payload && payload.address) $("walletAddress").value = payload.address;
        if (payload && payload.user && payload.user.last_chain_id) {
          $("network").value = String(payload.user.last_chain_id);
        }
        status("Session active.");
        refreshDashStats();
      } catch (_) {
        status("Session check failed.", true);
      }
    }

    async function refreshCapacity() {
      try {
        const res = await fetch(apiBase() + "/capacity/summary", { headers: authHeaders() });
        if (!res.ok) return;
        const p = await res.json();
        setText("capOnlineNodes", p.online_nodes || 0);
        setText("capTotalNodes", p.total_nodes || 0);
        setText("capCPU", p.online_cpu_cores || 0);
        setText("capMemGB", Number(p.online_memory_gb || 0).toFixed(2));
      } catch (_) {}
    }

    async function refreshMyUsage() {
      try {
        const res = await fetch(apiBase() + "/usage/me", { headers: authHeaders() });
        if (!res.ok) return;
        const p = await res.json();
        const t = p && p.totals ? p.totals : {};
        setText("uTotalJobs", t.total_jobs || 0);
        setText("uCompleted", t.jobs_completed || 0);
        setText("uJobSeconds", t.total_duration_seconds || 0);
        setText("uCPUSecs", t.total_cpu_core_seconds || 0);
      } catch (_) {}
    }

    async function refreshDashStats() {
      await Promise.all([refreshCapacity(), refreshMyUsage()]);
    }

    async function copyToken() {
      if (!bearer) {
        status("No key available.", true);
        return;
      }
      try {
        await navigator.clipboard.writeText(bearer);
        status("Key copied.");
      } catch (_) {
        status("Copy failed.", true);
      }
    }

    async function copyCommand() {
      const cmd = $("cliExample").textContent;
      try {
        await navigator.clipboard.writeText(cmd);
        status("Command copied.");
      } catch (_) {
        status("Copy command failed.", true);
      }
    }

    const savedToken = localStorage.getItem("aircloud_requester_token") || localStorage.getItem("magpie_requester_token") || "";
    if (savedToken && savedToken.startsWith("eyJ")) {
      localStorage.removeItem("aircloud_requester_token");
      localStorage.removeItem("magpie_requester_token");
      status("Legacy token found. Reconnect once to get short key.");
    } else if (savedToken) {
      bearer = savedToken;
      renderToken();
      status("Checking saved session...");
    }

    $("connectBtn").addEventListener("click", connectAndSignIn);
    $("meBtn").addEventListener("click", callMe);
    $("copyTokenBtn").addEventListener("click", copyToken);
    $("copyCmdBtn").addEventListener("click", copyCommand);
    $("revealBtn").addEventListener("click", () => {
      revealToken = !revealToken;
      renderToken();
    });
    $("apiBase").addEventListener("input", () => {
      updateCLIExample();
      refreshDashStats();
    });

    updateCLIExample();
    renderToken();
    callMe();
    setInterval(refreshDashStats, 5000);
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
