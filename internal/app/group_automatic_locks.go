package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"strconv"
	"strings"
	"time"
)

// Source: auto_lock.go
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
	{Key: "delete_all", Label: msgCentralized00B326D7F7E6EEE1},
	{Key: "absolute", Label: msgCentralized0EF988F3C8342CF5},
	{Key: "text", Label: msgCentralizedAD07DCE19C782ECE},
	{Key: "media", Label: msgCentralized2C7E5BE27226EF8C},
}

type autoLockChatCommand string

const (
	autoLockChatEnable  autoLockChatCommand = "enable"
	autoLockChatDisable autoLockChatCommand = "disable"
	autoLockChatStatus  autoLockChatCommand = "status"
)

func parseAutoLockChatCommand(raw string) (autoLockChatCommand, bool) {
	command := strings.ToLower(strings.Join(strings.Fields(normalizeTelegramDigits(strings.TrimSpace(raw))), " "))
	switch command {
	case msgCentralized07DCBED89437893F, "setautolock":
		return autoLockChatEnable, true
	case msgCentralized34FDF25585748958, "remautolock":
		return autoLockChatDisable, true
	case msgCentralized20324DB07C5FE643, "autolockstatus":
		return autoLockChatStatus, true
	default:
		return "", false
	}
}

func (h *Handler) handleAutoLockChatCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseAutoLockChatCommand(c.Message().Text)
	if !matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralizedE553E9B918A21FA0)
	}
	repo := NewModerationRepository(db)
	message := ""
	switch command {
	case autoLockChatEnable:
		if err := repo.setGroupSetting(ctx, autoLockEnabledKey, "on"); err != nil {
			return true, h.replyGroup(c, msgCentralized1C0C1F945A661759)
		}
		message = msgCentralizedDBDCBD81B709E8FB
	case autoLockChatDisable:
		if err := repo.setGroupSetting(ctx, autoLockEnabledKey, "off"); err != nil {
			return true, h.replyGroup(c, msgCentralizedAA6A0F911E8CF7A8)
		}
		message = msgCentralizedD41928617D98029B
	case autoLockChatStatus:
		if advancedSettingOn(ctx, repo, autoLockEnabledKey) {
			message = msgCentralized9D203000D91E82CF
		} else {
			message = msgCentralizedCCE06917D608C6E6
		}
	}
	h.scheduleGroupMessageDeletion(c.Message(), 30*time.Second)
	return true, h.replyGroup(c, message)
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
				return msgCentralized8A91C8BC5025222D
			case "absolute":
				return msgCentralizedD1A0CDE02FD350AB
			case "text":
				return msgCentralized0F076782B598F9E3
			case "media":
				return msgCentralized235E8143282D4560
			}
		}
	}
	return msgCentralized76EDDA09222C9D24
}

func autoLockModeDescription(mode string) string {
	switch mode {
	case "delete_all":
		return msgCentralizedF5468AC36DD5A81A
	case "absolute":
		return msgCentralized527CE1241B56CEC6
	case "text":
		return msgCentralizedF9B4877801D30673
	case "media":
		return msgCentralized5E6141B56014637E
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
	return fmt.Sprintf(msgCentralized16EC3D170AB37EDE, autoLockClock(schedule.StartHour, schedule.StartMinute), autoLockClock(schedule.EndHour, schedule.EndMinute))
}

func autoLockPanelMarkup(enabled bool, schedules []autoLockSchedule) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggleLabel := msgCentralized462635C5FD45C32B
	toggleStyle := tele.ButtonStylePrimary
	if enabled {
		toggleLabel = msgCentralized464B5BC5FD651FFA
		toggleStyle = tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:auto:toggle", "")
	toggle.Style = toggleStyle
	rows := []tele.Row{m.Row(toggle)}
	// Keep saved schedules visible and editable even while the feature is disabled.
	for index, schedule := range schedules {
		label := fmt.Sprintf(msgCentralizedD4D1EB8D5079C164, persianDigits(strconv.Itoa(index+1)), autoLockModeLabel(schedule.Mode), autoLockSummary(schedule))
		item := m.Data(label, fmt.Sprintf("ga:auto:item:%d", index), "")
		item.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(item))
	}
	add := m.Data(msgCentralized8BC84C48A74482F8, "ga:auto:add", "")
	add.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(add))
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:auto:back:panel", "")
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
	back := m.Data(msgCentralizedBDFA6B8520918C8E, backData, "")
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
	back := m.Data(msgCentralizedBDFA6B8520918C8E, backData, "")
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
	back := m.Data(msgCentralizedBDFA6B8520918C8E, fmt.Sprintf("ga:auto:back:end-minute:%d:%d:%d", startHour, startMinute, endHour), "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func autoLockManageMarkup(index int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	mode := m.Data(msgCentralized3A223D3D37C57FD8, fmt.Sprintf("ga:auto:item:mode:%d", index), "")
	mode.Style = tele.ButtonStylePrimary
	times := m.Data(msgCentralized57DBC1E8C4D3FF82, fmt.Sprintf("ga:auto:item:time:%d", index), "")
	times.Style = tele.ButtonStylePrimary
	remove := m.Data(msgCentralized1F06DF6F43B08F3E, fmt.Sprintf("ga:auto:delete:%d", index), "")
	remove.Style = tele.ButtonStyleDanger
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:auto:back", "")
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
	back := m.Data(msgCentralizedBDFA6B8520918C8E, fmt.Sprintf("ga:auto:item:%d", index), "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func autoLockDeleteMarkup(index int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	confirm := m.Data(msgCentralized9C46D08BC7B638C3, fmt.Sprintf("ga:auto:delete:confirm:%d", index), "")
	confirm.Style = tele.ButtonStyleDanger
	cancel := m.Data(msgPanelButton08, fmt.Sprintf("ga:auto:item:%d", index), "")
	cancel.Style = tele.ButtonStylePrimary
	m.Inline(m.Row(confirm), m.Row(cancel))
	return m
}

func (h *Handler) showAutoLockManage(c tele.Context, index int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	schedules, err := loadAutoLockSchedules(ctx, NewModerationRepository(db))
	if err != nil || index < 0 || index >= len(schedules) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE5ABB2E83F7E343C})
	}
	s := schedules[index]
	body := fmt.Sprintf(msgCentralized7161D4846FF69FEB, autoLockModeLabel(s.Mode), autoLockClock(s.StartHour, s.StartMinute), autoLockClock(s.EndHour, s.EndMinute))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockManageMarkup(index)})
}

