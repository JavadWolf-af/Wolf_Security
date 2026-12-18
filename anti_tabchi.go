package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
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
	antiTabchiTriggerKey = "anti_tabchi_trigger"
	antiAdvertiserEnabledKey = "anti_advertiser_enabled"
	antiBioLinkEnabledKey = "anti_bio_link_enabled"
	antiTabchiIdentifyEnabledKey = "anti_tabchi_identify_enabled"
	antiTabchiIdentifySecondsKey = "anti_tabchi_identify_seconds"
)

var (
	antiTabchiURLPattern = regexp.MustCompile(`(?i)(?:https?://|www\.|t\.me/|telegram\.me/|@[a-z][a-z0-9_]{4,})[^\s]*`)
	antiTabchiInvitePattern = regexp.MustCompile(`(?i)(t\.me/\+|t\.me/joinchat|telegram\.me/joinchat|joinchat/)`)
	antiTabchiPromoPattern = regexp.MustCompile(`(?i)(تبلیغ|تبچی|عضو شو|عضویت|فروش|خرید|تخفیف|کلیک کن|ثبت.?نام|کانال ما|گروه ما|دنبال کنید|join us|subscribe|discount|promotion|buy now|follow us)`)
)

func antiTabchiMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	enabled := advancedSettingOn(ctx, repo, antiTabchiEnabledKey)
	advertiser := advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey)
	bio := advancedSettingOn(ctx, repo, antiBioLinkEnabledKey)
	toggle := m.Data("قفل تبچی", "ga:anti-tabchi:toggle", "")
	if enabled { toggle.Text = " قفل تبچی ✅"; toggle.Style = tele.ButtonStyleSuccess } else { toggle.Style = tele.ButtonStylePrimary }
	ad := m.Data("قفل تبلیغ‌گر", "ga:anti-tabchi:advertiser", "")
	if advertiser { ad.Text = " قفل تبلیغ‌گر ✅"; ad.Style = tele.ButtonStyleSuccess } else { ad.Style = tele.ButtonStylePrimary }
	bioBtn := m.Data("قفل لینک در بیو", "ga:anti-tabchi:bio", "")
	if bio { bioBtn.Text = " قفل لینک در بیو ✅"; bioBtn.Style = tele.ButtonStyleSuccess } else { bioBtn.Style = tele.ButtonStylePrimary }
	rows := []tele.Row{m.Row(toggle), m.Row(ad), m.Row(bioBtn)}
	if enabled {
		action := advancedSetting(ctx, repo, antiTabchiActionKey, "mute")
		actionLabel := "حالت مقابله : سکوت"
		if action == "ban" { actionLabel = "حالت مقابله : بن" }
		actionBtn := m.Data(actionLabel, "ga:anti-tabchi:action", "")
		actionBtn.Style = tele.ButtonStylePrimary
		trigger := advancedSetting(ctx, repo, antiTabchiTriggerKey, "message")
		triggerLabel := "زمان مقابله : بعد از ارسال پیام"
		if trigger == "join" { triggerLabel = "زمان مقابله : به‌محض ورود" }
		triggerBtn := m.Data(triggerLabel, "ga:anti-tabchi:trigger", "")
		triggerBtn.Style = tele.ButtonStylePrimary
		identify := m.Data("ارسال پیام شناسایی : غیرفعال", "ga:anti-tabchi:identify", "")
		if advancedSettingOn(ctx, repo, antiTabchiIdentifyEnabledKey) {
			identify.Text = "ارسال پیام شناسایی : فعال"
			identify.Style = tele.ButtonStyleSuccess
		} else { identify.Style = tele.ButtonStylePrimary }
		rows = append(rows, m.Row(actionBtn), m.Row(triggerBtn), m.Row(identify))
		if advancedSettingOn(ctx, repo, antiTabchiIdentifyEnabledKey) {
			seconds, _ := strconv.Atoi(advancedSetting(ctx, repo, antiTabchiIdentifySecondsKey, "30"))
			if seconds < 10 { seconds = 30 }
			label := m.Data("زمان پیام شناسایی : "+persianDigits(strconv.Itoa(seconds))+" ثانیه", "ga:anti-tabchi:identify:noop", "")
			label.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(label), m.Row(
				m.Data("❮❮", "ga:anti-tabchi:identify:-30", ""),
				m.Data("❮", "ga:anti-tabchi:identify:-10", ""),
				m.Data("❯", "ga:anti-tabchi:identify:10", ""),
				m.Data("❯❯", "ga:anti-tabchi:identify:30", ""),
			))
		}
	}
	back := m.Data("بازگشت ⤷", "ga:anti-tabchi:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) showAntiTabchi(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در دریافت تنظیمات گروه."}) }
	repo := NewModerationRepository(db)
	body := "• در این بخش می‌توانید با تشخیص هوشمند پیام‌های تبلیغاتی و رفتارهای تکراری، از گروه محافظت کنید.\n\n⋆ لینک دعوت گروه‌ها و کانال‌ها\n⋆ پیام‌های تبلیغاتی و لینک‌دار\n⋆ ارسال پیام‌های مشابه و پشت‌سرهم\n\n• تلگرام اجازه خواندن بیوی اعضا را به ربات نمی‌دهد؛ گزینه لینک در بیو فقط محدودیت‌های قابل‌دسترسی پیام‌ها را پوشش می‌دهد."
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode:tele.ModeHTML, ReplyMarkup:antiTabchiMarkup(ctx, repo)})
}

