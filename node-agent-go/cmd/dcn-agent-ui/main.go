package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/eons/network/node-agent/internal/agent"
	"github.com/eons/network/node-agent/internal/config"
	"github.com/eons/network/node-agent/internal/ui"
)

type controllerState struct {
	Running     bool          `json:"running"`
	ConnectedAt int64         `json:"connected_at,omitempty"`
	LastError   string        `json:"last_error,omitempty"`
	Config      config.Config `json:"config"`
	UpdatedAt   int64         `json:"updated_at"`
}

type agentController struct {
	mu          sync.Mutex
	running     bool
	connectedAt time.Time
	lastError   string
	cfg         config.Config
	cancel      context.CancelFunc
	done        chan struct{}
}

func (c *agentController) connect(cfg config.Config) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.running {
		return fmt.Errorf("agent already running")
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.running = true
	c.connectedAt = time.Now().UTC()
	c.lastError = ""
	c.cfg = cfg
	c.cancel = cancel
	c.done = done

	go func(localCfg config.Config) {
		defer close(done)
		a := agent.New(localCfg)
		err := a.Run(ctx)

		c.mu.Lock()
		defer c.mu.Unlock()
		c.running = false
		c.cancel = nil
		if err != nil && err != context.Canceled {
			c.lastError = err.Error()
		}
	}(cfg)

	return nil
}

func (c *agentController) disconnect(timeout time.Duration) error {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return nil
	}
	cancel := c.cancel
	done := c.done
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	if done != nil {
		select {
		case <-done:
		case <-time.After(timeout):
			return fmt.Errorf("timed out waiting for agent shutdown")
		}
	}

	c.mu.Lock()
	c.running = false
	c.cancel = nil
	c.done = nil
	c.mu.Unlock()
	return nil
}

func (c *agentController) snapshot() controllerState {
	c.mu.Lock()
	defer c.mu.Unlock()

	st := controllerState{
		Running:   c.running,
		Config:    c.cfg,
		LastError: c.lastError,
		UpdatedAt: time.Now().UTC().UnixMilli(),
	}
	if !c.connectedAt.IsZero() {
		st.ConnectedAt = c.connectedAt.UnixMilli()
	}
	return st
}

type appServer struct {
	controller *agentController
	client     *http.Client
}

