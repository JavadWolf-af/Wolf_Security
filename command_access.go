package main

import (
	"context"
	"errors"
	"time"

	tele "gopkg.in/telebot.v4"
)

type botCommandCapability string

const (
	botCommandCapabilityModeration          botCommandCapability = "moderation"
	botCommandCapabilityGroupLock           botCommandCapability = "group_lock"
	botCommandCapabilityAdvancedSettings    botCommandCapability = "advanced_settings"
	botCommandCapabilityRoleManagement      botCommandCapability = "role_management"
	botCommandCapabilityBotOwnerManagement  botCommandCapability = "bot_owner_management"
)

// groupRole is the single source of truth for Wolf Security roles.
// Telegram administrator/creator status is deliberately not a bot role:
// only database-registered roles grant bot privileges.
func (h *Handler) groupRole(ctx context.Context, groupID, userID int64) (string, error) {
	if h == nil || userID <= 0 || groupID == 0 {
		return groupRoleMember, nil
	}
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
	return groupRoleMember, nil
}

// botCommandRoleAllowed keeps manager privileges capability-based. The three
// owner roles have full access; registered bot admins receive only the
// capabilities explicitly granted here until their detailed policy is set.
func botCommandRoleAllowed(role string, capability botCommandCapability) bool {
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner:
		return true
	case groupRoleAdmin:
		switch capability {
		case botCommandCapabilityModeration, botCommandCapabilityGroupLock:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

// authorizeBotCommand is the central authorization gate for command handlers.
// It never consults Telegram admin status.
func (h *Handler) authorizeBotCommand(ctx context.Context, groupID, userID int64, capability botCommandCapability) error {
	role, err := h.groupRole(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if !botCommandRoleAllowed(role, capability) {
		return errors.New("user is not authorized for this Wolf Security command")
	}
	return nil
}

// telegramGroupAdmin is intentionally informational only. Do not use it to
// authorize commands or exempt a sender from Wolf Security locks.
func telegramGroupAdmin(member *tele.ChatMember) bool {
	return member != nil && (member.Role == tele.Administrator || member.Role == tele.Creator)
}
