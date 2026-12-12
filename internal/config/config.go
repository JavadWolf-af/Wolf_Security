package config

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	BotToken       string
	SuperOwnerID   int64
	MySQLDSN       string
	AppEnv         string
	LogLevel       string
	GroupStorage   string
	PollingTimeout time.Duration
}

func Load() (Config, error) {
	// Loading .env is optional; systemd EnvironmentFile is also supported.
	loadDotEnv(".env")

	id, err := strconv.ParseInt(os.Getenv("SUPER_OWNER_ID"), 10, 64)
	if err != nil || id <= 0 {
		return Config{}, errors.New("SUPER_OWNER_ID must be a positive Telegram numeric ID")
	}

	timeout := 10 * time.Second
	if raw := os.Getenv("POLLING_TIMEOUT"); raw != "" {
		timeout, err = time.ParseDuration(raw)
		if err != nil || timeout <= 0 {
			return Config{}, errors.New("POLLING_TIMEOUT must be a positive duration, e.g. 10s")
		}
	}

	cfg := Config{
		BotToken:       os.Getenv("BOT_TOKEN"),
		SuperOwnerID:   id,
		MySQLDSN:       os.Getenv("MYSQL_DSN"),
		AppEnv:         envOr("APP_ENV", "production"),
		LogLevel:       envOr("LOG_LEVEL", "info"),
		GroupStorage:   envOr("GROUP_STORAGE_DIR", "./storage/groups"),
		PollingTimeout: timeout,
	}
	if cfg.BotToken == "" {
		return Config{}, errors.New("BOT_TOKEN is required")
	}
	if cfg.MySQLDSN == "" {
		return Config{}, errors.New("MYSQL_DSN is required")
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// loadDotEnv is intentionally small and conservative: process environment always wins.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			if decoded, err := strconv.Unquote(value); err == nil {
				value = decoded
			} else {
				value = value[1 : len(value)-1]
			}
		} else if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
			value = value[1 : len(value)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}