func newAppServer() *appServer {
	return &appServer{
		controller: &agentController{},
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

type connectRequest struct {
	CoordinatorWSURL  string `json:"coordinator_ws_url"`
	NodeID            string `json:"node_id"`
	NodeJWT           string `json:"node_jwt"`
	SwiftSocketPath   string `json:"swift_socket_path"`
	MaxCPUCores       int    `json:"max_cpu_cores"`
	MaxMemoryGB       int    `json:"max_memory_gb"`
	MaxConcurrentJobs int    `json:"max_concurrent_jobs"`
	HeartbeatSeconds  int    `json:"heartbeat_seconds"`
}

type authChallengeReq struct {
	CoordinatorAPIURL string `json:"coordinator_api_url"`
	Address           string `json:"address"`
	ChainID           int    `json:"chain_id"`
}

type authVerifyReq struct {
	CoordinatorAPIURL string `json:"coordinator_api_url"`
	Address           string `json:"address"`
	Message           string `json:"message"`
	Signature         string `json:"signature"`
}

type authMeReq struct {
	CoordinatorAPIURL string `json:"coordinator_api_url"`
	AuthToken         string `json:"auth_token"`
	APIKey            string `json:"api_key"`
}

type telemetryReq struct {
	CoordinatorAPIURL string `json:"coordinator_api_url"`
	NodeID            string `json:"node_id"`
	AuthToken         string `json:"auth_token"`
	APIKey            string `json:"api_key"`
}

type capacitySummary struct {
	TotalNodes     int     `json:"total_nodes"`
	OnlineNodes    int     `json:"online_nodes"`
	OfflineNodes   int     `json:"offline_nodes"`
	OnlineCPUCores int     `json:"online_cpu_cores"`
	OnlineMemoryMB int     `json:"online_memory_mb"`
	OnlineMemoryGB float64 `json:"online_memory_gb"`
	ObservedAtUnix int64   `json:"observed_at_unix"`
}

type nodeStatus struct {
	NodeID         string `json:"node_id"`
	Online         bool   `json:"online"`
	CPU            int    `json:"cpu"`
	MemoryMB       int    `json:"memory_mb"`
	RunningJobs    int    `json:"running_jobs"`
	MaxConcurrency int    `json:"max_concurrency"`
	LastHeartbeat  int64  `json:"last_heartbeat"`
}

type usageTotals struct {
	TotalJobs            int64 `json:"total_jobs"`
	JobsCompleted        int64 `json:"jobs_completed"`
	JobsFailed           int64 `json:"jobs_failed"`
	TimedOutJobs         int64 `json:"timed_out_jobs"`
	TotalDurationSeconds int64 `json:"total_duration_seconds"`
	TotalCPUCoresSeconds int64 `json:"total_cpu_core_seconds"`
	TotalMemoryMBSeconds int64 `json:"total_memory_mb_seconds"`
}

type usageNodeResp struct {
	NodeID string      `json:"node_id"`
	Totals usageTotals `json:"totals"`
}

type telemetryResp struct {
	Capacity           capacitySummary `json:"capacity"`
	Node               *nodeStatus     `json:"node,omitempty"`
	Usage              usageTotals     `json:"usage"`
	UtilizationPercent float64         `json:"utilization_percent"`
	Errors             []string        `json:"errors,omitempty"`
	FetchedAt          int64           `json:"fetched_at"`
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "7071"
	}

	app := newAppServer()
	mux := http.NewServeMux()

	mux.HandleFunc("/", ui.ServeDashboard)
	mux.HandleFunc("/api/state", app.handleState)
	mux.HandleFunc("/api/connect", app.handleConnect)
	mux.HandleFunc("/api/disconnect", app.handleDisconnect)
	mux.HandleFunc("/api/auth/challenge", app.handleAuthChallenge)
	mux.HandleFunc("/api/auth/verify", app.handleAuthVerify)
	mux.HandleFunc("/api/auth/me", app.handleAuthMe)
	mux.HandleFunc("/api/telemetry", app.handleTelemetry)

	addr := ":" + port
	log.Printf("agent ui listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("agent ui failed: %v", err)
	}
}

func (a *appServer) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, a.controller.snapshot())
}

func (a *appServer) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req connectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	cfg := config.Config{
		CoordinatorURL:    strings.TrimSpace(req.CoordinatorWSURL),
		NodeID:            strings.TrimSpace(req.NodeID),
		APIJWT:            strings.TrimSpace(req.NodeJWT),
		SwiftSocketPath:   strings.TrimSpace(req.SwiftSocketPath),
		MaxCPUCores:       req.MaxCPUCores,
		MaxMemoryGB:       req.MaxMemoryGB,
		MaxConcurrentJobs: req.MaxConcurrentJobs,
		HeartbeatSeconds:  req.HeartbeatSeconds,
	}

	if cfg.CoordinatorURL == "" || cfg.NodeID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "coordinator_ws_url and node_id are required"})
		return
	}
	if cfg.MaxCPUCores <= 0 {
		cfg.MaxCPUCores = 1
	}
	if cfg.MaxMemoryGB <= 0 {
		cfg.MaxMemoryGB = 1
	}
	if cfg.MaxConcurrentJobs <= 0 {
		cfg.MaxConcurrentJobs = 1
	}
	if cfg.HeartbeatSeconds <= 0 {
		cfg.HeartbeatSeconds = 10
	}
	if cfg.SwiftSocketPath == "" {
		cfg.SwiftSocketPath = "/tmp/dcn-agent.sock"
	}

	if err := a.controller.connect(cfg); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "agent connecting",
		"state":   a.controller.snapshot(),
	})
}

func (a *appServer) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	if err := a.controller.disconnect(5 * time.Second); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": a.controller.snapshot()})
}

func (a *appServer) handleAuthChallenge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req authChallengeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	upstream := strings.TrimRight(strings.TrimSpace(req.CoordinatorAPIURL), "/") + "/auth/challenge"
	body := map[string]any{"address": req.Address, "chain_id": req.ChainID}
	a.proxyJSON(w, r, http.MethodPost, upstream, body, nil)
}

