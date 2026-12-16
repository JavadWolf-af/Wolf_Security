package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	tele "gopkg.in/telebot.v4"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ==================== main.go ====================
func main() {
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
	Register(bot, cfg, repo, groups, logger)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-stop; logger.Info("shutdown signal received"); bot.Stop() }()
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

// ==================== database.go ====================
var ErrMemberNotFound = errors.New("member not found in this group's known users")

type ModerationRepository struct{ db *sql.DB }

func NewModerationRepository(db *sql.DB) *ModerationRepository { return &ModerationRepository{db: db} }

// Counts returns aggregate counts for this group's own database.
func (r *ModerationRepository) Counts(ctx context.Context) (Counts, error) {
	var result Counts
	queries := []struct {
		q   string
		dst *int64
	}{
		{`SELECT COUNT(*) FROM members`, &result.Members},
		{`SELECT COUNT(*) FROM admins`, &result.Admins},
		{`SELECT COUNT(*) FROM special_members WHERE expires_at_unix IS NULL OR expires_at_unix > UNIX_TIMESTAMP()`, &result.Special},
		{`SELECT COUNT(*) FROM warnings`, &result.Warnings},
	}
	for _, item := range queries {
		if err := r.db.QueryRowContext(ctx, item.q).Scan(item.dst); err != nil {
			return Counts{}, err
		}
	}
	return result, nil
}

func (r *ModerationRepository) UpsertMember(ctx context.Context, member Member) error {
	if member.TelegramID <= 0 {
		return errors.New("member Telegram ID must be positive")
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO members (telegram_id, username, display_name) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE username=VALUES(username), display_name=VALUES(display_name), updated_at=CURRENT_TIMESTAMP`,
		member.TelegramID, normalizeUsername(member.Username), strings.TrimSpace(member.Name))
	return err
}

func (r *ModerationRepository) FindMemberByID(ctx context.Context, id int64) (Member, error) {
	var m Member
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM members WHERE telegram_id=?`, id).
		Scan(&m.TelegramID, &m.Username, &m.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrMemberNotFound
	}
	return m, err
}

func (r *ModerationRepository) FindMemberByUsername(ctx context.Context, username string) (Member, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	var m Member
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM members WHERE LOWER(username)=LOWER(?) ORDER BY updated_at DESC LIMIT 1`, username).
		Scan(&m.TelegramID, &m.Username, &m.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrMemberNotFound
	}
	return m, err
}

func (r *ModerationRepository) AddAdmin(ctx context.Context, member Member) error {
	if member.TelegramID <= 0 {
		return errors.New("admin Telegram ID must be positive")
	}
	if err := r.UpsertMember(ctx, member); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO admins (telegram_id, username, display_name) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE username=VALUES(username), display_name=VALUES(display_name)`,
		member.TelegramID, normalizeUsername(member.Username), strings.TrimSpace(member.Name))
	return err
}

func (r *ModerationRepository) RemoveAdmin(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM admins WHERE telegram_id=?`, id)
	if err != nil {
		return err
	}
	return requireOne(result, "admin not found")
}

func (r *ModerationRepository) IsAdmin(ctx context.Context, id int64) (bool, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE telegram_id=?`, id).Scan(&count)
	return count > 0, err
}

func (r *ModerationRepository) ListAdmins(ctx context.Context, limit int) ([]Member, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, `SELECT telegram_id, username, display_name FROM admins ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.TelegramID, &m.Username, &m.Name); err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func (r *ModerationRepository) AddSpecial(ctx context.Context, member Member, expiresAtUnix *int64) error {
	if member.TelegramID <= 0 {
		return errors.New("special member Telegram ID must be positive")
	}
	if err := r.UpsertMember(ctx, member); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO special_members (telegram_id, username, display_name, expires_at_unix) VALUES (?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE username=VALUES(username), display_name=VALUES(display_name), expires_at_unix=VALUES(expires_at_unix)`,
		member.TelegramID, normalizeUsername(member.Username), strings.TrimSpace(member.Name), expiresAtUnix)
	return err
}

