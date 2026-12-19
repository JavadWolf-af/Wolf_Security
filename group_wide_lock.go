package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	groupWideLockEnabledKey = "group_lock"
	groupWideLockExpiresKey = "group_lock_expires_at"
)

type groupWideLockCommand struct {
	Matched  bool
	Enabled  bool
	Duration time.Duration
}

func parseGroupWideLockCommand(raw string) groupWideLockCommand {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(normalizeTelegramDigits(raw))))
	if len(fields) == 2 && fields[0] == "قفل" && fields[1] == "گروه" {
		return groupWideLockCommand{Matched: true, Enabled: true}
	}
	if len(fields) == 2 && fields[0] == "lock" && fields[1] == "group" {
		return groupWideLockCommand{Matched: true, Enabled: true}
	}
	if len(fields) == 2 && fields[0] == "بازکردن" && fields[1] == "گروه" {
		return groupWideLockCommand{Matched: true, Enabled: false}
	}
	if len(fields) == 2 && fields[0] == "unlock" && fields[1] == "group" {
		return groupWideLockCommand{Matched: true, Enabled: false}
	}
	if len(fields) != 4 {
		return groupWideLockCommand{}
	}
	persian := fields[0] == "قفل" && fields[1] == "گروه"
	english := fields[0] == "lock" && fields[1] == "group"
	if !persian && !english {
		return groupWideLockCommand{}
	}
	n, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || n <= 0 {
		return groupWideLockCommand{}
	}
	var unit time.Duration
	switch fields[3] {
	case "دقیقه", "دقیقه‌ای", "m":
		unit = time.Minute
	case "ساعت", "h":
		unit = time.Hour
	case "روز", "d":
		unit = 24 * time.Hour
	default:
		return groupWideLockCommand{}
	}
	if n > int64((time.Duration(1<<63-1))/unit) {
		return groupWideLockCommand{}
	}
	return groupWideLockCommand{Matched: true, Enabled: true, Duration: time.Duration(n) * unit}
}

func (h *Handler) authorizeGroupWideLockCommand(ctx context.Context, groupID, userID int64) error {
	role, err := h.groupRole(ctx, groupID, userID)
	if err != nil {
		return err
	}
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner:
		return nil
	}
	// A registered Wolf Security admin is authorized. A Telegram admin who
	// has not been appointed as a bot admin is exempt from the lock, but
	// cannot control it.
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return err
	}
	ok, err := NewModerationRepository(db).IsAdmin(ctx, userID)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	return fmt.Errorf("not authorized")
}

func (h *Handler) handleWholeGroupLockCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command := parseGroupWideLockCommand(c.Message().Text)
	if !command.Matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupWideLockCommand(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, "⛔ فقط مالک سازنده، مالک گروه، مالک ربات و مدیر ربات می‌توانند قفل گروه را تغییر دهند.")
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, "❌ دسترسی به تنظیمات گروه ناموفق بود.")
	}
	repo := NewModerationRepository(db)
	if command.Enabled {
		expiresAt := int64(0)
		if command.Duration > 0 {
			expiresAt = time.Now().Add(command.Duration).Unix()
		}
		if err := repo.setGroupSetting(ctx, groupWideLockExpiresKey, strconv.FormatInt(expiresAt, 10)); err != nil {
			return true, h.replyGroup(c, "❌ ذخیره زمان قفل گروه ناموفق بود.")
		}
		if err := repo.setGroupSetting(ctx, groupWideLockEnabledKey, "on"); err != nil {
			return true, h.replyGroup(c, "❌ فعال‌سازی قفل گروه ناموفق بود.")
		}
		return true, h.replyGroup(c, "🎉 قفل گروه با موفقیت فعال گردید 🧊")
	}
	if err := repo.setGroupSetting(ctx, groupWideLockEnabledKey, "off"); err != nil {
		return true, h.replyGroup(c, "❌ غیرفعال‌سازی قفل گروه ناموفق بود.")
	}
	if err := repo.setGroupSetting(ctx, groupWideLockExpiresKey, "0"); err != nil {
		return true, h.replyGroup(c, "❌ پاک‌سازی زمان قفل گروه ناموفق بود.")
	}
	return true, h.replyGroup(c, "🔓 قفل گروه با موفقیت غیرفعال گردید.")
}

// enforceWholeGroupLock removes all content from ordinary members without
// changing Telegram chat permissions. Special members are intentionally not
// exempt; only the five agreed office-holder categories may post.
func (h *Handler) enforceWholeGroupLock(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Message() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	enabled, err := repo.groupSetting(ctx, groupWideLockEnabledKey)
	if err != nil || !strings.EqualFold(enabled, "on") {
		return false, nil
	}
	rawExpiry, err := repo.groupSetting(ctx, groupWideLockExpiresKey)
	if err == nil {
		expiresAt, parseErr := strconv.ParseInt(rawExpiry, 10, 64)
		if parseErr == nil && expiresAt > 0 && expiresAt <= time.Now().Unix() {
			_ = repo.setGroupSetting(ctx, groupWideLockEnabledKey, "off")
			_ = repo.setGroupSetting(ctx, groupWideLockExpiresKey, "0")
			return false, nil
		}
	}
	// Check Telegram's current administrator status directly as well. A
	// special-member database role must not mask a Telegram admin exemption.
	if member, memberErr := h.bot.ChatMemberOf(c.Chat(), c.Sender()); memberErr == nil &&
		(member.Role == tele.Administrator || member.Role == tele.Creator) {
		return false, nil
	}
	role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if roleErr == nil {
		switch role {
		case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner, groupRoleAdmin:
			return false, nil
		}
	}
	if err := c.Delete(); err != nil && h.log != nil {
		h.log.Warn("delete message blocked by group-wide lock", "group_id", c.Chat().ID, "message_id", c.Message().ID, "error", err)
	}
	return true, nil
}
