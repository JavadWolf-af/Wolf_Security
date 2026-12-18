package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	tele "gopkg.in/telebot.v4"
)

var groupAccessSchemaReady sync.Map

const (
	groupRoleMember      = "member"
	groupRoleSpecial     = "special"
	groupRoleAdmin       = "admin"
	groupRoleBotOwner    = "bot_owner"
	groupRoleGroupOwner  = "group_owner"
	groupRoleSuperOwner  = "super_owner"
)

func ensureGroupAccessTables(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("group database is unavailable")
	}
	if _, ok := groupAccessSchemaReady.Load(db); ok {
		return nil
	}
	queries := []string{
		`CREATE TABLE IF NOT EXISTS group_bot_owners (
			telegram_id BIGINT PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			added_by BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_group_bot_owners_username (username)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_owner_silences (
			telegram_id BIGINT PRIMARY KEY,
			actor_id BIGINT NOT NULL,
			expires_at_unix BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, query := range queries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("ensure group access schema: %w", err)
		}
	}
	groupAccessSchemaReady.Store(db, struct{}{})
	return nil
}

func (r *ModerationRepository) AddBotOwner(ctx context.Context, member Member, actorID int64) error {
	if member.TelegramID <= 0 || actorID <= 0 {
		return errors.New("invalid bot owner identity")
	}
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	if err := r.UpsertMember(ctx, member); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_bot_owners (telegram_id, username, display_name, added_by)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE username=VALUES(username), display_name=VALUES(display_name), added_by=VALUES(added_by)`,
		member.TelegramID, strings.TrimPrefix(member.Username, "@"), member.Name, actorID)
	return err
}

func (r *ModerationRepository) FindBotOwnerByUsername(ctx context.Context, username string) (Member, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return Member{}, err
	}
	var member Member
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM group_bot_owners WHERE LOWER(username)=LOWER(?) LIMIT 1`, strings.TrimPrefix(strings.TrimSpace(username), "@")).Scan(&member.TelegramID, &member.Username, &member.Name)
	return member, err
}

func (r *ModerationRepository) RemoveBotOwner(ctx context.Context, userID int64) error {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM group_bot_owners WHERE telegram_id=?`, userID)
	return err
}

func (r *ModerationRepository) IsBotOwner(ctx context.Context, userID int64) (bool, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return false, err
	}
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_bot_owners WHERE telegram_id=?`, userID).Scan(&count)
	return count > 0, err
}

func (r *ModerationRepository) ListBotOwners(ctx context.Context, limit int) ([]Member, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `SELECT telegram_id, username, display_name FROM group_bot_owners ORDER BY created_at, telegram_id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Member
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.TelegramID, &member.Username, &member.Name); err != nil {
			return nil, err
		}
		result = append(result, member)
	}
	return result, rows.Err()
}

func (r *ModerationRepository) DeleteDepartedGroupRoles(ctx context.Context, userID int64) error {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	for _, table := range []string{"admins", "special_members", "group_bot_owners"} {
		if _, err := r.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE telegram_id=?", userID); err != nil {
			return fmt.Errorf("remove departed member role from %s: %w", table, err)
		}
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM group_owner_silences WHERE telegram_id=?`, userID)
	return err
}

func (r *ModerationRepository) SetGroupOwnerSilence(ctx context.Context, userID, actorID, expiresAt int64) error {
	if userID <= 0 || actorID <= 0 || expiresAt < 0 {
		return errors.New("invalid group owner silence")
	}
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_owner_silences (telegram_id, actor_id, expires_at_unix)
		VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE actor_id=VALUES(actor_id), expires_at_unix=VALUES(expires_at_unix)`,
		userID, actorID, expiresAt)
	return err
}