func (r *ModerationRepository) RemoveSpecial(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM special_members WHERE telegram_id=?`, id)
	if err != nil {
		return err
	}
	return requireOne(result, "special member not found")
}

func (r *ModerationRepository) ListSpecial(ctx context.Context, limit int) ([]Member, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, `SELECT telegram_id, username, display_name, expires_at_unix FROM special_members
		WHERE expires_at_unix IS NULL OR expires_at_unix > UNIX_TIMESTAMP()
		ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Member
	for rows.Next() {
		var m Member
		var expires sql.NullInt64
		if err := rows.Scan(&m.TelegramID, &m.Username, &m.Name, &expires); err != nil {
			return nil, err
		}
		if expires.Valid {
			value := expires.Int64
			m.ExpiresAtUnix = &value
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func (r *ModerationRepository) AddWarning(ctx context.Context, member Member, actorID int64, reason string) (int, error) {
	if member.TelegramID <= 0 {
		return 0, errors.New("warning target Telegram ID must be positive")
	}
	if err := r.UpsertMember(ctx, member); err != nil {
		return 0, err
	}
	if _, err := r.db.ExecContext(ctx, `INSERT INTO warnings (user_id, username, display_name, actor_id, reason) VALUES (?, ?, ?, ?, ?)`,
		member.TelegramID, normalizeUsername(member.Username), strings.TrimSpace(member.Name), actorID, strings.TrimSpace(reason)); err != nil {
		return 0, err
	}
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM warnings WHERE user_id=?`, member.TelegramID).Scan(&count)
	return count, err
}

func (r *ModerationRepository) Schedule(ctx context.Context, actionType string, userID, actorID, executeAtUnix int64) error {
	if actionType != "unban" && actionType != "unmute" {
		return fmt.Errorf("unsupported scheduled action %q", actionType)
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO scheduled_actions (action_type, user_id, execute_at_unix, actor_id)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE execute_at_unix=VALUES(execute_at_unix), actor_id=VALUES(actor_id)`,
		actionType, userID, executeAtUnix, actorID)
	return err
}

func (r *ModerationRepository) FindSchedule(ctx context.Context, actionType string, userID int64) (*ScheduledAction, error) {
	var item ScheduledAction
	err := r.db.QueryRowContext(ctx, `SELECT id, action_type, user_id, execute_at_unix, actor_id FROM scheduled_actions WHERE action_type=? AND user_id=?`, actionType, userID).
		Scan(&item.ID, &item.Type, &item.UserID, &item.ExecuteAtUnix, &item.ActorID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ModerationRepository) CancelSchedule(ctx context.Context, actionType string, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_actions WHERE action_type=? AND user_id=?`, actionType, userID)
	return err
}

func (r *ModerationRepository) DueActions(ctx context.Context, nowUnix int64, limit int) ([]ScheduledAction, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, action_type, user_id, execute_at_unix, actor_id FROM scheduled_actions WHERE execute_at_unix<=? ORDER BY execute_at_unix ASC LIMIT ?`, nowUnix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ScheduledAction
	for rows.Next() {
		var item ScheduledAction
		if err := rows.Scan(&item.ID, &item.Type, &item.UserID, &item.ExecuteAtUnix, &item.ActorID); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *ModerationRepository) DeleteScheduledByID(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_actions WHERE id=?`, id)
	return err
}

func (r *ModerationRepository) Log(ctx context.Context, entry LogEntry) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO moderation_logs (actor_id, actor_role, action, target_id, target_username, details)
		VALUES (?, ?, ?, ?, ?, ?)`, entry.ActorID, entry.ActorRole, entry.Action, entry.TargetID, normalizeUsername(entry.Username), entry.Details)
	return err
}

func (r *ModerationRepository) RecentLogs(ctx context.Context, limit int) ([]LogEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `SELECT actor_id, actor_role, action, target_id, target_username, details, created_at FROM moderation_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []LogEntry
	for rows.Next() {
		var item LogEntry
		if err := rows.Scan(&item.ActorID, &item.ActorRole, &item.Action, &item.TargetID, &item.Username, &item.Details, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func normalizeUsername(value string) string { return strings.TrimPrefix(strings.TrimSpace(value), "@") }

func requireOne(result sql.Result, message string) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New(message)
	}
	return nil
}

// ClearWarnings removes every warning recorded for the specified user in
// this group's isolated moderation database. It returns the number of rows
// deleted so callers can report whether anything was cleared.
func (r *ModerationRepository) ClearWarnings(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, errors.New("warning target Telegram ID must be positive")
	}

	result, err := r.db.ExecContext(ctx, `DELETE FROM warnings WHERE user_id = ?`, userID)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// MutePermissionSnapshot stores the exact ChatPermissions that were in effect
// immediately before Wolf Security muted a member. It is stored per group so
// manual and scheduled unmute operations can restore the same permissions.

// AllDenied reports whether every member permission is disabled. It is useful
// for validating snapshots, but must never be used to infer that a snapshot is
// missing: an all-false permission set can be the user's legitimate prior state.
func (p MutePermissionSnapshot) AllDenied() bool {
	return !p.CanSendMessages && !p.CanSendAudios && !p.CanSendDocuments &&
		!p.CanSendPhotos && !p.CanSendVideos && !p.CanSendVideoNotes &&
		!p.CanSendVoiceNotes && !p.CanSendPolls && !p.CanSendOther &&
		!p.CanAddPreviews && !p.CanReactToMessages && !p.CanEditTag &&
		!p.CanChangeInfo && !p.CanInviteUsers && !p.CanPinMessages &&
		!p.CanManageTopics
}

func (r *ModerationRepository) ensureMutePermissionTable(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS mute_permission_snapshots (
		user_id BIGINT NOT NULL PRIMARY KEY,
		permissions_json LONGTEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err != nil {
		return fmt.Errorf("create mute permission snapshot table: %w", err)
	}
	return nil
}

// SaveMutePermissionSnapshot stores the first pre-mute permissions. A repeated
// mute must not overwrite the original snapshot with the already-muted rights.
func (r *ModerationRepository) SaveMutePermissionSnapshot(ctx context.Context, userID int64, snapshot MutePermissionSnapshot) error {
	if userID <= 0 {
		return errors.New("mute snapshot user ID must be positive")
	}
	if err := r.ensureMutePermissionTable(ctx); err != nil {
		return err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("encode mute permission snapshot: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `INSERT IGNORE INTO mute_permission_snapshots (user_id, permissions_json)
		VALUES (?, ?)`, userID, string(data))
	if err != nil {
		return fmt.Errorf("save mute permission snapshot: %w", err)
	}
	return nil
}

// FindMutePermissionSnapshot returns nil when the user has no saved snapshot.
func (r *ModerationRepository) FindMutePermissionSnapshot(ctx context.Context, userID int64) (*MutePermissionSnapshot, error) {
	if userID <= 0 {
		return nil, errors.New("mute snapshot user ID must be positive")
	}
	if err := r.ensureMutePermissionTable(ctx); err != nil {
		return nil, err
	}
	var data string
	err := r.db.QueryRowContext(ctx, `SELECT permissions_json FROM mute_permission_snapshots WHERE user_id=?`, userID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mute permission snapshot: %w", err)
	}
	var snapshot MutePermissionSnapshot
	if err := json.Unmarshal([]byte(data), &snapshot); err != nil {
		return nil, fmt.Errorf("decode mute permission snapshot: %w", err)
	}
	return &snapshot, nil
}

func (r *ModerationRepository) DeleteMutePermissionSnapshot(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return errors.New("mute snapshot user ID must be positive")
	}
	if err := r.ensureMutePermissionTable(ctx); err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `DELETE FROM mute_permission_snapshots WHERE user_id=?`, userID); err != nil {
		return fmt.Errorf("delete mute permission snapshot: %w", err)
	}
	return nil
}

func OpenMasterDatabase(ctx context.Context, dsn string) (*MasterStore, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open MySQL: %w", err)
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect MySQL: %w", err)
	}
	store := &MasterStore{DB: db}
	if err := store.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *MasterStore) Close() error { return s.DB.Close() }

func (s *MasterStore) Migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS group_owners (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			telegram_id BIGINT NOT NULL UNIQUE,
			username VARCHAR(64) NOT NULL DEFAULT '',
			first_name VARCHAR(128) NOT NULL DEFAULT '',
			last_name VARCHAR(128) NOT NULL DEFAULT '',
			group_chat_id BIGINT NOT NULL,
			group_title VARCHAR(255) NOT NULL DEFAULT '',
			active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			INDEX idx_group_chat_id (group_chat_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS mandatory_chats (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			chat_id BIGINT NOT NULL UNIQUE,
			chat_title VARCHAR(255) NOT NULL DEFAULT '',
			chat_username VARCHAR(64) NOT NULL DEFAULT '',
			chat_type VARCHAR(32) NOT NULL DEFAULT '',
			invite_url VARCHAR(512) NOT NULL DEFAULT '',
			active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS announcements (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			body TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS bot_users (
			telegram_id BIGINT NOT NULL PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			first_name VARCHAR(128) NOT NULL DEFAULT '',
			last_name VARCHAR(128) NOT NULL DEFAULT '',
			first_seen_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			last_seen_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			actor_id BIGINT NOT NULL DEFAULT 0,
			action VARCHAR(64) NOT NULL,
			scope VARCHAR(64) NOT NULL DEFAULT 'system',
			details TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_audit_created (created_at),
			INDEX idx_audit_actor (actor_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS system_settings (
			setting_key VARCHAR(100) NOT NULL PRIMARY KEY,
			setting_value TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
	for _, stmt := range statements {
		if _, err := s.DB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("database migration: %w", err)
		}
	}
	return nil
}

var ErrOwnerAlreadyExists = errors.New("owner or group is already registered")
var ErrMandatoryChatNotFound = errors.New("mandatory chat not found")

func NewOwnerRepository(db *sql.DB) *OwnerRepository { return &OwnerRepository{db: db} }

const ownerSelectWithProfile = `
SELECT o.telegram_id,
       COALESCE(NULLIF(o.username, ''), u.username, ''),
       COALESCE(NULLIF(o.first_name, ''), u.first_name, ''),
       COALESCE(NULLIF(o.last_name, ''), u.last_name, ''),
       o.group_chat_id, o.group_title, o.active
FROM group_owners AS o
LEFT JOIN bot_users AS u ON u.telegram_id = o.telegram_id`

func (r *OwnerRepository) FindByTelegramID(ctx context.Context, id int64) (Owner, error) {
	var o Owner
	err := r.db.QueryRowContext(ctx, ownerSelectWithProfile+` WHERE o.telegram_id=?`, id).
		Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active)
	if err != nil {
		return Owner{}, err
	}
	return o, nil
}

// FindBotUserByTelegramID returns the public profile captured when a user starts the bot.
func (r *OwnerRepository) FindBotUserByTelegramID(ctx context.Context, id int64) (Owner, error) {
	var user Owner
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, first_name, last_name FROM bot_users WHERE telegram_id=?`, id).
		Scan(&user.TelegramID, &user.Username, &user.FirstName, &user.LastName)
	if err != nil {
		return Owner{}, err
	}
	return user, nil
}

// FindBotUserByUsername only finds users who have already interacted with this bot.
// Telegram's Bot API does not provide a global user search by username.
func (r *OwnerRepository) FindBotUserByUsername(ctx context.Context, username string) (Owner, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	var user Owner
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, first_name, last_name FROM bot_users WHERE LOWER(username)=LOWER(?) ORDER BY last_seen_at DESC LIMIT 1`, username).
		Scan(&user.TelegramID, &user.Username, &user.FirstName, &user.LastName)
	if err != nil {
		return Owner{}, err
	}
	return user, nil
}

// FindOwnerByUsername resolves a registered group owner by their current or
// last-known Telegram username. Only registered owners are returned.
func (r *OwnerRepository) FindOwnerByUsername(ctx context.Context, username string) (Owner, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	var o Owner
	err := r.db.QueryRowContext(ctx, ownerSelectWithProfile+` WHERE LOWER(COALESCE(NULLIF(o.username, ''), u.username, ''))=LOWER(?) OR LOWER(u.username)=LOWER(?) ORDER BY o.created_at DESC LIMIT 1`, username, username).
		Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active)
	if err != nil {
		return Owner{}, err
	}
	return o, nil
}

func (r *OwnerRepository) AddOwner(ctx context.Context, o Owner) error {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners WHERE telegram_id=? OR group_chat_id=?`, o.TelegramID, o.GroupChatID).Scan(&count); err != nil {
		return fmt.Errorf("check existing owner or group: %w", err)
	}
	if count > 0 {
		return ErrOwnerAlreadyExists
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_owners (telegram_id, username, first_name, last_name, group_chat_id, group_title, active) VALUES (?, ?, ?, ?, ?, ?, TRUE)`, o.TelegramID, o.Username, o.FirstName, o.LastName, o.GroupChatID, o.GroupTitle)
	if err != nil {
		return fmt.Errorf("insert group owner: %w", err)
	}
	return nil
}

func (r *OwnerRepository) ListOwners(ctx context.Context, limit int) ([]Owner, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, ownerSelectWithProfile+` ORDER BY o.created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var owners []Owner
	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active); err != nil {
			return nil, err
		}
		owners = append(owners, o)
	}
	return owners, rows.Err()
}

