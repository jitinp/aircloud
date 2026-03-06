package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/eons/network/coordinator-go/internal/auth"
	"github.com/eons/network/coordinator-go/internal/config"
	"github.com/eons/network/coordinator-go/internal/model"
	"github.com/eons/network/coordinator-go/internal/persistence"
	"github.com/eons/network/coordinator-go/internal/store"
	"github.com/eons/network/coordinator-go/internal/ui"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type CoordinatorServer struct {
	cfg        config.Config
	store      *store.Store
	sqlStore   *persistence.SQLiteStore
	walletAuth *auth.WalletAuthService
	server     *http.Server
	upgrader   websocket.Upgrader
	dispatchMu sync.Mutex
}

func New(cfg config.Config) *CoordinatorServer {
	sqlStore, err := persistence.NewSQLiteStore(cfg.SQLitePath)
	if err != nil {
		log.Printf("sqlite disabled (init failed): %v", err)
	}

	s := &CoordinatorServer{
		cfg:      cfg,
		store:    store.New(cfg.RedisURL, cfg.HeartbeatSeconds),
		sqlStore: sqlStore,
		walletAuth: auth.NewWalletAuthService(
			cfg.RequesterJWTSecret,
			time.Duration(cfg.AuthChallengeTTLSeconds)*time.Second,
			time.Duration(cfg.AuthTokenTTLSeconds)*time.Second,
			cfg.WalletDomain,
			cfg.WalletURI,
		),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(*http.Request) bool { return true },
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/docs", ui.ServeDocs)
	mux.HandleFunc("/openapi.json", ui.ServeOpenAPI)
	mux.HandleFunc("/auth/challenge", s.handleAuthChallenge)
	mux.HandleFunc("/auth/verify", s.handleAuthVerify)
	mux.HandleFunc("/auth/me", s.handleAuthMe)
	mux.HandleFunc("/usage/me", s.handleUsageMe)
	mux.HandleFunc("/usage/node/", s.handleUsageNodeByID)
	mux.HandleFunc("/jobs", s.handleJobs)
	mux.HandleFunc("/jobs/", s.handleJobByID)
	mux.HandleFunc("/nodes/status", s.handleNodesStatus)
	mux.HandleFunc("/capacity/summary", s.handleCapacitySummary)
	mux.HandleFunc("/ws/node", s.handleNodeWS)
	mux.HandleFunc("/", ui.ServeDashboard)

	s.server = &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: mux,
	}
	return s
}

func (s *CoordinatorServer) Run(ctx context.Context) error {
	defer func() {
		if err := s.store.Close(); err != nil {
			log.Printf("store close failed: %v", err)
		}
	}()
	defer func() {
		if err := s.sqlStore.Close(); err != nil {
			log.Printf("sqlite close failed: %v", err)
		}
	}()

	offlineAfterMs := int64(s.cfg.HeartbeatSeconds * 3 * 1000)

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.store.MarkNodeOffline(offlineAfterMs)
			}
		}
	}()

	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.dispatchJobs()
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("go coordinator listening on :%d", s.cfg.Port)
		err := s.server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.server.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func (s *CoordinatorServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"ts":     time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *CoordinatorServer) handleAuthChallenge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req struct {
		Address   string `json:"address"`
		ChainID   int    `json:"chain_id"`
		Statement string `json:"statement"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	challenge, err := s.walletAuth.CreateChallenge(req.Address, req.ChainID, req.Statement)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, challenge)
}

func (s *CoordinatorServer) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req struct {
		Address   string `json:"address"`
		Message   string `json:"message"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	jwtToken, expiresIn, address, chainID, err := s.walletAuth.Verify(req.Address, req.Message, req.Signature)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}

	now := time.Now().UTC()
	issuedToken := jwtToken
	if s.sqlStore != nil {
		sessionToken, sessionTTL, sessionErr := s.sqlStore.CreateSessionToken(address, time.Duration(s.cfg.AuthTokenTTLSeconds)*time.Second, now)
		if sessionErr != nil {
			log.Printf("sqlite create session token failed, falling back to JWT: %v", sessionErr)
		} else {
			issuedToken = sessionToken
			expiresIn = sessionTTL
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "aircloud_requester_token",
		Value:    issuedToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  now.Add(time.Duration(expiresIn) * time.Second),
	})

	var user model.WalletUser
	if s.sqlStore != nil {
		u, upsertErr := s.sqlStore.UpsertWalletUser(address, chainID, r.UserAgent(), now)
		if upsertErr != nil {
			log.Printf("sqlite upsert wallet user failed: %v", upsertErr)
		} else {
			user = u
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": issuedToken,
		"token_type":   "Bearer",
		"expires_in":   expiresIn,
		"address":      address,
		"chain_id":     chainID,
		"user":         user,
	})
}

