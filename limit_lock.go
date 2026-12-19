package main

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	limitEnabledKey       = "limit_lock_enabled"
	limitCountKey         = "limit_lock_count"
	limitDurationKey      = "limit_lock_duration_seconds"
	limitDurationUnitKey  = "limit_lock_duration_unit"
	limitModeKey          = "limit_lock_mode"
	limitReportEveryKey   = "limit_lock_report_every_seconds"
	defaultLimitCount     = 10
	minimumLimitCount     = 1
	maximumLimitCount     = 100
	defaultLimitDuration  = 5 * time.Minute
	minimumLimitReport    = 10 * time.Second
	defaultLimitReport    = time.Minute
	maximumLimitReport    = time.Hour
)

type limitLockSettings struct {
	Enabled       bool
	Count         int
	Duration      time.Duration
	Unit          string
	Mode          string
	ReportEvery   time.Duration
}

type limitLockRuntimeState struct {
	Events        []time.Time
	LastMessageID int
	ActiveUntil   time.Time
	LastReportAt  time.Time
	Chat          *tele.Chat
	User          *tele.User
	Settings      limitLockSettings
}

var limitLockRuntime = struct {
	sync.Mutex
	users map[string]limitLockRuntimeState
}{users: make(map[string]limitLockRuntimeState)}

func normalizeLimitDuration(unit string, amount int) time.Duration {
	switch unit {
	case "h":
		if amount < 1 { amount = 1 }
		if amount > 24 { amount = 24 }
		return time.Duration(amount) * time.Hour
	case "d":
		if amount < 1 { amount = 1 }
		if amount > 2 { amount = 2 }
		return time.Duration(amount) * 24 * time.Hour
	default:
		if amount < 1 { amount = 1 }
		if amount > 60 { amount = 60 }
		return time.Duration(amount) * time.Minute
	}
}

func limitDurationParts(duration time.Duration, unit string) (int, string) {
	switch unit {
	case "h":
		n := int(duration / time.Hour)
		if n < 1 { n = 1 }
		if n > 24 { n = 24 }
		return n, "ساعت"
	case "d":
		n := int(duration / (24 * time.Hour))
		if n < 1 { n = 1 }
		if n > 2 { n = 2 }
		return n, "روز"
	default:
		n := int(duration / time.Minute)
		if n < 1 { n = 1 }
		if n > 60 { n = 60 }
		return n, "دقیقه"
	}
}

func formatLimitDuration(duration time.Duration) string {
	if duration < 0 { duration = 0 }
	totalSeconds := int(duration.Round(time.Second).Seconds())
	days := totalSeconds / 86400
	totalSeconds %= 86400
	hours := totalSeconds / 3600
	totalSeconds %= 3600
	minutes := totalSeconds / 60
	seconds := totalSeconds % 60
	parts := make([]string, 0, 4)
	if days > 0 { parts = append(parts, persianDigits(strconv.Itoa(days))+" روز") }
	if hours > 0 { parts = append(parts, persianDigits(strconv.Itoa(hours))+" ساعت") }
	if minutes > 0 { parts = append(parts, persianDigits(strconv.Itoa(minutes))+" دقیقه") }
	if seconds > 0 || len(parts) == 0 { parts = append(parts, persianDigits(strconv.Itoa(seconds))+" ثانیه") }
	return strings.Join(parts, " و ")
}

func readLimitLockSettings(ctx context.Context, repo *ModerationRepository) limitLockSettings {
	settings := limitLockSettings{
		Enabled: advancedSettingOn(ctx, repo, limitEnabledKey),
		Count: defaultLimitCount,
		Duration: defaultLimitDuration,
		Unit: "m",
		Mode: "all",
		ReportEvery: defaultLimitReport,
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, limitCountKey, strconv.Itoa(defaultLimitCount))); err == nil && n >= minimumLimitCount && n <= maximumLimitCount {
		settings.Count = n
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, limitDurationKey, strconv.Itoa(int(defaultLimitDuration.Seconds())))); err == nil && n >= 60 && n <= int((48*time.Hour).Seconds()) {
		settings.Duration = time.Duration(n) * time.Second
	}
	switch advancedSetting(ctx, repo, limitDurationUnitKey, "m") {
	case "h": settings.Unit = "h"
	case "d": settings.Unit = "d"
	}
	switch advancedSetting(ctx, repo, limitModeKey, "all") {
	case "media": settings.Mode = "media"
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, limitReportEveryKey, strconv.Itoa(int(defaultLimitReport.Seconds())))); err == nil && n >= int(minimumLimitReport.Seconds()) && n <= int(maximumLimitReport.Seconds()) {
		settings.ReportEvery = time.Duration(n) * time.Second
	}
	return settings
}