// ListAllOwners returns all registered owners for broadcasts and cross-panel summaries.
func (r *OwnerRepository) ListAllOwners(ctx context.Context) ([]Owner, error) {
	rows, err := r.db.QueryContext(ctx, ownerSelectWithProfile+` ORDER BY o.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var owners []Owner
	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active); err != nil {
			return nil, err
		}
		owners = append(owners, o)
	}
	return owners, rows.Err()
}

func (r *OwnerRepository) SearchOwners(ctx context.Context, query string, limit int) ([]Owner, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	query = strings.TrimPrefix(strings.TrimSpace(query), "@")
	like := "%" + query + "%"
	rows, err := r.db.QueryContext(ctx, ownerSelectWithProfile+` WHERE CAST(o.telegram_id AS CHAR) LIKE ? OR CAST(o.group_chat_id AS CHAR) LIKE ? OR COALESCE(NULLIF(o.username, ''), u.username, '') LIKE ? OR COALESCE(NULLIF(o.first_name, ''), u.first_name, '') LIKE ? OR COALESCE(NULLIF(o.last_name, ''), u.last_name, '') LIKE ? OR o.group_title LIKE ? ORDER BY o.created_at DESC LIMIT ?`, like, like, like, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var owners []Owner
	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active); err != nil {
			return nil, err
		}
		owners = append(owners, o)
	}
	return owners, rows.Err()
}

func (r *OwnerRepository) SetOwnerActive(ctx context.Context, telegramID int64, active bool) error {
	_, err := r.db.ExecContext(ctx, `UPDATE group_owners SET active=? WHERE telegram_id=?`, active, telegramID)
	if err != nil {
		return err
	}
	var exists int
	err = r.db.QueryRowContext(ctx, `SELECT 1 FROM group_owners WHERE telegram_id=? LIMIT 1`, telegramID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("owner not found")
	}
	return err
}

func (r *OwnerRepository) DeleteOwner(ctx context.Context, telegramID int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM group_owners WHERE telegram_id=?`, telegramID)
	if err != nil {
		return err
	}
	return requireOneRow(result, "owner not found")
}