func (s *CoordinatorServer) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	address, ok := s.authenticatedRequesterAddress(w, r)
	if !ok {
		return
	}
	resp := map[string]any{
		"address": address,
	}
	if s.sqlStore != nil && address != "api-key-requester" {
		if user, found, err := s.sqlStore.GetWalletUser(address); err != nil {
			log.Printf("sqlite get wallet user failed: %v", err)
		} else if found {
			resp["user"] = user
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *CoordinatorServer) handleJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	requesterID, ok := s.authenticatedRequesterAddress(w, r)
	if !ok {
		return
	}

	var spec model.JobSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if err := validateJobSpec(spec); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	id := uuid.NewString()
	job := model.JobRecord{
		ID:          id,
		RequesterID: requesterID,
		State:       model.JobQueued,
		Spec:        spec,
		CreatedAt:   time.Now().UnixMilli(),
		EscrowState: model.EscrowLocked,
	}
	s.store.EnqueueJob(job)
	s.dispatchJobs()

	writeJSON(w, http.StatusAccepted, map[string]any{
		"job_id":       id,
		"state":        model.JobQueued,
		"escrow_state": model.EscrowLocked,
	})
}

func (s *CoordinatorServer) handleJobByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.requireRequesterAuth(w, r) {
		return
	}

	id := strings.TrimPrefix(r.URL.Path, "/jobs/")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing job id"})
		return
	}
	job, ok := s.store.GetJob(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *CoordinatorServer) handleNodesStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.requireRequesterAuth(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, s.store.ListNodeStatuses())
}

func (s *CoordinatorServer) handleCapacitySummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.requireRequesterAuth(w, r) {
		return
	}

	nodes := s.store.ListNodeStatuses()
	totalNodes := len(nodes)
	onlineNodes := 0
	offlineNodes := 0
	onlineCPU := 0
	onlineMemoryMB := 0

	for _, n := range nodes {
		if n.Online {
			onlineNodes++
			onlineCPU += n.CPU
			onlineMemoryMB += n.MemoryMB
		} else {
			offlineNodes++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_nodes":      totalNodes,
		"online_nodes":     onlineNodes,
		"offline_nodes":    offlineNodes,
		"online_cpu_cores": onlineCPU,
		"online_memory_mb": onlineMemoryMB,
		"online_memory_gb": float64(onlineMemoryMB) / 1024.0,
		"observed_at_unix": time.Now().UnixMilli(),
		"source":           "redis_or_memory_store",
	})
}

func (s *CoordinatorServer) handleUsageMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	requesterID, ok := s.authenticatedRequesterAddress(w, r)
	if !ok {
		return
	}

	totals := model.UsageTotals{}
	if s.sqlStore != nil {
		usage, err := s.sqlStore.GetRequesterUsage(requesterID)
		if err != nil {
			log.Printf("sqlite get requester usage failed: %v", err)
		} else {
			totals = usage
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"requester_id": requesterID,
		"totals":       totals,
	})
}

func (s *CoordinatorServer) handleUsageNodeByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.requireRequesterAuth(w, r) {
		return
	}

	nodeID := strings.TrimPrefix(r.URL.Path, "/usage/node/")
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing node id"})
		return
	}

	totals := model.UsageTotals{}
	if s.sqlStore != nil {
		usage, err := s.sqlStore.GetNodeUsage(nodeID)
		if err != nil {
			log.Printf("sqlite get node usage failed: %v", err)
		} else {
			totals = usage
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"node_id": nodeID,
		"totals":  totals,
	})
}

func (s *CoordinatorServer) handleNodeWS(w http.ResponseWriter, r *http.Request) {
	if !s.validateNodeJWT(r.Header.Get("Authorization")) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid node auth"})
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	go s.serveNodeConnection(conn)
}

