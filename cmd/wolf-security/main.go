package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/config"
	"github.com/JavadWolf-af/Wolf_Security/internal/database"
	"github.com/JavadWolf-af/Wolf_Security/internal/groupstore"
	"github.com/JavadWolf-af/Wolf_Security/internal/handlers"
	"github.com/JavadWolf-af/Wolf_Security/internal/owner"
	tele "gopkg.in/telebot.v4"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	master, err := database.Open(ctx, cfg.MySQLDSN)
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

	repo := owner.NewRepository(master.DB)
	if err := repo.EnsureOwnerTableReady(context.Background()); err != nil {
		log.Fatalf("owner repository check failed: %v", err)
	}
	groups := groupstore.New(cfg.MySQLDSN, cfg.GroupStorage)
	defer groups.Close()
	handlers.Register(bot, cfg, repo, groups, logger)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-stop; logger.Info("shutdown signal received"); bot.Stop() }()
	logger.Info("Wolf Security is running")
	bot.Start()
	logger.Info("Wolf Security stopped")
}
