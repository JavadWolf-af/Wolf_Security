package groupstore

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/go-sql-driver/mysql"
)

type Store struct {
	baseDSN string
	root    string
	mu      sync.Mutex
	dbs     map[int64]*sql.DB
}

func New(baseDSN, root string) *Store {
	return &Store{baseDSN: baseDSN, root: root, dbs: make(map[int64]*sql.DB)}
}

// Provision creates the per-group MySQL database, applies migrations and creates
// the group's isolated filesystem directories.
func (s *Store) Provision(ctx context.Context, chatID int64) error {
	if chatID == 0 {
		return fmt.Errorf("group chat ID cannot be zero")
	}
	name := DatabaseName(chatID)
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

// Open returns the cached connection pool for this group. Pools are closed by Store.Close.
func (s *Store) Open(ctx context.Context, chatID int64) (*sql.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if db := s.dbs[chatID]; db != nil {
		return db, nil
	}
	cfg, err := mysql.ParseDSN(s.baseDSN)
	if err != nil {
		return nil, err
	}
	cfg.DBName = DatabaseName(chatID)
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

func (s *Store) ensureDirectories(chatID int64) error {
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
func (s *Store) IsProvisioned(chatID int64) bool {
	info, err := os.Stat(filepath.Join(s.root, FolderName(chatID)))
	return err == nil && info.IsDir()
}

// ProvisionedChatIDs returns group IDs whose isolated storage directories exist.
// This includes creator-managed groups that have not yet been assigned to an owner.
func (s *Store) ProvisionedChatIDs() ([]int64, error) {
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

func (s *Store) Close() error {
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

func DatabaseName(chatID int64) string {
	id := strconv.FormatInt(chatID, 10)
	if strings.HasPrefix(id, "-") {
		id = "n" + strings.TrimPrefix(id, "-")
	}
	return "wolf_group_" + id
}

func FolderName(chatID int64) string { return DatabaseName(chatID) }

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