func (h *Handler) showAutoLockEditStartHour(c tele.Context, index int) error {
	return c.Edit(panelWidthText(msgCentralized52AD9D80E4BDCFE4), &tele.SendOptions{ReplyMarkup: autoLockHourMarkup(fmt.Sprintf("ga:auto:edit:start-hour:%d", index), fmt.Sprintf("ga:auto:item:%d", index), 4)})
}

func (h *Handler) showAutoLockEditStartMinute(c tele.Context, index, hour int) error {
	return c.Edit(panelWidthText(fmt.Sprintf(msgCentralized4DF1A673FDC42026, autoLockClock(hour, 0))), &tele.SendOptions{ReplyMarkup: autoLockMinuteMarkup(fmt.Sprintf("ga:auto:edit:start-minute:%d:%d", index, hour), fmt.Sprintf("ga:auto:edit:back:start-hour:%d", index))})
}

func (h *Handler) showAutoLockEditEndHour(c tele.Context, index, sh, sm int) error {
	return c.Edit(panelWidthText(fmt.Sprintf(msgCentralized02C8BBBD48185327, autoLockClock(sh, sm))), &tele.SendOptions{ReplyMarkup: autoLockHourMarkup(fmt.Sprintf("ga:auto:edit:end-hour:%d:%d:%d", index, sh, sm), fmt.Sprintf("ga:auto:edit:back:start-minute:%d:%d", index, sh), 4)})
}

func (h *Handler) showAutoLockEditEndMinute(c tele.Context, index, sh, sm, eh int) error {
	return c.Edit(panelWidthText(fmt.Sprintf(msgCentralized5D4D2B16058807F5, autoLockClock(sh, sm), autoLockClock(eh, 0))), &tele.SendOptions{ReplyMarkup: autoLockMinuteMarkup(fmt.Sprintf("ga:auto:edit:end-minute:%d:%d:%d:%d", index, sh, sm, eh), fmt.Sprintf("ga:auto:edit:back:end-hour:%d:%d:%d", index, sh, sm))})
}

func (h *Handler) showAutoLockPanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized8FB3DD67643124B4})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	schedules, err := loadAutoLockSchedules(ctx, repo)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5A2F245AEF67314A})
	}
	enabled := advancedSettingOn(ctx, repo, autoLockEnabledKey)
	body := msgCentralized967C5AD51848D690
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
	title := msgCentralizedD0DF91A4DAD7514E
	if stage == "mode" {
		title = ""
	} else if stage == "start-minute" {
		title = msgCentralized34DCC1766E6E6AF1
	} else if stage == "end-hour" {
		title = msgCentralized894D2758420E4C4E
	} else if stage == "end-minute" {
		title = msgCentralizedFC5635B6907A407F
	}
	if title == "" {
		return fmt.Sprintf(msgCentralized33861A7DAF92A4F7, start, end)
	}
	return fmt.Sprintf(msgCentralizedA1ABF1FF3D34C601, title, start, end)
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
	body := fmt.Sprintf(msgCentralized0AA50D91DED32934, autoLockClock(startHour, startMinute), autoLockClock(endHour, endMinute))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: autoLockModeMarkup(startHour, startMinute, endHour, endMinute)})
}

