package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	groupCleanupEnabledKey    = "group_cleanup_enabled"
	groupCleanupSchedulesKey  = "group_cleanup_schedules"
	groupCleanupTrackingSince = "group_cleanup_tracking_since"
	groupCleanupInterval      = 10 * time.Second
	groupCleanupMaxSchedules  = 5
	groupCleanupMessageTTL    = 48 * time.Hour
)

type groupCleanupSchedule struct {
	Hour   int    `json:"hour"`
	Minute int    `json:"minute"`
	Report string `json:"report"`
}

func validGroupCleanupSchedule(s groupCleanupSchedule) bool {
	return s.Hour >= 0 && s.Hour <= 23 && s.Minute >= 0 && s.Minute <= 59 &&
		(s.Report == "pin" || s.Report == "text" || s.Report == "off")
}

func groupCleanupClock(hour, minute int) string {
	return fmt.Sprintf("%02d:%02d", hour, minute)
}

func groupCleanupKey(s groupCleanupSchedule) string {
	return fmt.Sprintf("%02d%02d", s.Hour, s.Minute)
}

func groupCleanupReportLabel(report string) string {
	switch report {
	case "pin":
		return "به‌صورت سنجاق"
	case "text":
		return "به‌صورت متن"
	default:
		return "غیرفعال"
	}
}

func loadGroupCleanupSchedules(ctx context.Context, repo *ModerationRepository) ([]groupCleanupSchedule, error) {
	raw, err := repo.groupSetting(ctx, groupCleanupSchedulesKey)
	if err == sql.ErrNoRows || (err == nil && strings.TrimSpace(raw) == "") {
		return []groupCleanupSchedule{}, nil
	}
	if err != nil {
		return nil, err
	}
	var schedules []groupCleanupSchedule
	if err := json.Unmarshal([]byte(raw), &schedules); err != nil {
		return nil, fmt.Errorf("decode group cleanup schedules: %w", err)
	}
	if len(schedules) > groupCleanupMaxSchedules {
		return nil, fmt.Errorf("too many group cleanup schedules")
	}
	seen := make(map[string]bool, len(schedules))
	for _, schedule := range schedules {
		if !validGroupCleanupSchedule(schedule) || seen[groupCleanupKey(schedule)] {
			return nil, fmt.Errorf("invalid or duplicate group cleanup schedule")
		}
		seen[groupCleanupKey(schedule)] = true
	}
	return schedules, nil
}

func saveGroupCleanupSchedules(ctx context.Context, repo *ModerationRepository, schedules []groupCleanupSchedule) error {
	if len(schedules) > groupCleanupMaxSchedules {
		return fmt.Errorf("حداکثر پنج نوبت پاکسازی قابل ثبت است.")
	}
	seen := make(map[string]bool, len(schedules))
	for _, schedule := range schedules {
		if !validGroupCleanupSchedule(schedule) || seen[groupCleanupKey(schedule)] {
			return fmt.Errorf("زمان پاکسازی نامعتبر یا تکراری است.")
		}
		seen[groupCleanupKey(schedule)] = true
	}
	raw, err := json.Marshal(schedules)
	if err != nil {
		return err
	}
	return repo.setGroupSetting(ctx, groupCleanupSchedulesKey, string(raw))
}

func groupCleanupPanelMarkup(enabled bool, schedules []groupCleanupSchedule) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	label := "پاکسازی خودکار گروه : ✘"
	if enabled {
		label = "پاکسازی خودکار گروه : ✅"
	}
	toggle := m.Data(label, "ga:cleanup:toggle", "")
	if enabled {
		toggle.Style = tele.ButtonStyleSuccess
	} else {
		toggle.Style = tele.ButtonStylePrimary
	}
	rows := []tele.Row{m.Row(toggle)}
	if enabled {
		for i, schedule := range schedules {
			item := m.Data(fmt.Sprintf("🕒 نوبت %s پاکسازی ❯❯ %s", persianDigits(strconv.Itoa(i+1)), groupCleanupClock(schedule.Hour, schedule.Minute)),
				fmt.Sprintf("ga:cleanup:item:%d", i), "")
			item.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(item))
		}
		if len(schedules) < groupCleanupMaxSchedules {
			add := m.Data("✚ افزودن پاکسازی خودکار جدید", "ga:cleanup:add", "")
			add.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(add))
		}
	}
	back := m.Data("بازگشت ⤷", "ga:cleanup:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func groupCleanupHourMarkup() *tele.ReplyMarkup {
	return autoLockHourMarkup("ga:cleanup:hour", "ga:cleanup:back:panel", 4)
}

