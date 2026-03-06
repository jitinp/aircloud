package store

import (
	"context"
	"log"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eons/network/coordinator-go/internal/model"
	"github.com/redis/go-redis/v9"
)

const redisNodesSetKey = "dcn:nodes:ids"

type Store struct {
	mu    sync.RWMutex
	jobs  map[string]*model.JobRecord
	queue []string
	nodes map[string]*model.NodeRecord
	rng   *rand.Rand

	redisEnabled bool
	redisClient  *redis.Client
	nodeTTL      time.Duration
}

func New(redisURL string, heartbeatSeconds int) *Store {
	s := &Store{
		jobs:  make(map[string]*model.JobRecord),
		nodes: make(map[string]*model.NodeRecord),
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}

	if heartbeatSeconds <= 0 {
		heartbeatSeconds = 10
	}
	s.nodeTTL = time.Duration(heartbeatSeconds*3) * time.Second

	if redisURL == "" {
		return s
	}

	opts, err := redisOptions(redisURL)
	if err != nil {
		log.Printf("redis disabled (invalid REDIS_URL): %v", err)
		return s
	}

	client := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Printf("redis disabled (ping failed): %v", err)
		_ = client.Close()
		return s
	}

	s.redisEnabled = true
	s.redisClient = client
	log.Printf("redis node state enabled: %s", redisURL)
	return s
}

func redisOptions(redisURL string) (*redis.Options, error) {
	if strings.HasPrefix(redisURL, "redis://") || strings.HasPrefix(redisURL, "rediss://") {
		return redis.ParseURL(redisURL)
	}
	return &redis.Options{Addr: redisURL}, nil
}

func redisNodeKey(nodeID string) string {
	return "dcn:node:" + nodeID
}

func (s *Store) Close() error {
	if s.redisClient == nil {
		return nil
	}
	return s.redisClient.Close()
}

func (s *Store) EnqueueJob(job model.JobRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()

	copied := job
	s.jobs[job.ID] = &copied
	s.queue = append(s.queue, job.ID)
}

func (s *Store) GetJob(jobID string) (model.JobRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	job, ok := s.jobs[jobID]
	if !ok {
		return model.JobRecord{}, false
	}
	return *job, true
}

func (s *Store) UpsertNode(node model.NodeRecord) {
	s.mu.Lock()
	n := node
	s.nodes[n.ID] = &n
	snapshot := n
	s.mu.Unlock()

	s.syncNodeToRedis(snapshot)
}

func (s *Store) GetNode(nodeID string) (*model.NodeRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	n, ok := s.nodes[nodeID]
	return n, ok
}

func (s *Store) RemoveNode(nodeID string) {
	s.mu.Lock()
	delete(s.nodes, nodeID)
	s.mu.Unlock()

	s.removeNodeFromRedis(nodeID)
}

func (s *Store) ListNodeStatuses() []model.NodeStatus {
	if statuses, ok := s.listNodeStatusesFromRedis(); ok {
		return statuses
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]model.NodeStatus, 0, len(s.nodes))
	for _, n := range s.nodes {
		out = append(out, model.NodeStatus{
			NodeID:         n.ID,
			Online:         n.Online,
			CPU:            n.CPU,
			MemoryMB:       n.MemoryMB,
			RunningJobs:    n.RunningJobs,
			MaxConcurrency: n.MaxConcurrency,
			LastHeartbeat:  n.LastHeartbeat,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out
}

func (s *Store) ApplyHeartbeat(nodeID string, runningJobs int) {
	s.mu.Lock()
	n, ok := s.nodes[nodeID]
	if !ok {
		s.mu.Unlock()
		return
	}
	n.LastHeartbeat = time.Now().UnixMilli()
	n.Online = true
	n.RunningJobs = runningJobs
	snapshot := *n
	s.mu.Unlock()

	s.syncNodeToRedis(snapshot)
}

func (s *Store) MarkNodeOffline(thresholdMs int64) {
	s.mu.Lock()
	now := time.Now().UnixMilli()
	offlineSnapshots := make([]model.NodeRecord, 0)
	for _, n := range s.nodes {
		if now-n.LastHeartbeat > thresholdMs && n.Online {
			n.Online = false
			offlineSnapshots = append(offlineSnapshots, *n)
		}
	}
	s.mu.Unlock()

	for _, n := range offlineSnapshots {
		s.syncNodeToRedis(n)
	}
}

func (s *Store) SelectNextDispatchableJob() (model.JobRecord, bool) {
	s.mu.Lock()
	for i := 0; i < len(s.queue); i++ {
		jobID := s.queue[i]
		job := s.jobs[jobID]
		if job == nil || job.State != model.JobQueued {
			continue
		}

		node := s.pickNodeLocked(job.Spec)
		if node == nil {
			continue
		}

		s.queue = append(s.queue[:i], s.queue[i+1:]...)
		node.RunningJobs++
		job.State = model.JobRunning
		job.NodeID = node.ID
		job.StartedAt = time.Now().UnixMilli()

		nodeSnapshot := *node
		jobCopy := *job
		s.mu.Unlock()

		s.syncNodeToRedis(nodeSnapshot)
		return jobCopy, true
	}
	s.mu.Unlock()

	return model.JobRecord{}, false
}

func (s *Store) pickNodeLocked(spec model.JobSpec) *model.NodeRecord {
	candidates := make([]*model.NodeRecord, 0)
	for _, n := range s.nodes {
		if !n.Online {
			continue
		}
		if n.RunningJobs >= n.MaxConcurrency {
			continue
		}
		if n.CPU < spec.Resources.CPU {
			continue
		}
		if n.MemoryMB < spec.Resources.MemoryMB {
			continue
		}
		candidates = append(candidates, n)
	}
	if len(candidates) == 0 {
		return nil
	}
	return candidates[s.rng.Intn(len(candidates))]
}

func (s *Store) DecrementNodeLoad(nodeID string) {
	s.mu.Lock()
	n, ok := s.nodes[nodeID]
	if !ok {
		s.mu.Unlock()
		return
	}
	if n.RunningJobs > 0 {
		n.RunningJobs--
	}
	snapshot := *n
	s.mu.Unlock()

	s.syncNodeToRedis(snapshot)
}

func (s *Store) MarkJobCompleted(jobID string, payload model.CompletionPayload) {
	s.mu.Lock()
	defer s.mu.Unlock()

	job, ok := s.jobs[jobID]
	if !ok {
		return
	}
	job.State = model.JobCompleted
	job.Stdout = payload.Stdout
	job.Stderr = payload.Stderr
	job.ExitCode = payload.ExitCode
	job.TimedOut = payload.TimedOut
	job.ResultURL = payload.ResultURL
	job.CompletedAt = time.Now().UnixMilli()
	job.EscrowState = model.EscrowReleased
}

func (s *Store) MarkJobFailed(jobID, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	job, ok := s.jobs[jobID]
	if !ok {
		return
	}
	job.State = model.JobFailed
	job.Error = errMsg
	job.CompletedAt = time.Now().UnixMilli()
	job.EscrowState = model.EscrowRefunded
}

func (s *Store) syncNodeToRedis(node model.NodeRecord) {
	if !s.redisEnabled || s.redisClient == nil || node.ID == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	fields := map[string]any{
		"node_id":         node.ID,
		"online":          boolToInt(node.Online),
		"cpu":             node.CPU,
		"memory_mb":       node.MemoryMB,
		"running_jobs":    node.RunningJobs,
		"max_concurrency": node.MaxConcurrency,
		"last_heartbeat":  node.LastHeartbeat,
	}

	_, err := s.redisClient.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.SAdd(ctx, redisNodesSetKey, node.ID)
		pipe.HSet(ctx, redisNodeKey(node.ID), fields)
		pipe.Expire(ctx, redisNodeKey(node.ID), s.nodeTTL)
		return nil
	})
	if err != nil {
		log.Printf("redis sync node failed (%s): %v", node.ID, err)
	}
}