func (a *appServer) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req authVerifyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	upstream := strings.TrimRight(strings.TrimSpace(req.CoordinatorAPIURL), "/") + "/auth/verify"
	body := map[string]any{
		"address":   req.Address,
		"message":   req.Message,
		"signature": req.Signature,
	}
	a.proxyJSON(w, r, http.MethodPost, upstream, body, nil)
}

func (a *appServer) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req authMeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	upstream := strings.TrimRight(strings.TrimSpace(req.CoordinatorAPIURL), "/") + "/auth/me"
	headers := authHeaders(req.AuthToken, req.APIKey)
	a.proxyJSON(w, r, http.MethodGet, upstream, nil, headers)
}

func (a *appServer) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req telemetryReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	base := strings.TrimRight(strings.TrimSpace(req.CoordinatorAPIURL), "/")
	nodeID := strings.TrimSpace(req.NodeID)
	if base == "" || nodeID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "coordinator_api_url and node_id are required"})
		return
	}

	headers := authHeaders(req.AuthToken, req.APIKey)
	resp := telemetryResp{FetchedAt: time.Now().UTC().UnixMilli()}
	var errs []string

	if code, body, err := a.doRequest(r.Context(), http.MethodGet, base+"/capacity/summary", nil, headers); err != nil {
		errs = append(errs, "capacity request failed")
	} else if code >= 400 {
		errs = append(errs, fmt.Sprintf("capacity status %d", code))
	} else {
		var c capacitySummary
		if err := json.Unmarshal(body, &c); err != nil {
			errs = append(errs, "capacity parse failed")
		} else {
			resp.Capacity = c
		}
	}

	if code, body, err := a.doRequest(r.Context(), http.MethodGet, base+"/nodes/status", nil, headers); err != nil {
		errs = append(errs, "nodes request failed")
	} else if code >= 400 {
		errs = append(errs, fmt.Sprintf("nodes status %d", code))
	} else {
		var nodes []nodeStatus
		if err := json.Unmarshal(body, &nodes); err != nil {
			errs = append(errs, "nodes parse failed")
		} else {
			for i := range nodes {
				if nodes[i].NodeID == nodeID {
					resp.Node = &nodes[i]
					if nodes[i].MaxConcurrency > 0 {
						resp.UtilizationPercent = (float64(nodes[i].RunningJobs) / float64(nodes[i].MaxConcurrency)) * 100
					}
					break
				}
			}
		}
	}

	if code, body, err := a.doRequest(r.Context(), http.MethodGet, base+"/usage/node/"+nodeID, nil, headers); err != nil {
		errs = append(errs, "usage request failed")
	} else if code >= 400 {
		errs = append(errs, fmt.Sprintf("usage status %d", code))
	} else {
		var usage usageNodeResp
		if err := json.Unmarshal(body, &usage); err != nil {
			errs = append(errs, "usage parse failed")
		} else {
			resp.Usage = usage.Totals
		}
	}

	if len(errs) > 0 {
		resp.Errors = errs
	}
	writeJSON(w, http.StatusOK, resp)
}

func authHeaders(token, apiKey string) map[string]string {
	headers := map[string]string{}
	token = strings.TrimSpace(token)
	apiKey = strings.TrimSpace(apiKey)
	if token != "" {
		headers["Authorization"] = "Bearer " + token
	} else if apiKey != "" {
		headers["x-api-key"] = apiKey
	}
	return headers
}

func (a *appServer) proxyJSON(w http.ResponseWriter, r *http.Request, method, upstream string, body any, headers map[string]string) {
	code, respBody, err := a.doRequest(r.Context(), method, upstream, body, headers)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(respBody)
}

func (a *appServer) doRequest(ctx context.Context, method, target string, body any, headers map[string]string) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("marshal body: %w", err)
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, nil, fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("request upstream: %w", err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("read upstream response: %w", err)
	}
	return resp.StatusCode, payload, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("writeJSON failed: %v", err)
	}
}
