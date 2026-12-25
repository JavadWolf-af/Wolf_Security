package app

import (
	"bufio"
	"context"
	"errors"
	tele "gopkg.in/telebot.v4"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Source sections migrated from main.go: startup and configuration
// ==================== main.go ====================
func Run() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := LoadConfig()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	master, err := OpenMasterDatabase(ctx, cfg.MySQLDSN)
	cancel()
	if err != nil {
		log.Fatalf("database startup failed: %v", err)
	}
	defer master.Close()

	if err := os.MkdirAll(cfg.GroupStorage, 0750); err != nil {
		log.Fatalf("create group storage: %v", err)
	}
	bot, err := tele.NewBot(tele.Settings{
		Token: cfg.BotToken,
		Poller: &tele.LongPoller{
			Timeout: cfg.PollingTimeout,
			// chat_member is required for immediate notifications when a user
			// leaves one of the mandatory membership destinations.
			AllowedUpdates: []string{
				"message", "edited_message", "channel_post", "edited_channel_post",
				"callback_query", "my_chat_member", "chat_member", "chat_join_request",
				"poll", "poll_answer",
			},
		},
		OnError: func(err error, ctx tele.Context) {
			logger.Error("telegram update error", "error", err)
		},
	})
	if err != nil {
		log.Fatalf("telegram bot startup failed: %v", err)
	}
	logger.Info("telegram bot initialized", "username", bot.Me.Username)

	repo := NewOwnerRepository(master.DB)
	if err := repo.EnsureOwnerTableReady(context.Background()); err != nil {
		log.Fatalf("owner repository check failed: %v", err)
	}
	groups := NewGroupStore(cfg.MySQLDSN, cfg.GroupStorage)
	defer groups.Close()
	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()
	handler := Register(bot, cfg, repo, groups, logger)
	if cfg.TelegramAPIID > 0 {
		mtproto, mtprotoErr := NewMTProtoService(cfg, bot.Me.ID, logger)
		if mtprotoErr != nil {
			log.Fatalf("MTProto setup failed: %v", mtprotoErr)
		}
		handler.mtproto = mtproto
		go func() {
			if runErr := mtproto.Run(appCtx); runErr != nil && appCtx.Err() == nil {
				logger.Error("MTProto bot connection stopped", "error", runErr)
			}
		}()
		logger.Info("MTProto bot connection is enabled")
	} else {
		logger.Info("MTProto participant-list access is disabled; TELEGRAM_API_ID and TELEGRAM_API_HASH are not configured")
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-stop; appCancel(); logger.Info("shutdown signal received"); bot.Stop() }()
	logger.Info("Wolf Security is running")
	bot.Start()
	logger.Info("Wolf Security stopped")
}

// ==================== config.go ====================
func LoadConfig() (Config, error) {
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

	telegramAPIID, telegramAPIHash, err := telegramAPICredentialsFromEnv()
	if err != nil {
		return Config{}, err
	}
	sessionFile := strings.TrimSpace(os.Getenv("TELEGRAM_MTPROTO_SESSION_FILE"))
	if sessionFile == "" {
		groupStorage := envOr("GROUP_STORAGE_DIR", "./storage/groups")
		sessionFile = filepath.Join(filepath.Dir(groupStorage), "mtproto", "bot-session.json")
	}

	cfg := Config{
		BotToken:           os.Getenv("BOT_TOKEN"),
		SuperOwnerID:       id,
		MySQLDSN:           os.Getenv("MYSQL_DSN"),
		AppEnv:             envOr("APP_ENV", "production"),
		LogLevel:           envOr("LOG_LEVEL", "info"),
		GroupStorage:       envOr("GROUP_STORAGE_DIR", "./storage/groups"),
		PollingTimeout:     timeout,
		TelegramAPIID:      telegramAPIID,
		TelegramAPIHash:    telegramAPIHash,
		MTProtoSessionFile: sessionFile,
	}
	if cfg.BotToken == "" {
		return Config{}, errors.New("BOT_TOKEN is required")
	}
	if cfg.MySQLDSN == "" {
		return Config{}, errors.New("MYSQL_DSN is required")
	}
	return cfg, nil
}

// telegramAPICredentialsFromEnv accepts the short names used in existing
// server .env files, while retaining the TELEGRAM_ names for compatibility.
// TELEGRAM_ values take precedence when both forms are present.
func telegramAPICredentialsFromEnv() (int, string, error) {
	return parseTelegramAPICredentials(
		envOr("TELEGRAM_API_ID", os.Getenv("API_ID")),
		envOr("TELEGRAM_API_HASH", os.Getenv("API_HASH")),
	)
}

func parseTelegramAPICredentials(idRaw, hashRaw string) (int, string, error) {
	idRaw = strings.TrimSpace(idRaw)
	hashRaw = strings.TrimSpace(hashRaw)
	if idRaw == "" && hashRaw == "" {
		return 0, "", nil
	}
	if idRaw == "" || hashRaw == "" {
		return 0, "", errors.New("API_ID/API_HASH (or TELEGRAM_API_ID/TELEGRAM_API_HASH) must be configured together")
	}
	id, err := strconv.ParseInt(idRaw, 10, 32)
	if err != nil || id <= 0 {
		return 0, "", errors.New("API_ID must be a positive 32-bit integer")
	}
	if len(hashRaw) != 32 {
		return 0, "", errors.New("TELEGRAM_API_HASH must contain exactly 32 hexadecimal characters")
	}
	for _, ch := range hashRaw {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return 0, "", errors.New("TELEGRAM_API_HASH must contain exactly 32 hexadecimal characters")
		}
	}
	return int(id), hashRaw, nil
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