func (h *Handler) handleAutoLockCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}

	switch {
	case data == "ga:auto:open":
		return h.showAutoLockPanel(c)
	case data == "ga:auto:back":
		return h.showAutoLockPanel(c)
	case data == "ga:auto:back:panel":
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAdvancedSettings(c)
	case data == "ga:auto:back:start-hour":
		return h.showAutoLockStartHour(c)
	case strings.HasPrefix(data, "ga:auto:back:start-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:back:start-minute:"), ":")
		if len(parts) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		return h.showAutoLockStartMinute(c, sh)
	case strings.HasPrefix(data, "ga:auto:back:end-hour:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:back:end-hour:"), ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		return h.showAutoLockEndHour(c, sh, sm)
	case strings.HasPrefix(data, "ga:auto:back:end-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:back:end-minute:"), ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		return h.showAutoLockEndMinute(c, sh, sm, eh)
	case data == "ga:auto:add":
		return h.showAutoLockStartHour(c)
	case strings.HasPrefix(data, "ga:auto:item:set-mode:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:auto:item:set-mode:"), ":")
		if len(p) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		i, e := strconv.Atoi(p[0])
		if e != nil || i < 0 || !validAutoLockMode(p[1]) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
		}
		repo := NewModerationRepository(db)
		schedules, err := loadAutoLockSchedules(ctx, repo)
		if err != nil || i >= len(schedules) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE5ABB2E83F7E343C})
		}
		schedules[i].Mode = p[1]
		if err := saveAutoLockSchedules(ctx, repo, schedules); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE340C50A3AAE3E33})
		}
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized895AF59FA0BA21D3}); err != nil {
			return err
		}
		return h.showAutoLockManage(c, i)
	case strings.HasPrefix(data, "ga:auto:item:mode:"):
		i, e := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:item:mode:"))
		if e != nil || i < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		return c.Edit(panelWidthText(msgCentralized4481A88EB3DEE1D4), &tele.SendOptions{ReplyMarkup: autoLockEditModeMarkup(i)})
	case strings.HasPrefix(data, "ga:auto:item:time:"):
		i, e := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:item:time:"))
		if e != nil || i < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		return h.showAutoLockEditStartHour(c, i)
	case strings.HasPrefix(data, "ga:auto:item:"):
		i, e := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:item:"))
		if e != nil || i < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		return h.showAutoLockManage(c, i)
	case strings.HasPrefix(data, "ga:auto:delete:confirm:"):
		i, e := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:delete:confirm:"))
		if e != nil || i < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized7933A551A6D69D7F})
		}
		repo := NewModerationRepository(db)
		schedules, err := loadAutoLockSchedules(ctx, repo)
		if err != nil || i >= len(schedules) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE5ABB2E83F7E343C})
		}
		schedules = append(schedules[:i], schedules[i+1:]...)
		if err := saveAutoLockSchedules(ctx, repo, schedules); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized394ECA0A284A9303})
		}
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized0121E6021AD5CADD}); err != nil {
			return err
		}
		return h.showAutoLockPanel(c)
	case strings.HasPrefix(data, "ga:auto:delete:"):
		i, e := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:delete:"))
		if e != nil || i < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		return c.Edit(panelWidthText(msgCentralizedDEB8EC011C96F14F), &tele.SendOptions{ReplyMarkup: autoLockDeleteMarkup(i)})
	case strings.HasPrefix(data, "ga:auto:edit:back:start-hour:"):
		i, e := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:edit:back:start-hour:"))
		if e != nil || i < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF266E1835A6FBECD})
		}
		return h.showAutoLockEditStartHour(c, i)
	case strings.HasPrefix(data, "ga:auto:edit:back:start-minute:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:auto:edit:back:start-minute:"), ":")
		if len(p) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		i, e1 := strconv.Atoi(p[0])
		sh, e2 := strconv.Atoi(p[1])
		if e1 != nil || e2 != nil || i < 0 || sh < 0 || sh > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		return h.showAutoLockEditStartMinute(c, i, sh)
	case strings.HasPrefix(data, "ga:auto:edit:back:end-hour:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:auto:edit:back:end-hour:"), ":")
		if len(p) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		i, e1 := strconv.Atoi(p[0])
		sh, e2 := strconv.Atoi(p[1])
		sm, e3 := strconv.Atoi(p[2])
		if e1 != nil || e2 != nil || e3 != nil || i < 0 || sh < 0 || sh > 23 || sm < 0 || sm > 59 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		return h.showAutoLockEditEndHour(c, i, sh, sm)
	case strings.HasPrefix(data, "ga:auto:edit:start-hour:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:auto:edit:start-hour:"), ":")
		if len(p) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		i, e1 := strconv.Atoi(p[0])
		hr, e2 := strconv.Atoi(p[1])
		if e1 != nil || e2 != nil || i < 0 || hr < 0 || hr > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		return h.showAutoLockEditStartMinute(c, i, hr)
	case strings.HasPrefix(data, "ga:auto:edit:start-minute:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:auto:edit:start-minute:"), ":")
		if len(p) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		i, e1 := strconv.Atoi(p[0])
		sh, e2 := strconv.Atoi(p[1])
		sm, e3 := strconv.Atoi(p[2])
		if e1 != nil || e2 != nil || e3 != nil || i < 0 || sh < 0 || sh > 23 || sm < 0 || sm > 59 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		return h.showAutoLockEditEndHour(c, i, sh, sm)
	case strings.HasPrefix(data, "ga:auto:edit:end-hour:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:auto:edit:end-hour:"), ":")
		if len(p) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		i, e1 := strconv.Atoi(p[0])
		sh, e2 := strconv.Atoi(p[1])
		sm, e3 := strconv.Atoi(p[2])
		eh, e4 := strconv.Atoi(p[3])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || i < 0 || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		return h.showAutoLockEditEndMinute(c, i, sh, sm, eh)
	case strings.HasPrefix(data, "ga:auto:edit:end-minute:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:auto:edit:end-minute:"), ":")
		if len(p) != 5 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		i, e1 := strconv.Atoi(p[0])
		sh, e2 := strconv.Atoi(p[1])
		sm, e3 := strconv.Atoi(p[2])
		eh, e4 := strconv.Atoi(p[3])
		em, e5 := strconv.Atoi(p[4])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || i < 0 || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 || em < 0 || em > 59 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEBBB467C91FF69D5})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized3812D2D0413BB595})
		}
		repo := NewModerationRepository(db)
		schedules, err := loadAutoLockSchedules(ctx, repo)
		if err != nil || i >= len(schedules) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE5ABB2E83F7E343C})
		}
		schedules[i].StartHour = sh
		schedules[i].StartMinute = sm
		schedules[i].EndHour = eh
		schedules[i].EndMinute = em
		if err := saveAutoLockSchedules(ctx, repo, schedules); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized46B750011A0E8387})
		}
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedDC5A75DFEC862275}); err != nil {
			return err
		}
		return h.showAutoLockManage(c, i)
	case data == "ga:auto:toggle":
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
		}
		repo := NewModerationRepository(db)
		value := "on"
		if advancedSettingOn(ctx, repo, autoLockEnabledKey) {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, autoLockEnabledKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedDA25ADE206FA19CF})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockPanel(c)
	case strings.HasPrefix(data, "ga:auto:start-hour:"):
		hour, err := strconv.Atoi(strings.TrimPrefix(data, "ga:auto:start-hour:"))
		if err != nil || hour < 0 || hour > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized87B2ED0D31ABB26E})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockStartMinute(c, hour)
	case strings.HasPrefix(data, "ga:auto:start-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:start-minute:"), ":")
		if len(parts) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		hour, e1 := strconv.Atoi(parts[0])
		minute, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockEndHour(c, hour, minute)
	case strings.HasPrefix(data, "ga:auto:end-hour:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:end-hour:"), ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockEndMinute(c, sh, sm, eh)
	case strings.HasPrefix(data, "ga:auto:end-minute:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:end-minute:"), ":")
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		em, e4 := strconv.Atoi(parts[3])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 || em < 0 || em > 59 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAutoLockModeSelection(c, sh, sm, eh, em)
	case strings.HasPrefix(data, "ga:auto:mode:"):
		parts := strings.Split(strings.TrimPrefix(data, "ga:auto:mode:"), ":")
		if len(parts) != 5 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized13AE5BFEA5A939A3})
		}
		sh, e1 := strconv.Atoi(parts[0])
		sm, e2 := strconv.Atoi(parts[1])
		eh, e3 := strconv.Atoi(parts[2])
		em, e4 := strconv.Atoi(parts[3])
		schedule := autoLockSchedule{StartHour: sh, StartMinute: sm, EndHour: eh, EndMinute: em, Mode: parts[4]}
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || !validAutoLockSchedule(schedule) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedCCB79D2AA8D31026})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
		}
		repo := NewModerationRepository(db)
		schedules, err := loadAutoLockSchedules(ctx, repo)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized53D145D564CE783D})
		}
		schedules = append(schedules, schedule)
		if err := saveAutoLockSchedules(ctx, repo, schedules); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFC1495A1A9B884D5})
		}
		alert := fmt.Sprintf(msgCentralizedE8E79552174E4A32,
			autoLockClock(sh, sm), autoLockClock(eh, em), autoLockModeLabel(schedule.Mode), autoLockModeDescription(schedule.Mode))
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
			return err
		}
		return h.showAutoLockPanel(c)
	}
	return c.Respond(&tele.CallbackResponse{})
}