func (h *Handler) handleAntiTabchiCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	if data == "ga:anti-tabchi:back" { return h.showAdvancedSettings(c) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در پایگاه داده گروه."}) }
	repo := NewModerationRepository(db)
	alert := ""
	switch data {
	case "ga:anti-tabchi:toggle":
		value := "on"; if advancedSettingOn(ctx, repo, antiTabchiEnabledKey) { value = "off" }
		err = repo.setGroupSetting(ctx, antiTabchiEnabledKey, value)
		if value == "on" {
			for key, fallback := range map[string]string{antiTabchiActionKey:"mute", antiTabchiTriggerKey:"message", antiTabchiIdentifySecondsKey:"30"} {
				if advancedSetting(ctx, repo, key, "") == "" { if e := repo.setGroupSetting(ctx,key,fallback); e != nil { err=e; break } }
			}
			alert = "قفل تبچی فعال شد. پیام‌های مشکوک و تبلیغاتی با چند معیار بررسی می‌شوند."
		} else { alert = "قفل تبچی غیرفعال شد." }
	case "ga:anti-tabchi:advertiser":
		value := "on"; if advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey) { value = "off" }
		err = repo.setGroupSetting(ctx, antiAdvertiserEnabledKey, value)
		if value == "on" { alert = "قفل تبلیغ‌گر فعال شد. لینک‌های دعوت و پیام‌های دارای نشانه‌های تبلیغاتی بررسی می‌شوند." } else { alert = "قفل تبلیغ‌گر غیرفعال شد." }
	case "ga:anti-tabchi:bio":
		value := "on"; if advancedSettingOn(ctx, repo, antiBioLinkEnabledKey) { value = "off" }
		err = repo.setGroupSetting(ctx, antiBioLinkEnabledKey, value)
		if value == "on" { alert = "این گزینه فعال شد؛ اما تلگرام دسترسی خواندن بیوی اعضا را به ربات نمی‌دهد. لینک‌های قابل مشاهده در پیام‌ها بررسی می‌شوند." } else { alert = "قفل لینک در بیو غیرفعال شد." }
	case "ga:anti-tabchi:action":
		value := "ban"; if advancedSetting(ctx, repo, antiTabchiActionKey, "mute") == "ban" { value = "mute" }
		err = repo.setGroupSetting(ctx, antiTabchiActionKey, value)
		if value == "ban" { alert = "حالت مقابله روی بن قرار گرفت." } else { alert = "حالت مقابله روی سکوت قرار گرفت." }
	case "ga:anti-tabchi:trigger":
		value := "join"; if advancedSetting(ctx, repo, antiTabchiTriggerKey, "message") == "join" { value = "message" }
		err = repo.setGroupSetting(ctx, antiTabchiTriggerKey, value)
		if value == "join" { alert = "زمان مقابله روی بررسی از زمان ورود تنظیم شد. تشخیص نهایی پس از مشاهده نخستین پیام ممکن است." } else { alert = "زمان مقابله روی بعد از ارسال پیام تنظیم شد." }
	case "ga:anti-tabchi:identify":
		value := "on"; if advancedSettingOn(ctx, repo, antiTabchiIdentifyEnabledKey) { value = "off" }
		err = repo.setGroupSetting(ctx, antiTabchiIdentifyEnabledKey, value)
		if value == "on" { alert = "ارسال پیام شناسایی فعال شد." } else { alert = "ارسال پیام شناسایی غیرفعال شد." }
	default:
		if strings.HasPrefix(data, "ga:anti-tabchi:identify:") {
			raw := strings.TrimPrefix(data, "ga:anti-tabchi:identify:")
			if raw == "noop" { return c.Respond() }
			delta, parseErr := strconv.Atoi(raw)
			if parseErr != nil || (delta != -30 && delta != -10 && delta != 10 && delta != 30) { return c.Respond(&tele.CallbackResponse{Text:"مقدار زمان نامعتبر است."}) }
			value, _ := strconv.Atoi(advancedSetting(ctx, repo, antiTabchiIdentifySecondsKey, "30"))
			value += delta; if value < 10 { return c.Respond(&tele.CallbackResponse{Text:"حداقل زمان پیام شناسایی ۱۰ ثانیه است.", ShowAlert:true}) }; if value > 300 { value=300 }
			err = repo.setGroupSetting(ctx, antiTabchiIdentifySecondsKey, strconv.Itoa(value))
		} else { return c.Respond(&tele.CallbackResponse{Text:"درخواست نامعتبر است."}) }
	}
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره تنظیمات ناموفق بود."}) }
	if alert != "" { if err := c.Respond(&tele.CallbackResponse{Text:alert, ShowAlert:true}); err != nil { return err } } else if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
	return h.showAntiTabchi(c)
}