// limitLockCommand represents a text command that changes one limit setting.
type limitLockCommand struct {
	Action string
	Amount int
}

func normalizeLimitLockCommand(raw string) string {
	raw = normalizeTelegramDigits(strings.TrimSpace(raw))
	raw = strings.NewReplacer("ي", "ی", "ك", "ک", "\u200c", "", "\u200d", "", "\u0640", "").Replace(raw)
	return strings.Join(strings.Fields(strings.ToLower(raw)), " ")
}

func parseLimitLockCommand(raw string) (limitLockCommand, bool) {
	command := normalizeLimitLockCommand(raw)
	switch command {
	case "قفل لیمیت", "limit on":
		return limitLockCommand{Action: "enable"}, true
	case "باز کردن لیمیت", "بازکردن لیمیت", "limit off":
		return limitLockCommand{Action: "disable"}, true
	}
	for _, prefix := range []struct{ text, action string }{
		{"تنظیم تعداد لیمیت ", "count"},
		{"limitcount ", "count"},
		{"تنظیم زمان لیمیت ", "time"},
		{"limittime ", "time"},
	} {
		if strings.HasPrefix(command, prefix.text) {
			value := strings.TrimSpace(strings.TrimPrefix(command, prefix.text))
			if value == "" || strings.Contains(value, " ") { return limitLockCommand{}, false }
			amount, err := strconv.Atoi(value)
			if err != nil || amount < 1 { return limitLockCommand{}, false }
			return limitLockCommand{Action: prefix.action, Amount: amount}, true
		}
	}
	return limitLockCommand{}, false
}

func (h *Handler) sendLimitCommandNotice(chat *tele.Chat, message string) {
	if h == nil || h.bot == nil || chat == nil || strings.TrimSpace(message) == "" { return }
	sent, err := h.bot.Send(chat, message)
	if err != nil {
		h.log.Warn("send limit-lock command notice", "group_id", chat.ID, "error", err)
		return
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
}

func (h *Handler) handleLimitLockCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseLimitLockCommand(c.Message().Text)
	if !matched { return false, nil }

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		h.sendLimitCommandNotice(c.Chat(), "⛔ فقط مدیران مجاز، مالک گروه، مالک ربات و مالک سازنده می‌توانند تنظیمات لیمیت را تغییر دهند.")
		return true, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.sendLimitCommandNotice(c.Chat(), "❌ دریافت تنظیمات لیمیت ناموفق بود.")
		return true, nil
	}
	repo := NewModerationRepository(db)
	settings := readLimitLockSettings(ctx, repo)
	var notice string
	switch command.Action {
	case "enable":
		if err := repo.setGroupSetting(ctx, limitEnabledKey, "on"); err != nil {
			h.sendLimitCommandNotice(c.Chat(), "❌ فعال‌سازی قفل لیمیت ناموفق بود.")
			return true, nil
		}
		notice = "🎉 قفل لیمیت فعال گردید 🧊\n\n🔐 امنیت گروه با موفقیت به‌روزرسانی شد.\n\n🐺 Wolf Security"
	case "disable":
		if err := repo.setGroupSetting(ctx, limitEnabledKey, "off"); err != nil {
			h.sendLimitCommandNotice(c.Chat(), "❌ غیرفعال‌سازی قفل لیمیت ناموفق بود.")
			return true, nil
		}
		clearLimitLockGroup(c.Chat().ID)
		notice = "🎉 قفل لیمیت غیرفعال گردید 🧊\n\n🔓 محدودیت ارسال پیام برداشته شد.\n\n🐺 Wolf Security"
	case "count":
		if command.Amount > maximumLimitCount {
			h.sendLimitCommandNotice(c.Chat(), fmt.Sprintf("⚠️ تعداد پست‌های مجاز باید بین ۱ تا %s باشد.", persianDigits(strconv.Itoa(maximumLimitCount))))
			return true, nil
		}
		if err := repo.setGroupSetting(ctx, limitCountKey, strconv.Itoa(command.Amount)); err != nil {
			h.sendLimitCommandNotice(c.Chat(), "❌ ذخیره تعداد پست‌های مجاز ناموفق بود.")
			return true, nil
		}
		notice = fmt.Sprintf("✅ تعداد پست‌های مجاز لیمیت روی %s عدد تنظیم شد.\n\n🐺 Wolf Security", persianDigits(strconv.Itoa(command.Amount)))
	case "time":
		amount, unit := command.Amount, settings.Unit
		max := 60
		if unit == "h" { max = 24 } else if unit == "d" { max = 2 }
		if amount > max {
			h.sendLimitCommandNotice(c.Chat(), fmt.Sprintf("⚠️ حداکثر زمان در واحد انتخاب‌شده %s است.", persianDigits(strconv.Itoa(max))))
			return true, nil
		}
		duration := normalizeLimitDuration(unit, amount)
		if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(duration.Seconds()))); err != nil {
			h.sendLimitCommandNotice(c.Chat(), "❌ ذخیره زمان لیمیت ناموفق بود.")
			return true, nil
		}
		_, unitLabel := limitDurationParts(duration, unit)
		notice = fmt.Sprintf("✅ زمان لیمیت روی %s %s تنظیم شد.\n\n🐺 Wolf Security", persianDigits(strconv.Itoa(amount)), unitLabel)
	}
	h.sendLimitCommandNotice(c.Chat(), notice)
	return true, nil
}

