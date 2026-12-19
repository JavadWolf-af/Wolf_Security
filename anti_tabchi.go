package main

import (
	"context"
	"database/sql"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	antiTabchiEnabledKey = "anti_tabchi_enabled"
	antiTabchiActionKey = "anti_tabchi_action"
	antiAdvertiserEnabledKey = "anti_advertiser_enabled"
	antiBioLinkEnabledKey = "anti_bio_link_enabled"
)

var (
	antiTabchiURLPattern = regexp.MustCompile(`(?i)(?:https?://|www\.|t\.me/|telegram\.me/|@[a-z][a-z0-9_]{4,})[^\s]*`)
	antiTabchiInvitePattern = regexp.MustCompile(`(?i)(t\.me/\+|t\.me/joinchat|telegram\.me/joinchat|joinchat/)`)
	antiTabchiPromoPattern = regexp.MustCompile(`(?i)(تبلیغ|تبچی|عضو شو|عضویت|فروش|خرید|تخفیف|کلیک کن|ثبت.?نام|کانال ما|گروه ما|دنبال کنید|join us|subscribe|discount|promotion|buy now|follow us|از لینک|لینک بیو|bio link)`)
	antiTabchiBioKeywordPattern = regexp.MustCompile(`(?i)(بیو|bio)`)
)


// antiTabchiCommand describes one explicit group command. Each command changes
// exactly one setting; the main switch remains the master execution gate.
type antiTabchiCommand struct {
	SettingKey string
	Label      string
	Enabled    bool
}

func normalizeAntiTabchiCommand(raw string) string {
	raw = normalizeTelegramDigits(strings.TrimSpace(raw))
	raw = strings.NewReplacer(
		"ي", "ی", "ك", "ک",
		"\u200c", "", "\u200d", "", "\u0640", "",
	).Replace(raw)
	return strings.Join(strings.Fields(strings.ToLower(raw)), " ")
}

func parseAntiTabchiCommand(raw string) (antiTabchiCommand, bool) {
	command := normalizeAntiTabchiCommand(raw)
	commands := map[string]antiTabchiCommand{
		"قفل تبچی": {SettingKey: antiTabchiEnabledKey, Label: "تبچی", Enabled: true},
		"قفل تب چی": {SettingKey: antiTabchiEnabledKey, Label: "تبچی", Enabled: true},
		"قفل تب": {SettingKey: antiTabchiEnabledKey, Label: "تبچی", Enabled: true},
		"بازکردن تبچی": {SettingKey: antiTabchiEnabledKey, Label: "تبچی"},
		"باز کردن تبچی": {SettingKey: antiTabchiEnabledKey, Label: "تبچی"},
		"بازکردن تب چی": {SettingKey: antiTabchiEnabledKey, Label: "تبچی"},
		"باز کردن تب چی": {SettingKey: antiTabchiEnabledKey, Label: "تبچی"},
		"بازکردن تب": {SettingKey: antiTabchiEnabledKey, Label: "تبچی"},
		"باز کردن تب": {SettingKey: antiTabchiEnabledKey, Label: "تبچی"},
		"قفل تبلیغگر": {SettingKey: antiAdvertiserEnabledKey, Label: "تبلیغ‌گر", Enabled: true},
		"بازکردن تبلیغگر": {SettingKey: antiAdvertiserEnabledKey, Label: "تبلیغ‌گر"},
		"باز کردن تبلیغگر": {SettingKey: antiAdvertiserEnabledKey, Label: "تبلیغ‌گر"},
		"قفل لینک در بیو": {SettingKey: antiBioLinkEnabledKey, Label: "لینک در بیو", Enabled: true},
		"بازکردن لینک در بیو": {SettingKey: antiBioLinkEnabledKey, Label: "لینک در بیو"},
		"باز کردن لینک در بیو": {SettingKey: antiBioLinkEnabledKey, Label: "لینک در بیو"},
		"lock tabchi": {SettingKey: antiTabchiEnabledKey, Label: "تبچی", Enabled: true},
		"unlock tabchi": {SettingKey: antiTabchiEnabledKey, Label: "تبچی"},
		"lock advertiser": {SettingKey: antiAdvertiserEnabledKey, Label: "تبلیغ‌گر", Enabled: true},
		"unlock advertiser": {SettingKey: antiAdvertiserEnabledKey, Label: "تبلیغ‌گر"},
		"lock bio": {SettingKey: antiBioLinkEnabledKey, Label: "لینک در بیو", Enabled: true},
		"unlock bio": {SettingKey: antiBioLinkEnabledKey, Label: "لینک در بیو"},
		"lock bio link": {SettingKey: antiBioLinkEnabledKey, Label: "لینک در بیو", Enabled: true},
		"unlock bio link": {SettingKey: antiBioLinkEnabledKey, Label: "لینک در بیو"},
	}
	result, ok := commands[command]
	return result, ok
}

