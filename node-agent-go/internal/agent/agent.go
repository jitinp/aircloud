package agent

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eons/network/node-agent/internal/config"
	"github.com/gorilla/websocket"
)

type Agent struct {
	cfg         config.Config
	swiftClient SwiftClient
	runningJobs atomic.Int64
	jobSlots    chan struct{}
	writeMu     sync.Mutex
}

type inboundMessage struct {
	Type               string            `json:"type"`
	JobID              string            `json:"job_id"`
	Cmd                string            `json:"cmd"`
	MaxDurationSeconds int               `json:"max_duration_seconds"`
	Env                map[string]string `json:"env"`
	CPU                int               `json:"cpu"`
	MemoryMB           int               `json:"memory_mb"`
}

func New(cfg config.Config) *Agent {
	return &Agent{
		cfg:         cfg,
		swiftClient: SwiftClient{SocketPath: cfg.SwiftSocketPath},
		jobSlots:    make(chan struct{}, cfg.MaxConcurrentJobs),
	}
}

func (a *Agent) Run(ctx context.Context) error {
	attempt := 0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		err := a.runOnce(ctx)
		if err == nil {
			attempt = 0
			continue
		}

		attempt++
		wait := backoff(attempt)
		log.Printf("connection failed: %v; retrying in %s", err, wait)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (a *Agent) runOnce(ctx context.Context) error {
	headers := map[string][]string{}
	if a.cfg.APIJWT != "" {
		headers["Authorization"] = []string{"Bearer " + a.cfg.APIJWT}
	}

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, a.cfg.CoordinatorURL, headers)
	if err != nil {
		return fmt.Errorf("dial websocket: %w", err)
	}
	defer conn.Close()

	if err := a.sendRegistration(conn); err != nil {
		return err
	}

	heartbeatTicker := time.NewTicker(time.Duration(a.cfg.HeartbeatSeconds) * time.Second)
	defer heartbeatTicker.Stop()

	errCh := make(chan error, 1)
	go func() {
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}

			var msg inboundMessage
			if err := json.Unmarshal(payload, &msg); err != nil {
				log.Printf("invalid message payload: %v", err)
				continue
			}
			if msg.Type != "job_assignment" {
				continue
			}

			select {
			case a.jobSlots <- struct{}{}:
				go func(job inboundMessage) {
					defer func() { <-a.jobSlots }()
					a.handleJob(conn, job)
				}(msg)
			default:
				log.Printf("job %s skipped: max concurrency reached", msg.JobID)
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errCh:
			return fmt.Errorf("websocket read: %w", err)
		case <-heartbeatTicker.C:
			if err := a.sendHeartbeat(conn); err != nil {
				return err
			}
		}
	}
}

func (a *Agent) sendRegistration(conn *websocket.Conn) error {
	msg := map[string]any{
		"type":    "register",
		"node_id": a.cfg.NodeID,
		"resources": map[string]any{
			"cpu":             a.cfg.MaxCPUCores,
			"memory_mb":       a.cfg.MaxMemoryGB * 1024,
			"max_concurrency": a.cfg.MaxConcurrentJobs,
			"os":              "macos",
		},
	}
	return a.writeJSON(conn, msg)
}

func (a *Agent) sendHeartbeat(conn *websocket.Conn) error {
	msg := map[string]any{
		"type":    "heartbeat",
		"node_id": a.cfg.NodeID,
		"load": map[string]any{
			"running_jobs": a.runningJobs.Load(),
		},
	}
	return a.writeJSON(conn, msg)
}

