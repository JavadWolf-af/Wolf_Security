package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	advancedMediaInfo = "• با فعال کردن این قابلیت\n\n⋆ رسانه‌ها پس از زمان مشخص حذف می‌شوند.\n⋆ این قابلیت مانع فیلتر شدن گروه می‌شود."
	temporaryMediaEnabledKey = "temporary_media_enabled"
	temporaryMediaAllKey = "temporary_media_all_nontext"
	temporaryMediaMinutesKey = "temporary_media_minutes"
	temporaryMediaUserModeKey = "temporary_media_user_mode"
	warningCountSettingKey = "warning_count"
)

var temporaryMediaTypes = []struct{ Key, Label string }{
	{"gif", "گیف"}, {"sticker", "استیکر"}, {"video", "فیلم"},
	{"photo", "عکس"}, {"file", "فایل"}, {"audio", "آهنگ"},
}

func (h *Handler) authorizeAdvancedSettings(ctx context.Context, groupID, userID int64) error {
	if isSuperOwnerID(userID, h.cfg.SuperOwnerID) {
		return nil
	}
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err == nil && owner.Active && owner.TelegramID == userID {
		return nil
	}
	return errors.New("advanced settings are restricted to the group owner and bot creator")
}

func advancedSetting(ctx context.Context, repo *ModerationRepository, key, fallback string) string {
	value, err := repo.groupSetting(ctx, key)
	if err != nil || strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func advancedSettingOn(ctx context.Context, repo *ModerationRepository, key string) bool {
	return strings.EqualFold(advancedSetting(ctx, repo, key, "off"), "on")
}

func (h *Handler) showAdvancedSettings(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "تنظیمات پیشرفته فقط برای مالک گروه و سازنده ربات است."})
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "آماده‌سازی تنظیمات گروه ناموفق بود."}) }
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	var lines []string
	if advancedSettingOn(ctx, repo, burstEnabledKey) {
		lines = append(lines, "├ پیام رگباری : فعال")
	}
	if advancedSettingOn(ctx, repo, limitEnabledKey) {
		lines = append(lines, "├ قفل لیمیت : فعال")
	}
	if enabled, e := groupGreetingEnabled(ctx, repo, "welcome_enabled"); e == nil && enabled {
		lines = append(lines, "├ خوش‌آمدگویی : فعال")
	}
	if advancedSettingOn(ctx, repo, strictEnabledKey) {
		lines = append(lines, "├ قفل سخت‌گیرانه : فعال")
	}
	if advancedSettingOn(ctx, repo, autoLockEnabledKey) {
		lines = append(lines, "├ قفل خودکار : فعاله")
	}
	if advancedSettingOn(ctx, repo, groupCleanupEnabledKey) {
		lines = append(lines, "├ پاکسازی خودکار گروه : فعال")
	}
	if advancedSettingOn(ctx, repo, "anti_tabchi_enabled") {
		lines = append(lines, "├ ضد تبچی : فعال")
	}
	if advancedSettingOn(ctx, repo, temporaryMediaEnabledKey) {
		lines = append(lines, "├ رسانه موقت : فعال")
	}
	if advancedSettingOn(ctx, repo, identityGroupEnabledKey) {
		lines = append(lines, "├ تأیید هویت کاربران گروه : فعال")
	}
	if advancedSettingOn(ctx, repo, identityIncomingEnabledKey) {
		lines = append(lines, "├ تأیید هویت کاربران ورودی : فعال")
	}
	if advancedSettingOn(ctx, repo, antiTreasonEnabledKey) {
		lines = append(lines, "├ ضد خیانت : فعال")
	}
	if advancedSettingOn(ctx, repo, groupMandatoryEnabledKey) {
		lines = append(lines, "├ عضویت اجباری : فعال")
	}
	if advancedSettingOn(ctx, repo, forceAddEnabledKey) {
		lines = append(lines, "├ ادد اجباری : فعال")
	}
	body := "〽️ <b>تنظیمات پیشرفته :</b>"
	if len(lines) > 0 {
		body += "\n" + strings.Join(lines, "\n")
	}
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: advancedSettingsMarkup(ctx, repo)})
}

func advancedSettingsMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	media := m.Data("🕒 رسانه موقت", "ga:info", "")
	media.Style = tele.ButtonStylePrimary
	identity := m.Data("🔎 تأیید هویت", "ga:id:open", "")
	identity.Style = tele.ButtonStylePrimary
	treason := m.Data("🛡️ ضد خیانت", "ga:treason:open", "")
	treason.Style = tele.ButtonStylePrimary
	mandatory := m.Data("📮 عضویت اجباری", "ga:membership:open", "")
	mandatory.Style = tele.ButtonStylePrimary
	forceAdd := m.Data("👥 ادد اجباری", "ga:forceadd:open", "")
	forceAdd.Style = tele.ButtonStylePrimary
	welcome := m.Data("👋 خوش‌آمدگویی", "ga:welcome:open", "")
	welcome.Style = tele.ButtonStylePrimary
	warnings := m.Data("⚠️ تنظیم اخطار", "ga:warnings:open", "")
	warnings.Style = tele.ButtonStylePrimary

	antiTabchi := m.Data("📚 ضد تبچی", "ga:anti-tabchi:open", "")
	strict := m.Data("✂️ سختگیرانه", "ga:strict:intro", "")
	burst := m.Data("🖊️ پیام رگباری", "ga:burst:open", "")
	autoLock := m.Data("🔒 قفل خودکار", "ga:auto:open", "")
	groupPermissions := m.Data("⚙️ اختیارات گروه", "ga:permissions:open", "")
	limitLock := m.Data("♻️ قفل لیمیت", "ga:limit:open", "")
	featureLock := m.Data("🔒 قفل امکانات", "ga:placeholder:feature-lock", "")
	groupCleanup := m.Data("🧹 پاکسازی گروه", "ga:cleanup:open", "")
	antiTabchi.Style = tele.ButtonStylePrimary
	strict.Style = tele.ButtonStylePrimary
	burst.Style = tele.ButtonStylePrimary
	autoLock.Style = tele.ButtonStylePrimary
	groupPermissions.Style = tele.ButtonStylePrimary
	limitLock.Style = tele.ButtonStylePrimary
	featureLock.Style = tele.ButtonStylePrimary
	groupCleanup.Style = tele.ButtonStylePrimary
	back := m.Data("◀ بازگشت", "ga:back", "")
	back.Style = tele.ButtonStyleDanger
	next := m.Data("صفحه بعد ▶", "ga:advanced:page:2", "")
	next.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(media), m.Row(identity, treason), m.Row(mandatory, forceAdd), m.Row(welcome, warnings),
		m.Row(antiTabchi, strict), m.Row(burst, autoLock), m.Row(groupPermissions, limitLock),
		m.Row(featureLock, groupCleanup), m.Row(back, next))
	return m
}

func advancedSettingsSecondPageMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	goodbye := m.Data("👋 خداحافظی", "ga:goodbye:open", "")
	textLimit := m.Data("🔠 قفل طول متن (کاراکتر)", "ga:text-length:open", "")
	duplicate := m.Data("🔁 پیام تکراری", "ga:placeholder:duplicate", "")
	violationReport := m.Data("🚨 گزارش تخلف", "ga:violation-report:open", "")
	eventChannel := m.Data("🔎 کانال رویداد", "ga:placeholder:event-channel", "")
	channelMessage := m.Data("📣 پیام کانال", "ga:placeholder:channel-message", "")
	goodbye.Style = tele.ButtonStylePrimary
	textLimit.Style = tele.ButtonStylePrimary
	duplicate.Style = tele.ButtonStylePrimary
	violationReport.Style = tele.ButtonStylePrimary
	eventChannel.Style = tele.ButtonStylePrimary
	channelMessage.Style = tele.ButtonStylePrimary
	back := m.Data("◀ بازگشت", "ga:advanced:page:1", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(goodbye), m.Row(textLimit), m.Row(duplicate, violationReport), m.Row(eventChannel), m.Row(channelMessage), m.Row(back))
	return m
}

const (
	defaultWarningCount = 3
	warningModeSettingKey = "warning_mode"
	warningTemporaryMuteMinutesSettingKey = "warning_temporary_mute_minutes"
	defaultWarningTemporaryMuteMinutes = 180
	maxWarningTemporaryMuteMinutes = 43200
	warningMuteAfterEachEnabledKey = "warning_mute_after_each_enabled"
	warningMuteAfterEachMinutesKey = "warning_mute_after_each_minutes"
	defaultWarningMuteAfterEachMinutes = 30
	maxWarningMuteAfterEachMinutes = 43200
)

func formatWarningMuteDuration(minutes int) string {
	if minutes < 1 {
		minutes = defaultWarningTemporaryMuteMinutes
	}
	hours, remainder := minutes/60, minutes%60
	if hours > 0 && remainder > 0 {
		return fmt.Sprintf("%s ساعت و %s دقیقه", persianDigits(strconv.Itoa(hours)), persianDigits(strconv.Itoa(remainder)))
	}
	if hours > 0 {
		return fmt.Sprintf("%s ساعت", persianDigits(strconv.Itoa(hours)))
	}
	return fmt.Sprintf("%s دقیقه", persianDigits(strconv.Itoa(minutes)))
}

func warningSettingsMarkup(count int, mode string, temporaryMuteMinutes int, muteAfterEach bool, muteAfterEachMinutes int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	countButton := m.Data(fmt.Sprintf("تعداد اخطار: %s", persianDigits(strconv.Itoa(count))), "ga:warnings:count:noop", "")
	countButton.Style = tele.ButtonStylePrimary
	increase := m.Data("➕", "ga:warnings:count:1", "")
	decrease := m.Data("➖", "ga:warnings:count:-1", "")

	kickLabel, permanentMuteLabel, temporaryMuteLabel := "🚪 حالت اخراج", "🔇 حالت سکوت دائم", "⏳ حالت سکوت موقت"
	kickStyle, permanentMuteStyle, temporaryMuteStyle := tele.ButtonStylePrimary, tele.ButtonStylePrimary, tele.ButtonStylePrimary
	switch mode {
	case "kick":
		kickLabel, kickStyle = "✓ "+kickLabel, tele.ButtonStyleSuccess
	case "permanent_mute":
		permanentMuteLabel, permanentMuteStyle = "✓ "+permanentMuteLabel, tele.ButtonStyleSuccess
	case "temporary_mute":
		temporaryMuteLabel, temporaryMuteStyle = "✓ "+temporaryMuteLabel, tele.ButtonStyleSuccess
	}
	kick := m.Data(kickLabel, "ga:warnings:mode:kick", "")
	kick.Style = kickStyle
	permanentMute := m.Data(permanentMuteLabel, "ga:warnings:mode:permanent_mute", "")
	permanentMute.Style = permanentMuteStyle
	temporaryMute := m.Data(temporaryMuteLabel, "ga:warnings:mode:temporary_mute", "")
	temporaryMute.Style = temporaryMuteStyle
	back := m.Data("◀ بازگشت", "ga:warnings:back", "")
	back.Style = tele.ButtonStyleDanger

	rows := []tele.Row{m.Row(countButton), m.Row(increase, decrease), m.Row(kick), m.Row(permanentMute), m.Row(temporaryMute)}
	if mode == "temporary_mute" {
		duration := m.Data("⏱ مدت سکوت: "+formatWarningMuteDuration(temporaryMuteMinutes), "ga:warnings:mute-time:noop", "")
		duration.Style = tele.ButtonStylePrimary
		minusHour := m.Data("<<", "ga:warnings:mute-time:-60", "")
		minusTen := m.Data("<", "ga:warnings:mute-time:-10", "")
		plusTen := m.Data(">", "ga:warnings:mute-time:10", "")
		plusHour := m.Data(">>", "ga:warnings:mute-time:60", "")
		rows = append(rows, m.Row(duration), m.Row(minusHour, minusTen, plusTen, plusHour))
	}
	muteAfterEachLabel := "سکوت بعد از هر اخطار"
	muteAfterEachStyle := tele.ButtonStylePrimary
	if muteAfterEach {
		muteAfterEachLabel = "✓ سکوت بعد از هر اخطار"
		muteAfterEachStyle = tele.ButtonStyleSuccess
	}
	muteAfterEachButton := m.Data(muteAfterEachLabel, "ga:warnings:mute-after-each:toggle", "")
	muteAfterEachButton.Style = muteAfterEachStyle
	rows = append(rows, m.Row(muteAfterEachButton))
	if muteAfterEach {
		duration := m.Data("⏱ مدت سکوت بعد از اخطار: "+formatWarningMuteDuration(muteAfterEachMinutes), "ga:warnings:mute-after-each:time:noop", "")
		duration.Style = tele.ButtonStylePrimary
		minusThirty := m.Data("<<", "ga:warnings:mute-after-each:time:-30", "")
		minusFive := m.Data("<", "ga:warnings:mute-after-each:time:-5", "")
		plusFive := m.Data(">", "ga:warnings:mute-after-each:time:5", "")
		plusThirty := m.Data(">>", "ga:warnings:mute-after-each:time:30", "")
		rows = append(rows, m.Row(duration), m.Row(minusThirty, minusFive, plusFive, plusThirty))
	}
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) showWarningSettings(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	count, err := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
	if err != nil || count < 1 {
		count = defaultWarningCount
	}
	mode := advancedSetting(ctx, repo, warningModeSettingKey, "")
	muteMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
	if err != nil || muteMinutes < 1 || muteMinutes > maxWarningTemporaryMuteMinutes {
		muteMinutes = defaultWarningTemporaryMuteMinutes
	}
	muteAfterEach := advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey)
	muteAfterEachMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
	if err != nil || muteAfterEachMinutes < 1 || muteAfterEachMinutes > maxWarningMuteAfterEachMinutes {
		muteAfterEachMinutes = defaultWarningMuteAfterEachMinutes
	}
	body := "⚠️ <b>تنظیم اخطار</b>\n\nدر این بخش شما قادر هستید تعداد اخطار و حالت اخطار را تنظیم کنید."
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: warningSettingsMarkup(count, mode, muteMinutes, muteAfterEach, muteAfterEachMinutes)})
}