func requireOneRow(result sql.Result, message string) error {
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New(message)
	}
	return nil
}

func (r *OwnerRepository) Counts(ctx context.Context) (owners, groups int64, err error) {
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners WHERE active=TRUE`).Scan(&owners); err != nil {
		return
	}
	err = r.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT group_chat_id) FROM group_owners WHERE active=TRUE`).Scan(&groups)
	return
}

func (r *OwnerRepository) MandatoryChats(ctx context.Context) ([]MandatoryChat, error) {
	return r.listMandatoryChats(ctx, true)
}

func (r *OwnerRepository) AllMandatoryChats(ctx context.Context) ([]MandatoryChat, error) {
	return r.listMandatoryChats(ctx, false)
}

func (r *OwnerRepository) listMandatoryChats(ctx context.Context, activeOnly bool) ([]MandatoryChat, error) {
	query := `SELECT chat_id, chat_title, chat_username, chat_type, invite_url, active FROM mandatory_chats ORDER BY created_at DESC`
	if activeOnly {
		query = `SELECT chat_id, chat_title, chat_username, chat_type, invite_url, active FROM mandatory_chats WHERE active=TRUE ORDER BY created_at DESC`
	}
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var chats []MandatoryChat
	for rows.Next() {
		var chat MandatoryChat
		if err := rows.Scan(&chat.ID, &chat.Title, &chat.Username, &chat.Type, &chat.InviteURL, &chat.Active); err != nil {
			return nil, err
		}
		chats = append(chats, chat)
	}
	return chats, rows.Err()
}