// handleAntiTabchiCommand is the text-command counterpart of the panel. It
// persists only the selected switch and posts a short-lived group notice.
func (h *Handler) handleAntiTabchiCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseAntiTabchiCommand(c.Message().Text)
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, c.Send("⛔ فقط مالک سازنده، مالک گروه و مالک ربات می‌توانند تنظیمات ضدتبچی را تغییر دهند.")
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, c.Send("❌ دسترسی به تنظیمات گروه ناموفق بود.")
	}
	repo := NewModerationRepository(db)
	value, state := "off", "غیرفعال"
	if command.Enabled {
		value, state = "on", "فعال"
	}
	if err := repo.setGroupSetting(ctx, command.SettingKey, value); err != nil {
		return true, c.Send("❌ ذخیره وضعیت قفل ناموفق بود.")
	}
	if command.SettingKey == antiTabchiEnabledKey && command.Enabled &&
		advancedSetting(ctx, repo, antiTabchiActionKey, "") == "" {
		if err := repo.setGroupSetting(ctx, antiTabchiActionKey, "mute"); err != nil {
			return true, c.Send("❌ ذخیره حالت مقابله ناموفق بود.")
		}
	}
	detail := "🔓 محدودیت این قابلیت برداشته شد."
	if command.Enabled {
		detail = "🔐 امنیت گروه با موفقیت به‌روزرسانی شد."
	}
	notice := "🎉 قفل " + command.Label + " " + state + " گردید 🧊\n\n" + detail + "\n\n🐺 Wolf Security"
	return true, h.sendAntiTabchiNotice(c.Chat(), notice)
}

func antiTabchiMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	enabled := advancedSettingOn(ctx, repo, antiTabchiEnabledKey)
	adEnabled := advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey)
	bioEnabled := advancedSettingOn(ctx, repo, antiBioLinkEnabledKey)
	main := m.Data("قفل تبچی", "ga:anti-tabchi:toggle", "")
	ad := m.Data("قفل تبلیغ‌گر", "ga:anti-tabchi:advertiser", "")
	bio := m.Data("قفل لینک در بیو", "ga:anti-tabchi:bio", "")
	if enabled { main.Text = "قفل تبچی ✅"; main.Style = tele.ButtonStyleSuccess } else { main.Style = tele.ButtonStylePrimary }
	if adEnabled && enabled { ad.Text = "قفل تبلیغ‌گر ✅"; ad.Style = tele.ButtonStyleSuccess } else if adEnabled { ad.Text = "قفل تبلیغ‌گر ⏸️"; ad.Style = tele.ButtonStylePrimary } else { ad.Style = tele.ButtonStylePrimary }
	if bioEnabled && enabled { bio.Text = "قفل لینک در بیو ✅"; bio.Style = tele.ButtonStyleSuccess } else if bioEnabled { bio.Text = "قفل لینک در بیو ⏸️"; bio.Style = tele.ButtonStylePrimary } else { bio.Style = tele.ButtonStylePrimary }
	rows := []tele.Row{m.Row(main), m.Row(ad, bio)}
	if enabled {
		action := advancedSetting(ctx, repo, antiTabchiActionKey, "mute")
		label := "⚔️ حالت مقابله: سکوت دائمی"
		if action == "ban" { label = "⚔️ حالت مقابله: بن (اخراج)" }
		btn := m.Data(label, "ga:anti-tabchi:action", "")
		btn.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(btn))
	}
	back := m.Data("بازگشت ⤷", "ga:anti-tabchi:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) showAntiTabchi(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در دریافت تنظیمات گروه."}) }
	repo := NewModerationRepository(db)
	body := "🛡️ <b>محافظت در برابر تبچی و تبلیغات</b>\n\n" +
		"• قفل تبچی قابلیت اصلی این بخش است.\n• قفل تبلیغ‌گر پیام‌های دارای نشانه‌های تبلیغاتی را بررسی می‌کند.\n" +
		"• قفل لینک در بیو به واژه‌های «بیو» و «bio» در پیام گروه حساس می‌شود؛ اما تلگرام دسترسی عمومی برای خواندن بیوی اعضای گروه به ربات نمی‌دهد و در نبود اطلاعات قابل‌دسترسی، هیچ محدودیتی اعمال نمی‌شود.\n\n" +
		"⚔️ حالت مقابله: سکوت دائمی یا بن (اخراج).\nتنظیمات این صفحه فقط برای همین گروه ذخیره می‌شوند."
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode:tele.ModeHTML, ReplyMarkup:antiTabchiMarkup(ctx, repo)})
}

