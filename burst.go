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
	burstEnabledKey = "burst_message_enabled"
	burstModeKey = "burst_message_mode"
	burstCountKey = "burst_message_count"
	burstMuteMinutesKey = "burst_message_mute_minutes"
	defaultBurstCount = 7
	minimumBurstCount = 2
	maximumBurstCount = 100
	defaultBurstMuteMinutes = 5
	minimumBurstMuteMinutes = 1
	maximumBurstMuteMinutes = 60
	burstMessageInterval = 3 * time.Second
)

type burstWindow struct {
	Count      int
	Last       time.Time
	MessageIDs []int
	Triggered  bool
}

func formatBurstMuteDuration(minutes int) string {
	return fmt.Sprintf("%d دقیقه", minutes)
}

func burstNextCount(current int, last, now time.Time) int {
	if last.IsZero() || now.Before(last) || now.Sub(last) >= burstMessageInterval {
		return 1
	}
	return current + 1
}

func burstSettingsMarkup(enabled bool, mode string, count, muteMinutes int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggleLabel, toggleStyle := "قفل پیام مکرر: ✘", tele.ButtonStylePrimary
	if enabled {
		toggleLabel, toggleStyle = "قفل پیام مکرر: ✅", tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:burst:toggle", "")
	toggle.Style = toggleStyle
	rows := []tele.Row{m.Row(toggle)}
	if enabled {
		banLabel, muteLabel, tempLabel := "🚫 حالت پیام مکرر بن", "🔇 حالت پیام مکرر سکوت", "⏳ حالت پیام مکرر سکوت موقت"
		banStyle, muteStyle, tempStyle := tele.ButtonStylePrimary, tele.ButtonStylePrimary, tele.ButtonStylePrimary
		switch mode {
		case "ban":
			banLabel, banStyle = banLabel + " ✅", tele.ButtonStyleSuccess
		case "permanent_mute":
			muteLabel, muteStyle = muteLabel + " ✅", tele.ButtonStyleSuccess
		case "temporary_mute":
			tempLabel, tempStyle = tempLabel + " ✅", tele.ButtonStyleSuccess
		}
		ban := m.Data(banLabel, "ga:burst:mode:ban", "")
		ban.Style = banStyle
		mute := m.Data(muteLabel, "ga:burst:mode:permanent_mute", "")
		mute.Style = muteStyle
		temp := m.Data(tempLabel, "ga:burst:mode:temporary_mute", "")
		temp.Style = tempStyle
		rows = append(rows, m.Row(ban), m.Row(mute), m.Row(temp))
		if mode == "temporary_mute" {
			duration := m.Data(formatBurstMuteDuration(muteMinutes), "ga:burst:noop", "")
			duration.Style = tele.ButtonStylePrimary
			minus := m.Data("━", "ga:burst:duration:-", "")
			plus := m.Data("✚", "ga:burst:duration:+", "")
			rows = append(rows, m.Row(minus, duration, plus))
		}
		countHeading := m.Data(fmt.Sprintf("تعداد پیام‌های مکرر (%d)", count), "ga:burst:noop", "")
		countHeading.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(countHeading))
		countLabel := m.Data(strconv.Itoa(count)+" پیام", "ga:burst:noop", "")
		countLabel.Style = tele.ButtonStylePrimary
		decrease := m.Data("━", "ga:burst:count:-", "")
		increase := m.Data("✚", "ga:burst:count:+", "")
		rows = append(rows, m.Row(decrease, countLabel, increase))
	}
	back := m.Data("بازگشت ⤷", "ga:burst:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) burstSettings(ctx context.Context, groupID int64) (*ModerationRepository, bool, string, int, int, error) {
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return nil, false, "", 0, 0, err
	}
	repo := NewModerationRepository(db)
	enabled := advancedSettingOn(ctx, repo, burstEnabledKey)
	mode := advancedSetting(ctx, repo, burstModeKey, "ban")
	if mode != "ban" && mode != "permanent_mute" && mode != "temporary_mute" {
		mode = "ban"
	}
	count, err := strconv.Atoi(advancedSetting(ctx, repo, burstCountKey, strconv.Itoa(defaultBurstCount)))
	if err != nil || count < minimumBurstCount || count > maximumBurstCount {
		count = defaultBurstCount
	}
	muteMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, burstMuteMinutesKey, strconv.Itoa(defaultBurstMuteMinutes)))
	if err != nil || muteMinutes < minimumBurstMuteMinutes || muteMinutes > maximumBurstMuteMinutes {
		muteMinutes = defaultBurstMuteMinutes
	}
	return repo, enabled, mode, count, muteMinutes, nil
}