func (r *OwnerRepository) FindMandatoryChat(ctx context.Context, chatID int64) (MandatoryChat, error) {
	var chat MandatoryChat
	err := r.db.QueryRowContext(ctx, `SELECT chat_id, chat_title, chat_username, chat_type, invite_url, active FROM mandatory_chats WHERE chat_id=?`, chatID).
		Scan(&chat.ID, &chat.Title, &chat.Username, &chat.Type, &chat.InviteURL, &chat.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return MandatoryChat{}, ErrMandatoryChatNotFound
	}
	return chat, err
}

func (r *OwnerRepository) AddMandatoryChat(ctx context.Context, chat MandatoryChat) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO mandatory_chats (chat_id, chat_title, chat_username, chat_type, invite_url, active) VALUES (?, ?, ?, ?, ?, TRUE)`, chat.ID, chat.Title, chat.Username, chat.Type, chat.InviteURL)
	if err != nil {
		return fmt.Errorf("insert mandatory chat: %w", err)
	}
	return nil
}

func (r *OwnerRepository) UpdateMandatoryChat(ctx context.Context, oldID int64, chat MandatoryChat) error {
	var existing int
	if err := r.db.QueryRowContext(ctx, `SELECT 1 FROM mandatory_chats WHERE chat_id=? LIMIT 1`, oldID).Scan(&existing); errors.Is(err, sql.ErrNoRows) {
		return ErrMandatoryChatNotFound
	} else if err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `UPDATE mandatory_chats SET chat_id=?, chat_title=?, chat_username=?, chat_type=?, invite_url=? WHERE chat_id=?`, chat.ID, chat.Title, chat.Username, chat.Type, chat.InviteURL, oldID)
	if err != nil {
		return fmt.Errorf("update mandatory chat: %w", err)
	}
	return nil
}

func (r *OwnerRepository) DeleteMandatoryChat(ctx context.Context, chatID int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM mandatory_chats WHERE chat_id=?`, chatID)
	if err != nil {
		return err
	}
	return requireOneRow(result, "mandatory chat not found")
}

func (r *OwnerRepository) SetMandatoryActive(ctx context.Context, active bool) error {
	_, err := r.db.ExecContext(ctx, `UPDATE mandatory_chats SET active=?`, active)
	return err
}

