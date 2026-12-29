package config

import (
	"bufio"
	"errors"
	"os"
	"strings"
)

const (
	defaultPort   = "8080"
	defaultDriver = "sqlite"
)

var ErrDSNRequired = errors.New("DSN is required")

type Config struct {
	Port   string
	Driver string
	DSN    string
}

func Load(filename string) (*Config, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	env := make(map[string]string, 3)

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#") || !strings.HasPrefix(line, "DEBUI_") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		env[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	cfg := &Config{
		Port:   env["DEBUI_PORT"],
		Driver: env["DEBUI_DRIVER"],
		DSN:    env["DEBUI_DSN"],
	}

	if cfg.DSN == "" {
		return nil, ErrDSNRequired
	}
	if cfg.Port == "" {
		cfg.Port = defaultPort
	}
	if cfg.Driver == "" {
		cfg.Driver = defaultDriver
	}

	return cfg, nil
}