// Source: auto_lock_runtime.go
const (
	autoLockRuntimeStateKey = "auto_lock_runtime_state"
	autoLockRuntimeModeKey  = "auto_lock_runtime_mode"
	autoLockNoticeLead      = 3 * time.Minute
	autoLockOpenMessageTTL  = 10 * time.Minute
	autoLockRuntimeInterval = 10 * time.Second
)

type autoLockRuntimeState struct {
	StartUnix      int64                   `json:"start_unix"`
	EndUnix        int64                   `json:"end_unix"`
	Phase          string                  `json:"phase"`
	AnnouncementID int                     `json:"announcement_id,omitempty"`
	LockMessageID  int                     `json:"lock_message_id,omitempty"`
	OpenMessageID  int                     `json:"open_message_id,omitempty"`
	OpenDeleteAt   int64                   `json:"open_delete_at,omitempty"`
	OriginalRights *MutePermissionSnapshot `json:"original_rights,omitempty"`
}

func autoLockScheduleKey(s autoLockSchedule) string {
	return fmt.Sprintf("%02d%02d-%02d%02d-%s", s.StartHour, s.StartMinute, s.EndHour, s.EndMinute, s.Mode)
}

func autoLockRuntimeStates(ctx context.Context, repo *ModerationRepository) (map[string]autoLockRuntimeState, error) {
	raw, err := repo.groupSetting(ctx, autoLockRuntimeStateKey)
	if err == sql.ErrNoRows || (err == nil && strings.TrimSpace(raw) == "") {
		return map[string]autoLockRuntimeState{}, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]autoLockRuntimeState
	if err := json.Unmarshal([]byte(raw), &states); err != nil {
		return nil, fmt.Errorf("decode automatic lock runtime state: %w", err)
	}
	if states == nil {
		states = map[string]autoLockRuntimeState{}
	}
	return states, nil
}

func saveAutoLockRuntimeStates(ctx context.Context, repo *ModerationRepository, states map[string]autoLockRuntimeState) error {
	raw, err := json.Marshal(states)
	if err != nil {
		return err
	}
	return repo.setGroupSetting(ctx, autoLockRuntimeStateKey, string(raw))
}

