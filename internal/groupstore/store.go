package groupstore

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
)

type Store struct{ baseDSN, root string }

func New(baseDSN, root string) *Store { return &Store{baseDSN: baseDSN, root: root} }

// Provision creates one MySQL database and one filesystem directory per Telegram group.
// The MySQL account in MYSQL_DSN must have CREATE DATABASE privileges.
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
	// name is generated exclusively from a signed integer, not user input.
	if _, err := adminDB.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		return fmt.Errorf("create group database %s: %w", name, err)
	}
	cfg.DBName = name
	groupDB, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer groupDB.Close()
	if err := groupDB.PingContext(ctx); err != nil {
		return err
	}
	if err := migrateGroup(ctx, groupDB); err != nil {
		return err
	}
	folder := filepath.Join(s.root, FolderName(chatID))
	for _, dir := range []string{folder, filepath.Join(folder, "admins"), filepath.Join(folder, "special"), filepath.Join(folder, "members"), filepath.Join(folder, "settings")} {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return fmt.Errorf("create group storage directory: %w", err)
		}
	}
	return nil
}

func (s *Store) Open(ctx context.Context, chatID int64) (*sql.DB, error) {
	cfg, err := mysql.ParseDSN(s.baseDSN)
	if err != nil {
		return nil, err
	}
	cfg.DBName = DatabaseName(chatID)
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(3)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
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
		`CREATE TABLE IF NOT EXISTS group_settings (setting_key VARCHAR(100) PRIMARY KEY, setting_value TEXT NOT NULL, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS admins (telegram_id BIGINT PRIMARY KEY, username VARCHAR(64) NOT NULL DEFAULT '', display_name VARCHAR(255) NOT NULL DEFAULT '', created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS special_members (telegram_id BIGINT PRIMARY KEY, username VARCHAR(64) NOT NULL DEFAULT '', display_name VARCHAR(255) NOT NULL DEFAULT '', created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS members (telegram_id BIGINT PRIMARY KEY, username VARCHAR(64) NOT NULL DEFAULT '', display_name VARCHAR(255) NOT NULL DEFAULT '', joined_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, q := range queries {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("migrate group database: %w", err)
		}
	}
	return nil
}
