package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/eons/network/coordinator-go/internal/config"
	"github.com/eons/network/coordinator-go/internal/server"
)

func main() {
	cfg := config.Load()
	srv := server.New(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := srv.Run(ctx); err != nil {
		log.Fatalf("coordinator failed: %v", err)
	}
}
