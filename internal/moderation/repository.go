package moderation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrMemberNotFound = errors.New("member not found in this group's known users")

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

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

type Counts struct {
	Members  int64
	Admins   int64
	Special  int64
	Warnings int64
}

// Counts returns aggregate counts for this group's own database.
func (r *Repository) Counts(ctx context.Context) (Counts, error) {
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

func (r *Repository) UpsertMember(ctx context.Context, member Member) error {
	if member.TelegramID <= 0 {
		return errors.New("member Telegram ID must be positive")
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO members (telegram_id, username, display_name) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE username=VALUES(username), display_name=VALUES(display_name), updated_at=CURRENT_TIMESTAMP`,
		member.TelegramID, normalizeUsername(member.Username), strings.TrimSpace(member.Name))
	return err
}

func (r *Repository) FindMemberByID(ctx context.Context, id int64) (Member, error) {
	var m Member
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM members WHERE telegram_id=?`, id).
		Scan(&m.TelegramID, &m.Username, &m.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrMemberNotFound
	}
	return m, err
}

func (r *Repository) FindMemberByUsername(ctx context.Context, username string) (Member, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	var m Member
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM members WHERE LOWER(username)=LOWER(?) ORDER BY updated_at DESC LIMIT 1`, username).
		Scan(&m.TelegramID, &m.Username, &m.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrMemberNotFound
	}
	return m, err
}

func (r *Repository) AddAdmin(ctx context.Context, member Member) error {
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

func (r *Repository) RemoveAdmin(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM admins WHERE telegram_id=?`, id)
	if err != nil {
		return err
	}
	return requireOne(result, "admin not found")
}

func (r *Repository) IsAdmin(ctx context.Context, id int64) (bool, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE telegram_id=?`, id).Scan(&count)
	return count > 0, err
}

func (r *Repository) ListAdmins(ctx context.Context, limit int) ([]Member, error) {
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

func (r *Repository) AddSpecial(ctx context.Context, member Member, expiresAtUnix *int64) error {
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

func (r *Repository) RemoveSpecial(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM special_members WHERE telegram_id=?`, id)
	if err != nil {
		return err
	}
	return requireOne(result, "special member not found")
}

func (r *Repository) ListSpecial(ctx context.Context, limit int) ([]Member, error) {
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

func (r *Repository) AddWarning(ctx context.Context, member Member, actorID int64, reason string) (int, error) {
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

func (r *Repository) Schedule(ctx context.Context, actionType string, userID, actorID, executeAtUnix int64) error {
	if actionType != "unban" && actionType != "unmute" {
		return fmt.Errorf("unsupported scheduled action %q", actionType)
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO scheduled_actions (action_type, user_id, execute_at_unix, actor_id)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE execute_at_unix=VALUES(execute_at_unix), actor_id=VALUES(actor_id)`,
		actionType, userID, executeAtUnix, actorID)
	return err
}

func (r *Repository) FindSchedule(ctx context.Context, actionType string, userID int64) (*ScheduledAction, error) {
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

func (r *Repository) CancelSchedule(ctx context.Context, actionType string, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_actions WHERE action_type=? AND user_id=?`, actionType, userID)
	return err
}

func (r *Repository) DueActions(ctx context.Context, nowUnix int64, limit int) ([]ScheduledAction, error) {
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

func (r *Repository) DeleteScheduledByID(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_actions WHERE id=?`, id)
	return err
}

func (r *Repository) Log(ctx context.Context, entry LogEntry) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO moderation_logs (actor_id, actor_role, action, target_id, target_username, details)
		VALUES (?, ?, ?, ?, ?, ?)`, entry.ActorID, entry.ActorRole, entry.Action, entry.TargetID, normalizeUsername(entry.Username), entry.Details)
	return err
}

func (r *Repository) RecentLogs(ctx context.Context, limit int) ([]LogEntry, error) {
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