func (s *Store) removeNodeFromRedis(nodeID string) {
	if !s.redisEnabled || s.redisClient == nil || nodeID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	_, err := s.redisClient.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.SRem(ctx, redisNodesSetKey, nodeID)
		pipe.Del(ctx, redisNodeKey(nodeID))
		return nil
	})
	if err != nil {
		log.Printf("redis remove node failed (%s): %v", nodeID, err)
	}
}

func (s *Store) listNodeStatusesFromRedis() ([]model.NodeStatus, bool) {
	if !s.redisEnabled || s.redisClient == nil {
		return nil, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ids, err := s.redisClient.SMembers(ctx, redisNodesSetKey).Result()
	if err != nil {
		log.Printf("redis list nodes failed: %v", err)
		return nil, false
	}
	if len(ids) == 0 {
		return []model.NodeStatus{}, true
	}

	pipe := s.redisClient.Pipeline()
	hcmds := make(map[string]*redis.MapStringStringCmd, len(ids))
	ttlcmds := make(map[string]*redis.DurationCmd, len(ids))
	for _, id := range ids {
		key := redisNodeKey(id)
		hcmds[id] = pipe.HGetAll(ctx, key)
		ttlcmds[id] = pipe.TTL(ctx, key)
	}
	_, err = pipe.Exec(ctx)
	if err != nil && err != redis.Nil {
		log.Printf("redis fetch node hashes failed: %v", err)
		return nil, false
	}

	out := make([]model.NodeStatus, 0, len(ids))
	stale := make([]any, 0)
	for _, id := range ids {
		f := hcmds[id].Val()
		if len(f) == 0 {
			stale = append(stale, id)
			continue
		}

		ttl := ttlcmds[id].Val()
		status := model.NodeStatus{
			NodeID:         getStringField(f, "node_id", id),
			Online:         parseBoolField(f, "online"),
			CPU:            parseIntField(f, "cpu"),
			MemoryMB:       parseIntField(f, "memory_mb"),
			RunningJobs:    parseIntField(f, "running_jobs"),
			MaxConcurrency: parseIntField(f, "max_concurrency"),
			LastHeartbeat:  parseInt64Field(f, "last_heartbeat"),
		}
		if ttl <= 0 {
			status.Online = false
		}
		out = append(out, status)
	}

	if len(stale) > 0 {
		if err := s.redisClient.SRem(ctx, redisNodesSetKey, stale...).Err(); err != nil {
			log.Printf("redis cleanup stale node ids failed: %v", err)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out, true
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func parseIntField(fields map[string]string, key string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(fields[key]))
	return v
}

func parseInt64Field(fields map[string]string, key string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(fields[key]), 10, 64)
	return v
}

func parseBoolField(fields map[string]string, key string) bool {
	raw := strings.ToLower(strings.TrimSpace(fields[key]))
	return raw == "1" || raw == "true" || raw == "yes"
}

func getStringField(fields map[string]string, key, fallback string) string {
	if v := strings.TrimSpace(fields[key]); v != "" {
		return v
	}
	return fallback
}
