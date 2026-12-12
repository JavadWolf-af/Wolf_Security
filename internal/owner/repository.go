package owner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrOwnerAlreadyExists = errors.New("owner or group is already registered")
var ErrMandatoryChatNotFound = errors.New("mandatory chat not found")

type Owner struct {
	TelegramID  int64
	Username    string
	FirstName   string
	LastName    string
	GroupChatID int64
	GroupTitle  string
	Active      bool
}

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

const ownerSelectWithProfile = `
SELECT o.telegram_id,
       COALESCE(NULLIF(o.username, ''), u.username, ''),
       COALESCE(NULLIF(o.first_name, ''), u.first_name, ''),
       COALESCE(NULLIF(o.last_name, ''), u.last_name, ''),
       o.group_chat_id, o.group_title, o.active
FROM group_owners AS o
LEFT JOIN bot_users AS u ON u.telegram_id = o.telegram_id`

func (r *Repository) FindByTelegramID(ctx context.Context, id int64) (Owner, error) {
	var o Owner
	err := r.db.QueryRowContext(ctx, ownerSelectWithProfile+` WHERE o.telegram_id=?`, id).
		Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active)
	if err != nil {
		return Owner{}, err
	}
	return o, nil
}

// FindBotUserByTelegramID returns the public profile captured when a user starts the bot.
func (r *Repository) FindBotUserByTelegramID(ctx context.Context, id int64) (Owner, error) {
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
func (r *Repository) FindBotUserByUsername(ctx context.Context, username string) (Owner, error) {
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
func (r *Repository) FindOwnerByUsername(ctx context.Context, username string) (Owner, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	var o Owner
	err := r.db.QueryRowContext(ctx, ownerSelectWithProfile+` WHERE LOWER(COALESCE(NULLIF(o.username, ''), u.username, ''))=LOWER(?) OR LOWER(u.username)=LOWER(?) ORDER BY o.created_at DESC LIMIT 1`, username, username).
		Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active)
	if err != nil {
		return Owner{}, err
	}
	return o, nil
}

func (r *Repository) AddOwner(ctx context.Context, o Owner) error {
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

func (r *Repository) ListOwners(ctx context.Context, limit int) ([]Owner, error) {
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
func (r *Repository) ListAllOwners(ctx context.Context) ([]Owner, error) {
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

func (r *Repository) SearchOwners(ctx context.Context, query string, limit int) ([]Owner, error) {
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

func (r *Repository) SetOwnerActive(ctx context.Context, telegramID int64, active bool) error {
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

func (r *Repository) DeleteOwner(ctx context.Context, telegramID int64) error {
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

func (r *Repository) Counts(ctx context.Context) (owners, groups int64, err error) {
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners WHERE active=TRUE`).Scan(&owners); err != nil {
		return
	}
	err = r.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT group_chat_id) FROM group_owners WHERE active=TRUE`).Scan(&groups)
	return
}

type MandatoryChat struct {
	ID        int64
	Title     string
	Username  string
	Type      string
	InviteURL string
	Active    bool
}

func (r *Repository) MandatoryChats(ctx context.Context) ([]MandatoryChat, error) {
	return r.listMandatoryChats(ctx, true)
}

func (r *Repository) AllMandatoryChats(ctx context.Context) ([]MandatoryChat, error) {
	return r.listMandatoryChats(ctx, false)
}

func (r *Repository) listMandatoryChats(ctx context.Context, activeOnly bool) ([]MandatoryChat, error) {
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

func (r *Repository) FindMandatoryChat(ctx context.Context, chatID int64) (MandatoryChat, error) {
	var chat MandatoryChat
	err := r.db.QueryRowContext(ctx, `SELECT chat_id, chat_title, chat_username, chat_type, invite_url, active FROM mandatory_chats WHERE chat_id=?`, chatID).
		Scan(&chat.ID, &chat.Title, &chat.Username, &chat.Type, &chat.InviteURL, &chat.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return MandatoryChat{}, ErrMandatoryChatNotFound
	}
	return chat, err
}

func (r *Repository) AddMandatoryChat(ctx context.Context, chat MandatoryChat) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO mandatory_chats (chat_id, chat_title, chat_username, chat_type, invite_url, active) VALUES (?, ?, ?, ?, ?, TRUE)`, chat.ID, chat.Title, chat.Username, chat.Type, chat.InviteURL)
	if err != nil {
		return fmt.Errorf("insert mandatory chat: %w", err)
	}
	return nil
}

func (r *Repository) UpdateMandatoryChat(ctx context.Context, oldID int64, chat MandatoryChat) error {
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

func (r *Repository) DeleteMandatoryChat(ctx context.Context, chatID int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM mandatory_chats WHERE chat_id=?`, chatID)
	if err != nil {
		return err
	}
	return requireOneRow(result, "mandatory chat not found")
}

func (r *Repository) SetMandatoryActive(ctx context.Context, active bool) error {
	_, err := r.db.ExecContext(ctx, `UPDATE mandatory_chats SET active=?`, active)
	return err
}

func (r *Repository) IsMemberOfMandatoryChat(ctx context.Context, chatID int64) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mandatory_chats WHERE chat_id=? AND active=TRUE`, chatID).Scan(&n)
	return n > 0, err
}

func (r *Repository) EnsureOwnerTableReady(ctx context.Context) error {
	var n int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners`).Scan(&n); err != nil {
		return fmt.Errorf("read owners: %w", err)
	}
	return nil
}

// RecordStart stores public Telegram profile fields and reports whether this user's first /start.
func (r *Repository) RecordStart(ctx context.Context, id int64, username, firstName, lastName string) (bool, error) {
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

func (r *Repository) UpdateOwnerProfile(ctx context.Context, id int64, username, firstName, lastName string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE group_owners SET username=?, first_name=?, last_name=? WHERE telegram_id=?`, username, firstName, lastName, id)
	return err
}

// FindByGroupChatID returns the owner record attached to a Telegram group.
func (r *Repository) FindByGroupChatID(ctx context.Context, groupID int64) (Owner, error) {
	var o Owner
	err := r.db.QueryRowContext(ctx, ownerSelectWithProfile+` WHERE o.group_chat_id=? LIMIT 1`, groupID).
		Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active)
	return o, err
}

// GroupChatIDs returns all registered group identifiers, including inactive owners,
// because scheduled moderation actions must still be completed for every provisioned group.
func (r *Repository) GroupChatIDs(ctx context.Context) ([]int64, error) {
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

func (r *Repository) Overview(ctx context.Context) (activeOwners, inactiveOwners, activeGroups, knownUsers, mandatoryChats int64, err error) {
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

type AuditEntry struct {
	ActorID   int64
	Action    string
	Scope     string
	Details   string
	CreatedAt time.Time
}

func (r *Repository) RecordAudit(ctx context.Context, actorID int64, action, scope, details string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO audit_logs (actor_id, action, scope, details) VALUES (?, ?, ?, ?)`, actorID, action, scope, details)
	return err
}

func (r *Repository) RecentAudit(ctx context.Context, limit int) ([]AuditEntry, error) {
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

func (r *Repository) Setting(ctx context.Context, key string) (string, error) {
	var value string
	err := r.db.QueryRowContext(ctx, `SELECT setting_value FROM system_settings WHERE setting_key=?`, key).Scan(&value)
	return value, err
}

func (r *Repository) SetSetting(ctx context.Context, key, value string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO system_settings (setting_key, setting_value) VALUES (?, ?) ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, key, value)
	return err
}

// DBPing checks connectivity to the central MySQL database.
func (r *Repository) DBPing(ctx context.Context) error { return r.db.PingContext(ctx) }