func (r *ModerationRepository) ClearGroupOwnerSilence(ctx context.Context, userID int64) error {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM group_owner_silences WHERE telegram_id=?`, userID)
	return err
}

func (r *ModerationRepository) IsGroupOwnerSilenced(ctx context.Context, userID int64) (bool, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return false, err
	}
	var expiresAt int64
	err := r.db.QueryRowContext(ctx, `SELECT expires_at_unix FROM group_owner_silences WHERE telegram_id=?`, userID).Scan(&expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if expiresAt > 0 && expiresAt <= time.Now().Unix() {
		_, _ = r.db.ExecContext(ctx, `DELETE FROM group_owner_silences WHERE telegram_id=?`, userID)
		return false, nil
	}
	return true, nil
}

func (h *Handler) groupRole(ctx context.Context, groupID, userID int64) (string, error) {
	if isSuperOwnerID(userID, h.cfg.SuperOwnerID) {
		return groupRoleSuperOwner, nil
	}
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err == nil && owner.Active && owner.TelegramID == userID {
		return groupRoleGroupOwner, nil
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return "", err
	}
	repo := NewModerationRepository(db)
	isBotOwner, err := repo.IsBotOwner(ctx, userID)
	if err != nil {
		return "", err
	}
	if isBotOwner {
		return groupRoleBotOwner, nil
	}
	isAdmin, err := repo.IsAdmin(ctx, userID)
	if err != nil {
		return "", err
	}
	if isAdmin {
		return groupRoleAdmin, nil
	}
	var specialCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix > ?)`, userID, time.Now().Unix()).Scan(&specialCount); err != nil {
		return "", err
	}
	if specialCount > 0 {
		return groupRoleSpecial, nil
	}
	if member, memberErr := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: userID}); memberErr == nil {
		if member.Role == tele.Creator {
			return groupRoleGroupOwner, nil
		}
		if member.Role == tele.Administrator {
			return groupRoleAdmin, nil
		}
	}
	return groupRoleMember, nil
}

func roleRank(role string) int {
	switch role {
	case groupRoleSuperOwner:
		return 6
	case groupRoleGroupOwner:
		return 5
	case groupRoleBotOwner:
		return 4
	case groupRoleAdmin:
		return 3
	case groupRoleSpecial:
		return 2
	default:
		return 1
	}
}

func canModerateRole(actorRole, targetRole string) bool {
	if actorRole != groupRoleSuperOwner && actorRole != groupRoleGroupOwner &&
		actorRole != groupRoleBotOwner && actorRole != groupRoleAdmin {
		return false
	}
	return actorRole != targetRole && roleRank(actorRole) > roleRank(targetRole)
}

func (h *Handler) authorizeRoleManagement(ctx context.Context, groupID, actorID int64) error {
	role, err := h.groupRole(ctx, groupID, actorID)
	if err != nil {
		return err
	}
	if role != groupRoleSuperOwner && role != groupRoleGroupOwner && role != groupRoleBotOwner {
		return errors.New("role management is restricted to group owners, bot owners, and the bot creator")
	}
	return nil
}

func (h *Handler) authorizeBotOwnerManagement(ctx context.Context, groupID, actorID int64) error {
	role, err := h.groupRole(ctx, groupID, actorID)
	if err != nil {
		return err
	}
	if role != groupRoleSuperOwner && role != groupRoleGroupOwner {
		return errors.New("only the group owner or bot creator can appoint or remove a bot owner")
	}
	return nil
}

func (h *Handler) authorizeModerationTarget(ctx context.Context, groupID, actorID, targetID int64) error {
	if targetID <= 0 || actorID == targetID {
		return errors.New("invalid moderation target")
	}
	targetRole, err := h.groupRole(ctx, groupID, targetID)
	if err != nil {
		return err
	}
	// Automated protections use actorID=0. They may act only on ordinary
	// members; all registered office-holders are protected from automation.
	if actorID <= 0 {
		if targetRole != groupRoleMember {
			return errors.New("automatic moderation cannot target a group office-holder")
		}
		return nil
	}
	actorRole, err := h.groupRole(ctx, groupID, actorID)
	if err != nil {
		return err
	}
	if !canModerateRole(actorRole, targetRole) {
		return errors.New("you cannot moderate a member with an equal or higher access level")
	}
	return nil
}

