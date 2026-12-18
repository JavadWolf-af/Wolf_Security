package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	autoLockEnabledKey   = "auto_lock_enabled"
	autoLockSchedulesKey = "auto_lock_schedules"
)

type autoLockSchedule struct {
	StartHour   int    `json:"start_hour"`
	StartMinute int    `json:"start_minute"`
	EndHour     int    `json:"end_hour"`
	EndMinute   int    `json:"end_minute"`
	Mode        string `json:"mode"`
}

var autoLockModes = []struct {
	Key   string
	Label string
}{
	{Key: "delete_all", Label: "قفل گروه: حذف پیام"},
	{Key: "absolute", Label: "قفل گروه: خاموشی مطلق"},
	{Key: "text", Label: "قفل متن: حذف متن"},
	{Key: "media", Label: "قفل رسانه: حذف رسانه"},
}

func validAutoLockMode(mode string) bool {
	for _, item := range autoLockModes {
		if item.Key == mode {
			return true
		}
	}
	return false
}

func autoLockModeLabel(mode string) string {
	for _, item := range autoLockModes {
		if item.Key == mode {
			switch mode {
			case "delete_all":
				return "قفل همه"
			case "absolute":
				return "خاموشی مطلق"
			case "text":
				return "قفل متن"
			case "media":
				return "قفل رسانه"
			}
		}
	}
	return "قفل خودکار"
}

func autoLockModeDescription(mode string) string {
	switch mode {
	case "delete_all":
		return "تمامی پیام‌های ارسالی کاربران در زمان فعال بودن قفل حذف خواهند شد."
	case "absolute":
		return "در زمان فعال بودن قفل، گروه در حالت خاموشی مطلق قرار می‌گیرد."
	case "text":
		return "پیام‌های متنی در زمان فعال بودن قفل حذف خواهند شد."
	case "media":
		return "رسانه‌های ارسالی در زمان فعال بودن قفل حذف خواهند شد."
	default:
		return ""
	}
}

func loadAutoLockSchedules(ctx context.Context, repo *ModerationRepository) ([]autoLockSchedule, error) {
	raw, err := repo.groupSetting(ctx, autoLockSchedulesKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return []autoLockSchedule{}, nil
	}
	var schedules []autoLockSchedule
	if err := json.Unmarshal([]byte(raw), &schedules); err != nil {
		return nil, fmt.Errorf("decode automatic lock schedules: %w", err)
	}
	for _, schedule := range schedules {
		if !validAutoLockSchedule(schedule) {
			return nil, fmt.Errorf("stored automatic lock schedule is invalid")
		}
	}
	return schedules, nil
}

func saveAutoLockSchedules(ctx context.Context, repo *ModerationRepository, schedules []autoLockSchedule) error {
	for _, schedule := range schedules {
		if !validAutoLockSchedule(schedule) {
			return fmt.Errorf("invalid automatic lock schedule")
		}
	}
	if autoLockSchedulesOverlap(schedules) {
		return fmt.Errorf("automatic lock schedules cannot overlap")
	}
	raw, err := json.Marshal(schedules)
	if err != nil {
		return err
	}
	return repo.setGroupSetting(ctx, autoLockSchedulesKey, string(raw))
}

func validAutoLockSchedule(schedule autoLockSchedule) bool {
	return schedule.StartHour >= 0 && schedule.StartHour <= 23 &&
		schedule.EndHour >= 0 && schedule.EndHour <= 23 &&
		schedule.StartMinute >= 0 && schedule.StartMinute <= 59 &&
		schedule.EndMinute >= 0 && schedule.EndMinute <= 59 &&
		validAutoLockMode(schedule.Mode)
}

// autoLockScheduleWindow intentionally moves the end into the next calendar
// day when its clock time is earlier than or equal to the start clock time.
func autoLockScheduleWindow(day time.Time, schedule autoLockSchedule) (time.Time, time.Time, error) {
	if !validAutoLockSchedule(schedule) {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid automatic lock schedule")
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), schedule.StartHour, schedule.StartMinute, 0, 0, day.Location())
	end := time.Date(day.Year(), day.Month(), day.Day(), schedule.EndHour, schedule.EndMinute, 0, 0, day.Location())
	if !end.After(start) {
		end = end.AddDate(0, 0, 1)
	}
	return start, end, nil
}