func editBurstSettings(c tele.Context, enabled bool, mode string, count, muteMinutes int) error {
	body := "❄️ <b>مدیریت پیام مکرر</b>\n\nبا فعال‌سازی این قابلیت، تعداد پیام‌های پشت‌سرهم اعضا کنترل می‌شود.\n\n• فاصله زمانی بررسی پیام‌ها: ۳ ثانیه\n• فاصله بین هر دو پیام باید کمتر از ۳ ثانیه باشد؛ در غیر این صورت شمارش از پیام جدید آغاز می‌شود.\n• با رسیدن تعداد پیام‌ها به حد تعیین‌شده، مجازات انتخابی اجرا خواهد شد."
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: burstSettingsMarkup(enabled, mode, count, muteMinutes)})
}

func (h *Handler) showBurstSettings(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	_, enabled, mode, count, muteMinutes, err := h.burstSettings(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات پیام مکرر."})
	}
	return editBurstSettings(c, enabled, mode, count, muteMinutes)
}

func (h *Handler) toggleBurstProtection(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."})
	}
	repo := NewModerationRepository(db)
	enabled := advancedSettingOn(ctx, repo, burstEnabledKey)
	value := "on"
	if enabled {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, burstEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات پیام مکرر ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	if enabled {
		return h.showAdvancedSettings(c)
	}
	return h.showBurstSettings(c)
}

func (h *Handler) setBurstMode(c tele.Context, mode string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, burstModeKey, mode); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات پیام مکرر ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showBurstSettings(c)
}

func (h *Handler) adjustBurstCount(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."})
	}
	repo := NewModerationRepository(db)
	enabled := advancedSettingOn(ctx, repo, burstEnabledKey)
	mode := advancedSetting(ctx, repo, burstModeKey, "ban")
	if mode != "ban" && mode != "permanent_mute" && mode != "temporary_mute" {
		mode = "ban"
	}
	muteMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, burstMuteMinutesKey, strconv.Itoa(defaultBurstMuteMinutes)))
	if err != nil || muteMinutes < minimumBurstMuteMinutes || muteMinutes > maximumBurstMuteMinutes {
		muteMinutes = defaultBurstMuteMinutes
	}
	count, err := strconv.Atoi(advancedSetting(ctx, repo, burstCountKey, strconv.Itoa(defaultBurstCount)))
	if err != nil || count < minimumBurstCount || count > maximumBurstCount {
		count = defaultBurstCount
	}
	count += delta
	if count < minimumBurstCount || count > maximumBurstCount {
		return c.Respond(&tele.CallbackResponse{Text: "تعداد پیام باید بین ۲ تا ۱۰۰ باشد.", ShowAlert: true})
	}
	if err := repo.setGroupSetting(ctx, burstCountKey, strconv.Itoa(count)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تعداد پیام ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return editBurstSettings(c, enabled, mode, count, muteMinutes)
}

func nextBurstMuteDuration(minutes, direction int) int {
	if minutes < minimumBurstMuteMinutes || minutes > maximumBurstMuteMinutes {
		minutes = defaultBurstMuteMinutes
	}
	if direction > 0 {
		if minutes < 10 { minutes++ } else { minutes += 5 }
	} else if direction < 0 {
		if minutes > 10 { minutes -= 5 } else { minutes-- }
	}
	if minutes < minimumBurstMuteMinutes { return minimumBurstMuteMinutes }
	if minutes > maximumBurstMuteMinutes { return maximumBurstMuteMinutes }
	return minutes
}