func (s *CoordinatorServer) serveNodeConnection(conn *websocket.Conn) {
	defer conn.Close()

	nodeID := ""
	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var envelope struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(payload, &envelope); err != nil {
			continue
		}

		switch envelope.Type {
		case "register":
			var msg struct {
				Type      string `json:"type"`
				NodeID    string `json:"node_id"`
				Resources struct {
					CPU            int `json:"cpu"`
					MemoryMB       int `json:"memory_mb"`
					MaxConcurrency int `json:"max_concurrency"`
				} `json:"resources"`
			}
			if err := json.Unmarshal(payload, &msg); err != nil {
				continue
			}
			if msg.NodeID == "" {
				continue
			}
			nodeID = msg.NodeID
			s.store.UpsertNode(model.NodeRecord{
				ID:             msg.NodeID,
				CPU:            max(1, msg.Resources.CPU),
				MemoryMB:       max(256, msg.Resources.MemoryMB),
				MaxConcurrency: max(1, msg.Resources.MaxConcurrency),
				RunningJobs:    0,
				LastHeartbeat:  time.Now().UnixMilli(),
				Online:         true,
				Conn:           conn,
			})
			s.dispatchJobs()

		case "heartbeat":
			var msg struct {
				Type   string `json:"type"`
				NodeID string `json:"node_id"`
				Load   struct {
					RunningJobs int `json:"running_jobs"`
				} `json:"load"`
			}
			if err := json.Unmarshal(payload, &msg); err != nil {
				continue
			}
			s.store.ApplyHeartbeat(msg.NodeID, max(0, msg.Load.RunningJobs))

		case "job_result":
			var msg struct {
				Type       string `json:"type"`
				NodeID     string `json:"node_id"`
				JobID      string `json:"job_id"`
				Success    bool   `json:"success"`
				Stdout     string `json:"stdout"`
				Stderr     string `json:"stderr"`
				ExitCode   int    `json:"exit_code"`
				TimedOut   bool   `json:"timed_out"`
				Error      string `json:"error"`
				ArchiveURI string `json:"archivePath"`
			}
			if err := json.Unmarshal(payload, &msg); err != nil {
				continue
			}
			jobSnapshot, jobFound := s.store.GetJob(msg.JobID)
			s.store.DecrementNodeLoad(msg.NodeID)
			if msg.Success {
				resultURL := ""
				if msg.ArchiveURI != "" {
					resultURL = "file://" + msg.ArchiveURI
				}
				s.store.MarkJobCompleted(msg.JobID, model.CompletionPayload{
					Stdout:    msg.Stdout,
					Stderr:    msg.Stderr,
					ExitCode:  msg.ExitCode,
					TimedOut:  msg.TimedOut,
					ResultURL: resultURL,
				})
			} else {
				errMsg := msg.Error
				if errMsg == "" {
					errMsg = "job failed on node"
				}
				s.store.MarkJobFailed(msg.JobID, errMsg)
			}
			if jobFound {
				s.recordJobUsage(jobSnapshot, msg.NodeID, msg.Success, msg.TimedOut)
			}
			s.dispatchJobs()
		}
	}

	if nodeID != "" {
		s.store.RemoveNode(nodeID)
	}
}

func (s *CoordinatorServer) dispatchJobs() {
	s.dispatchMu.Lock()
	defer s.dispatchMu.Unlock()

	for {
		job, ok := s.store.SelectNextDispatchableJob()
		if !ok || job.NodeID == "" {
			return
		}

		node, nodeOK := s.store.GetNode(job.NodeID)
		if !nodeOK || node.Conn == nil {
			s.store.MarkJobFailed(job.ID, "node disconnected before dispatch")
			s.store.DecrementNodeLoad(job.NodeID)
			continue
		}

		assignment := map[string]any{
			"type":                 "job_assignment",
			"job_id":               job.ID,
			"cmd":                  job.Spec.Cmd,
			"max_duration_seconds": job.Spec.MaxDurationSeconds,
			"env":                  job.Spec.Env,
			"cpu":                  job.Spec.Resources.CPU,
			"memory_mb":            job.Spec.Resources.MemoryMB,
		}
		if assignment["env"] == nil {
			assignment["env"] = map[string]string{}
		}

		node.WriteMu.Lock()
		err := node.Conn.WriteJSON(assignment)
		node.WriteMu.Unlock()
		if err != nil {
			s.store.MarkJobFailed(job.ID, "node disconnected before dispatch")
			s.store.DecrementNodeLoad(job.NodeID)
			s.store.RemoveNode(job.NodeID)
			continue
		}
	}
}