func limitLockMarkup(settings limitLockSettings) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggleLabel, toggleStyle := "قفل لیمیت ✘", tele.ButtonStylePrimary
	if settings.Enabled { toggleLabel, toggleStyle = "قفل لیمیت ✅", tele.ButtonStyleSuccess }
	toggle := m.Data(toggleLabel, "ga:limit:toggle", "")
	toggle.Style = toggleStyle
	back := m.Data("بازگشت ⤷", "ga:limit:back", "")
	back.Style = tele.ButtonStyleDanger
	if !settings.Enabled {
		m.Inline(m.Row(toggle), m.Row(back))
		return m
	}

	countHeading := m.Data(fmt.Sprintf("تعداد پست‌های مجاز «%s» عدد", persianDigits(strconv.Itoa(settings.Count))), "ga:limit:noop", "")
	countHeading.Style = tele.ButtonStylePrimary
	countMinusFive := m.Data("❮❮", "ga:limit:count:-5", "")
	countMinusOne := m.Data("❮", "ga:limit:count:-1", "")
	countPlusOne := m.Data("❯", "ga:limit:count:1", "")
	countPlusFive := m.Data("❯❯", "ga:limit:count:5", "")

	amount, unitLabel := limitDurationParts(settings.Duration, settings.Unit)
	durationHeading := m.Data(fmt.Sprintf("بر مبنای زمان «%s» %s", persianDigits(strconv.Itoa(amount)), unitLabel), "ga:limit:noop", "")
	durationHeading.Style = tele.ButtonStylePrimary
	timeMinusFive := m.Data("❮❮", "ga:limit:time:-5", "")
	timeMinusOne := m.Data("❮", "ga:limit:time:-1", "")
	timePlusOne := m.Data("❯", "ga:limit:time:1", "")
	timePlusFive := m.Data("❯❯", "ga:limit:time:5", "")
	reset := m.Data("⟲", "ga:limit:time:reset", "")
	minutes := m.Data("m", "ga:limit:unit:m", "")
	hours := m.Data("h", "ga:limit:unit:h", "")
	days := m.Data("d", "ga:limit:unit:d", "")
	for _, item := range []struct{ button tele.Btn; unit string }{{minutes,"m"},{hours,"h"},{days,"d"}} {
		if settings.Unit == item.unit { item.button.Text = item.button.Text + "✅" }
	}

	modeLabel := "حالت لیمیت : همه‌ی پیام‌ها"
	if settings.Mode == "media" { modeLabel = "حالت لیمیت : پیام‌های رسانه" }
	mode := m.Data(modeLabel, "ga:limit:mode:toggle", "")
	mode.Style = tele.ButtonStylePrimary

	report := m.Data("ارسال گزارش در گروه : "+formatLimitDuration(settings.ReportEvery), "ga:limit:noop", "")
	report.Style = tele.ButtonStylePrimary
	reportMinusMinute := m.Data("❮❮", "ga:limit:report:-60", "")
	reportMinusTen := m.Data("❮", "ga:limit:report:-10", "")
	reportPlusTen := m.Data("❯", "ga:limit:report:10", "")
	reportPlusMinute := m.Data("❯❯", "ga:limit:report:60", "")

	m.Inline(
		m.Row(toggle),
		m.Row(countHeading),
		m.Row(countMinusFive, countMinusOne, countPlusOne, countPlusFive),
		m.Row(durationHeading),
		m.Row(timeMinusFive, timeMinusOne, timePlusOne, timePlusFive),
		m.Row(reset, minutes, hours, days),
		m.Row(mode),
		m.Row(report),
		m.Row(reportMinusMinute, reportMinusTen, reportPlusTen, reportPlusMinute),
		m.Row(back),
	)
	return m
}