func (h *Handler) handleAntiTabchiCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."})
	}
	if data == "ga:anti-tabchi:back" { return h.showAdvancedSettings(c) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در پایگاه داده گروه."}) }
	repo := NewModerationRepository(db)
	switch data {
	case "ga:anti-tabchi:toggle":
		value := "on"
		if advancedSettingOn(ctx, repo, antiTabchiEnabledKey) { value = "off" } else if advancedSetting(ctx, repo, antiTabchiActionKey, "") == "" {
			if err = repo.setGroupSetting(ctx, antiTabchiActionKey, "mute"); err != nil { break }
		}
		err = repo.setGroupSetting(ctx, antiTabchiEnabledKey, value)
	case "ga:anti-tabchi:advertiser":
		value := "on"
		if advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey) { value = "off" }
		err = repo.setGroupSetting(ctx, antiAdvertiserEnabledKey, value)
	case "ga:anti-tabchi:bio":
		value := "on"
		if advancedSettingOn(ctx, repo, antiBioLinkEnabledKey) { value = "off" }
		err = repo.setGroupSetting(ctx, antiBioLinkEnabledKey, value)
	case "ga:anti-tabchi:action":
		value := "ban"
		if advancedSetting(ctx, repo, antiTabchiActionKey, "mute") == "ban" { value = "mute" }
		err = repo.setGroupSetting(ctx, antiTabchiActionKey, value)
	default:
		return c.Respond(&tele.CallbackResponse{Text:"درخواست نامعتبر است."})
	}
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره تنظیمات ناموفق بود."}) }
	if err := c.Respond(); err != nil { return err }
	return h.showAntiTabchi(c)
}

func (h *Handler) sendAntiTabchiNotice(chat *tele.Chat, body string) error {
	if chat == nil { return nil }
	msg, err := h.bot.Send(chat, ensureRTL(body), &tele.SendOptions{ParseMode:tele.ModeHTML})
	if err != nil { return err }
	h.scheduleGroupMessageDeletion(msg, 30*time.Second)
	return nil
}