func (s *CoordinatorServer) recordJobUsage(job model.JobRecord, nodeID string, success bool, timedOut bool) {
	if s.sqlStore == nil {
		return
	}
	if job.StartedAt <= 0 {
		return
	}

	nowMS := time.Now().UnixMilli()
	durationMS := nowMS - job.StartedAt
	if durationMS < 0 {
		durationMS = 0
	}
	durationSeconds := durationMS / 1000
	if durationMS%1000 != 0 {
		durationSeconds++
	}
	if durationSeconds <= 0 {
		durationSeconds = 1
	}

	requesterID := strings.TrimSpace(job.RequesterID)
	if requesterID == "" {
		requesterID = "unknown-requester"
	}
	nID := strings.TrimSpace(nodeID)
	if nID == "" {
		nID = strings.TrimSpace(job.NodeID)
	}
	if nID == "" {
		nID = "unknown-node"
	}

	entry := model.JobUsageRecord{
		JobID:            job.ID,
		RequesterID:      requesterID,
		NodeID:           nID,
		DurationSeconds:  durationSeconds,
		CPUCores:         max(1, job.Spec.Resources.CPU),
		MemoryMB:         max(1, job.Spec.Resources.MemoryMB),
		Success:          success,
		TimedOut:         timedOut,
		RecordedAtUnixMS: nowMS,
	}
	if err := s.sqlStore.RecordJobUsage(entry); err != nil {
		log.Printf("sqlite record job usage failed: job=%s err=%v", job.ID, err)
	}
}

func (s *CoordinatorServer) requireRequesterAuth(w http.ResponseWriter, r *http.Request) bool {
	_, ok := s.authenticatedRequesterAddress(w, r)
	return ok
}

func (s *CoordinatorServer) authenticatedRequesterAddress(w http.ResponseWriter, r *http.Request) (string, bool) {
	if key := r.Header.Get("x-api-key"); key != "" && key == s.cfg.RequesterAPIKey {
		return "api-key-requester", true
	}

	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if s.sqlStore != nil {
			if address, ok, err := s.sqlStore.ValidateSessionToken(token, time.Now().UTC()); err != nil {
				log.Printf("sqlite validate session token failed: %v", err)
			} else if ok {
				return address, true
			}
		}
		address, err := s.walletAuth.ValidateBearer(token)
		if err == nil {
			return address, true
		}
	}

	cookie, err := r.Cookie("aircloud_requester_token")
	if (err != nil || cookie == nil || cookie.Value == "") && err == http.ErrNoCookie {
		cookie, err = r.Cookie("magpie_requester_token")
	}
	if err == nil && cookie != nil && cookie.Value != "" {
		if s.sqlStore != nil {
			if address, ok, dbErr := s.sqlStore.ValidateSessionToken(cookie.Value, time.Now().UTC()); dbErr != nil {
				log.Printf("sqlite validate cookie session failed: %v", dbErr)
			} else if ok {
				return address, true
			}
		}
		address, validateErr := s.walletAuth.ValidateBearer(cookie.Value)
		if validateErr == nil {
			return address, true
		}
	}

	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid requester auth"})
	return "", false
}

func (s *CoordinatorServer) validateNodeJWT(authHeader string) bool {
	if s.cfg.NodeJWTSecret == "" {
		return true
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return false
	}
	tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
	token, err := jwt.Parse(tokenStr, func(token *jwt.Token) (any, error) {
		_, ok := token.Method.(*jwt.SigningMethodHMAC)
		if !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.cfg.NodeJWTSecret), nil
	})
	return err == nil && token != nil && token.Valid
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write JSON response failed: %v", err)
	}
}

func validateJobSpec(spec model.JobSpec) error {
	if strings.TrimSpace(spec.Cmd) == "" {
		return fmt.Errorf("cmd is required")
	}
	if spec.Resources.CPU <= 0 {
		return fmt.Errorf("resources.cpu must be > 0")
	}
	if spec.Resources.MemoryMB <= 0 {
		return fmt.Errorf("resources.memory_mb must be > 0")
	}
	if spec.MaxDurationSeconds <= 0 {
		return fmt.Errorf("max_duration_seconds must be > 0")
	}
	return nil
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