func (h *Handler) adjustWarningTemporaryMuteTime(c tele.Context, delta int) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	minutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
	if err != nil || minutes < 1 {
		minutes = defaultWarningTemporaryMuteMinutes
	}
	minutes += delta
	if minutes < 1 {
		return c.Respond(&tele.CallbackResponse{Text: "مدت سکوت نمی‌تواند کمتر از یک دقیقه باشد.", ShowAlert: true})
	}
	if minutes > maxWarningTemporaryMuteMinutes {
		minutes = maxWarningTemporaryMuteMinutes
	}
	if err := repo.setGroupSetting(ctx, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(minutes)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) toggleWarningMuteAfterEach(c tele.Context) error {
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
	active := advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey)
	value := "on"
	alert := "سکوت بعد از هر اخطار فعال شد. از این پس کاربر بعد از دریافت هر اخطار به طور موقت سکوت هم می‌شود. این اقدام به کاهش تنش در گروه کمک می‌کند."
	if active {
		value = "off"
		alert = "سکوت بعد از هر اخطار غیرفعال شد."
	}
	if err := repo.setGroupSetting(ctx, warningMuteAfterEachEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) adjustWarningMuteAfterEachTime(c tele.Context, delta int) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	minutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
	if err != nil || minutes < 1 {
		minutes = defaultWarningMuteAfterEachMinutes
	}
	minutes += delta
	if minutes < 1 {
		return c.Respond(&tele.CallbackResponse{Text: "مدت سکوت نمی‌تواند کمتر از یک دقیقه باشد.", ShowAlert: true})
	}
	if minutes > maxWarningMuteAfterEachMinutes {
		minutes = maxWarningMuteAfterEachMinutes
	}
	if err := repo.setGroupSetting(ctx, warningMuteAfterEachMinutesKey, strconv.Itoa(minutes)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) adjustWarningCount(c tele.Context, delta int) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	count, err := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
	if err != nil || count < 1 {
		count = defaultWarningCount
	}
	if delta < 0 && count == 1 {
		return c.Respond(&tele.CallbackResponse{Text: "تعداد اخطار نمی‌تواند کمتر از ۱ باشد.", ShowAlert: true})
	}
	if delta > 0 && count < int(^uint(0)>>1) {
		count++
	} else if delta < 0 {
		count--
	}
	if err := repo.setGroupSetting(ctx, warningCountSettingKey, strconv.Itoa(count)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) showTemporaryMediaInfo(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	active := advancedSettingOn(ctx, NewModerationRepository(db), temporaryMediaEnabledKey)
	label := "✖ رسانه موقت"
	if active {
		label = "✓ رسانه موقت"
	}
	return c.Edit(advancedMediaInfo, &tele.SendOptions{ReplyMarkup: temporaryMediaInfoMarkup(label, active)})
}

func temporaryMediaInfoMarkup(label string, active bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data(label, "ga:toggle", "")
	if active {
		toggle.Style = tele.ButtonStyleSuccess
	} else {
		toggle.Style = tele.ButtonStylePrimary
	}
	back := m.Data("◀ بازگشت", "ga:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func (h *Handler) toggleTemporaryMedia(c tele.Context) error {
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
	active := advancedSettingOn(ctx, repo, temporaryMediaEnabledKey)
	value := "on"
	if active {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, temporaryMediaEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."})
	}
	if value == "on" {
		if err := c.Respond(&tele.CallbackResponse{Text: "رسانه موقت فعال شد."}); err != nil {
			return err
		}
		return h.showTemporaryMediaPanel(c)
	}
	if err := c.Respond(&tele.CallbackResponse{Text: "رسانه موقت غیرفعال شد."}); err != nil {
		return err
	}
	return h.showTemporaryMediaInfo(c)
}

func (h *Handler) showTemporaryMediaPanel(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	return c.Edit(advancedMediaInfo, &tele.SendOptions{ReplyMarkup: temporaryMediaPanelMarkup(ctx, repo)})
}

func temporaryMediaPanelMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 7)
	active := advancedSettingOn(ctx, repo, temporaryMediaEnabledKey)
	toggleLabel := "✖ رسانه موقت"
	toggleStyle := tele.ButtonStylePrimary
	if active {
		toggleLabel = "✓ رسانه موقت"
		toggleStyle = tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:toggle", "")
	toggle.Style = toggleStyle
	rows = append(rows, m.Row(toggle))

	all := advancedSettingOn(ctx, repo, temporaryMediaAllKey)
	allLabel := "هر نوع پیام غیر متنی"
	if all {
		allLabel = "✓ هر نوع پیام غیر متنی"
	}
	allButton := m.Data(allLabel, "ga:all", "")
	if all { allButton.Style = tele.ButtonStyleSuccess } else { allButton.Style = tele.ButtonStylePrimary }
	rows = append(rows, m.Row(allButton))

	typeRow := make([]tele.Btn, 0, 2)
	for _, item := range temporaryMediaTypes {
		on := all || advancedSettingOn(ctx, repo, "temporary_media_"+item.Key)
		button := m.Data(item.Label, "ga:type:"+item.Key, "")
		if on { button.Style = tele.ButtonStyleSuccess } else { button.Style = tele.ButtonStylePrimary }
		typeRow = append(typeRow, button)
		if len(typeRow) == 2 {
			rows = append(rows, m.Row(typeRow...))
			typeRow = make([]tele.Btn, 0, 2)
		}
	}
	if len(typeRow) > 0 {
		rows = append(rows, m.Row(typeRow...))
	}

	minutes, _ := strconv.Atoi(advancedSetting(ctx, repo, temporaryMediaMinutesKey, "20"))
	if minutes < 1 { minutes = 1 }
	timeButton := m.Data(fmt.Sprintf("زمان حذف رسانه: %d دقیقه", minutes), "ga:noop", "")
	timeButton.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(timeButton))
	minusFive := m.Data("<<", "ga:time:-5", "")
	minusOne := m.Data("<", "ga:time:-1", "")
	plusOne := m.Data(">", "ga:time:1", "")
	plusFive := m.Data(">>", "ga:time:5", "")
	for _, b := range []tele.Btn{minusFive, minusOne, plusOne, plusFive} { b.Style = tele.ButtonStylePrimary }
	rows = append(rows, m.Row(minusFive, minusOne, plusOne, plusFive))

	mode := advancedSetting(ctx, repo, temporaryMediaUserModeKey, "ordinary")
	userLabel := "نوع کاربر : بدون مقام"
	if mode == "all" { userLabel = "نوع کاربر : تمام اعضا" }
	userButton := m.Data(userLabel, "ga:user:toggle", "")
	userButton.Style = tele.ButtonStyleSuccess
	rows = append(rows, m.Row(userButton))
	back := m.Data("◀ بازگشت", "ga:info", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) updateTemporaryMediaSetting(c tele.Context, key, value string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."}) }
	if err := NewModerationRepository(db).setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."})
	}
	return h.showTemporaryMediaPanel(c)
}

