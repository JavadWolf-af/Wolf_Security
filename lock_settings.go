package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

// Group panel navigation is inline so it stays attached to the panel message.
const (
	groupPanelLists    = "📋 لیست‌ها"
	groupPanelLocks    = "🔒 قفل‌ها"
	groupPanelAdvanced = "⚙️ تنظیمات پیشرفته"
	groupPanelHelp     = "📖 راهنما"
	groupPanelClose    = "✖️ بستن"
)

type lockOption struct{ Key, Label string }

var lockPages = [][]lockOption{
	{
		{"hyperlink", "هایپرلینک"}, {"link", "لینک"},
		{"hashtag", "هشتگ"}, {"username", "یوزرنیم"},
		{"telegram_service", "سرویس تلگرام"}, {"writing", "نوشتار"},
		{"profanity", "فحش"}, {"emoji", "ایموجی"},
		{"glass_button", "دکمه شیشه‌ای"}, {"forward", "فوروارد"},
		{"hidden_identity", "هویت مخفی"}, {"game", "بازی"},
		{"bot", "ربات"}, {"add_bot", "اد کردن ربات"},
		{"edit_media", "ویرایش رسانه"}, {"edit_message", "ویرایش پیام"},
	},
	{
		{"photo", "عکس"}, {"video", "فیلم"},
		{"audio", "آهنگ"}, {"file", "فایل"},
		{"gif", "گیف"}, {"sticker", "استیکر"},
		{"location", "مکان"}, {"contact", "مخاطب"},
		{"animated_sticker", "استیکر متحرک"}, {"commands", "دستورات"},
		{"voice", "ویس"}, {"video_note", "فیلم سلفی"},
	},
	{
		{"mention", "منشن"}, {"command", "کامند"},
		{"spoiler", "اسپویلر"}, {"new_member", "عضو جدید"},
		{"reply", "ریپلای"}, {"external_reply", "ریپلای خارجی"},
		{"poll", "نظرسنجی"}, {"story", "استوری"},
	},
}

func groupPanelInline() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	m.Inline(
		m.Row(m.Data(groupPanelLists, "gp:lists", ""), m.Data(groupPanelLocks, "gp:locks:1", "")),
		m.Row(m.Data(groupPanelAdvanced, "gp:advanced", ""), m.Data(groupPanelHelp, "gp:help", "")),
		m.Row(m.Data(groupPanelClose, "gp:close", "")),
	)
	return m
}

func lockPageMarkup(ctx context.Context, repo *ModerationRepository, page int) *tele.ReplyMarkup {
	if page < 1 || page > len(lockPages) {
		page = 1
	}
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 10)
	opts := lockPages[page-1]
	for i := 0; i < len(opts); i += 2 {
		row := make([]tele.Btn, 0, 2)
		for j := i; j < i+2 && j < len(opts); j++ {
			item := opts[j]
			value, err := repo.groupSetting(ctx, "lock_"+item.Key)
			label := item.Label
			if err == nil && value == "on" {
				label = "✓ " + label
			}
			row = append(row, m.Data(label, "lock:"+strconv.Itoa(page)+":"+item.Key, "toggle"))
		}
		rows = append(rows, m.Row(row...))
	}
	nav := make([]tele.Btn, 0, 2)
	if page > 1 {
		nav = append(nav, m.Data("◀ صفحه قبل", "lock:"+strconv.Itoa(page-1)+":page", "open"))
	}
	if page < len(lockPages) {
		nav = append(nav, m.Data("صفحه بعد ▶", "lock:"+strconv.Itoa(page+1)+":page", "open"))
	}
	if len(nav) > 0 {
		rows = append(rows, m.Row(nav...))
	}
	rows = append(rows, m.Row(m.Data("◀ بازگشت", "gp:locks", "")))
	m.Inline(rows...)
	return m
}

func (h *Handler) handleLockCallback(c tele.Context) error {
	cb := c.Callback()
	if cb == nil || c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	data := cb.Data
	if strings.HasPrefix(data, "gp:") {
		switch data {
		case "gp:close":
			return c.Edit("پنل بسته شد.", &tele.SendOptions{ReplyMarkup: nil})
		case "gp:lists":
			return c.Edit("📋 بخش لیست‌ها\nمحتوای این بخش در مرحله بعد طراحی می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:advanced":
			return c.Edit("⚙️ تنظیمات پیشرفته\nمحتوای این بخش در مرحله بعد طراحی می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:help":
			return c.Edit("📖 راهنمای پنل گروه\nبرای تغییر وضعیت هر قفل، دکمه مربوط به آن را لمس کنید.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:locks", "gp:locks:1":
			return h.showLockPage(c, 1)
		}
	}
	if strings.HasPrefix(data, "lock:") {
		parts := strings.Split(data, ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: "درخواست نامعتبر است."})
		}
		page, err := strconv.Atoi(parts[1])
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "صفحه نامعتبر است."})
		}
		if parts[2] == "page" {
			return h.showLockPage(c, page)
		}
		if page < 1 || page > len(lockPages) {
			return c.Respond(&tele.CallbackResponse{Text: "صفحه نامعتبر است."})
		}
		key := parts[2]
		valid := false
		for _, item := range lockPages[page-1] {
			if item.Key == key {
				valid = true
				break
			}
		}
		if !valid {
			return c.Respond(&tele.CallbackResponse{Text: "گزینه نامعتبر است."})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "خطا در دسترسی به تنظیمات گروه."})
		}
		repo := NewModerationRepository(db)
		old, err := repo.groupSetting(ctx, "lock_"+key)
		next := "on"
		if err == nil && old == "on" {
			next = "off"
		}
		if err := repo.setGroupSetting(ctx, "lock_"+key, next); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره وضعیت قفل ناموفق بود."})
		}
		_ = c.Respond(&tele.CallbackResponse{Text: map[bool]string{true: "قفل فعال شد.", false: "قفل غیرفعال شد."}[next == "on"]})
		return h.showLockPage(c, page)
	}
	return nil
}

func (h *Handler) showLockPage(c tele.Context, page int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دسترسی به تنظیمات گروه."})
	}
	title := fmt.Sprintf("🔒 قفل‌های گروه\nصفحه %d از %d\n\nبا انتخاب هر گزینه، وضعیت قفل آن تغییر می‌کند.", page, len(lockPages))
	return c.Edit(title, &tele.SendOptions{ReplyMarkup: lockPageMarkup(ctx, NewModerationRepository(db), page)})
}

func (h *Handler) authorizeGroupPanel(ctx context.Context, groupID, userID int64) error {
	if isSuperOwnerID(userID, h.cfg.SuperOwnerID) {
		return nil
	}
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err == nil && owner.Active && owner.TelegramID == userID {
		return nil
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return err
	}
	var count int
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE telegram_id = ?`, userID).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return errors.New("not authorized")
}

func isGroupLockOn(ctx context.Context, repo *ModerationRepository, key string) bool {
	value, err := repo.groupSetting(ctx, "lock_"+key)
	return err == nil && strings.EqualFold(value, "on")
}

func lockDeniedText(label string) string {
	return "⛔ ارسال «" + html.EscapeString(label) + "» در این گروه قفل است."
}

var _ = sql.ErrNoRows