func autoLockOccurrence(now time.Time, schedule autoLockSchedule) (time.Time, time.Time, bool) {
	now = now.In(tehranLocation)
	var activeStart, activeEnd time.Time
	var nextStart, nextEnd time.Time
	for offset := -1; offset <= 1; offset++ {
		day := now.AddDate(0, 0, offset)
		start, end, err := autoLockScheduleWindow(day, schedule)
		if err != nil {
			continue
		}
		if !now.Before(start) && now.Before(end) {
			activeStart, activeEnd = start, end
			break
		}
		if now.Before(start) && (nextStart.IsZero() || start.Before(nextStart)) {
			nextStart, nextEnd = start, end
		}
	}
	if !activeStart.IsZero() {
		return activeStart, activeEnd, true
	}
	if !nextStart.IsZero() {
		return nextStart, nextEnd, true
	}
	return time.Time{}, time.Time{}, false
}

func autoLockMessageMatches(msg *tele.Message, mode string) bool {
	if msg == nil {
		return false
	}
	switch mode {
	case "delete_all":
		return len(groupMessageLockKeys(msg)) > 0
	case "text":
		return strings.TrimSpace(msg.Text) != "" || strings.TrimSpace(msg.Caption) != ""
	case "media":
		return msg.Photo != nil || msg.Video != nil || msg.Audio != nil ||
			msg.Voice != nil || msg.Document != nil || msg.Animation != nil ||
			msg.Sticker != nil || msg.VideoNote != nil
	default:
		return false
	}
}

func autoLockModePhrase(mode string) string {
	switch mode {
	case "delete_all":
		return msgCentralized5E88CC0ACC416E45
	case "absolute":
		return msgCentralized8FFCEEB7DC2255CE
	case "text":
		return msgCentralized8442CCD7E29DF33C
	case "media":
		return msgCentralizedFD9635C2D6C4A819
	default:
		return msgCentralized5E88CC0ACC416E45
	}
}

func autoLockAnnouncementText(schedule autoLockSchedule) string {
	return fmt.Sprintf(msgCentralized4C46BF32D535FB61, autoLockModePhrase(schedule.Mode))
}

func autoLockLockedText(schedule autoLockSchedule) string {
	return fmt.Sprintf(msgCentralizedA79045A29BD38B77,
		autoLockModePhrase(schedule.Mode),
		autoLockClock(schedule.StartHour, schedule.StartMinute),
		autoLockClock(schedule.EndHour, schedule.EndMinute))
}

const autoLockOpenedText = msgCentralizedF688950487EAA104