func (h *Handler) adjustTemporaryMediaTime(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات."}) }
	repo := NewModerationRepository(db)
	minutes, _ := strconv.Atoi(advancedSetting(ctx, repo, temporaryMediaMinutesKey, "20"))
	minutes += delta
	if minutes < 1 { minutes = 1 }
	if minutes > 1440 { minutes = 1440 }
	if err := repo.setGroupSetting(ctx, temporaryMediaMinutesKey, strconv.Itoa(minutes)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره زمان ناموفق بود."})
	}
	return h.showTemporaryMediaPanel(c)
}

func (h *Handler) toggleWelcomeAutoDelete(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	value := "on"
	if advancedSettingOn(ctx, repo, welcomeAutoDeleteEnabledKey) {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, welcomeAutoDeleteEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showNormalWelcomePanel(c)
}

func (h *Handler) adjustWelcomeAutoDeleteTime(c tele.Context, delta int) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	seconds := welcomeAutoDeleteSeconds(ctx, repo) + delta
	if seconds < minimumWelcomeAutoDeleteSeconds {
		return c.Respond(&tele.CallbackResponse{
			Text:      "حداقل زمان حذف خودکار خوش‌آمدگویی ۱۰ ثانیه است.",
			ShowAlert: true,
		})
	}
	if seconds > 5999 {
		seconds = 5999
	}
	if err := repo.setGroupSetting(ctx, welcomeAutoDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showNormalWelcomePanel(c)
}

const managerRestrictionEnabledKey = "manager_restrictions_enabled"

type managerRestrictionOption struct {
	Key   string
	Label string
}

var managerRestrictionOptions = []managerRestrictionOption{
	{Key: "ban", Label: "بن"},
	{Key: "mute", Label: "سکوت"},
	{Key: "warning", Label: "اخطار"},
	{Key: "settings", Label: "تنظیمات"},
	{Key: "cleanup", Label: "پاکسازی"},
	{Key: "exemption", Label: "معافیت"},
	{Key: "pin", Label: "سنجاق"},
	{Key: "bot_link", Label: "لینک ربات"},
	{Key: "change_bot_link", Label: "تغییر لینک ربات"},
	{Key: "fun_commands", Label: "دستورات سرگرمی"},
	{Key: "echo", Label: "دستور بگو (Echo)"},
	{Key: "special_member", Label: "افزودن عضو ویژه"},
}

func managerRestrictionSettingKey(option string) string {
	return "manager_restriction_" + option
}

func (h *Handler) managerRestrictionRepository(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, nil, nil, errors.New("اطلاعات گروه یا کاربر در دسترس نیست.")
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, nil, nil, errors.New("دسترسی ندارید.")
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			cancel()
			return nil, nil, nil, errors.New("آماده‌سازی تنظیمات گروه ناموفق بود.")
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, nil, nil, errors.New("خطا در دریافت تنظیمات گروه.")
	}
	return ctx, cancel, NewModerationRepository(db), nil
}

func managerRestrictionsMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	masterEnabled := advancedSettingOn(ctx, repo, managerRestrictionEnabledKey)
	masterLabel := "محدودیت مدیران : ✘"
	if masterEnabled {
		masterLabel = "محدودیت مدیران : ✅"
	}
	master := m.Data(masterLabel, "ga:feature-lock:master", "")
	master.Style = tele.ButtonStylePrimary
	back := m.Data("🔙 بازگشت", "ga:feature-lock:back", "")
	back.Style = tele.ButtonStyleDanger
	if !masterEnabled {
		m.Inline(m.Row(master), m.Row(back))
		return m
	}

	rows := make([]tele.Row, 0, len(managerRestrictionOptions)+2)
	rows = append(rows, m.Row(master))
	for _, option := range managerRestrictionOptions {
		label := "دسترسی به " + option.Label + " : ✘"
		if advancedSettingOn(ctx, repo, managerRestrictionSettingKey(option.Key)) {
			label = "دسترسی به " + option.Label + " : ✅"
		}
		button := m.Data(label, "ga:feature-lock:toggle:"+option.Key, "")
		button.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(button))
	}
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) showManagerRestrictions(c tele.Context) error {
	ctx, cancel, repo, err := h.managerRestrictionRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	body := "• در این بخش می‌توانید محدودیت مدیران را تنظیم نمایید\n\n• این محدودیت‌ها بر روی مالک ربات اعمال نمی‌شود!"
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: managerRestrictionsMarkup(ctx, repo)})
}

