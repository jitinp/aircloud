package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"

	"github.com/eons/network/node-agent/internal/agent"
	"github.com/eons/network/node-agent/internal/config"
)

func main() {
	configPath := flag.String("config", "./node-agent.yaml", "path to node agent config")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	a := agent.New(cfg)
	if err := a.Run(ctx); err != nil && err != context.Canceled {
		log.Fatalf("agent stopped with error: %v", err)
	}
}