func (h *Handler) sendAutoLockGroupMessage(groupID int64, body string) (*tele.Message, error) {
	return h.bot.Send(&tele.Chat{ID: groupID}, body, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) deleteAutoLockMessage(groupID int64, messageID int) {
	if messageID <= 0 {
		return
	}
	if err := h.bot.Delete(&tele.Message{ID: messageID, Chat: &tele.Chat{ID: groupID}}); err != nil && h.log != nil {
		h.log.Warn("delete automatic lock notice", "group_id", groupID, "message_id", messageID, "error", err)
	}
}

func (h *Handler) setAutoLockDefaultPermissions(groupID int64, rights tele.Rights) error {
	_, err := h.bot.Raw("setChatPermissions", map[string]interface{}{
		"chat_id": groupID, "permissions": rights,
	})
	return err
}

func (h *Handler) applyAutoLockMode(ctx context.Context, groupID int64, repo *ModerationRepository, schedule autoLockSchedule, state *autoLockRuntimeState) error {
	if schedule.Mode == "absolute" {
		if state.OriginalRights == nil {
			rights, err := h.defaultMemberRights(groupID)
			if err != nil {
				return fmt.Errorf("read original group permissions: %w", err)
			}
			snapshot := muteSnapshotFromRights(rights)
			state.OriginalRights = &snapshot
		}
		if err := h.setAutoLockDefaultPermissions(groupID, mutedMemberRights()); err != nil {
			return fmt.Errorf("restrict group permissions: %w", err)
		}
	}
	if err := repo.setGroupSetting(ctx, autoLockRuntimeModeKey, schedule.Mode); err != nil {
		if schedule.Mode == "absolute" && state.OriginalRights != nil {
			_ = h.setAutoLockDefaultPermissions(groupID, rightsFromMuteSnapshot(*state.OriginalRights))
		}
		return err
	}
	return nil
}

func (h *Handler) restoreAutoLockMode(ctx context.Context, groupID int64, repo *ModerationRepository, state autoLockRuntimeState) error {
	var firstErr error
	if state.OriginalRights != nil {
		if err := h.setAutoLockDefaultPermissions(groupID, rightsFromMuteSnapshot(*state.OriginalRights)); err != nil {
			firstErr = fmt.Errorf("restore group permissions: %w", err)
		}
	}
	if err := repo.setGroupSetting(ctx, autoLockRuntimeModeKey, ""); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func (h *Handler) finishAutoLockOccurrence(ctx context.Context, groupID int64, repo *ModerationRepository, key string, state autoLockRuntimeState, states map[string]autoLockRuntimeState, now time.Time) {
	if err := h.restoreAutoLockMode(ctx, groupID, repo, state); err != nil {
		h.log.Error("restore automatic group lock", "group_id", groupID, "error", err)
		return
	}
	h.deleteAutoLockMessage(groupID, state.LockMessageID)
	message, err := h.sendAutoLockGroupMessage(groupID, autoLockOpenedText)
	if err != nil {
		h.log.Error("send automatic group unlock notice", "group_id", groupID, "error", err)
		return
	}
	state.Phase = "open"
	state.OpenMessageID = message.ID
	state.OpenDeleteAt = now.Add(autoLockOpenMessageTTL).Unix()
	state.LockMessageID = 0
	state.AnnouncementID = 0
	state.OriginalRights = nil
	states[key] = state
	if err := saveAutoLockRuntimeStates(ctx, repo, states); err != nil {
		h.log.Error("save automatic group unlock state", "group_id", groupID, "error", err)
	}
}

func (h *Handler) cleanupAutoLockOccurrence(ctx context.Context, groupID int64, repo *ModerationRepository, key string, state autoLockRuntimeState, states map[string]autoLockRuntimeState) {
	if state.Phase == "locked" {
		if err := h.restoreAutoLockMode(ctx, groupID, repo, state); err != nil {
			h.log.Error("restore stale automatic group lock", "group_id", groupID, "error", err)
			return
		}
	}
	h.deleteAutoLockMessage(groupID, state.AnnouncementID)
	h.deleteAutoLockMessage(groupID, state.LockMessageID)
	if state.Phase == "open" {
		h.deleteAutoLockMessage(groupID, state.OpenMessageID)
	}
	delete(states, key)
}

func (h *Handler) processAutoLockGroup(ctx context.Context, groupID int64, now time.Time) {
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		h.log.Warn("open group database for automatic lock", "group_id", groupID, "error", err)
		return
	}
	repo := NewModerationRepository(db)
	states, err := autoLockRuntimeStates(ctx, repo)
	if err != nil {
		h.log.Error("read automatic lock runtime state", "group_id", groupID, "error", err)
		return
	}
	schedules, err := loadAutoLockSchedules(ctx, repo)
	if err != nil {
		h.log.Error("read automatic lock schedules", "group_id", groupID, "error", err)
		return
	}
	enabled := advancedSettingOn(ctx, repo, autoLockEnabledKey)
	if !enabled {
		for key, state := range states {
			h.cleanupAutoLockOccurrence(ctx, groupID, repo, key, state, states)
		}
		_ = saveAutoLockRuntimeStates(ctx, repo, states)
		return
	}

	validKeys := make(map[string]struct{}, len(schedules))
	for _, schedule := range schedules {
		key := autoLockScheduleKey(schedule)
		validKeys[key] = struct{}{}
	}
	statesChanged := false
	for key, state := range states {
		if state.Phase == "locked" && now.Unix() >= state.EndUnix {
			h.finishAutoLockOccurrence(ctx, groupID, repo, key, state, states, now)
			continue
		}
		if _, ok := validKeys[key]; !ok && state.Phase != "open" {
			h.cleanupAutoLockOccurrence(ctx, groupID, repo, key, state, states)
			statesChanged = true
		}
		if state.Phase == "open" && now.Unix() >= state.OpenDeleteAt {
			h.deleteAutoLockMessage(groupID, state.OpenMessageID)
			delete(states, key)
			statesChanged = true
		}
	}
	if statesChanged {
		if err := saveAutoLockRuntimeStates(ctx, repo, states); err != nil {
			h.log.Error("save automatic lock cleanup state", "group_id", groupID, "error", err)
		}
	}

	now = now.In(tehranLocation)
	for _, schedule := range schedules {
		key := autoLockScheduleKey(schedule)
		start, end, ok := autoLockOccurrence(now, schedule)
		if !ok {
			continue
		}
		state := states[key]
		if state.Phase == "open" && now.Unix() < state.OpenDeleteAt {
			continue
		}
		if state.StartUnix != start.Unix() {
			if state.Phase == "locked" {
				h.cleanupAutoLockOccurrence(ctx, groupID, repo, key, state, states)
			}
			state = autoLockRuntimeState{StartUnix: start.Unix(), EndUnix: end.Unix()}
		}
		switch {
		case !now.Before(start) && now.Before(end):
			if state.Phase != "locked" {
				h.deleteAutoLockMessage(groupID, state.AnnouncementID)
				if schedule.Mode == "absolute" && state.OriginalRights == nil {
					rights, rightsErr := h.defaultMemberRights(groupID)
					if rightsErr != nil {
						h.log.Error("read group permissions before automatic lock", "group_id", groupID, "error", rightsErr)
						continue
					}
					snapshot := muteSnapshotFromRights(rights)
					state.OriginalRights = &snapshot
					states[key] = state
					if saveErr := saveAutoLockRuntimeStates(ctx, repo, states); saveErr != nil {
						h.log.Error("persist original group permissions before automatic lock", "group_id", groupID, "error", saveErr)
						continue
					}
				}
				if err := h.applyAutoLockMode(ctx, groupID, repo, schedule, &state); err != nil {
					h.log.Error("apply automatic group lock", "group_id", groupID, "mode", schedule.Mode, "error", err)
					continue
				}
				message, sendErr := h.sendAutoLockGroupMessage(groupID, autoLockLockedText(schedule))
				if sendErr != nil {
					h.log.Error("send automatic group lock notice", "group_id", groupID, "error", sendErr)
					_ = h.restoreAutoLockMode(ctx, groupID, repo, state)
					continue
				}
				state.Phase = "locked"
				state.LockMessageID = message.ID
				state.AnnouncementID = 0
				states[key] = state
				_ = saveAutoLockRuntimeStates(ctx, repo, states)
			}
		case now.Before(start) && !now.Before(start.Add(-autoLockNoticeLead)):
			if state.Phase == "" {
				message, sendErr := h.sendAutoLockGroupMessage(groupID, autoLockAnnouncementText(schedule))
				if sendErr != nil {
					h.log.Error("send automatic group lock warning", "group_id", groupID, "error", sendErr)
					continue
				}
				state.Phase = "announced"
				state.AnnouncementID = message.ID
				states[key] = state
				_ = saveAutoLockRuntimeStates(ctx, repo, states)
			}
		}
	}
}

func (h *Handler) runAutoLockScheduler(ctx context.Context) {
	ticker := time.NewTicker(autoLockRuntimeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			registered, regErr := h.owners.GroupChatIDs(runCtx)
			provisioned, provisionErr := h.groups.ProvisionedChatIDs()
			if regErr != nil && provisionErr != nil {
				h.log.Error("load groups for automatic lock", "registered_error", regErr, "provisioned_error", provisionErr)
				cancel()
				continue
			}
			for _, groupID := range mergeUniqueGroupIDs(registered, provisioned) {
				h.processAutoLockGroup(runCtx, groupID, now)
			}
			cancel()
		}
	}
}