func (h *Handler) adjustBurstDuration(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."})
	}
	repo := NewModerationRepository(db)
	enabled := advancedSettingOn(ctx, repo, burstEnabledKey)
	mode := advancedSetting(ctx, repo, burstModeKey, "ban")
	if mode != "ban" && mode != "permanent_mute" && mode != "temporary_mute" {
		mode = "ban"
	}
	count, err := strconv.Atoi(advancedSetting(ctx, repo, burstCountKey, strconv.Itoa(defaultBurstCount)))
	if err != nil || count < minimumBurstCount || count > maximumBurstCount {
		count = defaultBurstCount
	}
	minutes, err := strconv.Atoi(advancedSetting(ctx, repo, burstMuteMinutesKey, strconv.Itoa(defaultBurstMuteMinutes)))
	if err != nil || minutes < minimumBurstMuteMinutes || minutes > maximumBurstMuteMinutes {
		minutes = defaultBurstMuteMinutes
	}
	minutes = nextBurstMuteDuration(minutes, delta)
	if err := repo.setGroupSetting(ctx, burstMuteMinutesKey, strconv.Itoa(minutes)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره مدت سکوت ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return editBurstSettings(c, enabled, mode, count, minutes)
}

func (h *Handler) nextBurstWindow(groupID, userID int64, messageID, threshold int, now time.Time) (int, bool) {
	key := fmt.Sprintf("%d:%d", groupID, userID)
	h.burstMu.Lock()
	defer h.burstMu.Unlock()
	if h.burstWindows == nil {
		h.burstWindows = make(map[string]burstWindow)
	}
	for staleKey, window := range h.burstWindows {
		if now.Sub(window.Last) > 10*time.Minute {
			delete(h.burstWindows, staleKey)
		}
	}
	window := h.burstWindows[key]
	if window.Last.IsZero() || now.Before(window.Last) || now.Sub(window.Last) >= burstMessageInterval {
		window = burstWindow{}
	}
	window.Count++
	window.Last = now
	window.MessageIDs = append(window.MessageIDs, messageID)
	trigger := window.Count >= threshold && !window.Triggered
	if trigger {
		window.Triggered = true
	}
	h.burstWindows[key] = window
	return window.Count, trigger
}

// waitForBurstWindowQuiet waits until no more messages arrive within the
// configured three-second burst interval, then atomically takes every ID.
func (h *Handler) waitForBurstWindowQuiet(groupID, userID int64) []int {
	key := fmt.Sprintf("%d:%d", groupID, userID)
	for {
		h.burstMu.Lock()
		window, ok := h.burstWindows[key]
		if !ok {
			h.burstMu.Unlock()
			return nil
		}
		remaining := burstMessageInterval - time.Since(window.Last)
		if remaining <= 0 {
			ids := append([]int(nil), window.MessageIDs...)
			delete(h.burstWindows, key)
			h.burstMu.Unlock()
			return ids
		}
		h.burstMu.Unlock()
		time.Sleep(remaining + time.Millisecond)
	}
}

func (h *Handler) enforceBurstProtection(c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	repo, enabled, mode, threshold, muteMinutes, err := h.burstSettings(ctx, c.Chat().ID)
	if err != nil || !enabled {
		cancel()
		return false, nil
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		cancel()
		return false, nil
	}
	if owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID); ownerErr == nil && owner.TelegramID == c.Sender().ID {
		cancel()
		return false, nil
	}
	telegramMember, memberErr := h.bot.ChatMemberOf(c.Chat(), c.Sender())
	if memberErr != nil || telegramMember == nil || telegramMember.Role == tele.Creator || telegramMember.Role == tele.Administrator {
		cancel()
		return false, nil
	}
	var exemptCount int
	query := "SELECT (SELECT COUNT(*) FROM admins WHERE telegram_id=?) + " +
		"(SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix>UNIX_TIMESTAMP())) + " +
		"(SELECT COUNT(*) FROM exempt_members WHERE telegram_id=?)"
	if err := repo.db.QueryRowContext(ctx, query, c.Sender().ID, c.Sender().ID, c.Sender().ID).Scan(&exemptCount); err != nil || exemptCount > 0 {
		cancel()
		return false, nil
	}
	_, shouldModerate := h.nextBurstWindow(c.Chat().ID, c.Sender().ID, msg.ID, threshold, time.Now())
	cancel()
	if !shouldModerate {
		return false, nil
	}

	// Do not block the Telegram update handler while waiting for the burst to
	// become quiet. Blocking here prevents later updates from being counted on
	// sequential pollers and makes long bursts appear as separate windows.
	chatCopy := *c.Chat()
	target := Member{
		TelegramID: c.Sender().ID,
		Username: c.Sender().Username,
		Name: strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName),
	}
	go h.finishBurstModeration(&chatCopy, target, mode, muteMinutes)
	return false, nil
}