func groupCleanupMinuteMarkup(hour int) *tele.ReplyMarkup {
	return autoLockMinuteMarkup(fmt.Sprintf("ga:cleanup:minute:%d", hour), "ga:cleanup:back:hour")
}

func groupCleanupReportMarkup(hour, minute int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 4)
	for _, item := range []struct{ label, key string }{
		{"📌 بصورت سنجاق", "pin"},
		{"📝 بصورت متن", "text"},
		{"🔕 غیر فعال", "off"},
	} {
		btn := m.Data(item.label, fmt.Sprintf("ga:cleanup:report:%d:%d:%s", hour, minute, item.key), "")
		btn.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(btn))
	}
	back := m.Data("بازگشت ⤷", "ga:cleanup:back:minute:"+strconv.Itoa(hour), "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func groupCleanupDeleteMarkup(index int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	yes := m.Data("بله", fmt.Sprintf("ga:cleanup:delete:yes:%d", index), "")
	yes.Style = tele.ButtonStyleDanger
	no := m.Data("خیر", "ga:cleanup:delete:no", "")
	no.Style = tele.ButtonStylePrimary
	m.Inline(m.Row(yes, no))
	return m
}

func (h *Handler) showGroupCleanupPanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "تنظیمات پاکسازی گروه فقط برای مالک گروه و سازنده ربات است."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	schedules, err := loadGroupCleanupSchedules(ctx, repo)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خواندن برنامه‌های پاکسازی ناموفق بود."})
	}
	body := "• در این بخش شما قادر هستید\n\n⋆ یک الی پنج نوبت پاکسازی تنظیم نمایید\n⋆ گروه هر روز در ساعات تنظیمی پاکسازی می‌شود"
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupPanelMarkup(advancedSettingOn(ctx, repo, groupCleanupEnabledKey), schedules)})
}

func (h *Handler) showGroupCleanupStartHour(c tele.Context) error {
	body := "• ساعت شروع پاکسازی را انتخاب نمایید\n\nشروع پاکسازی --:--"
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupHourMarkup()})
}

func (h *Handler) showGroupCleanupStartMinute(c tele.Context, hour int) error {
	body := fmt.Sprintf("• دقیقه شروع پاکسازی را انتخاب نمایید\n\nشروع پاکسازی %s", groupCleanupClock(hour, 0)[:2]+":--")
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupMinuteMarkup(hour)})
}

func (h *Handler) showGroupCleanupReport(c tele.Context, hour, minute int) error {
	body := fmt.Sprintf("• نوع گزارش قبل از پاکسازی را انتخاب نمایید\n\nزمان پاکسازی : %s", groupCleanupClock(hour, minute))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupReportMarkup(hour, minute)})
}

func (h *Handler) showGroupCleanupDeleteConfirm(c tele.Context, index int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت برنامه پاکسازی."})
	}
	schedules, err := loadGroupCleanupSchedules(ctx, NewModerationRepository(db))
	if err != nil || index < 0 || index >= len(schedules) {
		return c.Respond(&tele.CallbackResponse{Text: "این نوبت پاکسازی دیگر وجود ندارد."})
	}
	body := fmt.Sprintf("• زمان 【 <b>%s</b> 】 از لیست پاکسازی خودکار حذف شود؟", groupCleanupClock(schedules[index].Hour, schedules[index].Minute))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupCleanupDeleteMarkup(index)})
}