func (r *OwnerRepository) IsMemberOfMandatoryChat(ctx context.Context, chatID int64) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mandatory_chats WHERE chat_id=? AND active=TRUE`, chatID).Scan(&n)
	return n > 0, err
}

func (r *OwnerRepository) EnsureOwnerTableReady(ctx context.Context) error {
	var n int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners`).Scan(&n); err != nil {
		return fmt.Errorf("read owners: %w", err)
	}
	return nil
}

// RecordStart stores public Telegram profile fields and reports whether this user's first /start.
func (r *OwnerRepository) RecordStart(ctx context.Context, id int64, username, firstName, lastName string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `INSERT IGNORE INTO bot_users (telegram_id, username, first_name, last_name) VALUES (?, ?, ?, ?)`, id, username, firstName, lastName)
	if err != nil {
		return false, err
	}
	if _, err := r.db.ExecContext(ctx, `UPDATE bot_users SET username=?, first_name=?, last_name=? WHERE telegram_id=?`, username, firstName, lastName, id); err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (r *OwnerRepository) UpdateOwnerProfile(ctx context.Context, id int64, username, firstName, lastName string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE group_owners SET username=?, first_name=?, last_name=? WHERE telegram_id=?`, username, firstName, lastName, id)
	return err
}

// FindByGroupChatID returns the owner record attached to a Telegram group.
func (r *OwnerRepository) FindByGroupChatID(ctx context.Context, groupID int64) (Owner, error) {
	var o Owner
	err := r.db.QueryRowContext(ctx, ownerSelectWithProfile+` WHERE o.group_chat_id=? LIMIT 1`, groupID).
		Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active)
	return o, err
}

// GroupChatIDs returns all registered group identifiers, including inactive owners,
// because scheduled moderation actions must still be completed for every provisioned group.
func (r *OwnerRepository) GroupChatIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT group_chat_id FROM group_owners ORDER BY group_chat_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *OwnerRepository) Overview(ctx context.Context) (activeOwners, inactiveOwners, activeGroups, knownUsers, mandatoryChats int64, err error) {
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners WHERE active=TRUE`).Scan(&activeOwners); err != nil {
		return
	}
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners WHERE active=FALSE`).Scan(&inactiveOwners); err != nil {
		return
	}
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT group_chat_id) FROM group_owners WHERE active=TRUE`).Scan(&activeGroups); err != nil {
		return
	}
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM bot_users`).Scan(&knownUsers); err != nil {
		return
	}
	err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mandatory_chats WHERE active=TRUE`).Scan(&mandatoryChats)
	return
}

func (r *OwnerRepository) RecordAudit(ctx context.Context, actorID int64, action, scope, details string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO audit_logs (actor_id, action, scope, details) VALUES (?, ?, ?, ?)`, actorID, action, scope, details)
	return err
}

func (r *OwnerRepository) RecentAudit(ctx context.Context, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `SELECT actor_id, action, scope, details, created_at FROM audit_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ActorID, &e.Action, &e.Scope, &e.Details, &e.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}

func (r *OwnerRepository) Setting(ctx context.Context, key string) (string, error) {
	var value string
	err := r.db.QueryRowContext(ctx, `SELECT setting_value FROM system_settings WHERE setting_key=?`, key).Scan(&value)
	return value, err
}

func (r *OwnerRepository) SetSetting(ctx context.Context, key, value string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO system_settings (setting_key, setting_value) VALUES (?, ?) ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, key, value)
	return err
}

// DBPing checks connectivity to the central MySQL database.
func (r *OwnerRepository) DBPing(ctx context.Context) error { return r.db.PingContext(ctx) }

func NewGroupStore(baseDSN, root string) *GroupStore {
	return &GroupStore{baseDSN: baseDSN, root: root, dbs: make(map[int64]*sql.DB)}
}

// Provision creates the per-group MySQL database, applies migrations and creates
// the group's isolated filesystem directories.
func (s *GroupStore) Provision(ctx context.Context, chatID int64) error {
	if chatID == 0 {
		return fmt.Errorf("group chat ID cannot be zero")
	}
	name := GroupDatabaseName(chatID)
	cfg, err := mysql.ParseDSN(s.baseDSN)
	if err != nil {
		return fmt.Errorf("parse MYSQL_DSN: %w", err)
	}
	cfg.DBName = ""
	adminDB, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer adminDB.Close()
	if err := adminDB.PingContext(ctx); err != nil {
		return fmt.Errorf("connect MySQL server: %w", err)
	}
	// The database name is derived only from a signed Telegram chat ID.
	if _, err := adminDB.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		return fmt.Errorf("create group database %s: %w", name, err)
	}

	s.mu.Lock()
	if existing := s.dbs[chatID]; existing != nil {
		if err := migrateGroup(ctx, existing); err == nil {
			s.mu.Unlock()
			return s.ensureDirectories(chatID)
		}
		_ = existing.Close()
		delete(s.dbs, chatID)
	}
	cfg.DBName = name
	groupDB, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		s.mu.Unlock()
		return err
	}
	groupDB.SetMaxOpenConns(4)
	groupDB.SetMaxIdleConns(2)
	if err := groupDB.PingContext(ctx); err != nil {
		_ = groupDB.Close()
		s.mu.Unlock()
		return fmt.Errorf("connect group database: %w", err)
	}
	if err := migrateGroup(ctx, groupDB); err != nil {
		_ = groupDB.Close()
		s.mu.Unlock()
		return err
	}
	s.dbs[chatID] = groupDB
	s.mu.Unlock()
	return s.ensureDirectories(chatID)
}