func (a *Agent) handleJob(conn *websocket.Conn, job inboundMessage) {
	a.runningJobs.Add(1)
	defer a.runningJobs.Add(-1)
	log.Printf("job %s started", job.JobID)

	vmID := "vm-" + job.JobID
	if _, err := a.swiftClient.Call(map[string]any{
		"action":     "create_vm",
		"request_id": job.JobID + "-create",
		"vm_id":      vmID,
		"cpu_cores":  max(1, job.CPU),
		"memory_mb":  max(256, job.MemoryMB),
	}); err != nil {
		log.Printf("job %s create_vm failed: %v", job.JobID, err)
		a.sendJobResult(conn, job.JobID, false, "", "", -1, true, "", fmt.Sprintf("create_vm failed: %v", err))
		return
	}
	log.Printf("job %s create_vm ok", job.JobID)

	resp, err := a.swiftClient.Call(map[string]any{
		"action":               "run_job",
		"request_id":           job.JobID + "-run",
		"vm_id":                vmID,
		"cmd":                  job.Cmd,
		"max_duration_seconds": max(1, job.MaxDurationSeconds),
		"env":                  job.Env,
	})
	if err != nil {
		log.Printf("job %s run_job failed: %v", job.JobID, err)
		a.sendJobResult(conn, job.JobID, false, "", "", -1, true, "", fmt.Sprintf("run_job failed: %v", err))
		return
	}
	log.Printf("job %s run_job response received", job.JobID)

	_, _ = a.swiftClient.Call(map[string]any{
		"action":     "destroy_vm",
		"request_id": job.JobID + "-destroy",
		"vm_id":      vmID,
	})

	ok, _ := resp["ok"].(bool)
	if !ok {
		log.Printf("job %s run_job returned error payload: %s", job.JobID, getString(resp, "error"))
		a.sendJobResult(conn, job.JobID, false, "", "", -1, true, "", getString(resp, "error"))
		return
	}

	data, _ := resp["data"].(map[string]any)
	stdout := getString(data, "stdout")
	stderr := getString(data, "stderr")
	exitCode := getInt(data, "exit_code")
	timedOut := getString(data, "timed_out") == "true"
	resultDir := getString(data, "result_dir")

	archivePath := ""
	if resultDir != "" {
		archivePath, err = compressDir(resultDir)
		if err != nil {
			log.Printf("compress result dir failed: %v", err)
		}
	}

	log.Printf("job %s completed, sending result", job.JobID)
	a.sendJobResult(conn, job.JobID, true, stdout, stderr, exitCode, timedOut, archivePath, "")
}

func (a *Agent) sendJobResult(conn *websocket.Conn, jobID string, success bool, stdout, stderr string, exitCode int, timedOut bool, archivePath, errMsg string) {
	msg := map[string]any{
		"type":        "job_result",
		"node_id":     a.cfg.NodeID,
		"job_id":      jobID,
		"success":     success,
		"stdout":      stdout,
		"stderr":      stderr,
		"exit_code":   exitCode,
		"timed_out":   timedOut,
		"error":       errMsg,
		"archivePath": archivePath,
	}
	if err := a.writeJSON(conn, msg); err != nil {
		log.Printf("send job result failed: %v", err)
	}
}

func (a *Agent) writeJSON(conn *websocket.Conn, msg map[string]any) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	return conn.WriteJSON(msg)
}

func backoff(attempt int) time.Duration {
	s := math.Min(30, math.Pow(2, float64(attempt)))
	return time.Duration(s) * time.Second
}

func compressDir(dir string) (string, error) {
	archivePath := filepath.Join(os.TempDir(), fmt.Sprintf("dcn-result-%d.tar.gz", time.Now().UnixNano()))
	out, err := os.Create(archivePath)
	if err != nil {
		return "", err
	}
	defer out.Close()

	gz := gzip.NewWriter(out)
	defer gz.Close()

	tw := tar.NewWriter(gz)
	defer tw.Close()

	err = filepath.Walk(dir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = relPath
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}

		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
		return "", err
	}

	return archivePath, nil
}

func getString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if ok {
		return s
	}
	return fmt.Sprint(v)
}

func getInt(m map[string]any, key string) int {
	s := getString(m, key)
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