func autoLockClock(hour, minute int) string {
	return persianDigits(fmt.Sprintf("%02d:%02d", hour, minute))
}

func autoLockSummary(schedule autoLockSchedule) string {
	return fmt.Sprintf("%s الی %s", autoLockClock(schedule.StartHour, schedule.StartMinute), autoLockClock(schedule.EndHour, schedule.EndMinute))
}

func autoLockPanelMarkup(enabled bool, schedules []autoLockSchedule) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggleLabel := "قفل خودکار گروه: ✘"
	toggleStyle := tele.ButtonStylePrimary
	if enabled {
		toggleLabel = "قفل خودکار گروه: ✅"
		toggleStyle = tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:auto:toggle", "")
	toggle.Style = toggleStyle
	rows := []tele.Row{m.Row(toggle)}
	for index, schedule := range schedules {
		label := fmt.Sprintf("%s 🔒 %s", autoLockModeLabel(schedule.Mode), autoLockSummary(schedule))
		item := m.Data(label, fmt.Sprintf("ga:auto:item:%d", index), "")
		item.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(item))
	}
	add := m.Data("➕ افزودن قفل خودکار جدید", "ga:auto:add", "")
	add.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(add))
	back := m.Data("بازگشت ⤷", "ga:auto:back:panel", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func autoLockHourMarkup(callbackPrefix, backData string, columns int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 7)
	for start := 0; start < 24; start += columns {
		row := make([]tele.Btn, 0, columns)
		for value := start; value < start+columns && value < 24; value++ {
			btn := m.Data(strconv.Itoa(value), fmt.Sprintf("%s:%d", callbackPrefix, value), "")
			btn.Style = tele.ButtonStylePrimary
			row = append(row, btn)
		}
		rows = append(rows, m.Row(row...))
	}
	back := m.Data("بازگشت ⤷", backData, "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func autoLockMinuteMarkup(callbackPrefix, backData string) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 13)
	for start := 0; start < 60; start += 5 {
		row := make([]tele.Btn, 0, 5)
		for value := start; value < start+5; value++ {
			btn := m.Data(strconv.Itoa(value), fmt.Sprintf("%s:%d", callbackPrefix, value), "")
			btn.Style = tele.ButtonStylePrimary
			row = append(row, btn)
		}
		rows = append(rows, m.Row(row...))
	}
	back := m.Data("بازگشت ⤷", backData, "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func autoLockModeMarkup(startHour, startMinute, endHour, endMinute int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(autoLockModes)+1)
	for _, mode := range autoLockModes {
		btn := m.Data(mode.Label, fmt.Sprintf("ga:auto:mode:%d:%d:%d:%d:%s", startHour, startMinute, endHour, endMinute, mode.Key), "")
		btn.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(btn))
	}
	back := m.Data("بازگشت ⤷", fmt.Sprintf("ga:auto:back:end-minute:%d:%d:%d", startHour, startMinute, endHour), "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}


func autoLockManageMarkup(index int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	mode := m.Data("🔄 تغییر نوع قفل", fmt.Sprintf("ga:auto:item:mode:%d", index), "")
	mode.Style = tele.ButtonStylePrimary
	times := m.Data("🕒 ویرایش ساعت شروع و پایان", fmt.Sprintf("ga:auto:item:time:%d", index), "")
	times.Style = tele.ButtonStylePrimary
	remove := m.Data("🗑 حذف برنامه", fmt.Sprintf("ga:auto:delete:%d", index), "")
	remove.Style = tele.ButtonStylePrimary
	back := m.Data("بازگشت ⤷", "ga:auto:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(mode), m.Row(times), m.Row(remove), m.Row(back))
	return m
}

func autoLockEditModeMarkup(index int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	var rows []tele.Row
	for _, item := range autoLockModes {
		btn := m.Data(item.Label, fmt.Sprintf("ga:auto:item:set-mode:%d:%s", index, item.Key), "")
		btn.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(btn))
	}
	back := m.Data("بازگشت ⤷", fmt.Sprintf("ga:auto:item:%d", index), "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func autoLockDeleteMarkup(index int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	confirm := m.Data("بله، حذف شود", fmt.Sprintf("ga:auto:delete:confirm:%d", index), "")
	confirm.Style = tele.ButtonStyleDanger
	cancel := m.Data("انصراف", fmt.Sprintf("ga:auto:item:%d", index), "")
	cancel.Style = tele.ButtonStylePrimary
	m.Inline(m.Row(confirm), m.Row(cancel))
	return m
}

func (h *Handler) showAutoLockManage(c tele.Context, index int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."}) }
	schedules, err := loadAutoLockSchedules(ctx, NewModerationRepository(db))
	if err != nil || index < 0 || index >= len(schedules) { return c.Respond(&tele.CallbackResponse{Text: "این برنامه دیگر در دسترس نیست."}) }
	s := schedules[index]
	body := fmt.Sprintf("🔒 مدیریت برنامه قفل خودکار\n\nنوع قفل: %s\nشروع قفل: %s\nپایان قفل: %s", autoLockModeLabel(s.Mode), autoLockClock(s.StartHour, s.StartMinute), autoLockClock(s.EndHour, s.EndMinute))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockManageMarkup(index)})
}

func (h *Handler) showAutoLockEditStartHour(c tele.Context, index int) error {
	return c.Edit(panelWidthText("• ساعت شروع قفل خودکار را انتخاب نمایید"), &tele.SendOptions{ReplyMarkup: autoLockHourMarkup(fmt.Sprintf("ga:auto:edit:start-hour:%d", index), fmt.Sprintf("ga:auto:item:%d", index), 4)})
}

func (h *Handler) showAutoLockEditStartMinute(c tele.Context, index, hour int) error {
	return c.Edit(panelWidthText(fmt.Sprintf("• دقیقه شروع قفل خودکار را انتخاب نمایید\n\nساعت انتخاب‌شده: %s", autoLockClock(hour, 0))), &tele.SendOptions{ReplyMarkup: autoLockMinuteMarkup(fmt.Sprintf("ga:auto:edit:start-minute:%d:%d", index, hour), fmt.Sprintf("ga:auto:edit:back:start-hour:%d", index))})
}

func (h *Handler) showAutoLockEditEndHour(c tele.Context, index, sh, sm int) error {
	return c.Edit(panelWidthText(fmt.Sprintf("• ساعت پایان قفل خودکار را انتخاب نمایید\n\nشروع قفل: %s", autoLockClock(sh, sm))), &tele.SendOptions{ReplyMarkup: autoLockHourMarkup(fmt.Sprintf("ga:auto:edit:end-hour:%d:%d:%d", index, sh, sm), fmt.Sprintf("ga:auto:edit:back:start-minute:%d:%d", index, sh), 4)})
}

func (h *Handler) showAutoLockEditEndMinute(c tele.Context, index, sh, sm, eh int) error {
	return c.Edit(panelWidthText(fmt.Sprintf("• دقیقه پایان قفل خودکار را انتخاب نمایید\n\nشروع قفل: %s\nساعت پایان: %s", autoLockClock(sh, sm), autoLockClock(eh, 0))), &tele.SendOptions{ReplyMarkup: autoLockMinuteMarkup(fmt.Sprintf("ga:auto:edit:end-minute:%d:%d:%d:%d", index, sh, sm, eh), fmt.Sprintf("ga:auto:edit:back:end-hour:%d:%d:%d", index, sh, sm))})
}

func (h *Handler) showAutoLockPanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "تنظیمات قفل خودکار فقط برای مالک گروه و سازنده ربات است."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	schedules, err := loadAutoLockSchedules(ctx, repo)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خواندن برنامه‌های قفل خودکار ناموفق بود."})
	}
	enabled := advancedSettingOn(ctx, repo, autoLockEnabledKey)
	body := "• در این بخش شما قادر هستید زمان و حالت قفل خودکار را تنظیم نمایید.\n\nگروه در هر روز در ساعت تنظیمی قفل می‌شود."
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockPanelMarkup(enabled, schedules)})
}

