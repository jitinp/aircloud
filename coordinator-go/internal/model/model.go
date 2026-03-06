package model

import (
	"sync"

	"github.com/gorilla/websocket"
)

type JobState string

const (
	JobQueued    JobState = "queued"
	JobRunning   JobState = "running"
	JobCompleted JobState = "completed"
	JobFailed    JobState = "failed"
)

type EscrowState string

const (
	EscrowLocked   EscrowState = "locked"
	EscrowReleased EscrowState = "released"
	EscrowRefunded EscrowState = "refunded"
)

type JobSpec struct {
	Image              string            `json:"image,omitempty"`
	Cmd                string            `json:"cmd"`
	Env                map[string]string `json:"env,omitempty"`
	Resources          JobResources      `json:"resources"`
	MaxDurationSeconds int               `json:"max_duration_seconds"`
}

type JobResources struct {
	CPU      int `json:"cpu"`
	MemoryMB int `json:"memory_mb"`
}

type JobRecord struct {
	ID          string      `json:"id"`
	RequesterID string      `json:"requester_id,omitempty"`
	State       JobState    `json:"state"`
	Spec        JobSpec     `json:"spec"`
	CreatedAt   int64       `json:"createdAt"`
	NodeID      string      `json:"nodeId,omitempty"`
	StartedAt   int64       `json:"startedAt,omitempty"`
	CompletedAt int64       `json:"completedAt,omitempty"`
	Stdout      string      `json:"stdout,omitempty"`
	Stderr      string      `json:"stderr,omitempty"`
	ExitCode    int         `json:"exitCode,omitempty"`
	TimedOut    bool        `json:"timedOut,omitempty"`
	ResultURL   string      `json:"resultUrl,omitempty"`
	Error       string      `json:"error,omitempty"`
	EscrowState EscrowState `json:"escrowState"`
}

type NodeRecord struct {
	ID             string
	CPU            int
	MemoryMB       int
	MaxConcurrency int
	RunningJobs    int
	LastHeartbeat  int64
	Online         bool
	Conn           *websocket.Conn
	WriteMu        sync.Mutex
}

type NodeStatus struct {
	NodeID         string `json:"node_id"`
	Online         bool   `json:"online"`
	CPU            int    `json:"cpu"`
	MemoryMB       int    `json:"memory_mb"`
	RunningJobs    int    `json:"running_jobs"`
	MaxConcurrency int    `json:"max_concurrency"`
	LastHeartbeat  int64  `json:"last_heartbeat"`
}

type CompletionPayload struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	TimedOut  bool
	ResultURL string
}

type WalletUser struct {
	Address       string `json:"address"`
	FirstSeenAt   int64  `json:"first_seen_at"`
	LastLoginAt   int64  `json:"last_login_at"`
	LastChainID   int    `json:"last_chain_id"`
	LoginCount    int64  `json:"login_count"`
	LastUserAgent string `json:"last_user_agent,omitempty"`
}

type UsageTotals struct {
	TotalJobs            int64 `json:"total_jobs"`
	JobsCompleted        int64 `json:"jobs_completed"`
	JobsFailed           int64 `json:"jobs_failed"`
	TimedOutJobs         int64 `json:"timed_out_jobs"`
	TotalDurationSeconds int64 `json:"total_duration_seconds"`
	TotalCPUCoresSeconds int64 `json:"total_cpu_core_seconds"`
	TotalMemoryMBSeconds int64 `json:"total_memory_mb_seconds"`
}

type JobUsageRecord struct {
	JobID            string
	RequesterID      string
	NodeID           string
	DurationSeconds  int64
	CPUCores         int
	MemoryMB         int
	Success          bool
	TimedOut         bool
	RecordedAtUnixMS int64
}