func autoLockSchedulesOverlap(schedules []autoLockSchedule) bool {
	base := time.Date(2026, time.January, 5, 0, 0, 0, 0, tehranLocation)
	for i := 0; i < len(schedules); i++ {
		for j := i + 1; j < len(schedules); j++ {
			for leftDay := -1; leftDay <= 1; leftDay++ {
				leftStart, leftEnd, err := autoLockScheduleWindow(base.AddDate(0, 0, leftDay), schedules[i])
				if err != nil {
					continue
				}
				for rightDay := -1; rightDay <= 1; rightDay++ {
					rightStart, rightEnd, err := autoLockScheduleWindow(base.AddDate(0, 0, rightDay), schedules[j])
					if err != nil {
						continue
					}
					if leftStart.Before(rightEnd) && rightStart.Before(leftEnd) {
						return true
					}
				}
			}
		}
	}
	return false
}

// Source: burst.go
const (
	burstEnabledKey         = "burst_message_enabled"
	burstModeKey            = "burst_message_mode"
	burstCountKey           = "burst_message_count"
	burstMuteMinutesKey     = "burst_message_mute_minutes"
	defaultBurstCount       = 7
	minimumBurstCount       = 2
	maximumBurstCount       = 100
	defaultBurstMuteMinutes = 5
	minimumBurstMuteMinutes = 1
	maximumBurstMuteMinutes = 60
	burstMessageInterval    = 3 * time.Second
)

type burstChatAction string

const (
	burstChatEnable   burstChatAction = "enable"
	burstChatDisable  burstChatAction = "disable"
	burstChatSetMode  burstChatAction = "set_mode"
	burstChatSetCount burstChatAction = "set_count"
)

type burstChatCommand struct {
	Action burstChatAction
	Mode   string
	Count  int
}

func parseBurstChatCommand(raw string) (burstChatCommand, bool) {
	text := strings.ToLower(strings.Join(strings.Fields(normalizeTelegramDigits(strings.TrimSpace(raw))), " "))
	switch text {
	case msgCentralizedF0213A7AF6EE6E16, "flood on":
		return burstChatCommand{Action: burstChatEnable}, true
	case msgCentralized5D406AC1684C64D5, msgCentralized5AEF32B7251C8E79, "flood off":
		return burstChatCommand{Action: burstChatDisable}, true
	case msgCentralizedE70F362816585994, "floodmode mute":
		return burstChatCommand{Action: burstChatSetMode, Mode: "permanent_mute"}, true
	case msgCentralizedA86ED934D61EA9CF, "floodmode tmute", "floodmode temporarymute":
		return burstChatCommand{Action: burstChatSetMode, Mode: "temporary_mute"}, true
	case msgCentralizedF1B6C5873ADFFDC0, "floodmode ban":
		return burstChatCommand{Action: burstChatSetMode, Mode: "ban"}, true
	}
	fields := strings.Fields(text)
	if len(fields) == 3 && fields[0] == msgCentralized0E7A81ECF6032C57 && fields[1] == msgCentralized04FC98F9EC5DB66F {
		count, err := strconv.Atoi(fields[2])
		if err == nil {
			return burstChatCommand{Action: burstChatSetCount, Count: count}, true
		}
	}
	if len(fields) == 2 && fields[0] == "floodcount" {
		count, err := strconv.Atoi(fields[1])
		if err == nil {
			return burstChatCommand{Action: burstChatSetCount, Count: count}, true
		}
	}
	return burstChatCommand{}, false
}