func (h *Handler) handleGroupCleanupCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	// Handle every Back navigation before opening the group database.
	// Hour/minute screens are presentation-only and must remain navigable even
	// when the group's settings database is slow or temporarily unavailable.
	if strings.HasPrefix(data, "ga:cleanup:back") {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		switch {
		case data == "ga:cleanup:back":
			if err := c.Respond(&tele.CallbackResponse{}); err != nil {
				return err
			}
			return h.showAdvancedSettings(c)
		case data == "ga:cleanup:back:panel":
			if err := c.Respond(&tele.CallbackResponse{}); err != nil {
				return err
			}
			return h.showGroupCleanupPanel(c)
		case data == "ga:cleanup:back:hour":
			if err := c.Respond(&tele.CallbackResponse{}); err != nil {
				return err
			}
			return h.showGroupCleanupStartHour(c)
		case strings.HasPrefix(data, "ga:cleanup:back:minute:"):
			hour, err := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:back:minute:"))
			if err != nil || hour < 0 || hour > 23 {
				return c.Respond(&tele.CallbackResponse{Text: "ساعت انتخاب‌شده معتبر نیست."})
			}
			if err := c.Respond(&tele.CallbackResponse{}); err != nil {
				return err
			}
			return h.showGroupCleanupStartMinute(c, hour)
		default:
			return c.Respond(&tele.CallbackResponse{Text: "مسیر بازگشت معتبر نیست."})
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دسترسی به تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)

	switch {
	case data == "ga:cleanup:open":
		return h.showGroupCleanupPanel(c)
	case data == "ga:cleanup:back", data == "ga:cleanup:back:panel":
		return h.showGroupCleanupPanel(c)
	case data == "ga:cleanup:toggle":
		enabled := advancedSettingOn(ctx, repo, groupCleanupEnabledKey)
		value := "on"
		if enabled {
			value = "off"
		} else {
			if _, err := repo.db.ExecContext(ctx, `DELETE FROM group_cleanup_messages`); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: "آماده‌سازی پاکسازی ناموفق بود."})
			}
			if err := repo.setGroupSetting(ctx, groupCleanupTrackingSince, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: "ذخیره زمان شروع ردیابی ناموفق بود."})
			}
		}
		if err := repo.setGroupSetting(ctx, groupCleanupEnabledKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره وضعیت پاکسازی ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
		return h.showGroupCleanupPanel(c)
	case data == "ga:cleanup:add":
		schedules, err := loadGroupCleanupSchedules(ctx, repo)
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خواندن برنامه‌ها ناموفق بود."}) }
		if len(schedules) >= groupCleanupMaxSchedules {
			return c.Respond(&tele.CallbackResponse{Text: "حداکثر پنج نوبت پاکسازی قابل ثبت است.", ShowAlert: true})
		}
		return h.showGroupCleanupStartHour(c)
	case data == "ga:cleanup:back:hour":
		return h.showGroupCleanupStartHour(c)
	case strings.HasPrefix(data, "ga:cleanup:back:minute:"):
		hour, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:back:minute:"))
		if e != nil || hour < 0 || hour > 23 { return c.Respond(&tele.CallbackResponse{Text: "ساعت انتخاب‌شده معتبر نیست."}) }
		return h.showGroupCleanupStartMinute(c, hour)
	case strings.HasPrefix(data, "ga:cleanup:hour:"):
		hour, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:hour:"))
		if e != nil || hour < 0 || hour > 23 { return c.Respond(&tele.CallbackResponse{Text: "ساعت انتخاب‌شده معتبر نیست."}) }
		if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
		return h.showGroupCleanupStartMinute(c, hour)
	case strings.HasPrefix(data, "ga:cleanup:minute:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:cleanup:minute:"), ":")
		if len(p) != 2 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		hour, e1 := strconv.Atoi(p[0]); minute, e2 := strconv.Atoi(p[1])
		if e1 != nil || e2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
		return h.showGroupCleanupReport(c, hour, minute)
	case strings.HasPrefix(data, "ga:cleanup:report:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:cleanup:report:"), ":")
		if len(p) != 3 { return c.Respond(&tele.CallbackResponse{Text: "نوع گزارش معتبر نیست."}) }
		hour, e1 := strconv.Atoi(p[0]); minute, e2 := strconv.Atoi(p[1])
		schedule := groupCleanupSchedule{Hour: hour, Minute: minute, Report: p[2]}
		if e1 != nil || e2 != nil || !validGroupCleanupSchedule(schedule) { return c.Respond(&tele.CallbackResponse{Text: "زمان یا نوع گزارش معتبر نیست."}) }
		schedules, err := loadGroupCleanupSchedules(ctx, repo)
		if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خواندن برنامه‌های قبلی ناموفق بود."}) }
		if len(schedules) >= groupCleanupMaxSchedules { return c.Respond(&tele.CallbackResponse{Text: "حداکثر پنج نوبت پاکسازی قابل ثبت است.", ShowAlert: true}) }
		schedules = append(schedules, schedule)
		if err := saveGroupCleanupSchedules(ctx, repo, schedules); err != nil { return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true}) }
		if advancedSetting(ctx, repo, groupCleanupTrackingSince, "") == "" {
			_ = repo.setGroupSetting(ctx, groupCleanupTrackingSince, strconv.FormatInt(time.Now().Unix(), 10))
		}
		alert := fmt.Sprintf("🕒 زمان پاکسازی با موفقیت تنظیم شد!\n\nزمان پاکسازی : %s\nنوبت پاکسازی : %s\nگزارش قبل از پاکسازی %s",
			groupCleanupClock(hour, minute), persianDigits(strconv.Itoa(len(schedules))), groupCleanupReportLabel(schedule.Report))
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil { return err }
		return h.showGroupCleanupPanel(c)
	case strings.HasPrefix(data, "ga:cleanup:item:"):
		index, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:item:"))
		if e != nil || index < 0 { return c.Respond(&tele.CallbackResponse{Text: "نوبت انتخاب‌شده معتبر نیست."}) }
		return h.showGroupCleanupDeleteConfirm(c, index)
	case data == "ga:cleanup:delete:no":
		if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
		return h.showGroupCleanupPanel(c)
	case strings.HasPrefix(data, "ga:cleanup:delete:yes:"):
		index, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:delete:yes:"))
		if e != nil || index < 0 { return c.Respond(&tele.CallbackResponse{Text: "نوبت انتخاب‌شده معتبر نیست."}) }
		schedules, err := loadGroupCleanupSchedules(ctx, repo)
		if err != nil || index >= len(schedules) { return c.Respond(&tele.CallbackResponse{Text: "این نوبت پاکسازی دیگر وجود ندارد."}) }
		schedules = append(schedules[:index], schedules[index+1:]...)
		if err := saveGroupCleanupSchedules(ctx, repo, schedules); err != nil { return c.Respond(&tele.CallbackResponse{Text: "حذف نوبت پاکسازی ناموفق بود."}) }
		if err := c.Respond(&tele.CallbackResponse{Text: "نوبت پاکسازی حذف شد."}); err != nil { return err }
		return h.showGroupCleanupPanel(c)
	}
	return c.Respond(&tele.CallbackResponse{})
}