func (h *Handler) ensureAntiTabchiTables(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS anti_tabchi_message_events (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
		user_id BIGINT NOT NULL,
		message_hash CHAR(64) NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		INDEX idx_anti_tabchi_user_time (user_id, created_at),
		INDEX idx_anti_tabchi_hash_time (message_hash, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

func antiTabchiScore(text string, advertiserLock bool) (int, string) {
	normalized := normalizeFilterText(text)
	if normalized == "" { return 0, "" }
	score, reason := 0, ""
	if antiTabchiInvitePattern.MatchString(normalized) { score += 4; reason = "لینک دعوت" }
	urls := antiTabchiURLPattern.FindAllString(normalized, -1)
	if len(urls) >= 2 { score += 2; reason = "چند لینک در یک پیام" }
	if len(urls) > 0 && antiTabchiPromoPattern.MatchString(normalized) { score += 3; reason = "محتوای تبلیغاتی لینک‌دار" }
	if advertiserLock && len(urls) > 0 { score += 2; if reason == "" { reason = "ارسال لینک" } }
	return score, reason
}

func (h *Handler) enforceAntiTabchi(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) || c.Sender().IsBot { return false,nil }
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second); defer cancel()
	if isSuperOwnerID(c.Sender().ID,h.cfg.SuperOwnerID) { return false,nil }
	if owner, e := h.owners.FindByGroupChatID(ctx,c.Chat().ID); e == nil && owner.Active && owner.TelegramID == c.Sender().ID { return false,nil }
	db, err := h.groups.Open(ctx,c.Chat().ID); if err != nil { return false,nil }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx,repo,antiTabchiEnabledKey) && !advancedSettingOn(ctx,repo,antiAdvertiserEnabledKey) && !advancedSettingOn(ctx,repo,antiBioLinkEnabledKey) { return false,nil }
	if admin, e := repo.IsAdmin(ctx,c.Sender().ID); e == nil && admin { return false,nil }
	if member, e := h.bot.ChatMemberOf(c.Chat(),c.Sender()); e == nil && (member.Role == tele.Administrator || member.Role == tele.Creator) { return false,nil }
	msg := c.Message()
	body := strings.TrimSpace(msg.Text); if body == "" { body = strings.TrimSpace(msg.Caption) }
	if body == "" { return false,nil }
	if err := h.ensureAntiTabchiTables(ctx,db); err != nil { h.log.Warn("prepare anti-tabchi table","error",err); return false,nil }
	score, reason := antiTabchiScore(body,advancedSettingOn(ctx,repo,antiAdvertiserEnabledKey) || advancedSettingOn(ctx,repo,antiBioLinkEnabledKey))
	hash := fmt.Sprintf("%x",sha256.Sum256([]byte(normalizeFilterText(body))))
	var repeats int
	_ = db.QueryRowContext(ctx,`SELECT COUNT(*) FROM anti_tabchi_message_events WHERE user_id=? AND message_hash=? AND created_at >= DATE_SUB(NOW(), INTERVAL 5 MINUTE)`,c.Sender().ID,hash).Scan(&repeats)
	_, _ = db.ExecContext(ctx,`INSERT INTO anti_tabchi_message_events (user_id,message_hash) VALUES (?,?)`,c.Sender().ID,hash)
	if repeats >= 2 { if score < 4 { score = 4 }; reason = "ارسال پیام تکراری" }
	_, _ = db.ExecContext(ctx,`DELETE FROM anti_tabchi_message_events WHERE created_at < DATE_SUB(NOW(), INTERVAL 1 DAY)`)
	if advancedSetting(ctx,repo,antiTabchiTriggerKey,"message") == "join" {
		var joined time.Time
		if e := db.QueryRowContext(ctx,`SELECT updated_at FROM members WHERE telegram_id=?`,c.Sender().ID).Scan(&joined); e == nil && time.Since(joined) > 10*time.Minute {
			// In join-trigger mode, only the first ten minutes after joining are scored.
			score = 0
		}
	}
	if score < 4 { return false,nil }
	_ = c.Delete()
	target := Member{TelegramID:c.Sender().ID,Username:c.Sender().Username,Name:strings.TrimSpace(c.Sender().FirstName+" "+c.Sender().LastName)}
	action := advancedSetting(ctx,repo,antiTabchiActionKey,"mute")
	var result string
	if action == "ban" { result,err = h.applyBan(ctx,c.Chat().ID,repo,0,"anti_tabchi",target,0) } else { result,err = h.applyMute(ctx,c.Chat().ID,repo,0,"anti_tabchi",target,30) }
	if err != nil { h.log.Warn("anti-tabchi moderation failed","group_id",c.Chat().ID,"user_id",target.TelegramID,"reason",reason,"error",err); return true,nil }
	notice, sendErr := h.bot.Send(c.Chat(), "🛡️ پیام مشکوک حذف شد و اقدام حفاظتی انجام شد. دلیل: "+html.EscapeString(reason), &tele.SendOptions{ParseMode:tele.ModeHTML})
	if sendErr == nil { h.scheduleGroupMessageDeletion(notice,30*time.Second) }
	_ = result
	return true,nil
}