// Open returns the cached connection pool for this group. Pools are closed by GroupStore.Close.
func (s *GroupStore) Open(ctx context.Context, chatID int64) (*sql.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if db := s.dbs[chatID]; db != nil {
		return db, nil
	}
	cfg, err := mysql.ParseDSN(s.baseDSN)
	if err != nil {
		return nil, err
	}
	cfg.DBName = GroupDatabaseName(chatID)
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateGroup(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	s.dbs[chatID] = db
	return db, nil
}

func (s *GroupStore) ensureDirectories(chatID int64) error {
	folder := filepath.Join(s.root, FolderName(chatID))
	for _, dir := range []string{
		folder,
		filepath.Join(folder, "admins"),
		filepath.Join(folder, "special"),
		filepath.Join(folder, "members"),
		filepath.Join(folder, "settings"),
		filepath.Join(folder, "backups"),
	} {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return fmt.Errorf("create group storage directory: %w", err)
		}
	}
	return nil
}

// IsProvisioned reports whether a group has an isolated storage directory.
// It lets the bot cache members and run moderation for creator-managed groups
// before an owner record is assigned in the central database.
func (s *GroupStore) IsProvisioned(chatID int64) bool {
	info, err := os.Stat(filepath.Join(s.root, FolderName(chatID)))
	return err == nil && info.IsDir()
}