func (h *Handler) enforceGroupOwnerSilence(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	owner, err := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if err != nil || !owner.Active || owner.TelegramID != c.Sender().ID {
		return false, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, err
	}
	silenced, err := NewModerationRepository(db).IsGroupOwnerSilenced(ctx, c.Sender().ID)
	if err != nil || !silenced {
		return false, err
	}
	if err := h.bot.Delete(c.Message()); err != nil && h.log != nil {
		h.log.Warn("delete message from silenced group owner", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
	}
	return true, nil
}

func (h *Handler) handleBotOwnerCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) || c.Message() == nil {
		return false, nil
	}
	fields := strings.Fields(strings.TrimSpace(normalizeTelegramDigits(c.Message().Text)))
	if len(fields) < 2 || (fields[0] != "تنظیم" && fields[0] != "حذف") || fields[1] != "مالک" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeBotOwnerManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, "⛔ فقط مالک گروه و مالک سازنده می‌توانند مالک ربات ثبت یا حذف کنند.")
	}
	if !h.groups.IsProvisioned(c.Chat().ID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			return true, h.replyGroup(c, "❌ آماده‌سازی پایگاه داده گروه ناموفق بود.")
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, "❌ دسترسی به پایگاه داده گروه ناموفق بود.")
	}
	repo := NewModerationRepository(db)
	var target Member
	if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
		u := c.Message().ReplyTo.Sender
		target = Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
	} else if len(fields) >= 3 {
		token := strings.TrimSpace(fields[2])
		if id, parseErr := strconv.ParseInt(normalizeTelegramDigits(token), 10, 64); parseErr == nil && id > 0 {
			target, err = repo.FindMemberByID(ctx, id)
			if err != nil {
				target = Member{TelegramID: id}
			}
			if target.TelegramID == 0 {
				target.TelegramID = id
			}
		} else {
			target, err = h.resolveKnownGroupUsername(ctx, repo, c.Chat().ID, strings.TrimPrefix(token, "@"))
			if err != nil {
				return true, h.replyGroup(c, "⚠️ کاربر پیدا نشد. برای شناسایی username، کاربر باید قبلاً در گروه دیده شده باشد یا با ربات تعامل کرده باشد.")
			}
		}
	} else {
		return true, h.replyGroup(c, "⚠️ برای انتخاب کاربر، روی پیام او ریپلای کنید یا شناسه عددی/username را پس از دستور بنویسید.")
	}
	if target.TelegramID <= 0 {
		return true, h.replyGroup(c, "⚠️ شناسه کاربر معتبر نیست.")
	}
	if target.TelegramID == h.cfg.SuperOwnerID {
		return true, h.replyGroup(c, "⛔ مالک سازنده را نمی‌توان به‌عنوان مالک ربات گروه ثبت کرد.")
	}
	if owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID); ownerErr == nil && owner.TelegramID == target.TelegramID {
		return true, h.replyGroup(c, "⛔ مالک گروه نیازی به ثبت مجدد به‌عنوان مالک ربات ندارد.")
	}
	if fields[0] == "تنظیم" {
		member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
		if memberErr != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
			return true, h.replyGroup(c, "⚠️ این کاربر عضو گروه نیست؛ ابتدا باید وارد گروه شود.")
		}
	}
	if fields[0] == "تنظیم" {
		if err := repo.AddBotOwner(ctx, target, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, "❌ ثبت مالک ربات ناموفق بود.")
		}
		return true, h.replyGroup(c, fmt.Sprintf("✅ %s به‌عنوان مالک ربات این گروه ثبت شد.", htmlEscapeMember(target)))
	}
	isBotOwner, checkErr := repo.IsBotOwner(ctx, target.TelegramID)
	if checkErr != nil {
		return true, h.replyGroup(c, "❌ بررسی وضعیت مالک ربات ناموفق بود.")
	}
	if !isBotOwner {
		return true, h.replyGroup(c, "ℹ️ این کاربر در این گروه مالک ربات نیست.")
	}
	if err := repo.RemoveBotOwner(ctx, target.TelegramID); err != nil {
		return true, h.replyGroup(c, "❌ حذف مالک ربات ناموفق بود.")
	}
	return true, h.replyGroup(c, fmt.Sprintf("✅ دسترسی مالک ربات از %s گرفته شد.", htmlEscapeMember(target)))
}

func htmlEscapeMember(member Member) string {
	name := strings.TrimSpace(member.Name)
	if name == "" && member.Username != "" {
		name = "@" + strings.TrimPrefix(member.Username, "@")
	}
	if name == "" {
		name = strconv.FormatInt(member.TelegramID, 10)
	}
	return html.EscapeString(name)
}
