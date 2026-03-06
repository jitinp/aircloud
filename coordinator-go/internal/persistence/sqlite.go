package persistence

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eons/network/coordinator-go/internal/model"
	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLiteStore(path string) (*SQLiteStore, error) {
	if path == "" {
		path = "./data/coordinator.db"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create sqlite dir: %w", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	store := &SQLiteStore{db: db}
	if err := store.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS wallet_users (
  address TEXT PRIMARY KEY,
  first_seen_at INTEGER NOT NULL,
  last_login_at INTEGER NOT NULL,
  last_chain_id INTEGER NOT NULL,
  login_count INTEGER NOT NULL,
  last_user_agent TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS usage_ledger (
  job_id TEXT PRIMARY KEY,
  requester_id TEXT NOT NULL,
  node_id TEXT NOT NULL,
  duration_seconds INTEGER NOT NULL,
  cpu_cores INTEGER NOT NULL,
  memory_mb INTEGER NOT NULL,
  success INTEGER NOT NULL,
  timed_out INTEGER NOT NULL,
  recorded_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_sessions (
  token_hash TEXT PRIMARY KEY,
  token_prefix TEXT NOT NULL,
  address TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  revoked INTEGER NOT NULL DEFAULT 0
);`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate sqlite schema: %w", err)
	}
	return nil
}

func (s *SQLiteStore) UpsertWalletUser(address string, chainID int, userAgent string, at time.Time) (model.WalletUser, error) {
	const upsert = `
INSERT INTO wallet_users(address, first_seen_at, last_login_at, last_chain_id, login_count, last_user_agent)
VALUES (?, ?, ?, ?, 1, ?)
ON CONFLICT(address) DO UPDATE SET
  last_login_at=excluded.last_login_at,
  last_chain_id=excluded.last_chain_id,
  login_count=wallet_users.login_count + 1,
  last_user_agent=excluded.last_user_agent;`

	ts := at.UnixMilli()
	if _, err := s.db.Exec(upsert, address, ts, ts, chainID, userAgent); err != nil {
		return model.WalletUser{}, fmt.Errorf("upsert wallet user: %w", err)
	}

	user, ok, err := s.GetWalletUser(address)
	if err != nil {
		return model.WalletUser{}, err
	}
	if !ok {
		return model.WalletUser{}, fmt.Errorf("wallet user not found after upsert")
	}
	return user, nil
}

func (s *SQLiteStore) GetWalletUser(address string) (model.WalletUser, bool, error) {
	const query = `
SELECT address, first_seen_at, last_login_at, last_chain_id, login_count, last_user_agent
FROM wallet_users
WHERE address = ?;`

	var u model.WalletUser
	err := s.db.QueryRow(query, address).Scan(
		&u.Address,
		&u.FirstSeenAt,
		&u.LastLoginAt,
		&u.LastChainID,
		&u.LoginCount,
		&u.LastUserAgent,
	)
	if err == sql.ErrNoRows {
		return model.WalletUser{}, false, nil
	}
	if err != nil {
		return model.WalletUser{}, false, fmt.Errorf("get wallet user: %w", err)
	}
	return u, true, nil
}

func (s *SQLiteStore) RecordJobUsage(entry model.JobUsageRecord) error {
	const upsert = `
INSERT INTO usage_ledger(
  job_id,
  requester_id,
  node_id,
  duration_seconds,
  cpu_cores,
  memory_mb,
  success,
  timed_out,
  recorded_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(job_id) DO NOTHING;`

	successInt := 0
	if entry.Success {
		successInt = 1
	}
	timedOutInt := 0
	if entry.TimedOut {
		timedOutInt = 1
	}

	_, err := s.db.Exec(
		upsert,
		entry.JobID,
		entry.RequesterID,
		entry.NodeID,
		entry.DurationSeconds,
		entry.CPUCores,
		entry.MemoryMB,
		successInt,
		timedOutInt,
		entry.RecordedAtUnixMS,
	)
	if err != nil {
		return fmt.Errorf("record job usage: %w", err)
	}
	return nil
}

func (s *SQLiteStore) GetRequesterUsage(requesterID string) (model.UsageTotals, error) {
	const query = `
SELECT
  COALESCE(COUNT(*), 0) AS total_jobs,
  COALESCE(SUM(CASE WHEN success = 1 THEN 1 ELSE 0 END), 0) AS jobs_completed,
  COALESCE(SUM(CASE WHEN success = 0 THEN 1 ELSE 0 END), 0) AS jobs_failed,
  COALESCE(SUM(CASE WHEN timed_out = 1 THEN 1 ELSE 0 END), 0) AS timed_out_jobs,
  COALESCE(SUM(duration_seconds), 0) AS total_duration_seconds,
  COALESCE(SUM(duration_seconds * cpu_cores), 0) AS total_cpu_core_seconds,
  COALESCE(SUM(duration_seconds * memory_mb), 0) AS total_memory_mb_seconds
FROM usage_ledger
WHERE requester_id = ?;`

	var out model.UsageTotals
	if err := s.db.QueryRow(query, requesterID).Scan(
		&out.TotalJobs,
		&out.JobsCompleted,
		&out.JobsFailed,
		&out.TimedOutJobs,
		&out.TotalDurationSeconds,
		&out.TotalCPUCoresSeconds,
		&out.TotalMemoryMBSeconds,
	); err != nil {
		return model.UsageTotals{}, fmt.Errorf("get requester usage: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) GetNodeUsage(nodeID string) (model.UsageTotals, error) {
	const query = `
SELECT
  COALESCE(COUNT(*), 0) AS total_jobs,
  COALESCE(SUM(CASE WHEN success = 1 THEN 1 ELSE 0 END), 0) AS jobs_completed,
  COALESCE(SUM(CASE WHEN success = 0 THEN 1 ELSE 0 END), 0) AS jobs_failed,
  COALESCE(SUM(CASE WHEN timed_out = 1 THEN 1 ELSE 0 END), 0) AS timed_out_jobs,
  COALESCE(SUM(duration_seconds), 0) AS total_duration_seconds,
  COALESCE(SUM(duration_seconds * cpu_cores), 0) AS total_cpu_core_seconds,
  COALESCE(SUM(duration_seconds * memory_mb), 0) AS total_memory_mb_seconds
FROM usage_ledger
WHERE node_id = ?;`

	var out model.UsageTotals
	if err := s.db.QueryRow(query, nodeID).Scan(
		&out.TotalJobs,
		&out.JobsCompleted,
		&out.JobsFailed,
		&out.TimedOutJobs,
		&out.TotalDurationSeconds,
		&out.TotalCPUCoresSeconds,
		&out.TotalMemoryMBSeconds,
	); err != nil {
		return model.UsageTotals{}, fmt.Errorf("get node usage: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) CreateSessionToken(address string, ttl time.Duration, now time.Time) (string, int64, error) {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	raw := make([]byte, 18)
	if _, err := rand.Read(raw); err != nil {
		return "", 0, fmt.Errorf("generate session token: %w", err)
	}

	enc := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	token := "mpk_" + strings.ToLower(enc)

	sum := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(sum[:])
	createdAt := now.UnixMilli()
	expiresAt := now.Add(ttl).UnixMilli()
	expiresIn := int64(ttl.Seconds())

	const insert = `
INSERT OR REPLACE INTO auth_sessions(
  token_hash, token_prefix, address, created_at, expires_at, revoked
) VALUES (?, ?, ?, ?, ?, 0);`
	if _, err := s.db.Exec(insert, tokenHash, token[:min(10, len(token))], address, createdAt, expiresAt); err != nil {
		return "", 0, fmt.Errorf("insert session token: %w", err)
	}

	return token, expiresIn, nil
}

func (s *SQLiteStore) ValidateSessionToken(token string, now time.Time) (string, bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false, nil
	}

	sum := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(sum[:])

	const query = `
SELECT address, expires_at, revoked
FROM auth_sessions
WHERE token_hash = ?;`

	var (
		address   string
		expiresAt int64
		revoked   int
	)
	err := s.db.QueryRow(query, tokenHash).Scan(&address, &expiresAt, &revoked)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("validate session token: %w", err)
	}
	if revoked == 1 {
		return "", false, nil
	}
	if now.UnixMilli() > expiresAt {
		return "", false, nil
	}
	return address, true, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *SQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}