func (h *Handler) trackGroupCleanupMessage(c tele.Context) {
	if c == nil || c.Chat() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return
	}
	msg := c.Message()
	if msg.ID <= 0 || msg.Time().IsZero() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, groupCleanupEnabledKey) {
		return
	}
	rawSchedules, err := repo.groupSetting(ctx, groupCleanupSchedulesKey)
	if err != nil || strings.TrimSpace(rawSchedules) == "" {
		return
	}
	since, err := strconv.ParseInt(advancedSetting(ctx, repo, groupCleanupTrackingSince, "0"), 10, 64)
	if err != nil || since <= 0 || msg.Time().Unix() < since {
		return
	}
	_, err = db.ExecContext(ctx, `INSERT IGNORE INTO group_cleanup_messages (message_id, message_date_unix) VALUES (?, ?)`,
		msg.ID, msg.Time().Unix())
	if err != nil && h.log != nil {
		h.log.Warn("track group cleanup message", "group_id", c.Chat().ID, "message_id", msg.ID, "error", err)
	}
}

func groupCleanupNoticeText(schedule groupCleanupSchedule) string {
	return fmt.Sprintf("❄️ <b>آماده‌سازی برای پاکسازی گروه</b>\n\n🕒 اعضای گرامی، یک ساعت دیگر پاکسازی خودکار گروه انجام خواهد شد.\n\n⏰ <b>زمان پاکسازی:</b> <code>%s</code>\n\nلطفاً پیام‌های موردنیاز خود را ذخیره کنید.\n\n🐺 <b>WOLF SECURITY</b>", groupCleanupClock(schedule.Hour, schedule.Minute))
}