func (h *Handler) showLimitLock(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات قفل لیمیت."}) }
	settings := readLimitLockSettings(ctx, NewModerationRepository(db))
	body := "• در این بخش شما قادر هستید\nبرای کاربران محدودیت ارسال پیام تعیین کنید!"
	if settings.Enabled {
		amount, unit := limitDurationParts(settings.Duration, settings.Unit)
		mode := "همه‌ی پیام‌ها"
		if settings.Mode == "media" { mode = "پیام‌های رسانه" }
		body = fmt.Sprintf("• قفل لیمیت فعال است:\n\n• ارسال <b>%s</b> پیام در هر <b>%s %s</b>\n• حالت محدودیت: <b>%s</b>", persianDigits(strconv.Itoa(settings.Count)), persianDigits(strconv.Itoa(amount)), unit, mode)
	}
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: limitLockMarkup(settings)})
}

func (h *Handler) updateLimitLockSetting(c tele.Context, key, value, alert string) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."}) }
	if err := NewModerationRepository(db).setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات قفل لیمیت ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: alert != ""}); err != nil { return err }
	return h.showLimitLock(c)
}

func (h *Handler) toggleLimitLock(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."}) }
	repo := NewModerationRepository(db)
	value := "on"
	if advancedSettingOn(ctx, repo, limitEnabledKey) { value = "off" }
	if err := repo.setGroupSetting(ctx, limitEnabledKey, value); err != nil { return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات قفل لیمیت ناموفق بود."}) }
	if value == "off" { clearLimitLockGroup(c.Chat().ID) }
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
	return h.showLimitLock(c)
}

func (h *Handler) adjustLimitCount(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در ذخیره تنظیمات."}) }
	repo := NewModerationRepository(db); s := readLimitLockSettings(ctx, repo)
	n := s.Count + delta
	if n < minimumLimitCount { n = minimumLimitCount }; if n > maximumLimitCount { n = maximumLimitCount }
	if err := repo.setGroupSetting(ctx, limitCountKey, strconv.Itoa(n)); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره تعداد پیام ناموفق بود."}) }
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }; return h.showLimitLock(c)
}

func (h *Handler) adjustLimitDuration(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در ذخیره تنظیمات."}) }
	repo := NewModerationRepository(db); s := readLimitLockSettings(ctx, repo)
	amount, _ := limitDurationParts(s.Duration, s.Unit)
	amount += delta
	switch s.Unit {
	case "h": if amount < 1 { amount = 1 }; if amount > 24 { amount = 24 }
	case "d": if amount < 1 { amount = 1 }; if amount > 2 { amount = 2 }
	default: if amount < 1 { amount = 1 }; if amount > 60 { amount = 60 }
	}
	d := normalizeLimitDuration(s.Unit, amount)
	if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(d.Seconds()))); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره زمان ناموفق بود."}) }
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }; return h.showLimitLock(c)
}

