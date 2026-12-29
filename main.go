package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nxkh4ng/debui/config"
	"github.com/nxkh4ng/debui/database"
	"github.com/nxkh4ng/debui/server"
)

const (
	dbTimeout       = 15 * time.Second
	shutdownTimeout = 30 * time.Second
)

func main() {
	if code := run(); code == 1 {
		os.Exit(1)
	}
}

func run() int {
	// Configuration
	cfg, err := config.Load(".env")
	if err != nil {
		slog.Error("debui: config load failed", "error", err)
		return 1
	}
	slog.Info("debui: config loaded", "port", cfg.Port, "driver", cfg.Driver, "dsn", cfg.DSN)

	// Database
	dbCtx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	db, err := database.New(dbCtx, cfg.Driver, cfg.DSN)
	if err != nil {
		slog.Error("debui: db new failed", "error", err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Warn("debui: db close failed", "error", err)
		}
	}()
	slog.Info("debui: db connected")

	// Context signal
	srvCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Server
	addr := "127.0.0.1:" + cfg.Port
	srv := server.New(addr, db)
	slog.Info("debui: server listen on", "addr", addr)

	if err := srv.RunAndShutdown(srvCtx, shutdownTimeout); err != nil {
		slog.Error("debui: server failed", "error", err)
		return 1
	}
	slog.Info("debui: server shutdown")

	return 0
}