func autoLockTimeSelectionText(startHour, startMinute, endHour, endMinute int, stage string) string {
	start := "--:--"
	end := "--:--"
	if startHour >= 0 {
		minute := "--"
		if startMinute >= 0 {
			minute = fmt.Sprintf("%02d", startMinute)
		}
		start = persianDigits(fmt.Sprintf("%02d:%s", startHour, minute))
	}
	if endHour >= 0 {
		minute := "--"
		if endMinute >= 0 {
			minute = fmt.Sprintf("%02d", endMinute)
		}
		end = persianDigits(fmt.Sprintf("%02d:%s", endHour, minute))
	}
	title := "ساعت شروع قفل خودکار را انتخاب نمایید"
	if stage == "mode" {
		title = ""
	} else if stage == "start-minute" {
		title = "دقیقه شروع قفل خودکار را انتخاب نمایید"
	} else if stage == "end-hour" {
		title = "ساعت پایان قفل خودکار را انتخاب نمایید"
	} else if stage == "end-minute" {
		title = "دقیقه پایان قفل خودکار را انتخاب نمایید"
	}
	if title == "" {
		return fmt.Sprintf("شروع قفل: %s\nپایان قفل: %s", start, end)
	}
	return fmt.Sprintf("• %s\n\nشروع قفل: %s\nپایان قفل: %s", title, start, end)
}