func (h *Handler) selectLimitUnit(c tele.Context, unit string) error {
	if unit != "m" && unit != "h" && unit != "d" { return c.Respond(&tele.CallbackResponse{Text:"واحد زمان معتبر نیست."}) }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در ذخیره تنظیمات."}) }
	repo := NewModerationRepository(db)
	if err := repo.setGroupSetting(ctx, limitDurationUnitKey, unit); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره واحد زمان ناموفق بود."}) }
	if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(normalizeLimitDuration(unit, 1).Seconds()))); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره زمان ناموفق بود."}) }
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }; return h.showLimitLock(c)
}

func (h *Handler) resetLimitDuration(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در ذخیره تنظیمات."}) }
	repo := NewModerationRepository(db)
	if err := repo.setGroupSetting(ctx, limitDurationUnitKey, "m"); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره زمان ناموفق بود."}) }
	if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(defaultLimitDuration.Seconds()))); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره زمان ناموفق بود."}) }
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }; return h.showLimitLock(c)
}

func (h *Handler) adjustLimitReport(c tele.Context, deltaSeconds int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در ذخیره تنظیمات."}) }
	repo := NewModerationRepository(db); s := readLimitLockSettings(ctx, repo)
	n := int(s.ReportEvery.Seconds()) + deltaSeconds
	if n < int(minimumLimitReport.Seconds()) { n = int(minimumLimitReport.Seconds()) }
	if n > int(maximumLimitReport.Seconds()) { n = int(maximumLimitReport.Seconds()) }
	if err := repo.setGroupSetting(ctx, limitReportEveryKey, strconv.Itoa(n)); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره بازه گزارش ناموفق بود."}) }
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }; return h.showLimitLock(c)
}

func clearLimitLockGroup(groupID int64) {
	prefix := fmt.Sprintf("%d:", groupID)
	limitLockRuntime.Lock()
	for key := range limitLockRuntime.users {
		if strings.HasPrefix(key, prefix) { delete(limitLockRuntime.users, key) }
	}
	limitLockRuntime.Unlock()
}

func isLimitLockMediaMessage(msg *tele.Message) bool {
	return msg != nil && (msg.Photo != nil || msg.Video != nil || msg.Animation != nil ||
		msg.Sticker != nil || msg.Document != nil || msg.Audio != nil || msg.Voice != nil ||
		msg.VideoNote != nil)
}

func limitLockUserKey(groupID, userID int64) string { return fmt.Sprintf("%d:%d", groupID, userID) }

func (h *Handler) enforceLimitLock(ctx context.Context, repo *ModerationRepository, c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || c.Chat() == nil || c.Sender() == nil { return false, nil }
	s := readLimitLockSettings(ctx, repo)
	if !s.Enabled { return false, nil }
	media := isLimitLockMediaMessage(msg)
	if s.Mode == "media" && !media { return false, nil }

	now := time.Now()
	key := limitLockUserKey(c.Chat().ID, c.Sender().ID)
	limitLockRuntime.Lock()
	for staleKey, stale := range limitLockRuntime.users {
		if !stale.ActiveUntil.IsZero() && !now.Before(stale.ActiveUntil) && len(stale.Events) == 0 {
			delete(limitLockRuntime.users, staleKey)
		}
	}
	state := limitLockRuntime.users[key]
	if !state.ActiveUntil.IsZero() && !now.Before(state.ActiveUntil) {
		state = limitLockRuntimeState{}
	}
	if !state.ActiveUntil.IsZero() && now.Before(state.ActiveUntil) {
		shouldReport := state.LastReportAt.IsZero() || now.Sub(state.LastReportAt) >= s.ReportEvery
		if shouldReport { state.LastReportAt = now }
		limitLockRuntime.users[key] = state
		limitLockRuntime.Unlock()
		if s.Mode == "all" || media {
			if err := c.Delete(); err != nil { h.log.Warn("delete message under limit lock", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err) }
		}
		if shouldReport { h.sendLimitLockNotice(c.Chat(), c.Sender(), s, time.Until(state.ActiveUntil)) }
		return true, nil
	}

	// Some media handlers pass through this enforcement point twice. Count a
	// Telegram message ID only once so one post can never consume two slots.
	if state.LastMessageID != msg.ID {
		cutoff := now.Add(-s.Duration)
		kept := state.Events[:0]
		for _, event := range state.Events { if !event.Before(cutoff) { kept = append(kept, event) } }
		state.Events = append(kept, now)
		state.LastMessageID = msg.ID
	}
	if len(state.Events) > s.Count {
		state.ActiveUntil = now.Add(s.Duration)
		state.LastReportAt = now
		chatCopy, userCopy := *c.Chat(), *c.Sender()
		state.Chat, state.User, state.Settings = &chatCopy, &userCopy, s
		limitLockRuntime.users[key] = state
		limitLockRuntime.Unlock()
		if err := c.Delete(); err != nil { h.log.Warn("delete message that exceeded limit", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err) }
		h.sendLimitLockNotice(c.Chat(), c.Sender(), s, s.Duration)
		return true, nil
	}
	limitLockRuntime.users[key] = state
	limitLockRuntime.Unlock()
	return false, nil
}