func (h *Handler) ensureAntiTabchiTables(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS anti_tabchi_tracked_messages (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
		user_id BIGINT NOT NULL,
		message_id BIGINT NOT NULL,
		message_text TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE KEY uq_anti_tabchi_message (message_id),
		INDEX idx_anti_tabchi_user_time (user_id, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

func antiTabchiScore(text string, advertiserLock bool) (int, string) {
	normalized := normalizeFilterText(text)
	if normalized == "" { return 0, "" }
	score, reason := 0, ""
	if antiTabchiInvitePattern.MatchString(normalized) { score, reason = 4, "لینک دعوت" }
	urls := antiTabchiURLPattern.FindAllString(normalized, -1)
	if len(urls) >= 2 { score += 2; reason = "چند لینک در یک پیام" }
	if len(urls) > 0 && antiTabchiPromoPattern.MatchString(normalized) { score += 3; reason = "محتوای تبلیغاتی لینک‌دار" }
	if advertiserLock && len(urls) > 0 { score += 2; if reason == "" { reason = "ارسال لینک در حالت قفل تبلیغ‌گر" } }
	return score, reason
}

func (h *Handler) antiTabchiExempt(ctx context.Context, groupID, userID int64, repo *ModerationRepository) bool {
	if isSuperOwnerID(userID, h.cfg.SuperOwnerID) { return true }
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active && owner.TelegramID == userID { return true }
	if ok, err := repo.IsBotOwner(ctx, userID); err == nil && ok { return true }
	if ok, err := repo.IsAdmin(ctx, userID); err == nil && ok { return true }
	// Special users are intentionally subject to anti-tabchi enforcement.
	return false
}

func (h *Handler) trackAntiTabchiMessage(ctx context.Context, db *sql.DB, userID int64, msg *tele.Message) error {
	if msg == nil { return nil }
	body := strings.TrimSpace(msg.Text)
	if body == "" { body = strings.TrimSpace(msg.Caption) }
	_, err := db.ExecContext(ctx, `INSERT INTO anti_tabchi_tracked_messages (user_id,message_id,message_text)
		VALUES (?,?,?) ON DUPLICATE KEY UPDATE message_text=VALUES(message_text)`, userID, msg.ID, body)
	return err
}

func (h *Handler) deleteTrackedAntiTabchiAds(ctx context.Context, db *sql.DB, chat *tele.Chat, userID int64) {
	rows, err := db.QueryContext(ctx, `SELECT message_id,message_text FROM anti_tabchi_tracked_messages WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil { h.log.Warn("read anti-tabchi messages", "error", err); return }
	type item struct { id int; body string }
	var all []item
	for rows.Next() { var x item; if rows.Scan(&x.id,&x.body)==nil { all=append(all,x) } }
	_ = rows.Close()
	for _, x := range all {
		if score, _ := antiTabchiScore(x.body,true); score >= 4 {
			if err := h.bot.Delete(&tele.Message{ID:x.id,Chat:chat}); err != nil { h.log.Debug("delete anti-tabchi message", "message_id", x.id, "error", err) }
		}
	}
	_, _ = db.ExecContext(ctx, `DELETE FROM anti_tabchi_tracked_messages WHERE user_id=? AND created_at < DATE_SUB(NOW(), INTERVAL 2 DAY)`, userID)
}

func (h *Handler) notifyAntiTabchiOwner(ctx context.Context, chat *tele.Chat, reason string) {
	if chat == nil { return }
	owner, err := h.owners.FindByGroupChatID(ctx, chat.ID)
	if err != nil || !owner.Active || owner.TelegramID <= 0 { return }
	member, err := h.bot.ChatMemberOf(chat, &tele.User{ID:owner.TelegramID})
	if err != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked { return }
	name := strings.TrimSpace(owner.FirstName+" "+owner.LastName)
	if name == "" { name = "مالک گروه" }
	body := "⚠️ <a href=\"tg://user?id="+strconv.FormatInt(owner.TelegramID,10)+"\">"+html.EscapeString(name)+"</a> عزیز، ربات نتوانست تبلیغ‌گر را محدود کند. لطفاً او را دستی سکوت یا از گروه اخراج کنید.\n\nدلیل: "+html.EscapeString(reason)+"\n\n🐺 Wolf Security"
	_ = h.sendAntiTabchiNotice(chat, body)
}

func (h *Handler) enforceAntiTabchi(c tele.Context) (bool, error) {
	if c == nil || c.Chat()==nil || c.Sender()==nil || c.Message()==nil || !isGroupChat(c.Chat()) || c.Sender().IsBot { return false,nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx,c.Chat().ID)
	if err != nil { return false,nil }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx,repo,antiTabchiEnabledKey) { return false,nil }
	if h.antiTabchiExempt(ctx,c.Chat().ID,c.Sender().ID,repo) { return false,nil }
	body := strings.TrimSpace(c.Message().Text)
	if body == "" { body = strings.TrimSpace(c.Message().Caption) }
	if err := h.ensureAntiTabchiTables(ctx,db); err != nil { h.log.Warn("prepare anti-tabchi tracking", "error",err); return false,nil }
	_ = h.trackAntiTabchiMessage(ctx,db,c.Sender().ID,c.Message())
	// The bio keyword is recognized, but the Bot API does not expose group
	// members' bios. Therefore the bio-specific check itself takes no action;
	// the independent advertiser detector below may still inspect this message.
	_ = advancedSettingOn(ctx,repo,antiBioLinkEnabledKey) && antiTabchiBioKeywordPattern.MatchString(body)
	score, reason := antiTabchiScore(body, advancedSettingOn(ctx,repo,antiAdvertiserEnabledKey))
	if score < 4 { return false,nil }
	target := Member{TelegramID:c.Sender().ID,Username:c.Sender().Username,Name:strings.TrimSpace(c.Sender().FirstName+" "+c.Sender().LastName)}
	action := advancedSetting(ctx,repo,antiTabchiActionKey,"mute")
	if action == "ban" { _,err = h.applyBan(ctx,c.Chat().ID,repo,0,"anti_tabchi",target,0) } else { _,err = h.applyMute(ctx,c.Chat().ID,repo,0,"anti_tabchi",target,0) }
	if err != nil {
		h.log.Warn("anti-tabchi moderation failed","group_id",c.Chat().ID,"user_id",target.TelegramID,"reason",reason,"error",err)
		h.notifyAntiTabchiOwner(ctx,c.Chat(),err.Error())
		return false,nil
	}
	h.deleteTrackedAntiTabchiAds(ctx,db,c.Chat(),target.TelegramID)
	actionText := "سکوت دائمی"
	if action == "ban" { actionText = "اخراج از گروه" }
	name := target.Name
	if name == "" && target.Username != "" { name = "@"+target.Username }
	if name == "" { name = "کاربر" }
	notice := "🛡️ امنیت گروه برقرار شد!\n\nکاربر <b>"+html.EscapeString(name)+"</b> به دلیل فعالیت تبلیغاتی شناسایی و محدود شد.\n\n🧹 محتوای تبلیغاتی پاک‌سازی شد.\n\n⚔️ اقدام: "+actionText+"\n\n🐺 Wolf Security"
	_ = h.sendAntiTabchiNotice(c.Chat(),notice)
	return true,nil
}