func (h *Handler) toggleManagerRestrictionMaster(c tele.Context) error {
	ctx, cancel, repo, err := h.managerRestrictionRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	value := "on"
	if advancedSettingOn(ctx, repo, managerRestrictionEnabledKey) {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, managerRestrictionEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود.", ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showManagerRestrictions(c)
}

func (h *Handler) toggleManagerRestrictionOption(c tele.Context, optionKey string) error {
	var option *managerRestrictionOption
	for i := range managerRestrictionOptions {
		if managerRestrictionOptions[i].Key == optionKey {
			option = &managerRestrictionOptions[i]
			break
		}
	}
	if option == nil {
		return c.Respond(&tele.CallbackResponse{Text: "گزینه انتخاب‌شده معتبر نیست.", ShowAlert: true})
	}
	ctx, cancel, repo, err := h.managerRestrictionRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	if !advancedSettingOn(ctx, repo, managerRestrictionEnabledKey) {
		return c.Respond(&tele.CallbackResponse{Text: "ابتدا محدودیت مدیران را فعال کنید.", ShowAlert: true})
	}
	key := managerRestrictionSettingKey(option.Key)
	enabled := !advancedSettingOn(ctx, repo, key)
	value := "off"
	status := "غیرفعال"
	permission := "می‌توانند"
	if enabled {
		value = "on"
		status = "فعال"
		permission = "نمی‌توانند"
	}
	if err := repo.setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود.", ShowAlert: true})
	}
	alert := fmt.Sprintf("• محدودیت مدیران در بخش %s %s شد\n\n──────── ✦ ────────\n\n📁 از این پس مدیران %s از دستورات %s استفاده کنند!", option.Label, status, permission, option.Label)
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
		return err
	}
	return h.showManagerRestrictions(c)
}

