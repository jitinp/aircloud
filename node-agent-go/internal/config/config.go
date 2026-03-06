package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	CoordinatorURL    string `yaml:"coordinator_url"`
	NodeID            string `yaml:"node_id"`
	APIJWT            string `yaml:"api_jwt"`
	SwiftSocketPath   string `yaml:"swift_socket_path"`
	MaxCPUCores       int    `yaml:"max_cpu_cores"`
	MaxMemoryGB       int    `yaml:"max_memory_gb"`
	MaxConcurrentJobs int    `yaml:"max_concurrent_jobs"`
	HeartbeatSeconds  int    `yaml:"heartbeat_seconds"`
}

func Load(path string) (Config, error) {
	var cfg Config
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("parse yaml: %w", err)
	}
	if cfg.HeartbeatSeconds <= 0 {
		cfg.HeartbeatSeconds = 10
	}
	if cfg.MaxConcurrentJobs <= 0 {
		cfg.MaxConcurrentJobs = 1
	}
	if cfg.SwiftSocketPath == "" {
		cfg.SwiftSocketPath = "/tmp/dcn-agent.sock"
	}
	if cfg.CoordinatorURL == "" || cfg.NodeID == "" {
		return cfg, fmt.Errorf("coordinator_url and node_id are required")
	}
	return cfg, nil
}
