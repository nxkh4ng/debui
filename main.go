package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/nxkh4ng/debui/config"
	"github.com/nxkh4ng/debui/database"
)

const dbTimeout = 15 * time.Second

func main() {
	if code := run(); code == 1 {
		os.Exit(1)
	}
}

func run() int {
	// Configuration
	cfg, err := config.Load(".env")
	if err != nil {
		slog.Error("debui: config failed", "error", err)
		return 1
	}
	slog.Info("config", "port", cfg.Port, "driver", cfg.Driver, "dsn", cfg.DSN)

	// Database
	dbCtx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	db, err := database.New(dbCtx, cfg.Driver, cfg.DSN)
	if err != nil {
		slog.Error("debui: db failed", "error", err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Warn("db close failed", "error", err)
		}
	}()
	slog.Info("db connected")
	return 0
}
