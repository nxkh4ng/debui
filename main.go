package main

import (
	"log/slog"
	"os"

	"github.com/nxkh4ng/debui/config"
)

func main() {
	if code := run(); code == 1 {
		os.Exit(1)
	}
}

func run() int {
	cfg, err := config.Load(".env")
	if err != nil {
		slog.Error("debui: config", "error", err)
		return 1
	}
	slog.Info("config", "port", cfg.Port, "driver", cfg.Driver, "dsn", cfg.DSN)
	return 0
}