func (h *Handler) sendLimitLockNotice(chat *tele.Chat, user *tele.User, settings limitLockSettings, remaining time.Duration) {
	if chat == nil || user == nil { return }
	mode := "همه‌ی پیام‌ها"
	if settings.Mode == "media" { mode = "پیام‌های رسانه" }
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if user.Username != "" { name = "@"+user.Username }
	if name == "" { name = fmt.Sprintf("کاربر %d", user.ID) }
	amount, unit := limitDurationParts(settings.Duration, settings.Unit)
	body := fmt.Sprintf("🌨️ طوفان برفی؛ محدودیت پیام!\n\nکاربر «%s» از تعداد پیام‌های مجاز عبور کرد و تا پایان زمان محدودیت، امکان ارسال %s را ندارد.\n\n🚫 نوع محدودیت: %s\n📊 حد مجاز: %s پیام در هر %s %s\n⏳ زمان باقی‌مانده: %s\n\n🐺 WOLF SECURITY",
		html.EscapeString(name), map[bool]string{true:"رسانه",false:"پیام"}[settings.Mode=="media"], mode,
		persianDigits(strconv.Itoa(settings.Count)), persianDigits(strconv.Itoa(amount)), unit, formatLimitDuration(remaining))
	sent, err := h.bot.Send(chat, body)
	if err != nil { h.log.Warn("send limit lock notice", "group_id", chat.ID, "user_id", user.ID, "error", err); return }
	if sent != nil {
		go func(message *tele.Message) { time.Sleep(30*time.Second); if err := h.bot.Delete(message); err != nil { h.log.Debug("delete limit lock notice", "group_id", chat.ID, "message_id", message.ID, "error", err) } }(sent)
	}
}

type limitLockReport struct {
	chat      *tele.Chat
	user      *tele.User
	settings  limitLockSettings
	expiresAt time.Time
}

func (h *Handler) runLimitLockReporter(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			reports := make([]limitLockReport, 0)
			limitLockRuntime.Lock()
			for key, state := range limitLockRuntime.users {
				if !state.ActiveUntil.IsZero() {
					if !now.Before(state.ActiveUntil) {
						delete(limitLockRuntime.users, key)
						continue
					}
					if state.Chat != nil && state.User != nil && now.Sub(state.LastReportAt) >= state.Settings.ReportEvery {
						state.LastReportAt = now
						limitLockRuntime.users[key] = state
						reports = append(reports, limitLockReport{chat: state.Chat, user: state.User, settings: state.Settings, expiresAt: state.ActiveUntil})
					}
					continue
				}
				if len(state.Events) > 0 && now.Sub(state.Events[len(state.Events)-1]) > 48*time.Hour {
					delete(limitLockRuntime.users, key)
				}
			}
			limitLockRuntime.Unlock()
			for _, report := range reports {
				h.sendLimitLockNotice(report.chat, report.user, report.settings, time.Until(report.expiresAt))
			}
		}
	}
}
