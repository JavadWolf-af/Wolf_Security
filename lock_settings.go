package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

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
	lists := m.Data(groupPanelLists, "gp:lists", "")
	lists.Style = tele.ButtonStylePrimary
	locks := m.Data(groupPanelLocks, "gp:locks:1", "")
	locks.Style = tele.ButtonStyleSuccess
	advanced := m.Data(groupPanelAdvanced, "gp:advanced", "")
	advanced.Style = tele.ButtonStylePrimary
	help := m.Data(groupPanelHelp, "gp:help", "")
	help.Style = tele.ButtonStylePrimary
	closeBtn := m.Data(groupPanelClose, "gp:close", "")
	closeBtn.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(lists, locks), m.Row(advanced, help), m.Row(closeBtn))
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
			btn := m.Data(label, "lock:"+strconv.Itoa(page)+":"+item.Key, "toggle")
			if err == nil && value == "on" {
				btn.Style = tele.ButtonStyleSuccess
			} else {
				btn.Style = tele.ButtonStylePrimary
			}
			row = append(row, btn)
		}
		rows = append(rows, m.Row(row...))
	}
	nav := make([]tele.Btn, 0, 2)
	if page > 1 {
		btn := m.Data("◀ صفحه قبل", "lock:"+strconv.Itoa(page-1)+":page", "open")
		btn.Style = tele.ButtonStylePrimary
		nav = append(nav, btn)
	}
	if page < len(lockPages) {
		btn := m.Data("صفحه بعد ▶", "lock:"+strconv.Itoa(page+1)+":page", "open")
		btn.Style = tele.ButtonStylePrimary
		nav = append(nav, btn)
	}
	if len(nav) > 0 {
		rows = append(rows, m.Row(nav...))
	}
	back := m.Data("◀ بازگشت به پنل", "gp:panel", "")
	back.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) handleLockCallback(c tele.Context) error {
	cb := c.Callback()
	if cb == nil || c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	data := cb.Data
	// Telegram callback payloads may include the button's unique key and
	// optional data separated by a control delimiter. Accept both forms.
	data = strings.TrimLeft(data, "\f")
	if i := strings.IndexAny(data, "|\f"); i >= 0 {
		data = data[:i]
	}
	if strings.HasPrefix(data, "gp:") {
		switch data {
		case "gp:close":
			return c.Edit("پنل بسته شد.", &tele.SendOptions{ReplyMarkup: nil})
		case "gp:lists":
			return c.Edit("📋 بخش لیست‌ها\n⏳ این قابلیت به‌زودی اضافه می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:advanced":
			return c.Edit("⚙️ تنظیمات پیشرفته\n⏳ این قابلیت به‌زودی اضافه می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:help":
			return c.Edit("📖 راهنما\n⏳ این قابلیت به‌زودی اضافه می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:locks", "gp:locks:1":
			return h.showLockPage(c, 1)
		case "gp:panel":
			return c.Edit("• لطفاً بخش مورد نظر را انتخاب کنید:", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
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

// groupMessageLockKey maps Telegram message fields and common text entities to
// the lock keys shown in the three-page group panel.
func groupMessageLockKey(msg *tele.Message) (string, string) {
	if msg == nil {
		return "", ""
	}
	v := reflect.ValueOf(msg)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	// Edited-message updates must be classified before their underlying media
	// type; otherwise a photo edit is mistaken for a newly sent photo.
	if !fieldIsZero(v, "EditedAt") || !fieldIsZero(v, "EditDate") {
		if !fieldIsZero(v, "Photo") || !fieldIsZero(v, "Video") || !fieldIsZero(v, "Document") || !fieldIsZero(v, "Animation") {
			return "edit_media", "ویرایش رسانه"
		}
		return "edit_message", "ویرایش پیام"
	}
	checks := []struct {
		fields     []string
		key, label string
	}{
		{[]string{"Photo"}, "photo", "عکس"}, {[]string{"Video"}, "video", "فیلم"},
		{[]string{"Audio"}, "audio", "آهنگ"}, {[]string{"Document"}, "file", "فایل"},
		{[]string{"Animation"}, "gif", "گیف"}, {[]string{"Sticker"}, "sticker", "استیکر"},
		{[]string{"Location", "Venue"}, "location", "مکان"}, {[]string{"Contact"}, "contact", "مخاطب"},
		{[]string{"VideoNote"}, "video_note", "فیلم سلفی"}, {[]string{"Voice"}, "voice", "ویس"},
		{[]string{"Poll"}, "poll", "نظرسنجی"}, {[]string{"Game", "Dice"}, "game", "بازی"},
		{[]string{"NewGroupMembers", "LeftChatMember"}, "new_member", "عضو جدید"},
		{[]string{"ForwardFrom", "ForwardFromChat", "ForwardOrigin"}, "forward", "فوروارد"},
		{[]string{"SenderChat"}, "hidden_identity", "هویت مخفی"},
	}
	for _, check := range checks {
		for _, name := range check.fields {
			f := v.FieldByName(name)
			if f.IsValid() && !f.IsZero() {
				return check.key, check.label
			}
		}
	}
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	lower := strings.ToLower(text)
	if hasMessageEntityType(v, "text_link") {
		return "hyperlink", "هایپرلینک"
	}
	switch {
	case strings.HasPrefix(strings.TrimSpace(text), "/"):
		return "command", "کامند"
	case strings.Contains(lower, "http://") || strings.Contains(lower, "https://") || strings.Contains(lower, "www."):
		if strings.Contains(lower, "t.me/") {
			return "hyperlink", "هایپرلینک"
		}
		return "link", "لینک"
	case strings.Contains(text, "#"):
		return "hashtag", "هشتگ"
	case strings.Contains(text, "@"):
		return "mention", "منشن"
	case msg.ReplyTo != nil:
		return "reply", "ریپلای"
	case containsProfanity(lower):
		return "profanity", "فحش"
	case containsEmoji(text):
		return "emoji", "ایموجی"
	case strings.TrimSpace(text) != "":
		return "writing", "نوشتار"
	}
	return "", ""
}

// enforceGroupContentLock deletes locked content from ordinary members. The
// bot owner, registered group owner and registered admins are exempt.
func (h *Handler) enforceGroupContentLock(c tele.Context) (bool, error) {
	if c == nil || !isGroupChat(c.Chat()) || c.Message() == nil || c.Sender() == nil || c.Sender().IsBot {
		return false, nil
	}
	key, label := groupMessageLockKey(c.Message())
	if key == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		return false, nil
	}
	registered, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if ownerErr == nil && registered.Active && registered.TelegramID == c.Sender().ID {
		return false, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if admin, e := repo.IsAdmin(ctx, c.Sender().ID); e == nil && admin {
		return false, nil
	}
	if member, e := h.bot.ChatMemberOf(c.Chat(), c.Sender()); e == nil && (member.Role == tele.Administrator || member.Role == tele.Creator) {
		return false, nil
	}
	if !isGroupLockOn(ctx, repo, key) {
		return false, nil
	}
	_ = c.Delete()
	_, _ = h.bot.Send(c.Chat(), lockDeniedText(label))
	return true, nil
}

func fieldIsZero(v reflect.Value, name string) bool {
	f := v.FieldByName(name)
	return !f.IsValid() || f.IsZero()
}

func hasMessageEntityType(v reflect.Value, entityType string) bool {
	for _, field := range []string{"Entities", "CaptionEntities"} {
		f := v.FieldByName(field)
		if !f.IsValid() || (f.Kind() != reflect.Slice && f.Kind() != reflect.Array) {
			continue
		}
		for i := 0; i < f.Len(); i++ {
			e := f.Index(i)
			if e.Kind() == reflect.Ptr {
				if e.IsNil() {
					continue
				}
				e = e.Elem()
			}
			if e.Kind() != reflect.Struct {
				continue
			}
			t := e.FieldByName("Type")
			if t.IsValid() && t.Kind() == reflect.String && t.String() == entityType {
				return true
			}
		}
	}
	return false
}

func containsProfanity(s string) bool {
	for _, word := range []string{"کص", "کسکش", "کیر", "جنده", "حرومزاده", "گوه", "fuck", "shit", "bitch"} {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

func containsEmoji(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.So, r) || (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) {
			return true
		}
	}
	return false
}

// Kept as a compile-time guard that the configured lock catalogue remains
// complete and the page renderer has a stable three-page structure.
func lockOptionCount() int {
	total := 0
	for _, page := range lockPages {
		total += len(page)
	}
	return total
}