const groupCleanupStartedText = "🌨️ <b>عملیات پاکسازی گروه آغاز شد!</b>\n\n🧹 پاکسازی پیام‌های گروه در حال انجام است.\n\n❄️ پیام‌های ارسالی در محدوده مجاز ۴۸ ساعت گذشته بررسی و حذف می‌شوند.\n\n⏳ لطفاً تا پایان عملیات منتظر بمانید.\n\n🐺 <b>WOLF SECURITY</b>"

func groupCleanupFinishedText(deleted int, schedule groupCleanupSchedule) string {
	return fmt.Sprintf("☃️ <b>پاکسازی گروه با موفقیت انجام شد!</b>\n\nعملیات پاکسازی به پایان رسید. ✅\n\n🗑️ <b>تعداد پیام‌های حذف‌شده:</b> <code>%s</code>\n\n🕒 <b>زمان پاکسازی:</b> <code>%s</code>\n\n❄️ گروه اکنون آماده ادامه فعالیت است.\n\n🐺 <b>WOLF SECURITY</b>", persianDigits(strconv.Itoa(deleted)), groupCleanupClock(schedule.Hour, schedule.Minute))
}

func (h *Handler) sendGroupCleanupNotice(groupID int64, body string, pin bool) (*tele.Message, error) {
	msg, err := h.bot.Send(&tele.Chat{ID: groupID}, body, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil { return nil, err }
	if pin {
		if _, pinErr := h.bot.Raw("pinChatMessage", map[string]interface{}{"chat_id": groupID, "message_id": msg.ID, "disable_notification": true}); pinErr != nil && h.log != nil {
			h.log.Warn("pin group cleanup notice", "group_id", groupID, "message_id", msg.ID, "error", pinErr)
		}
	}
	return msg, nil
}

func (h *Handler) deleteGroupCleanupNoticeLater(msg *tele.Message) {
	if msg == nil || msg.Chat == nil {
		return
	}
	go func(chatID int64, messageID int) {
		time.Sleep(30 * time.Second)
		if err := h.bot.Delete(&tele.Message{ID: messageID, Chat: &tele.Chat{ID: chatID}}); err != nil && h.log != nil {
			h.log.Debug("delete temporary group cleanup notice", "group_id", chatID, "message_id", messageID, "error", err)
		}
	}(msg.Chat.ID, msg.ID)
}

func (h *Handler) executeGroupCleanup(ctx context.Context, groupID int64, repo *ModerationRepository, schedule groupCleanupSchedule, target time.Time) bool {
	// Remove the one-hour warning (including a pinned copy) once cleanup starts.
	noticeKey := "group_cleanup_notice_message_" + groupCleanupKey(schedule)
	if noticeID, parseErr := strconv.Atoi(advancedSetting(ctx, repo, noticeKey, "0")); parseErr == nil && noticeID > 0 {
		if err := h.bot.Delete(&tele.Message{ID: noticeID, Chat: &tele.Chat{ID: groupID}}); err != nil && h.log != nil {
			h.log.Debug("delete one-hour group cleanup notice", "group_id", groupID, "message_id", noticeID, "error", err)
		}
		_ = repo.setGroupSetting(ctx, noticeKey, "")
	}
	started, err := h.bot.Send(&tele.Chat{ID: groupID}, groupCleanupStartedText, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		h.log.Error("send group cleanup start notice", "group_id", groupID, "error", err)
		return false
	}
	h.deleteGroupCleanupNoticeLater(started)
	cutoff := time.Now().Add(-groupCleanupMessageTTL).Unix()
	rows, err := repo.db.QueryContext(ctx, `SELECT message_id, message_date_unix FROM group_cleanup_messages WHERE message_date_unix<=? ORDER BY message_date_unix, message_id`, target.Unix())
	if err != nil {
		h.log.Error("read group cleanup message queue", "group_id", groupID, "error", err)
		return false
	}
	type tracked struct { id int; at int64 }
	var messages []tracked
	for rows.Next() {
		var item tracked
		if scanErr := rows.Scan(&item.id, &item.at); scanErr != nil {
			_ = rows.Close()
			h.log.Error("read tracked cleanup message", "group_id", groupID, "error", scanErr)
			return false
		}
		messages = append(messages, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		h.log.Error("iterate tracked cleanup messages", "group_id", groupID, "error", err)
		return false
	}
	_ = rows.Close()

	deleted := 0
	for _, item := range messages {
		if item.at < cutoff {
			_, _ = repo.db.ExecContext(ctx, `DELETE FROM group_cleanup_messages WHERE message_id=?`, item.id)
			continue
		}
		if err := h.bot.Delete(&tele.Message{ID: item.id, Chat: &tele.Chat{ID: groupID}}); err == nil {
			deleted++
			_, _ = repo.db.ExecContext(ctx, `DELETE FROM group_cleanup_messages WHERE message_id=?`, item.id)
		} else if h.log != nil {
			h.log.Warn("delete tracked group cleanup message", "group_id", groupID, "message_id", item.id, "error", err)
		}
	}
	finished, err := h.bot.Send(&tele.Chat{ID: groupID}, groupCleanupFinishedText(deleted, schedule), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		h.log.Error("send group cleanup completion notice", "group_id", groupID, "error", err)
	} else {
		h.deleteGroupCleanupNoticeLater(finished)
	}
	return true
}

func (h *Handler) processGroupCleanupGroup(ctx context.Context, groupID int64, now time.Time) {
	db, err := h.groups.Open(ctx, groupID)
	if err != nil { return }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, groupCleanupEnabledKey) { return }
	schedules, err := loadGroupCleanupSchedules(ctx, repo)
	if err != nil || len(schedules) == 0 { return }
	now = now.In(tehranLocation)
	trackingSince, _ := strconv.ParseInt(advancedSetting(ctx, repo, groupCleanupTrackingSince, "0"), 10, 64)
	for _, schedule := range schedules {
		target := time.Date(now.Year(), now.Month(), now.Day(), schedule.Hour, schedule.Minute, 0, 0, tehranLocation)
		dateKey := target.Format("20060102")
		key := groupCleanupKey(schedule)
		lastRunKey := "group_cleanup_last_" + key
		noticeKey := "group_cleanup_notice_" + key
		lastRun := advancedSetting(ctx, repo, lastRunKey, "")
		noticeSent := advancedSetting(ctx, repo, noticeKey, "")
		if now.Before(target) && !now.Before(target.Add(-time.Hour)) && noticeSent != dateKey && schedule.Report != "off" {
			pin := schedule.Report == "pin"
			notice, sendErr := h.sendGroupCleanupNotice(groupID, groupCleanupNoticeText(schedule), pin)
			if sendErr != nil {
				h.log.Error("send one-hour group cleanup notice", "group_id", groupID, "time", key, "error", sendErr)
			} else {
				_ = repo.setGroupSetting(ctx, noticeKey, dateKey)
				_ = repo.setGroupSetting(ctx, "group_cleanup_notice_message_"+key, strconv.Itoa(notice.ID))
			}
		}
		if now.Before(target) || lastRun == dateKey || target.Unix() < trackingSince {
			continue
		}
		if !h.executeGroupCleanup(ctx, groupID, repo, schedule, target) {
			continue
		}
		if err := repo.setGroupSetting(ctx, lastRunKey, dateKey); err != nil {
			h.log.Error("save group cleanup run marker", "group_id", groupID, "time", key, "error", err)
		}
	}
}

func (h *Handler) runGroupCleanupScheduler(ctx context.Context) {
	ticker := time.NewTicker(groupCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			registered, regErr := h.owners.GroupChatIDs(runCtx)
			provisioned, provisionErr := h.groups.ProvisionedChatIDs()
			if regErr != nil && provisionErr != nil {
				h.log.Error("load groups for automatic cleanup", "registered_error", regErr, "provisioned_error", provisionErr)
				cancel()
				continue
			}
			for _, groupID := range mergeUniqueGroupIDs(registered, provisioned) {
				h.processGroupCleanupGroup(runCtx, groupID, now)
			}
			cancel()
		}
	}
}
