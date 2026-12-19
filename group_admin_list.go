package main

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const groupAdminListDeleteAfter = 60 * time.Second

func normalizeGroupAdminListCommand(raw string) string {
	raw = strings.TrimSpace(normalizeTelegramDigits(raw))
	raw = strings.NewReplacer("ي", "ی", "ك", "ک", "\u200c", " ", "\u200d", "", "\u0640", "").Replace(raw)
	return strings.Join(strings.Fields(strings.ToLower(raw)), " ")
}

func isGroupAdminListCommand(raw string) bool {
	switch normalizeGroupAdminListCommand(raw) {
	case "لیست ادمین ها", "لیست مدیران", "فهرست مدیران", "فهرست ادمین ها",
		"لیست ادمین", "لیست مدیر", "فهرست مدیر", "فهرست ادمین":
		return true
	default:
		return false
	}
}

// groupListMemberLabel follows the requested identity priority: display name,
// mention, username, and finally numeric Telegram ID.
func groupListMemberLabel(name, username string, userID int64) string {
	if name = strings.TrimSpace(name); name != "" {
		return html.EscapeString(name)
	}
	if userID > 0 {
		return fmt.Sprintf(`<a href="tg://user?id=%d">کاربر</a>`, userID)
	}
	if username = strings.TrimSpace(strings.TrimPrefix(username, "@")); username != "" {
		return "@" + html.EscapeString(username)
	}
	if userID != 0 {
		return html.EscapeString(strconv.FormatInt(userID, 10))
	}
	return "کاربر ناشناس"
}

func telegramAdminDisplayName(user *tele.User) string {
	if user == nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimSpace(user.FirstName) + " " + strings.TrimSpace(user.LastName))
}

func (h *Handler) handleGroupAdminListCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	if !isGroupAdminListCommand(c.Message().Text) {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return true, h.replyGroup(c, "❌ بررسی دسترسی شما برای مشاهده فهرست مدیران ناموفق بود.")
	}
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner, groupRoleAdmin:
		// These are the four roles allowed to view the two separate lists.
	default:
		return true, h.replyGroup(c, "⛔ فقط مالک سازنده، مالک گروه، مالک ربات و مدیران گروه می‌توانند فهرست مدیران را مشاهده کنند.")
	}

	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, "❌ دسترسی به اطلاعات مدیران ربات ناموفق بود.")
	}
	repo := NewModerationRepository(db)
	botAdmins, err := repo.ListAdmins(ctx, 100)
	if err != nil {
		return true, h.replyGroup(c, "❌ دریافت فهرست مدیران ثبت‌شده در ربات ناموفق بود.")
	}
	telegramAdmins, err := h.bot.AdminsOf(c.Chat())
	if err != nil {
		return true, h.replyGroup(c, "❌ دریافت فهرست مدیران تلگرام ناموفق بود.")
	}

	var b strings.Builder
	b.WriteString("❄️ <b>فهرست مدیران گروه</b> ❄️\n")
	b.WriteString("🐺 WOLF SECURITY\n\n")
	b.WriteString("👥 <b>مدیران ثبت‌شده در تلگرام:</b>\n")

	ownerShown := false
	adminIndex := 0
	for _, admin := range telegramAdmins {
		if admin == nil || admin.User == nil {
			continue
		}
		user := admin.User
		label := groupListMemberLabel(telegramAdminDisplayName(user), user.Username, user.ID)
		if admin.Role == tele.Creator {
			fmt.Fprintf(&b, "👑 %s\n", label)
			ownerShown = true
			continue
		}
		adminIndex++
		fmt.Fprintf(&b, "👮 %s\n", label)
	}
	if !ownerShown {
		b.WriteString("👑 مالک گروه در اطلاعات تلگرام در دسترس نیست.\n")
	}
	if adminIndex == 0 {
		b.WriteString("هنوز مدیری در تلگرام ثبت نشده است.\n")
	}

	b.WriteString("\n━━━━━━━━━━━━━━━━━━━━\n")
	b.WriteString("👥 <b>مدیران ثبت‌شده در ربات Wolf Security:</b>\n")
	if len(botAdmins) == 0 {
		b.WriteString("هنوز هیچ مدیری در ربات ثبت نشده است.\n")
	} else {
		for _, member := range botAdmins {
			fmt.Fprintf(&b, "🤖 %s\n", groupListMemberLabel(member.Name, member.Username, member.TelegramID))
		}
	}
	b.WriteString("\n🧊 <b>مدیریت هوشمند، امنیت پایدار</b> 🧊")

	sent, err := h.bot.Send(c.Chat(), ensureRTL(b.String()), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		return true, err
	}
	h.scheduleGroupMessageDeletion(sent, groupAdminListDeleteAfter)
	h.scheduleGroupMessageDeletion(c.Message(), groupAdminListDeleteAfter)
	return true, nil
}