func (h *Handler) showAutoLockStartHour(c tele.Context) error {
	body := autoLockTimeSelectionText(-1, -1, -1, -1, "start-hour")
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockHourMarkup("ga:auto:start-hour", "ga:auto:back", 4)})
}

func (h *Handler) showAutoLockStartMinute(c tele.Context, startHour int) error {
	body := autoLockTimeSelectionText(startHour, -1, -1, -1, "start-minute")
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockMinuteMarkup(fmt.Sprintf("ga:auto:start-minute:%d", startHour), "ga:auto:back:start-hour")})
}

func (h *Handler) showAutoLockEndHour(c tele.Context, startHour, startMinute int) error {
	body := autoLockTimeSelectionText(startHour, startMinute, -1, -1, "end-hour")
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockHourMarkup(fmt.Sprintf("ga:auto:end-hour:%d:%d", startHour, startMinute), fmt.Sprintf("ga:auto:back:start-minute:%d:%d", startHour, startMinute), 4)})
}

func (h *Handler) showAutoLockEndMinute(c tele.Context, startHour, startMinute, endHour int) error {
	body := autoLockTimeSelectionText(startHour, startMinute, endHour, -1, "end-minute")
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockMinuteMarkup(fmt.Sprintf("ga:auto:end-minute:%d:%d:%d", startHour, startMinute, endHour), fmt.Sprintf("ga:auto:back:end-hour:%d:%d:%d", startHour, startMinute, endHour))})
}

func (h *Handler) showAutoLockModeSelection(c tele.Context, startHour, startMinute, endHour, endMinute int) error {
	body := fmt.Sprintf("• لطفاً نوع قفل خودکار را انتخاب نمایید\n\nشروع قفل: %s\nپایان قفل: %s", autoLockClock(startHour, startMinute), autoLockClock(endHour, endMinute))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockModeMarkup(startHour, startMinute, endHour, endMinute)})
}