func (h *Handler) handleBurstChatCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseBurstChatCommand(c.Message().Text)
	if !matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized10EC58F0A6977749)
	}
	repo := NewModerationRepository(db)
	var message string
	switch command.Action {
	case burstChatEnable:
		if err := repo.setGroupSetting(ctx, burstEnabledKey, "on"); err != nil {
			return true, h.replyGroup(c, msgCentralized3E2A1A9F130E358F)
		}
		message = msgCentralized6656B380D460085E
	case burstChatDisable:
		if err := repo.setGroupSetting(ctx, burstEnabledKey, "off"); err != nil {
			return true, h.replyGroup(c, msgCentralizedF2929D50D37EBFD4)
		}
		message = msgCentralized982090E01FDAA08F
	case burstChatSetMode:
		if err := repo.setGroupSetting(ctx, burstModeKey, command.Mode); err != nil {
			return true, h.replyGroup(c, msgCentralizedF3612D7A85DFB0E0)
		}
		switch command.Mode {
		case "permanent_mute":
			message = msgCentralized87F4946C76201508
		case "temporary_mute":
			message = msgCentralized8B47D964E04D7BFD
		case "ban":
			message = msgCentralizedD13F307FC28CA168
		}
	case burstChatSetCount:
		if command.Count < minimumBurstCount || command.Count > maximumBurstCount {
			return true, h.replyGroup(c, msgCentralized5DAC30AEA8B94165)
		}
		if err := repo.setGroupSetting(ctx, burstCountKey, strconv.Itoa(command.Count)); err != nil {
			return true, h.replyGroup(c, msgCentralized1D898C1705E3A634)
		}
		message = fmt.Sprintf(msgCentralizedFFA69DE8F9CFBF76, persianDigits(strconv.Itoa(command.Count)))
	}
	return true, h.replyGroup(c, message)
}

type burstWindow struct {
	Count      int
	Last       time.Time
	MessageIDs []int
	Triggered  bool
}

func formatBurstMuteDuration(minutes int) string {
	return fmt.Sprintf(msgCentralizedB68B8A2B07F00E86, minutes)
}

func burstNextCount(current int, last, now time.Time) int {
	if last.IsZero() || now.Before(last) || now.Sub(last) >= burstMessageInterval {
		return 1
	}
	return current + 1
}

func burstSettingsMarkup(enabled bool, mode string, count, muteMinutes int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggleLabel, toggleStyle := msgCentralized11E12C198FF3507E, tele.ButtonStylePrimary
	if enabled {
		toggleLabel, toggleStyle = msgCentralized11A0D6198FBCDA67, tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:burst:toggle", "")
	toggle.Style = toggleStyle
	rows := []tele.Row{m.Row(toggle)}
	if enabled {
		banLabel, muteLabel, tempLabel := msgCentralized3E89C100C75DA202, msgCentralized3D4A89BA73D544DE, msgCentralized3400C3F9DD4FE719
		banStyle, muteStyle, tempStyle := tele.ButtonStylePrimary, tele.ButtonStylePrimary, tele.ButtonStylePrimary
		switch mode {
		case "ban":
			banLabel, banStyle = banLabel+" ✅", tele.ButtonStyleSuccess
		case "permanent_mute":
			muteLabel, muteStyle = muteLabel+" ✅", tele.ButtonStyleSuccess
		case "temporary_mute":
			tempLabel, tempStyle = tempLabel+" ✅", tele.ButtonStyleSuccess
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
		countHeading := m.Data(fmt.Sprintf(msgCentralizedC07CC57994C7D331, count), "ga:burst:noop", "")
		countHeading.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(countHeading))
		countLabel := m.Data(strconv.Itoa(count)+msgCentralized09606EAB2BE9EF59, "ga:burst:noop", "")
		countLabel.Style = tele.ButtonStylePrimary
		decrease := m.Data("━", "ga:burst:count:-", "")
		increase := m.Data("✚", "ga:burst:count:+", "")
		rows = append(rows, m.Row(decrease, countLabel, increase))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:burst:back", "")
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
	body := msgCentralized955E176B2561D499
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: burstSettingsMarkup(enabled, mode, count, muteMinutes)})
}

func (h *Handler) showBurstSettings(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	_, enabled, mode, count, muteMinutes, err := h.burstSettings(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized96B62DA51DF36BC5})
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	enabled := advancedSettingOn(ctx, repo, burstEnabledKey)
	value := "on"
	if enabled {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, burstEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized67E77E7BD9A67D7B})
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, burstModeKey, mode); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized67E77E7BD9A67D7B})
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized8C9001D78C33782D, ShowAlert: true})
	}
	if err := repo.setGroupSetting(ctx, burstCountKey, strconv.Itoa(count)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA62681AE519452B3})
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
		if minutes < 10 {
			minutes++
		} else {
			minutes += 5
		}
	} else if direction < 0 {
		if minutes > 10 {
			minutes -= 5
		} else {
			minutes--
		}
	}
	if minutes < minimumBurstMuteMinutes {
		return minimumBurstMuteMinutes
	}
	if minutes > maximumBurstMuteMinutes {
		return maximumBurstMuteMinutes
	}
	return minutes
}

func (h *Handler) adjustBurstDuration(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFCD1EFE286B5D42D})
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
		Username:   c.Sender().Username,
		Name:       strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName),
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
		notice = fmt.Sprintf(msgCentralized4E66DC366CE78D20, name)
	case "permanent_mute":
		notice = fmt.Sprintf(msgCentralized329FFE55BB2AF3AB, name)
	case "temporary_mute":
		notice = fmt.Sprintf(msgCentralized623E8A2C2FB2EA1D, name, formatWarningMuteDuration(muteMinutes))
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
