package ui

import (
	"encoding/json"
	"net/http"
)

const docsHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Aircloud API Docs</title>
  <style>
    :root {
      --bg: #0a1122;
      --bg2: #0e1831;
      --card: #121f3a;
      --line: #2d426e;
      --ink: #e5efff;
      --muted: #9db0d5;
      --accent: #38d7b8;
      --accent2: #5ea2ff;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: "IBM Plex Sans", "Segoe UI", Roboto, sans-serif;
      color: var(--ink);
      background:
        radial-gradient(circle at 90% -20%, rgba(56, 215, 184, 0.2), transparent 45%),
        radial-gradient(circle at 4% 0%, rgba(94, 162, 255, 0.25), transparent 45%),
        linear-gradient(180deg, var(--bg), var(--bg2));
    }
    .wrap { max-width: 1000px; margin: 26px auto; padding: 0 16px 40px; }
    h1 { margin: 0 0 8px; }
    p { margin: 0 0 16px; color: var(--muted); }
    .grid { display: grid; grid-template-columns: 1fr; gap: 12px; }
    .card {
      border: 1px solid var(--line);
      border-radius: 12px;
      background: var(--card);
      padding: 14px;
    }
    h2 { margin: 0 0 10px; font-size: 20px; }
    h3 { margin: 12px 0 6px; font-size: 15px; }
    code {
      background: #0a142b;
      border: 1px solid var(--line);
      border-radius: 6px;
      padding: 2px 6px;
      font-family: "SFMono-Regular", Menlo, Monaco, monospace;
      color: #d7e8ff;
    }
    pre {
      margin: 6px 0 0;
      background: #081226;
      border: 1px solid var(--line);
      border-radius: 8px;
      padding: 10px;
      overflow-x: auto;
      font-size: 12px;
      line-height: 1.45;
    }
    .endpoint { margin-bottom: 12px; }
    .method {
      display: inline-block;
      font-size: 11px;
      font-weight: 700;
      border-radius: 999px;
      border: 1px solid var(--line);
      padding: 2px 8px;
      margin-right: 8px;
      color: var(--accent);
    }
    a { color: #a8d6ff; text-decoration: none; }
    a:hover { text-decoration: underline; }
  </style>
</head>
<body>
  <div class="wrap">
    <h1>Aircloud API Docs</h1>
    <p>Central coordinator APIs for requester auth, jobs, usage, and connected Mac provider nodes.</p>

    <div class="grid">
      <section class="card">
        <h2>Authentication</h2>
        <p>Protected endpoints accept either <code>x-api-key</code> (dev) or <code>Authorization: Bearer &lt;jwt&gt;</code>.</p>

        <div class="endpoint">
          <span class="method">POST</span><code>/auth/challenge</code>
          <pre>{"address":"0x...","chain_id":8453}</pre>
        </div>
        <div class="endpoint">
          <span class="method">POST</span><code>/auth/verify</code>
          <pre>{"address":"0x...","message":"...","signature":"0x..."}</pre>
        </div>
        <div class="endpoint">
          <span class="method">GET</span><code>/auth/me</code>
        </div>
      </section>

      <section class="card">
        <h2>Job API</h2>
        <div class="endpoint">
          <span class="method">POST</span><code>/jobs</code>
          <pre>{
  "image": "alpine",
  "cmd": "echo hello",
  "env": {"FOO": "bar"},
  "resources": {"cpu": 1, "memory_mb": 512},
  "max_duration_seconds": 30
}</pre>
        </div>
        <div class="endpoint">
          <span class="method">GET</span><code>/jobs/:id</code>
        </div>
        <div class="endpoint">
          <span class="method">GET</span><code>/nodes/status</code>
        </div>
        <div class="endpoint">
          <span class="method">GET</span><code>/capacity/summary</code>
        </div>
        <div class="endpoint">
          <span class="method">GET</span><code>/usage/me</code>
        </div>
        <div class="endpoint">
          <span class="method">GET</span><code>/usage/node/:id</code>
        </div>
      </section>

      <section class="card">
        <h2>Node Channel</h2>
        <div class="endpoint">
          <span class="method">WS</span><code>/ws/node</code>
          <pre>{"type":"register","node_id":"node-1","resources":{"cpu":4,"memory_mb":8192,"max_concurrency":2,"os":"macos"}}</pre>
        </div>
      </section>

      <section class="card">
        <h2>Quick Test</h2>
        <h3>Storage Modes</h3>
        <pre>SQLITE_PATH=./data/coordinator.db\nREDIS_URL=redis://127.0.0.1:6379/0</pre>
        <h3>Health</h3>
        <pre>curl -sS http://127.0.0.1:6060/health</pre>
        <h3>OpenAPI</h3>
        <p><a href="/openapi.json" target="_blank">Open /openapi.json</a></p>
      </section>
    </div>
  </div>
</body>
</html>`

func ServeDocs(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/docs" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(docsHTML))
}

func ServeOpenAPI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/openapi.json" {
		http.NotFound(w, r)
		return
	}
	spec := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":   "Aircloud Coordinator API",
			"version": "0.1.0",
		},
		"servers": []map[string]any{{"url": "http://127.0.0.1:6060"}},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"BearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT",
				},
				"ApiKeyAuth": map[string]any{
					"type": "apiKey",
					"name": "x-api-key",
					"in":   "header",
				},
			},
		},
			"paths": map[string]any{
				"/health":           map[string]any{"get": map[string]any{"summary": "Health check"}},
				"/auth/challenge":   map[string]any{"post": map[string]any{"summary": "Create wallet sign-in challenge"}},
				"/auth/verify":      map[string]any{"post": map[string]any{"summary": "Verify signature and issue bearer token"}},
				"/auth/me":          map[string]any{"get": map[string]any{"summary": "Return requester identity", "security": []map[string]any{{"BearerAuth": []any{}}, {"ApiKeyAuth": []any{}}}}},
				"/jobs":             map[string]any{"post": map[string]any{"summary": "Submit a job", "security": []map[string]any{{"BearerAuth": []any{}}, {"ApiKeyAuth": []any{}}}}},
				"/jobs/{id}":        map[string]any{"get": map[string]any{"summary": "Get job status", "security": []map[string]any{{"BearerAuth": []any{}}, {"ApiKeyAuth": []any{}}}}},
				"/nodes/status":     map[string]any{"get": map[string]any{"summary": "List node states", "security": []map[string]any{{"BearerAuth": []any{}}, {"ApiKeyAuth": []any{}}}}},
				"/capacity/summary": map[string]any{"get": map[string]any{"summary": "Cluster online capacity summary", "security": []map[string]any{{"BearerAuth": []any{}}, {"ApiKeyAuth": []any{}}}}},
				"/usage/me":         map[string]any{"get": map[string]any{"summary": "Requester billable usage", "security": []map[string]any{{"BearerAuth": []any{}}, {"ApiKeyAuth": []any{}}}}},
				"/usage/node/{id}":  map[string]any{"get": map[string]any{"summary": "Provider node billable usage", "security": []map[string]any{{"BearerAuth": []any{}}, {"ApiKeyAuth": []any{}}}}},
				"/ws/node":          map[string]any{"get": map[string]any{"summary": "Node websocket channel"}},
			},
		}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(spec)
}
