package owner

import (
	"context"
	"database/sql"
	"fmt"
)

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

func (r *Repository) FindByTelegramID(ctx context.Context, id int64) (Owner, error) {
	var o Owner
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, first_name, last_name, group_chat_id, group_title, active FROM group_owners WHERE telegram_id=?`, id).
		Scan(&o.TelegramID, &o.Username, &o.FirstName, &o.LastName, &o.GroupChatID, &o.GroupTitle, &o.Active)
	if err != nil {
		return Owner{}, err
	}
	return o, nil
}

func (r *Repository) Counts(ctx context.Context) (owners, groups int64, err error) {
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_owners WHERE active=TRUE`).Scan(&owners); err != nil {
		return
	}
	// The initial data model associates one managed group with each owner record.
	err = r.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT group_chat_id) FROM group_owners WHERE active=TRUE`).Scan(&groups)
	return
}

type MandatoryChat struct {
	ID        int64
	Title     string
	Username  string
	InviteURL string
}

func (r *Repository) MandatoryChats(ctx context.Context) ([]MandatoryChat, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT chat_id, chat_title, chat_username, invite_url FROM mandatory_chats WHERE active=TRUE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var chats []MandatoryChat
	for rows.Next() {
		var chat MandatoryChat
		if err := rows.Scan(&chat.ID, &chat.Title, &chat.Username, &chat.InviteURL); err != nil {
			return nil, err
		}
		chats = append(chats, chat)
	}
	return chats, rows.Err()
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

// RecordStart stores public Telegram profile fields and reports whether this is the user's first /start.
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