func (h *Handler) handleAdvancedCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	switch {
	case data == "ga:advanced:page:2":
		if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
		return c.Edit("〽️ <b>تنظیمات پیشرفته بخش دوم:</b>", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: advancedSettingsSecondPageMarkup()})
	case data == "ga:advanced:page:1":
		return h.showAdvancedSettings(c)
	case data == "ga:anti-tabchi:open":
		return h.showAntiTabchi(c)
	case data == "ga:strict:intro":
		return h.showStrictEntry(c)
	case strings.HasPrefix(data, "ga:strict:"):
		return h.handleStrictCallback(c, data)
	case strings.HasPrefix(data, "ga:anti-tabchi:"):
		return h.handleAntiTabchiCallback(c, data)
	case strings.HasPrefix(data, "ga:cleanup:"):
		return h.handleGroupCleanupCallback(c, data)
	case strings.HasPrefix(data, "ga:auto:"):
		return h.handleAutoLockCallback(c, data)
	case data == "ga:limit:open":
		return h.showLimitLock(c)
	case data == "ga:limit:toggle":
		return h.toggleLimitLock(c)
	case data == "ga:limit:noop":
		return c.Respond()
	case data == "ga:limit:back":
		return h.showAdvancedSettings(c)
	case strings.HasPrefix(data, "ga:limit:count:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:limit:count:"))
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "مقدار تعداد معتبر نیست."}) }
		return h.adjustLimitCount(c, delta)
	case strings.HasPrefix(data, "ga:limit:time:"):
		action := strings.TrimPrefix(data, "ga:limit:time:")
		if action == "reset" { return h.resetLimitDuration(c) }
		delta, err := strconv.Atoi(action)
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان معتبر نیست."}) }
		return h.adjustLimitDuration(c, delta)
	case strings.HasPrefix(data, "ga:limit:unit:"):
		return h.selectLimitUnit(c, strings.TrimPrefix(data, "ga:limit:unit:"))
	case data == "ga:limit:mode:toggle":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."}) }
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."}) }
		repo := NewModerationRepository(db)
		mode := "media"
		alert := "حالت فقط برای پیام‌های رسانه فعال شد."
		if advancedSetting(ctx, repo, limitModeKey, "all") == "media" {
			mode = "all"
			alert = "لیمیت برای همه‌ی پیام‌ها فعال شد."
		}
		if err := repo.setGroupSetting(ctx, limitModeKey, mode); err != nil { return c.Respond(&tele.CallbackResponse{Text: "ذخیره حالت لیمیت ناموفق بود."}) }
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil { return err }
		return h.showLimitLock(c)
	case strings.HasPrefix(data, "ga:limit:report:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:limit:report:"))
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "مقدار گزارش معتبر نیست."}) }
		return h.adjustLimitReport(c, delta)
	case data == "ga:permissions:open":
		return h.showGroupPermissions(c)
	case strings.HasPrefix(data, "ga:permissions:toggle:"):
		return h.toggleGroupPermission(c, strings.TrimPrefix(data, "ga:permissions:toggle:"))
	case data == "ga:permissions:back":
		return h.showAdvancedSettings(c)
	case data == "ga:burst:open":
		return h.showBurstSettings(c)
	case data == "ga:burst:toggle":
		return h.toggleBurstProtection(c)
	case strings.HasPrefix(data, "ga:burst:mode:"):
		mode := strings.TrimPrefix(data, "ga:burst:mode:")
		if mode != "ban" && mode != "permanent_mute" && mode != "temporary_mute" {
			return c.Respond(&tele.CallbackResponse{Text: "حالت انتخاب‌شده معتبر نیست."})
		}
		return h.setBurstMode(c, mode)
	case data == "ga:burst:count:+", data == "ga:burst:count:-":
		delta := 1
		if strings.HasSuffix(data, ":-") { delta = -1 }
		return h.adjustBurstCount(c, delta)
	case data == "ga:burst:duration:+":
		return h.adjustBurstDuration(c, 1)
	case data == "ga:burst:duration:-":
		return h.adjustBurstDuration(c, -1)
	case data == "ga:burst:noop":
		return c.Respond()
	case data == "ga:burst:back":
		return h.showAdvancedSettings(c)
	case data == "ga:placeholder:feature-lock":
		return h.showManagerRestrictions(c)
	case data == "ga:feature-lock:master":
		return h.toggleManagerRestrictionMaster(c)
	case data == "ga:feature-lock:back":
		return h.showAdvancedSettings(c)
	case strings.HasPrefix(data, "ga:feature-lock:toggle:"):
		return h.toggleManagerRestrictionOption(c, strings.TrimPrefix(data, "ga:feature-lock:toggle:"))
	case data == "ga:violation-report:open":
		return h.showViolationReport(c)
	case data == "ga:violation-report:back":
		return h.showAdvancedSettings(c)
	case data == "ga:violation-report:toggle":
		return h.toggleViolationReport(c)
	case data == "ga:violation-report:recipients":
		return h.showViolationReportRecipients(c)
	case data == "ga:violation-report:recipients:back":
		return h.showViolationReport(c)
	case strings.HasPrefix(data, "ga:violation-report:recipient:"):
		return h.toggleViolationReportRecipient(c, strings.TrimPrefix(data, "ga:violation-report:recipient:"))
	case data == "ga:text-length:open":
		return h.showTextLengthSettings(c)
	case data == "ga:text-length:back":
		return h.showAdvancedSettings(c)
	case data == "ga:text-length:noop":
		return c.Respond()
	case data == "ga:text-length:min:toggle":
		return h.toggleTextLengthSetting(c, "min")
	case data == "ga:text-length:max:toggle":
		return h.toggleTextLengthSetting(c, "max")
	case strings.HasPrefix(data, "ga:text-length:min:delta:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:text-length:min:delta:"))
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "مقدار تغییر معتبر نیست.", ShowAlert: true}) }
		return h.adjustTextLength(c, "min", delta)
	case strings.HasPrefix(data, "ga:text-length:max:delta:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:text-length:max:delta:"))
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "مقدار تغییر معتبر نیست.", ShowAlert: true}) }
		return h.adjustTextLength(c, "max", delta)
	case strings.HasPrefix(data, "ga:placeholder:"):
		return c.Respond(&tele.CallbackResponse{Text: "این دکمه فعلاً فقط طراحی شده است."})
	case data == "ga:back":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."}) }
		return c.Edit("• لطفاً بخش مورد نظر را انتخاب کنید:", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
	case data == "ga:id:open":
		return h.showIdentityVerification(c)
	case data == "ga:treason:open":
		return h.showAntiTreason(c)
	case strings.HasPrefix(data, "ga:treason:"):
		return h.handleAntiTreasonCallback(c, data)
	case data == "ga:id:advanced":
		return h.showAdvancedSettings(c)
	case data == "ga:id:gate":
		return h.showIdentityIncomingInfo(c)
	case data == "ga:id:group":
		return h.toggleIdentityVerification(c, identityGroupEnabledKey, false)
	case data == "ga:id:incoming":
		return h.toggleIdentityVerification(c, identityIncomingEnabledKey, true)
	case data == "ga:id:back":
		return h.showIdentityVerification(c)
	case data == "ga:goodbye:open":
		return h.showGoodbyeSettingsEntry(c)
	case data == "ga:goodbye:intro:enable":
		return h.enableGoodbye(c)
	case data == "ga:goodbye:toggle":
		return h.disableGoodbye(c)
	case data == "ga:goodbye:intro:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:goodbye:media:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showGoodbyeMediaSettings(c)
	case data == "ga:goodbye:media:settings:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showGoodbyePanel(c)
	case data == "ga:goodbye:media:add":
		return h.beginGoodbyeMediaInput(c)
	case data == "ga:goodbye:media:cancel":
		return h.cancelGoodbyeMediaInput(c, false)
	case data == "ga:goodbye:media:back":
		return h.cancelGoodbyeMediaInput(c, true)
	case data == "ga:goodbye:preview":
		return h.previewGoodbyeMessage(c)
	case data == "ga:goodbye:auto-delete:toggle":
		return h.toggleGoodbyeAutoDelete(c)
	case strings.HasPrefix(data, "ga:goodbye:auto-delete:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:goodbye:auto-delete:time:"))
		if err != nil || (delta != -60 && delta != -1 && delta != 1 && delta != 60) {
			return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان نامعتبر است."})
		}
		return h.adjustGoodbyeAutoDeleteTime(c, delta)
	case data == "ga:goodbye:auto-delete:noop":
		return c.Respond()
	case strings.HasPrefix(data, "ga:goodbye:placeholder:"):
		return c.Respond(&tele.CallbackResponse{Text: "این گزینه در مرحله بعد تنظیم می‌شود."})
	case data == "ga:welcome:open":
		return h.showWelcomeSettingsEntry(c)
	case data == "ga:warnings:open":
		return h.showWarningSettings(c)
	case data == "ga:warnings:back":
		return h.showAdvancedSettings(c)
	case data == "ga:warnings:count:noop":
		return c.Respond()
	case data == "ga:warnings:count:1":
		return h.adjustWarningCount(c, 1)
	case data == "ga:warnings:count:-1":
		return h.adjustWarningCount(c, -1)
	case strings.HasPrefix(data, "ga:warnings:mode:"):
		mode := strings.TrimPrefix(data, "ga:warnings:mode:")
		if mode != "kick" && mode != "permanent_mute" && mode != "temporary_mute" {
			return c.Respond(&tele.CallbackResponse{Text: "حالت انتخاب‌شده معتبر نیست."})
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
		if err := NewModerationRepository(db).setGroupSetting(ctx, warningModeSettingKey, mode); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showWarningSettings(c)
	case strings.HasPrefix(data, "ga:warnings:mute-time:"):
		raw := strings.TrimPrefix(data, "ga:warnings:mute-time:")
		if raw == "noop" {
			return c.Respond()
		}
		delta, err := strconv.Atoi(raw)
		if err != nil || (delta != -60 && delta != -10 && delta != 10 && delta != 60) {
			return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان نامعتبر است."})
		}
		return h.adjustWarningTemporaryMuteTime(c, delta)
	case data == "ga:warnings:mute-after-each:toggle":
		return h.toggleWarningMuteAfterEach(c)
	case strings.HasPrefix(data, "ga:warnings:mute-after-each:time:"):
		raw := strings.TrimPrefix(data, "ga:warnings:mute-after-each:time:")
		if raw == "noop" {
			return c.Respond()
		}
		delta, err := strconv.Atoi(raw)
		if err != nil || (delta != -30 && delta != -5 && delta != 5 && delta != 30) {
			return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان نامعتبر است."})
		}
		return h.adjustWarningMuteAfterEachTime(c, delta)
	case data == "ga:welcome:normal":
		return h.enableNormalWelcome(c)
	case data == "ga:welcome:toggle", data == "ga:advanced:welcome:toggle":
		return h.disableNormalWelcome(c)
	case data == "ga:welcome:intro:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:welcome:media:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showWelcomeMediaSettings(c)
	case data == "ga:welcome:media:settings:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showNormalWelcomePanel(c)
	case data == "ga:welcome:media:add":
		return h.beginWelcomeMediaInput(c)
	case data == "ga:welcome:media:cancel":
		return h.cancelWelcomeMediaInput(c, false)
	case data == "ga:welcome:media:back":
		return h.cancelWelcomeMediaInput(c, true)
	case data == "ga:welcome:preview":
		return h.previewWelcomeMessage(c)
	case data == "ga:welcome:auto-delete:toggle":
		return h.toggleWelcomeAutoDelete(c)
	case strings.HasPrefix(data, "ga:welcome:auto-delete:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:welcome:auto-delete:time:"))
		if err != nil || (delta != -60 && delta != -1 && delta != 1 && delta != 60) {
			return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان نامعتبر است."})
		}
		return h.adjustWelcomeAutoDeleteTime(c, delta)
	case data == "ga:welcome:auto-delete:noop":
		return c.Respond()
	case strings.HasPrefix(data, "ga:welcome:placeholder:"):
		return c.Respond(&tele.CallbackResponse{Text: "این گزینه در مرحله بعد تنظیم می‌شود."})
	case data == "ga:advanced:welcome:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:forceadd:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showForceAdd(c)
	case data == "ga:forceadd:toggle":
		return h.toggleForceAdd(c)
	case data == "ga:forceadd:mode":
		return h.toggleForceAddMode(c)
	case strings.HasPrefix(data, "ga:forceadd:count:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:forceadd:count:"))
		if err != nil || (delta != -1 && delta != 1) { return c.Respond(&tele.CallbackResponse{Text: "مقدار تعداد نامعتبر است."}) }
		return h.adjustForceAddRequired(c, delta)
	case data == "ga:forceadd:noop":
		return c.Respond()
	case strings.HasPrefix(data, "ga:forceadd:delete-time:"):
		raw := strings.TrimPrefix(data, "ga:forceadd:delete-time:")
		if raw == "noop" { return c.Respond() }
		delta, err := strconv.Atoi(raw)
		if err != nil || (delta != -1 && delta != 1) { return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان نامعتبر است."}) }
		return h.adjustForceAddDeleteTime(c, delta)
	case data == "ga:forceadd:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:membership:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showGroupMandatoryMembership(c)
	case data == "ga:membership:toggle":
		h.clearOwnerAction(c.Sender().ID)
		return h.toggleGroupMandatoryMembership(c)
	case data == "ga:membership:destination":
		return h.beginGroupMandatoryInput(c, "group_mandatory_destination")
	case data == "ga:membership:noop":
		return c.Respond()
	case data == "ga:membership:verify":
		return h.verifyGroupMandatoryMembership(c)
	case strings.HasPrefix(data, "ga:membership:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:membership:time:"))
		if err != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) {
			return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان نامعتبر است."})
		}
		return h.adjustGroupMandatoryDeleteTime(c, delta)
	case data == "ga:membership:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:info":
		return h.showTemporaryMediaInfo(c)
	case data == "ga:toggle":
		return h.toggleTemporaryMedia(c)
	case data == "ga:all":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."}) }
		db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."}) }
		repo := NewModerationRepository(db)
		on := !advancedSettingOn(ctx, repo, temporaryMediaAllKey)
		value := "off"; if on { value = "on" }
		if err := repo.setGroupSetting(ctx, temporaryMediaAllKey, value); err != nil { return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."}) }
		for _, item := range temporaryMediaTypes {
			v := "off"; if on { v = "on" }
			if err := repo.setGroupSetting(ctx, "temporary_media_"+item.Key, v); err != nil { return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."}) }
		}
		return h.showTemporaryMediaPanel(c)
	case strings.HasPrefix(data, "ga:type:"):
		key := strings.TrimPrefix(data, "ga:type:")
		valid := false; for _, item := range temporaryMediaTypes { if item.Key == key { valid = true; break } }
		if !valid { return c.Respond(&tele.CallbackResponse{Text: "گزینه نامعتبر است."}) }
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."}) }
		db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."}) }
		repo := NewModerationRepository(db)
		if advancedSettingOn(ctx, repo, temporaryMediaAllKey) {
			if err := repo.setGroupSetting(ctx, temporaryMediaAllKey, "off"); err != nil { return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."}) }
		}
		settingKey := "temporary_media_" + key
		value := "on"; if advancedSettingOn(ctx, repo, settingKey) { value = "off" }
		if err := repo.setGroupSetting(ctx, settingKey, value); err != nil { return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."}) }
		all := true; for _, item := range temporaryMediaTypes { if !advancedSettingOn(ctx, repo, "temporary_media_"+item.Key) { all = false; break } }
		if all { _ = repo.setGroupSetting(ctx, temporaryMediaAllKey, "on") }
		return h.showTemporaryMediaPanel(c)
	case strings.HasPrefix(data, "ga:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:time:")); if err != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) { return c.Respond(&tele.CallbackResponse{Text: "مقدار زمان نامعتبر است."}) }
		return h.adjustTemporaryMediaTime(c, delta)
	case data == "ga:user:toggle":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."}) }
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات."}) }
		repo := NewModerationRepository(db)
		mode := "ordinary"
		if advancedSetting(ctx, repo, temporaryMediaUserModeKey, "ordinary") == "ordinary" { mode = "all" }
		if err := repo.setGroupSetting(ctx, temporaryMediaUserModeKey, mode); err != nil { return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."}) }
		notice := "نوع کاربر تغییر کرد: کاربران بدون مقام\nفقط رسانه‌های ارسالی کاربران بدون مقام به‌صورت خودکار حذف می‌شوند."
		if mode == "all" { notice = "نوع کاربر تغییر کرد: تمام اعضا\nرسانه‌های ارسالی تمام اعضای گروه، حتی مدیران ربات، به‌صورت خودکار حذف می‌شوند." }
		if err := c.Respond(&tele.CallbackResponse{Text: notice}); err != nil { return err }
		return h.showTemporaryMediaPanel(c)
	case data == "ga:noop":
		return c.Respond(&tele.CallbackResponse{})
	}
	return nil
}

func (h *Handler) handleTemporaryMedia(c tele.Context) error {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot { return nil }
	kind := ""
	switch {
	case msg.Animation != nil: kind = "gif"
	case msg.Sticker != nil: kind = "sticker"
	case msg.Video != nil: kind = "video"
	case msg.Photo != nil: kind = "photo"
	case msg.Document != nil: kind = "file"
	case msg.Audio != nil: kind = "audio"
	}
	if kind == "" { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second); defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID); if err != nil { return nil }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, temporaryMediaEnabledKey) { return nil }
	if !advancedSettingOn(ctx, repo, "temporary_media_"+kind) && !advancedSettingOn(ctx, repo, temporaryMediaAllKey) { return nil }
	mode := advancedSetting(ctx, repo, temporaryMediaUserModeKey, "ordinary")
	if mode != "all" {
		member, memberErr := h.bot.ChatMemberOf(c.Chat(), c.Sender())
		if memberErr == nil && (member.Role == tele.Creator || member.Role == tele.Administrator) { return nil }
		var count int
		if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM admins WHERE telegram_id = ?) + (SELECT COUNT(*) FROM special_members WHERE telegram_id = ?)`, c.Sender().ID, c.Sender().ID).Scan(&count); err == nil && count > 0 { return nil }
		owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
		if ownerErr == nil && owner.TelegramID == c.Sender().ID { return nil }
		if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) { return nil }
	}
	minutes, _ := strconv.Atoi(advancedSetting(ctx, repo, temporaryMediaMinutesKey, "20"))
	if minutes < 1 { minutes = 20 }
	if err := repo.Schedule(ctx, "delete_message", int64(msg.ID), c.Sender().ID, time.Now().Add(time.Duration(minutes)*time.Minute).Unix()); err != nil {
		h.log.Warn("schedule temporary media deletion", "group_id", c.Chat().ID, "message_id", msg.ID, "error", err)
	}
	return nil
}

var _ = sql.ErrNoRows


func advancedWelcomeIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	welcome := m.Data("✖ خوش‌آمدگویی", "ga:welcome:normal", "")
	welcome.Style = tele.ButtonStylePrimary
	back := m.Data("بازگشت", "ga:advanced:welcome:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(welcome), m.Row(back))
	return m
}

func (h *Handler) showAdvancedWelcomeIntro(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	body := "• در این بخش شما قادر هستید\nخوش‌آمدگویی را بر اساس سلیقه خود تنظیم کنید!"
	return c.Edit(body, &tele.SendOptions{ReplyMarkup: advancedWelcomeIntroMarkup()})
}

func (h *Handler) showWelcomeSettingsEntry(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	enabled, err := groupGreetingEnabled(ctx, NewModerationRepository(db), "welcome_enabled")
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if enabled {
		return h.showNormalWelcomePanel(c)
	}
	return h.showAdvancedWelcomeIntro(c)
}

func normalWelcomeMarkup(enabled, hasMedia, autoDeleteEnabled bool, autoDeleteSeconds int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	welcome := m.Data("✓ خوش‌آمدگویی", "ga:welcome:toggle", "")
	welcome.Style = tele.ButtonStyleSuccess

	editLabel := "✏️ تنظیم پیام خوش‌آمدگویی"
	editStyle := tele.ButtonStylePrimary
	if hasMedia {
		editLabel = "✓ تنظیم پیام خوش‌آمدگویی"
		editStyle = tele.ButtonStyleSuccess
	}
	editMessage := m.Data(editLabel, "ga:welcome:media:open", "")
	editMessage.Style = editStyle
	preview := m.Data("👁 مشاهده پیام خوش‌آمد", "ga:welcome:preview", "")
	preview.Style = tele.ButtonStylePrimary

	autoDeleteLabel := "✖ حذف خودکار خوش‌آمدگویی: غیرفعال"
	autoDeleteStyle := tele.ButtonStylePrimary
	if autoDeleteEnabled {
		autoDeleteLabel = "✓ حذف خودکار خوش‌آمدگویی: فعال"
		autoDeleteStyle = tele.ButtonStyleSuccess
	}
	autoDelete := m.Data(autoDeleteLabel, "ga:welcome:auto-delete:toggle", "")
	autoDelete.Style = autoDeleteStyle
	back := m.Data("◀ بازگشت", "ga:welcome:intro:back", "")
	back.Style = tele.ButtonStyleDanger

	if autoDeleteEnabled {
		timeButton := m.Data("⏱ زمان حذف: "+formatWelcomeAutoDeleteDuration(autoDeleteSeconds), "ga:welcome:auto-delete:noop", "")
		timeButton.Style = tele.ButtonStylePrimary
		minusMinute := m.Data("<<", "ga:welcome:auto-delete:time:-60", "")
		minusSecond := m.Data("<", "ga:welcome:auto-delete:time:-1", "")
		plusSecond := m.Data(">", "ga:welcome:auto-delete:time:1", "")
		plusMinute := m.Data(">>", "ga:welcome:auto-delete:time:60", "")
		for _, button := range []tele.Btn{minusMinute, minusSecond, plusSecond, plusMinute} {
			button.Style = tele.ButtonStylePrimary
		}
		m.Inline(m.Row(welcome), m.Row(editMessage), m.Row(preview), m.Row(autoDelete), m.Row(timeButton), m.Row(minusMinute, minusSecond, plusSecond, plusMinute), m.Row(back))
	} else {
		m.Inline(m.Row(welcome), m.Row(editMessage), m.Row(preview), m.Row(autoDelete), m.Row(back))
	}
	return m
}

func (h *Handler) sendNormalWelcomePanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Send("دسترسی ندارید.") }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Send("خطا در دریافت تنظیمات گروه.") }
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "welcome_enabled")
	if err != nil { return c.Send(msgGreetingSettingsFailed) }
	_, fileID := readWelcomeMedia(ctx, repo)
	body := "<b>متن پیش‌فرض خوش‌آمدگویی</b>\n\n" + defaultWelcomeCaption
	if fileID != "" {
		body += "\n\n<i>رسانه خوش‌آمدگویی ثبت شده است.</i>"
	}
	return c.Send(panelWidthTextWithWidth(body, 52), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: normalWelcomeMarkup(enabled, fileID != "", advancedSettingOn(ctx, repo, welcomeAutoDeleteEnabledKey), welcomeAutoDeleteSeconds(ctx, repo))})
}

func (h *Handler) showNormalWelcomePanel(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	enabled, err := groupGreetingEnabled(ctx, NewModerationRepository(db), "welcome_enabled")
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	_, fileID := readWelcomeMedia(ctx, NewModerationRepository(db))
	body := "<b>متن پیش‌فرض خوش‌آمدگویی</b>\n\n" + defaultWelcomeCaption
	if fileID != "" {
		body += "\n\n<i>رسانه خوش‌آمدگویی ثبت شده است.</i>"
	}
	return c.Edit(panelWidthTextWithWidth(body, 52), &tele.SendOptions{
		ParseMode: tele.ModeHTML,
		ReplyMarkup: normalWelcomeMarkup(enabled, fileID != "", advancedSettingOn(ctx, NewModerationRepository(db), welcomeAutoDeleteEnabledKey), welcomeAutoDeleteSeconds(ctx, NewModerationRepository(db))),
	})
}

func (h *Handler) enableNormalWelcome(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "welcome_enabled", "on"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showNormalWelcomePanel(c)
}

func (h *Handler) disableNormalWelcome(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "welcome_enabled", "off"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showAdvancedWelcomeIntro(c)
}