func (h *Handler) finishBurstModeration(chat *tele.Chat, target Member, mode string, muteMinutes int) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, chat.ID)
	if err != nil {
		h.log.Warn("open group database for burst moderation", "group_id", chat.ID, "error", err)
		return
	}
	repo := NewModerationRepository(db)
	var actionErr error
	switch mode {
	case "ban":
		_, actionErr = h.applyBan(ctx, chat.ID, repo, 0, "automatic", target, 0)
	case "permanent_mute":
		_, actionErr = h.applyMute(ctx, chat.ID, repo, 0, "automatic", target, 0)
	case "temporary_mute":
		_, actionErr = h.applyMute(ctx, chat.ID, repo, 0, "automatic", target, int64(muteMinutes))
	default:
		return
	}
	if actionErr != nil {
		h.log.Warn("automatic burst moderation failed", "group_id", chat.ID, "user_id", target.TelegramID, "mode", mode, "error", actionErr)
		return
	}
	// Apply the selected punishment immediately after the threshold is reached.
	// Keep collecting the burst until it becomes quiet, then delete every message.
	burstMessageIDs := h.waitForBurstWindowQuiet(chat.ID, target.TelegramID)
	for _, messageID := range burstMessageIDs {
		message := &tele.Message{ID: messageID, Chat: chat}
		if deleteErr := h.bot.Delete(message); deleteErr != nil {
			h.log.Warn("delete burst message failed", "group_id", chat.ID, "user_id", target.TelegramID, "message_id", messageID, "error", deleteErr)
		}
	}
	name := memberDisplay(target)
	var notice string
	switch mode {
	case "ban":
		notice = fmt.Sprintf("❄️ سرمای زمستان؛ پایان حضور!\n\nکاربر «%s» به دلیل ارسال پیام‌های مکرر و پشت‌سرهم، از گروه اخراج و مسدود شد.\n\n🔒 مجازات: بن\n\n🐺 WOLF SECURITY", name)
	case "permanent_mute":
		notice = fmt.Sprintf("🥶 سرمای زمستان؛ سکوت!\n\nکاربر «%s» به دلیل ارسال پیام‌های مکرر، از ارسال پیام در گروه محروم شد.\n\n🔇 مجازات: سکوت\n\n🐺 WOLF SECURITY", name)
	case "temporary_mute":
		notice = fmt.Sprintf("🌨️ طوفان برفی؛ سکوت موقت!\n\nکاربر «%s» به دلیل ارسال پیام‌های مکرر، موقتاً از ارسال پیام محروم شد.\n\n🔇 مجازات: سکوت موقت\n⏳ مدت محرومیت: %s\n\n🐺 WOLF SECURITY", name, formatWarningMuteDuration(muteMinutes))
	}
	sent, sendErr := h.bot.Send(chat, notice)
	if sendErr == nil && sent != nil {
		go func(message *tele.Message) {
			time.Sleep(30 * time.Second)
			if err := h.bot.Delete(message); err != nil {
				h.log.Debug("delete burst moderation notice", "group_id", chat.ID, "message_id", message.ID, "error", err)
			}
		}(sent)
	} else if sendErr != nil {
		h.log.Warn("send burst moderation notice", "group_id", chat.ID, "user_id", target.TelegramID, "error", sendErr)
	}
}