// ProvisionedChatIDs returns group IDs whose isolated storage directories exist.
// This includes creator-managed groups that have not yet been assigned to an owner.
func (s *GroupStore) ProvisionedChatIDs() ([]int64, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	const prefix = "wolf_group_"
	ids := make([]int64, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		value := strings.TrimPrefix(entry.Name(), prefix)
		if strings.HasPrefix(value, "n") {
			value = "-" + strings.TrimPrefix(value, "n")
		}
		id, parseErr := strconv.ParseInt(value, 10, 64)
		if parseErr == nil && id != 0 {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *GroupStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var first error
	for id, db := range s.dbs {
		if err := db.Close(); err != nil && first == nil {
			first = fmt.Errorf("close group database %d: %w", id, err)
		}
		delete(s.dbs, id)
	}
	return first
}

func GroupDatabaseName(chatID int64) string {
	id := strconv.FormatInt(chatID, 10)
	if strings.HasPrefix(id, "-") {
		id = "n" + strings.TrimPrefix(id, "-")
	}
	return "wolf_group_" + id
}

func FolderName(chatID int64) string { return GroupDatabaseName(chatID) }

func migrateGroup(ctx context.Context, db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS group_settings (
			setting_key VARCHAR(100) PRIMARY KEY,
			setting_value TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS admins (
			telegram_id BIGINT PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS special_members (
			telegram_id BIGINT PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			expires_at_unix BIGINT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS members (
			telegram_id BIGINT PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			joined_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			INDEX idx_members_username (username)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS force_add_invite_links (
			invite_link VARCHAR(512) NOT NULL PRIMARY KEY,
			inviter_id BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_force_add_inviter (inviter_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS force_add_invited_members (
			invited_user_id BIGINT NOT NULL PRIMARY KEY,
			inviter_id BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_force_add_invited_by (inviter_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS force_add_completions (
			inviter_id BIGINT NOT NULL PRIMARY KEY,
			completed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_filter_config (
			id TINYINT PRIMARY KEY,
			action_mode VARCHAR(24) NOT NULL DEFAULT '',
			mute_minutes BIGINT NOT NULL DEFAULT 30,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_filter_words (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			word VARCHAR(120) NOT NULL,
			created_by BIGINT NOT NULL DEFAULT 0,
			is_active TINYINT(1) NOT NULL DEFAULT 1,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_filter_word (word)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS exempt_members (
			telegram_id BIGINT PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			added_by BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS warnings (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			actor_id BIGINT NOT NULL,
			reason TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_warnings_user (user_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS scheduled_actions (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			action_type VARCHAR(16) NOT NULL,
			user_id BIGINT NOT NULL,
			execute_at_unix BIGINT NOT NULL,
			actor_id BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_scheduled_action (action_type, user_id),
			INDEX idx_scheduled_due (execute_at_unix)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS moderation_logs (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			actor_id BIGINT NOT NULL,
			actor_role VARCHAR(24) NOT NULL,
			action VARCHAR(40) NOT NULL,
			target_id BIGINT NOT NULL DEFAULT 0,
			target_username VARCHAR(64) NOT NULL DEFAULT '',
			details TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_moderation_logs_created (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, query := range queries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("migrate group database: %w", err)
		}
	}

	// Upgrade databases created by older releases where special_members had no expiry column.
	var columnCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='special_members' AND COLUMN_NAME='expires_at_unix'`).Scan(&columnCount); err != nil {
		return fmt.Errorf("check special member expiry column: %w", err)
	}
	if columnCount == 0 {
		if _, err := db.ExecContext(ctx, `ALTER TABLE special_members ADD COLUMN expires_at_unix BIGINT NULL AFTER display_name`); err != nil {
			return fmt.Errorf("add special member expiry column: %w", err)
		}
	}
	return nil
}

// ==================== models.go ====================
type Config struct {
	BotToken       string
	SuperOwnerID   int64
	MySQLDSN       string
	AppEnv         string
	LogLevel       string
	GroupStorage   string
	PollingTimeout time.Duration
}

type Member struct {
	TelegramID    int64
	Username      string
	Name          string
	ExpiresAtUnix *int64
}

type ScheduledAction struct {
	ID            int64
	Type          string
	UserID        int64
	ExecuteAtUnix int64
	ActorID       int64
}

type LogEntry struct {
	ActorID   int64
	ActorRole string
	Action    string
	TargetID  int64
	Username  string
	Details   string
	CreatedAt time.Time
}

type Counts struct {
	Members  int64
	Admins   int64
	Special  int64
	Warnings int64
}

type MutePermissionSnapshot struct {
	CanSendMessages    bool `json:"can_send_messages"`
	CanSendAudios      bool `json:"can_send_audios"`
	CanSendDocuments   bool `json:"can_send_documents"`
	CanSendPhotos      bool `json:"can_send_photos"`
	CanSendVideos      bool `json:"can_send_videos"`
	CanSendVideoNotes  bool `json:"can_send_video_notes"`
	CanSendVoiceNotes  bool `json:"can_send_voice_notes"`
	CanSendPolls       bool `json:"can_send_polls"`
	CanSendOther       bool `json:"can_send_other_messages"`
	CanAddPreviews     bool `json:"can_add_web_page_previews"`
	CanReactToMessages bool `json:"can_react_to_messages"`
	CanEditTag         bool `json:"can_edit_tag"`
	CanChangeInfo      bool `json:"can_change_info"`
	CanInviteUsers     bool `json:"can_invite_users"`
	CanPinMessages     bool `json:"can_pin_messages"`
	CanManageTopics    bool `json:"can_manage_topics"`
}

type MasterStore struct{ DB *sql.DB }

type Owner struct {
	TelegramID  int64
	Username    string
	FirstName   string
	LastName    string
	GroupChatID int64
	GroupTitle  string
	Active      bool
}

type OwnerRepository struct{ db *sql.DB }

type MandatoryChat struct {
	ID        int64
	Title     string
	Username  string
	Type      string
	InviteURL string
	Active    bool
}

type AuditEntry struct {
	ActorID   int64
	Action    string
	Scope     string
	Details   string
	CreatedAt time.Time
}

type GroupStore struct {
	baseDSN string
	root    string
	mu      sync.Mutex
	dbs     map[int64]*sql.DB
}

// ==================== utils.go ====================
type Stats struct{ Hostname, OSArch, CPU, Memory, Disk string }

func ReadServerInfo() Stats {
	host, _ := os.Hostname()
	return Stats{Hostname: fallback(host, msgReadServerInfo01), OSArch: runtime.GOOS + "/" + runtime.GOARCH, CPU: fmt.Sprintf(msgReadServerInfo02, runtime.NumCPU()), Memory: memoryInfo(), Disk: diskInfo(".")}
}
func memoryInfo() string {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return msgReadServerInfo01
	}
	var total, available uint64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			total = v
		case "MemAvailable:":
			available = v
		}
	}
	if total == 0 {
		return msgReadServerInfo01
	}
	used := total - available
	return fmt.Sprintf("%s / %s", gib(used*1024), gib(total*1024))
}
func diskInfo(path string) string {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return msgReadServerInfo01
	}
	total := st.Blocks * uint64(st.Bsize)
	free := st.Bavail * uint64(st.Bsize)
	return fmt.Sprintf(msgDiskInfo01, gib(free), gib(total))
}
func gib(n uint64) string { return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024)) }
func fallback(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