func (h *Handler) handleAutoLockCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}

	switch {
	case data == "ga:auto:open":
		return h.showAutoLockPanel(c)
	case data == "ga:auto:back":
		return h.showAutoLockPanel(c)
	case data == "ga:auto:back:panel":
		if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }; return h.showAdvancedSettings(c)
	case data == "ga:auto:back:start-hour":
		return h.showAutoLockStartHour(c)
	case strings.HasPrefix(data, "ga:auto:back:start-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:back:start-minute:"), ":")
		if len(parts) != 2 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		sh, e1 := strconv.Atoi(parts[0]); sm, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		return h.showAutoLockStartMinute(c, sh)
	case strings.HasPrefix(data, "ga:auto:back:end-hour:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:back:end-hour:"), ":")
		if len(parts) != 3 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		sh, e1 := strconv.Atoi(parts[0]); sm, e2 := strconv.Atoi(parts[1]); eh, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		return h.showAutoLockEndHour(c, sh, sm)
	case strings.HasPrefix(data, "ga:auto:back:end-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:back:end-minute:"), ":")
		if len(parts) != 3 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		sh, e1 := strconv.Atoi(parts[0]); sm, e2 := strconv.Atoi(parts[1]); eh, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 { return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."}) }
		return h.showAutoLockEndMinute(c, sh, sm, eh)
	case data == "ga:auto:add":
		return h.showAutoLockStartHour(c)
	case strings.HasPrefix(data, "ga:auto:item:set-mode:"):
		p:=strings.Split(strings.TrimPrefix(data,"ga:auto:item:set-mode:"),":"); if len(p)!=2{return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; i,e:=strconv.Atoi(p[0]); if e!=nil||i<0||!validAutoLockMode(p[1]){return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; db,err:=h.groups.Open(ctx,c.Chat().ID); if err!=nil{return c.Respond(&tele.CallbackResponse{Text:"خطا در ذخیره تنظیمات."})}; repo:=NewModerationRepository(db); schedules,err:=loadAutoLockSchedules(ctx,repo); if err!=nil||i>=len(schedules){return c.Respond(&tele.CallbackResponse{Text:"این برنامه دیگر در دسترس نیست."})}; schedules[i].Mode=p[1]; if err:=saveAutoLockSchedules(ctx,repo,schedules);err!=nil{return c.Respond(&tele.CallbackResponse{Text:"تغییر نوع قفل ذخیره نشد."})}; if err:=c.Respond(&tele.CallbackResponse{Text:"نوع قفل برنامه تغییر کرد."});err!=nil{return err}; return h.showAutoLockManage(c,i)
	case strings.HasPrefix(data, "ga:auto:item:mode:"):
		i,e:=strconv.Atoi(strings.TrimPrefix(data,"ga:auto:item:mode:")); if e!=nil||i<0{return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; return c.Edit(panelWidthText("• لطفاً نوع جدید قفل خودکار را انتخاب نمایید"),&tele.SendOptions{ReplyMarkup:autoLockEditModeMarkup(i)})
	case strings.HasPrefix(data, "ga:auto:item:time:"):
		i,e:=strconv.Atoi(strings.TrimPrefix(data,"ga:auto:item:time:")); if e!=nil||i<0{return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; return h.showAutoLockEditStartHour(c,i)
	case strings.HasPrefix(data, "ga:auto:item:"):
		i,e:=strconv.Atoi(strings.TrimPrefix(data,"ga:auto:item:")); if e!=nil||i<0{return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; return h.showAutoLockManage(c,i)
	case strings.HasPrefix(data, "ga:auto:delete:confirm:"):
		i,e:=strconv.Atoi(strings.TrimPrefix(data,"ga:auto:delete:confirm:")); if e!=nil||i<0{return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; db,err:=h.groups.Open(ctx,c.Chat().ID); if err!=nil{return c.Respond(&tele.CallbackResponse{Text:"خطا در حذف برنامه."})}; repo:=NewModerationRepository(db); schedules,err:=loadAutoLockSchedules(ctx,repo); if err!=nil||i>=len(schedules){return c.Respond(&tele.CallbackResponse{Text:"این برنامه دیگر در دسترس نیست."})}; schedules=append(schedules[:i],schedules[i+1:]...); if err:=saveAutoLockSchedules(ctx,repo,schedules);err!=nil{return c.Respond(&tele.CallbackResponse{Text:"حذف برنامه ناموفق بود."})}; if err:=c.Respond(&tele.CallbackResponse{Text:"برنامه قفل خودکار حذف شد."});err!=nil{return err}; return h.showAutoLockPanel(c)
	case strings.HasPrefix(data, "ga:auto:delete:"):
		i,e:=strconv.Atoi(strings.TrimPrefix(data,"ga:auto:delete:")); if e!=nil||i<0{return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; return c.Edit(panelWidthText("⚠️ آیا از حذف این برنامه قفل خودکار مطمئن هستید؟"),&tele.SendOptions{ReplyMarkup:autoLockDeleteMarkup(i)})
	case strings.HasPrefix(data, "ga:auto:edit:back:start-hour:"):
		i,e:=strconv.Atoi(strings.TrimPrefix(data,"ga:auto:edit:back:start-hour:")); if e!=nil||i<0{return c.Respond(&tele.CallbackResponse{Text:"برنامه معتبر نیست."})}; return h.showAutoLockEditStartHour(c,i)
	case strings.HasPrefix(data, "ga:auto:edit:back:start-minute:"):
		p:=strings.Split(strings.TrimPrefix(data,"ga:auto:edit:back:start-minute:"),":"); if len(p)!=2{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; i,e1:=strconv.Atoi(p[0]); sh,e2:=strconv.Atoi(p[1]); if e1!=nil||e2!=nil||i<0||sh<0||sh>23{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; return h.showAutoLockEditStartMinute(c,i,sh)
	case strings.HasPrefix(data, "ga:auto:edit:back:end-hour:"):
		p:=strings.Split(strings.TrimPrefix(data,"ga:auto:edit:back:end-hour:"),":"); if len(p)!=3{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; i,e1:=strconv.Atoi(p[0]); sh,e2:=strconv.Atoi(p[1]); sm,e3:=strconv.Atoi(p[2]); if e1!=nil||e2!=nil||e3!=nil||i<0||sh<0||sh>23||sm<0||sm>59{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; return h.showAutoLockEditEndHour(c,i,sh,sm)
	case strings.HasPrefix(data, "ga:auto:edit:start-hour:"):
		p:=strings.Split(strings.TrimPrefix(data,"ga:auto:edit:start-hour:"),":"); if len(p)!=2{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; i,e1:=strconv.Atoi(p[0]); hr,e2:=strconv.Atoi(p[1]); if e1!=nil||e2!=nil||i<0||hr<0||hr>23{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; return h.showAutoLockEditStartMinute(c,i,hr)
	case strings.HasPrefix(data, "ga:auto:edit:start-minute:"):
		p:=strings.Split(strings.TrimPrefix(data,"ga:auto:edit:start-minute:"),":"); if len(p)!=3{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; i,e1:=strconv.Atoi(p[0]); sh,e2:=strconv.Atoi(p[1]); sm,e3:=strconv.Atoi(p[2]); if e1!=nil||e2!=nil||e3!=nil||i<0||sh<0||sh>23||sm<0||sm>59{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; return h.showAutoLockEditEndHour(c,i,sh,sm)
	case strings.HasPrefix(data, "ga:auto:edit:end-hour:"):
		p:=strings.Split(strings.TrimPrefix(data,"ga:auto:edit:end-hour:"),":"); if len(p)!=4{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; i,e1:=strconv.Atoi(p[0]); sh,e2:=strconv.Atoi(p[1]); sm,e3:=strconv.Atoi(p[2]); eh,e4:=strconv.Atoi(p[3]); if e1!=nil||e2!=nil||e3!=nil||e4!=nil||i<0||sh<0||sh>23||sm<0||sm>59||eh<0||eh>23{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; return h.showAutoLockEditEndMinute(c,i,sh,sm,eh)
	case strings.HasPrefix(data, "ga:auto:edit:end-minute:"):
		p:=strings.Split(strings.TrimPrefix(data,"ga:auto:edit:end-minute:"),":"); if len(p)!=5{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; i,e1:=strconv.Atoi(p[0]); sh,e2:=strconv.Atoi(p[1]); sm,e3:=strconv.Atoi(p[2]); eh,e4:=strconv.Atoi(p[3]); em,e5:=strconv.Atoi(p[4]); if e1!=nil||e2!=nil||e3!=nil||e4!=nil||e5!=nil||i<0||sh<0||sh>23||sm<0||sm>59||eh<0||eh>23||em<0||em>59{return c.Respond(&tele.CallbackResponse{Text:"زمان معتبر نیست."})}; db,err:=h.groups.Open(ctx,c.Chat().ID); if err!=nil{return c.Respond(&tele.CallbackResponse{Text:"خطا در ذخیره زمان."})}; repo:=NewModerationRepository(db); schedules,err:=loadAutoLockSchedules(ctx,repo); if err!=nil||i>=len(schedules){return c.Respond(&tele.CallbackResponse{Text:"این برنامه دیگر در دسترس نیست."})}; schedules[i].StartHour=sh; schedules[i].StartMinute=sm; schedules[i].EndHour=eh; schedules[i].EndMinute=em; if err:=saveAutoLockSchedules(ctx,repo,schedules);err!=nil{return c.Respond(&tele.CallbackResponse{Text:"ذخیره زمان جدید ناموفق بود."})}; if err:=c.Respond(&tele.CallbackResponse{Text:"زمان برنامه به‌روزرسانی شد."});err!=nil{return err}; return h.showAutoLockManage(c,i)
	case data == "ga:auto:toggle":
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."})
		}
		repo := NewModerationRepository(db)
		value := "on"
		if advancedSettingOn(ctx, repo, autoLockEnabledKey) {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, autoLockEnabledKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره وضعیت قفل خودکار ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockPanel(c)
	case strings.HasPrefix(data, "ga:auto:start-hour:"):
		hour, err := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:start-hour:"))
		if err != nil || hour < 0 || hour > 23 {
			return c.Respond(&tele.CallbackResponse{Text: "ساعت انتخاب‌شده معتبر نیست."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockStartMinute(c, hour)
	case strings.HasPrefix(data, "ga:auto:start-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:start-minute:"), ":")
		if len(parts) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."})
		}
		hour, e1 := strconv.Atoi(parts[0])
		minute, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
			return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockEndHour(c, hour, minute)
	case strings.HasPrefix(data, "ga:auto:end-hour:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:end-hour:"), ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 {
			return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockEndMinute(c, sh, sm, eh)
	case strings.HasPrefix(data, "ga:auto:end-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:end-minute:"), ":")
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		em, e4 := strconv.Atoi(parts[3])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 || em < 0 || em > 59 {
			return c.Respond(&tele.CallbackResponse{Text: "زمان انتخاب‌شده معتبر نیست."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockModeSelection(c, sh, sm, eh, em)
	case strings.HasPrefix(data, "ga:auto:mode:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:mode:"), ":")
		if len(parts) != 5 {
			return c.Respond(&tele.CallbackResponse{Text: "نوع قفل انتخاب‌شده معتبر نیست."})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		em, e4 := strconv.Atoi(parts[3])
		schedule := autoLockSchedule{StartHour: sh, StartMinute: sm, EndHour: eh, EndMinute: em, Mode: parts[4]}
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || !validAutoLockSchedule(schedule) {
			return c.Respond(&tele.CallbackResponse{Text: "زمان یا نوع قفل انتخاب‌شده معتبر نیست."})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "خطا در ذخیره تنظیمات."})
		}
		repo := NewModerationRepository(db)
		schedules, err := loadAutoLockSchedules(ctx, repo)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "خواندن برنامه‌های قبلی ناموفق بود."})
		}
		schedules = append(schedules, schedule)
		if err := saveAutoLockSchedules(ctx, repo, schedules); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ثبت برنامه قفل خودکار ناموفق بود."})
		}
		alert := fmt.Sprintf("ثبت زمان قفل خودکار انجام شد!\n\n• شروع: %s\n• پایان: %s\n\n• حالت: %s\n\n%s",
			autoLockClock(sh, sm), autoLockClock(eh, em), autoLockModeLabel(schedule.Mode), autoLockModeDescription(schedule.Mode))
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
			return err
		}
		return h.showAutoLockPanel(c)
	}
	return c.Respond(&tele.CallbackResponse{})
}
