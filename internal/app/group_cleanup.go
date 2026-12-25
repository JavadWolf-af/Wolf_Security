package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gotd/td/tg"
	tele "gopkg.in/telebot.v4"
	"html"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// Source: group_cleanup.go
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
		return msgCentralizedB1F752409CBB6566
	case "text":
		return msgCentralizedC1D24D06F59445F1
	default:
		return msgHandleCreatorFlow33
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
		return fmt.Errorf(msgCentralized9318F6F32C0E6FC7)
	}
	seen := make(map[string]bool, len(schedules))
	for _, schedule := range schedules {
		if !validGroupCleanupSchedule(schedule) || seen[groupCleanupKey(schedule)] {
			return fmt.Errorf(msgCentralizedFF9FB476C88CDA02)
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
	label := msgCentralized2D1E71AA4956194E
	if enabled {
		label = msgCentralized2D4A5BAA497B2ED7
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
			item := m.Data(fmt.Sprintf(msgCentralizedE970C2C01F18ECCD, persianDigits(strconv.Itoa(i+1)), groupCleanupClock(schedule.Hour, schedule.Minute)),
				fmt.Sprintf("ga:cleanup:item:%d", i), "")
			item.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(item))
		}
		if len(schedules) < groupCleanupMaxSchedules {
			add := m.Data(msgCentralized066AA7A60230497A, "ga:cleanup:add", "")
			add.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(add))
		}
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:cleanup:back", "")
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
		{msgCentralized72A15DE770BB0D63, "pin"},
		{msgCentralized6E50D811119346DD, "text"},
		{msgCentralizedD7A267952A9D9DC8, "off"},
	} {
		btn := m.Data(item.label, fmt.Sprintf("ga:cleanup:report:%d:%d:%s", hour, minute, item.key), "")
		btn.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(btn))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:cleanup:back:minute:"+strconv.Itoa(hour), "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func groupCleanupDeleteMarkup(index int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	yes := m.Data(msgCentralized71C26F727147D938, fmt.Sprintf("ga:cleanup:delete:yes:%d", index), "")
	yes.Style = tele.ButtonStyleDanger
	no := m.Data(msgCentralized0EC5C3385453D140, "ga:cleanup:delete:no", "")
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE44AF16FEBE1FB6C})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	schedules, err := loadGroupCleanupSchedules(ctx, repo)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC945D83CC2C5DCC7})
	}
	body := msgCentralizedAC706BF5771875EF
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupPanelMarkup(advancedSettingOn(ctx, repo, groupCleanupEnabledKey), schedules)})
}

func (h *Handler) showGroupCleanupStartHour(c tele.Context) error {
	body := msgCentralizedABE6958B7E61AC6D
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupHourMarkup()})
}

func (h *Handler) showGroupCleanupStartMinute(c tele.Context, hour int) error {
	body := fmt.Sprintf(msgCentralized6527B585ED4C2EEE, groupCleanupClock(hour, 0)[:2]+":--")
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupMinuteMarkup(hour)})
}

func (h *Handler) showGroupCleanupReport(c tele.Context, hour, minute int) error {
	body := fmt.Sprintf(msgCentralizedD44923BE35BC3BA3, groupCleanupClock(hour, minute))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: groupCleanupReportMarkup(hour, minute)})
}

func (h *Handler) showGroupCleanupDeleteConfirm(c tele.Context, index int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF31D6BF2A02FDEF1})
	}
	schedules, err := loadGroupCleanupSchedules(ctx, NewModerationRepository(db))
	if err != nil || index < 0 || index >= len(schedules) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4420FFB866F87CFE})
	}
	body := fmt.Sprintf(msgCentralized6943E17845219415, groupCleanupClock(schedules[index].Hour, schedules[index].Minute))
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
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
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
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized87B2ED0D31ABB26E})
			}
			if err := c.Respond(&tele.CallbackResponse{}); err != nil {
				return err
			}
			return h.showGroupCleanupStartMinute(c, hour)
		default:
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized387A999D2396736C})
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF0B6B6D9C22698B3})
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
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized911C68EC844F5D25})
			}
			if err := repo.setGroupSetting(ctx, groupCleanupTrackingSince, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized0F3DFFD6CE48F80E})
			}
		}
		if err := repo.setGroupSetting(ctx, groupCleanupEnabledKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC9ADDF22E5C330F0})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showGroupCleanupPanel(c)
	case data == "ga:cleanup:add":
		schedules, err := loadGroupCleanupSchedules(ctx, repo)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB5D0952C338122FB})
		}
		if len(schedules) >= groupCleanupMaxSchedules {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized9318F6F32C0E6FC7, ShowAlert: true})
		}
		return h.showGroupCleanupStartHour(c)
	case data == "ga:cleanup:back:hour":
		return h.showGroupCleanupStartHour(c)
	case strings.HasPrefix(data, "ga:cleanup:back:minute:"):
		hour, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:back:minute:"))
		if e != nil || hour < 0 || hour > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized87B2ED0D31ABB26E})
		}
		return h.showGroupCleanupStartMinute(c, hour)
	case strings.HasPrefix(data, "ga:cleanup:hour:"):
		hour, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:hour:"))
		if e != nil || hour < 0 || hour > 23 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized87B2ED0D31ABB26E})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showGroupCleanupStartMinute(c, hour)
	case strings.HasPrefix(data, "ga:cleanup:minute:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:cleanup:minute:"), ":")
		if len(p) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		hour, e1 := strconv.Atoi(p[0])
		minute, e2 := strconv.Atoi(p[1])
		if e1 != nil || e2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC6F488F3D50F8A9F})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showGroupCleanupReport(c, hour, minute)
	case strings.HasPrefix(data, "ga:cleanup:report:"):
		p := strings.Split(strings.TrimPrefix(data, "ga:cleanup:report:"), ":")
		if len(p) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized063EF513CCB41E49})
		}
		hour, e1 := strconv.Atoi(p[0])
		minute, e2 := strconv.Atoi(p[1])
		schedule := groupCleanupSchedule{Hour: hour, Minute: minute, Report: p[2]}
		if e1 != nil || e2 != nil || !validGroupCleanupSchedule(schedule) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedCEFAA0B85BC3BF0A})
		}
		schedules, err := loadGroupCleanupSchedules(ctx, repo)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized53D145D564CE783D})
		}
		if len(schedules) >= groupCleanupMaxSchedules {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized9318F6F32C0E6FC7, ShowAlert: true})
		}
		schedules = append(schedules, schedule)
		if err := saveGroupCleanupSchedules(ctx, repo, schedules); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
		}
		if advancedSetting(ctx, repo, groupCleanupTrackingSince, "") == "" {
			_ = repo.setGroupSetting(ctx, groupCleanupTrackingSince, strconv.FormatInt(time.Now().Unix(), 10))
		}
		alert := fmt.Sprintf(msgCentralized064E006CAF5129F3,
			groupCleanupClock(hour, minute), persianDigits(strconv.Itoa(len(schedules))), groupCleanupReportLabel(schedule.Report))
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
			return err
		}
		return h.showGroupCleanupPanel(c)
	case strings.HasPrefix(data, "ga:cleanup:item:"):
		index, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:item:"))
		if e != nil || index < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedBE93244AE3F55FA7})
		}
		return h.showGroupCleanupDeleteConfirm(c, index)
	case data == "ga:cleanup:delete:no":
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showGroupCleanupPanel(c)
	case strings.HasPrefix(data, "ga:cleanup:delete:yes:"):
		index, e := strconv.Atoi(strings.TrimPrefix(data, "ga:cleanup:delete:yes:"))
		if e != nil || index < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedBE93244AE3F55FA7})
		}
		schedules, err := loadGroupCleanupSchedules(ctx, repo)
		if err != nil || index >= len(schedules) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized4420FFB866F87CFE})
		}
		schedules = append(schedules[:index], schedules[index+1:]...)
		if err := saveGroupCleanupSchedules(ctx, repo, schedules); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized5D9ABD3670D0CB39})
		}
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized97F3A7F5E6AD440C}); err != nil {
			return err
		}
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
	if err != nil {
		return
	}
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
	return fmt.Sprintf(msgCentralized2614424B29084780, groupCleanupClock(schedule.Hour, schedule.Minute))
}

const groupCleanupStartedText = msgCentralizedC7D3286CB1071906

func groupCleanupFinishedText(deleted int, schedule groupCleanupSchedule) string {
	return fmt.Sprintf(msgCentralized355ED6EEB7ACAF24, persianDigits(strconv.Itoa(deleted)), groupCleanupClock(schedule.Hour, schedule.Minute))
}

func (h *Handler) sendGroupCleanupNotice(groupID int64, body string, pin bool) (*tele.Message, error) {
	msg, err := h.bot.Send(&tele.Chat{ID: groupID}, body, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		return nil, err
	}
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
	type tracked struct {
		id int
		at int64
	}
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
	if err != nil {
		return
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, groupCleanupEnabledKey) {
		return
	}
	schedules, err := loadGroupCleanupSchedules(ctx, repo)
	if err != nil || len(schedules) == 0 {
		return
	}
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

// Source: group_cleanup_commands.go
const (
	groupCleanupDeleteMaxMessages   = 1000
	groupCleanupParticipantPageSize = 200
	groupCleanupParticipantMaxCount = 50000
	groupCleanupParticipantTimeout  = 3 * time.Minute
	groupCleanupDeleteInterval      = 40 * time.Millisecond
)

type groupCleanupTextCommand struct {
	Action   string
	Count    int
	ParseErr string
}

// parseGroupCleanupTextCommand deliberately recognizes only the exact cleanup
// commands. In particular, "حذف مدیر" and the moderation command "حذف <user>"
// keep their existing meanings.
// normalizeGroupCleanupCommandText removes invisible directional/formatting
// characters inserted by the guide's copyable command lines. It also strips
// the decorative arrow when a client copies the whole displayed line.
func normalizeGroupCleanupCommandText(raw string) string {
	raw = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) && r != '\u200c' {
			return -1
		}
		return r
	}, normalizeTelegramDigits(raw))
	raw = strings.TrimSpace(raw)
	raw = strings.TrimLeft(raw, "❯›»•")
	return strings.TrimSpace(raw)
}

func parseGroupCleanupTextCommand(raw string) (groupCleanupTextCommand, bool) {
	raw = normalizeGroupCleanupCommandText(raw)
	if raw == "" {
		return groupCleanupTextCommand{}, false
	}
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return groupCleanupTextCommand{}, false
	}

	joined := strings.Join(fields, " ")
	lowerJoined := strings.ToLower(joined)
	switch {
	case joined == msgCentralized574070D055DA7C8E || lowerJoined == "setautoclean":
		return groupCleanupTextCommand{Action: "auto_enable"}, true
	case joined == msgCentralizedB5FA8AF91EBEF67D || lowerJoined == "remautoclean":
		return groupCleanupTextCommand{Action: "auto_remove"}, true
	case joined == msgCentralizedCD482D3651DC8F8A || lowerJoined == "autoclean stats":
		return groupCleanupTextCommand{Action: "auto_status"}, true
	case joined == msgCentralized975EDECE858CB04A || lowerJoined == "clean restrictlist":
		return groupCleanupTextCommand{Action: "restricted"}, true
	case joined == msgCentralized52C625F2E73CF57A || lowerJoined == "clean banlist":
		return groupCleanupTextCommand{Action: "banned"}, true
	case joined == msgCentralized59427B7EBDCA0220 || lowerJoined == "clean blocklist":
		return groupCleanupTextCommand{Action: "blocklist"}, true
	case joined == msgCentralizedDA08E4D7361D0234 || lowerJoined == "clean fake":
		return groupCleanupTextCommand{Action: "fake"}, true
	case joined == msgCentralized555EC0B01E6B82C2 || lowerJoined == "clean nicknames":
		return groupCleanupTextCommand{Action: "nicknames"}, true
	case joined == msgCentralized0E5355F2ED6274E9 || joined == msgCentralizedBE8D415CF0F2A07F || joined == msgCentralizedF4FDD39064F5A28B || joined == msgCentralizedB4ABA17048A9F03F || joined == msgCentralizedEB1C33A3BCACF24B || lowerJoined == "clean bots":
		return groupCleanupTextCommand{Action: "bots"}, true
	case joined == msgCentralized5D229EE9A490F779 || joined == msgCentralized7DA7A3566E9E714D || lowerJoined == "clean deletelist":
		return groupCleanupTextCommand{Action: "deleted"}, true
	}

	deleteCommand := fields[0] == msgHandleCreatorFlow17 || strings.EqualFold(fields[0], "del")
	if deleteCommand && len(fields) == 2 {
		count, err := strconv.Atoi(fields[1])
		if err != nil {
			return groupCleanupTextCommand{}, false
		}
		command := groupCleanupTextCommand{Action: "delete_messages", Count: count}
		switch {
		case count <= 0:
			command.ParseErr = msgCentralized2FA476B67BA3636F
		case count > groupCleanupDeleteMaxMessages:
			command.ParseErr = fmt.Sprintf(msgCentralized12BE71E0957F4A02, persianDigits(strconv.Itoa(groupCleanupDeleteMaxMessages)))
		}
		return command, true
	}

	return groupCleanupTextCommand{}, false
}

// isGroupCleanupTextCommand is shared with the central management-command gate.
func isGroupCleanupTextCommand(raw string) bool {
	_, matched := parseGroupCleanupTextCommand(raw)
	return matched
}

func (h *Handler) handleGroupCleanupTextCommand(c tele.Context, raw string) (bool, error) {
	command, matched := parseGroupCleanupTextCommand(raw)
	if !matched {
		return false, nil
	}
	if c == nil || c.Chat() == nil || c.Sender() == nil {
		return true, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, msgCentralizedA043CFA8A43F5331)
	}

	switch command.Action {
	case "delete_messages":
		if command.ParseErr != "" {
			return true, h.replyGroup(c, "⚠️ "+command.ParseErr)
		}
		return true, h.startPreviousMessageDeletion(c, command.Count)
	case "auto_enable":
		return true, h.enableGroupCleanupFromCommand(c, ctx)
	case "auto_remove":
		return true, h.removeGroupCleanupFromCommand(c, ctx)
	case "auto_status":
		return true, h.showGroupCleanupStatusFromCommand(c, ctx)
	case "restricted", "banned", "blocklist", "bots", "fake", "deleted":
		return true, h.startTelegramParticipantCleanup(c, command.Action)
	case "nicknames":
		return true, h.replyGroup(c, msgCentralizedE189E95B7F2D576A)
	default:
		return false, nil
	}
}

func (h *Handler) enableGroupCleanupFromCommand(c tele.Context, ctx context.Context) error {
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized3D6B83E65E65969B)
	}
	repo := NewModerationRepository(db)
	schedules, err := loadGroupCleanupSchedules(ctx, repo)
	if err != nil {
		return h.replyGroup(c, msgCentralized2F44E738EA252225)
	}
	if len(schedules) == 0 {
		return h.replyGroup(c, msgCentralized7183A7AF76FA10C3)
	}
	if advancedSettingOn(ctx, repo, groupCleanupEnabledKey) {
		return h.replyGroup(c, msgCentralized14C54C9F0B03DBA5)
	}
	if _, err := repo.db.ExecContext(ctx, `DELETE FROM group_cleanup_messages`); err != nil {
		return h.replyGroup(c, msgCentralizedC785FD587E38240D)
	}
	if err := repo.setGroupSetting(ctx, groupCleanupTrackingSince, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
		return h.replyGroup(c, msgCentralized5198FFA57B962615)
	}
	if err := repo.setGroupSetting(ctx, groupCleanupEnabledKey, "on"); err != nil {
		return h.replyGroup(c, msgCentralizedF481C43A6D4ACB54)
	}
	return h.replyGroup(c, fmt.Sprintf(msgCentralizedF0F347ACF58A82C5, persianDigits(strconv.Itoa(len(schedules)))))
}

func (h *Handler) removeGroupCleanupFromCommand(c tele.Context, ctx context.Context) error {
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized3D6B83E65E65969B)
	}
	repo := NewModerationRepository(db)
	if err := repo.setGroupSetting(ctx, groupCleanupEnabledKey, "off"); err != nil {
		return h.replyGroup(c, msgCentralized204365CBCA1A20B1)
	}
	if err := saveGroupCleanupSchedules(ctx, repo, []groupCleanupSchedule{}); err != nil {
		return h.replyGroup(c, msgCentralizedD090C8F8748AE593)
	}
	_ = repo.setGroupSetting(ctx, groupCleanupTrackingSince, "")
	_, _ = repo.db.ExecContext(ctx, `DELETE FROM group_cleanup_messages`)
	return h.replyGroup(c, msgCentralized4BED03A29BE6CA59)
}

func (h *Handler) showGroupCleanupStatusFromCommand(c tele.Context, ctx context.Context) error {
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized62F6A1975CD8D14C)
	}
	repo := NewModerationRepository(db)
	schedules, err := loadGroupCleanupSchedules(ctx, repo)
	if err != nil {
		return h.replyGroup(c, msgCentralizedC24D8646F0637272)
	}
	status := msgCentralized56BEDB629E5A52BB
	if advancedSettingOn(ctx, repo, groupCleanupEnabledKey) {
		status = msgHandleCreatorFeatureButton09
	}
	var b strings.Builder
	fmt.Fprintf(&b, msgCentralized8B65A32F56CA43F4, status, persianDigits(strconv.Itoa(len(schedules))))
	if len(schedules) == 0 {
		b.WriteString(msgCentralized9B925DB22111966D)
	} else {
		b.WriteString(msgCentralized744C7D134F01D381)
		for i, schedule := range schedules {
			fmt.Fprintf(&b, msgCentralized6FF07DDEEE5230C3, persianDigits(strconv.Itoa(i+1)), groupCleanupClock(schedule.Hour, schedule.Minute), groupCleanupReportLabel(schedule.Report))
		}
	}
	sent, sendErr := h.bot.Send(c.Chat(), b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if sendErr == nil {
		h.scheduleGroupMessageDeletion(sent, 30*time.Second)
	}
	return sendErr
}

func (h *Handler) startPreviousMessageDeletion(c tele.Context, count int) error {
	if count <= 0 || count > groupCleanupDeleteMaxMessages {
		return h.replyGroup(c, msgCentralized1CA94CB848292E22)
	}
	started, err := h.bot.Send(c.Chat(), fmt.Sprintf(msgCentralized7AE0FF8B31E9BDA3, persianDigits(strconv.Itoa(count))))
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(started, 30*time.Second)
	groupID := c.Chat().ID
	beforeMessageID := c.Message().ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), groupCleanupParticipantTimeout)
		defer cancel()
		deleted, attempted := h.deletePreviousGroupMessageIDs(ctx, groupID, beforeMessageID, count)
		body := fmt.Sprintf(msgCentralized249080B6456A2954,
			persianDigits(strconv.Itoa(deleted)), persianDigits(strconv.Itoa(count)))
		if deleted < count {
			body += fmt.Sprintf(msgCentralized17CF5BF612930E04,
				persianDigits(strconv.Itoa(attempted)))
		}
		if result, sendErr := h.bot.Send(&tele.Chat{ID: groupID}, body, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr == nil {
			h.scheduleGroupMessageDeletion(result, 30*time.Second)
		} else if h.log != nil {
			h.log.Warn("send manual group cleanup result", "group_id", groupID, "error", sendErr)
		}
	}()
	return nil
}

// deletePreviousGroupMessageIDs works from the command message's preceding
// message IDs. It does not need a history read, and counts only successful
// Bot API deletions. Telegram may reject IDs for old or non-deletable messages.
func (h *Handler) deletePreviousGroupMessageIDs(ctx context.Context, groupID int64, beforeMessageID, count int) (deleted, attempted int) {
	chat := &tele.Chat{ID: groupID}
	maxCandidates := count * 3
	consecutiveFailures := 0
	for offset := 1; offset <= maxCandidates && deleted < count; offset++ {
		if ctx.Err() != nil {
			break
		}
		messageID := beforeMessageID - offset
		if messageID <= 0 {
			break
		}
		attempted++
		if err := h.bot.Delete(&tele.Message{ID: messageID, Chat: chat}); err == nil {
			deleted++
			consecutiveFailures = 0
		} else {
			consecutiveFailures++
			// Stop after a run of failures: this usually means either that the
			// bot lacks delete rights or that the scan reached messages Telegram
			// will no longer let the bot delete.
			if consecutiveFailures >= 25 {
				break
			}
		}
		if offset < maxCandidates && deleted < count {
			select {
			case <-ctx.Done():
				return deleted, attempted
			case <-time.After(groupCleanupDeleteInterval):
			}
		}
	}
	return deleted, attempted
}

type mtprotoGroupParticipant struct {
	UserID       int64
	Username     string
	Name         string
	Bot          bool
	Deleted      bool
	Fake         bool
	Scam         bool
	Admin        bool
	Left         bool
	ViewMessages bool
}

var groupCleanupCommandRunning sync.Map

var errGroupCleanupListEmpty = errors.New("Telegram cleanup list is empty")

type telegramParticipantCleanupResultError struct {
	skipped int
	failed  int
}

func (e *telegramParticipantCleanupResultError) Error() string {
	if e.failed > 0 {
		return fmt.Sprintf(msgCentralized83C08BD02103844F, persianDigits(strconv.Itoa(e.failed)))
	}
	return msgCentralizedEF4526690E077B68
}

func isTelegramParticipantUnchangeable(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, fragment := range []string{
		"can't remove chat owner",
		"not enough rights",
		"chat_admin_required",
		"user is an administrator",
		"have no rights",
	} {
		if strings.Contains(message, fragment) {
			return true
		}
	}
	return false
}

func groupCleanupEmptyListMessage(action string) string {
	switch action {
	case "restricted":
		return msgCentralized977BCD4A8FF8BCEB
	case "banned", "blocklist":
		return msgCentralizedB9F3EA45E2A6106A
	case "bots":
		return msgCentralized43A57C355F851C16
	case "fake":
		return msgCentralized6B767A763DEFDEBB
	case "deleted":
		return msgCentralizedFEBB3C7A03FB3278
	default:
		return msgCentralized0D06022CEA638530
	}
}

func groupCleanupSuccessMessage(action string, count int) string {
	n := persianDigits(strconv.Itoa(count))
	switch action {
	case "restricted":
		return fmt.Sprintf(msgCentralizedB116852C28DDC79D, n)
	case "banned", "blocklist":
		return fmt.Sprintf(msgCentralized1B37FDC54209D9AB, n)
	case "bots":
		return fmt.Sprintf(msgCentralized54CD4F9F0FDAA91E, n)
	case "fake":
		return fmt.Sprintf(msgCentralizedDBFC35726B6F30B6, n)
	case "deleted":
		return fmt.Sprintf(msgCentralizedF5A4D3F10E51C6C0, n)
	default:
		return fmt.Sprintf(msgCentralized7E7D39BA1263AF9E, n)
	}
}

func (h *Handler) startTelegramParticipantCleanup(c tele.Context, action string) error {
	if h.mtproto == nil {
		return h.replyGroup(c, msgCentralizedC383A84FB5021CFF)
	}
	if _, err := telegramSupergroupChannelID(c.Chat().ID); err != nil {
		return h.replyGroup(c, msgCentralized3FDC39C527E267D6)
	}
	if _, loaded := groupCleanupCommandRunning.LoadOrStore(c.Chat().ID, struct{}{}); loaded {
		return h.replyGroup(c, msgCentralized4A844C64352ABB67)
	}
	label := map[string]string{
		"restricted": msgCentralized7E412B5A9D93B223,
		"banned":     msgCentralized0A9834F489546B41,
		"blocklist":  msgCentralized0A9834F489546B41,
		"bots":       msgCentralized4CAF05BFD07A1205,
		"fake":       msgCentralized7253083D4C0AEFEA,
		"deleted":    msgCentralized3D33770125EBF6D8,
	}[action]
	groupID := c.Chat().ID
	go func() {
		defer groupCleanupCommandRunning.Delete(groupID)
		ctx, cancel := context.WithTimeout(context.Background(), groupCleanupParticipantTimeout)
		defer cancel()
		count, err := h.executeTelegramParticipantCleanup(ctx, groupID, action)
		body := ""
		if errors.Is(err, errGroupCleanupListEmpty) {
			body = groupCleanupEmptyListMessage(action)
		} else if action == "restricted" || action == "banned" || action == "blocklist" {
			var details *telegramParticipantCleanupResultError
			if errors.As(err, &details) {
				if action == "banned" || action == "blocklist" {
					body = fmt.Sprintf(msgCentralized828BD68C7E3D9101, label, persianDigits(strconv.Itoa(count)))
				} else {
					body = fmt.Sprintf(msgCentralized040B657679B45B64, label, persianDigits(strconv.Itoa(count)))
				}
				if details.skipped > 0 {
					body += fmt.Sprintf(msgCentralizedAC7612E926011DA4, persianDigits(strconv.Itoa(details.skipped)))
				}
				if details.failed > 0 {
					body += fmt.Sprintf(msgCentralized006F2A8033EAC283, persianDigits(strconv.Itoa(details.failed)))
				}
			} else if err != nil {
				body = msgCentralized98E0FC64744BD1A3 + label + msgCentralized1484D34329573CE7 + html.EscapeString(err.Error())
			} else {
				body = groupCleanupSuccessMessage(action, count)
			}
		} else if err != nil {
			body = msgCentralized98E0FC64744BD1A3 + label + msgCentralized1484D34329573CE7 + html.EscapeString(err.Error())
			if count > 0 {
				body += fmt.Sprintf(msgCentralized4A21FD4ABF085DC4, persianDigits(strconv.Itoa(count)))
			}
		} else {
			body = groupCleanupSuccessMessage(action, count)
		}
		result, sendErr := h.bot.Send(&tele.Chat{ID: groupID}, body, &tele.SendOptions{ParseMode: tele.ModeHTML})
		if sendErr == nil {
			h.scheduleGroupMessageDeletion(result, 30*time.Second)
		} else if h.log != nil {
			h.log.Warn("send Telegram participant cleanup result", "group_id", groupID, "action", action, "error", sendErr)
		}
	}()
	return nil
}

func telegramSupergroupChannelID(groupID int64) (int64, error) {
	const supergroupPrefix = int64(1_000_000_000_000)
	if groupID >= 0 || groupID > -supergroupPrefix {
		return 0, errors.New("chat is not a Bot API supergroup ID")
	}
	channelID := -groupID - supergroupPrefix
	if channelID <= 0 {
		return 0, errors.New("invalid supergroup channel ID")
	}
	return channelID, nil
}

func (h *Handler) executeTelegramParticipantCleanup(ctx context.Context, groupID int64, action string) (int, error) {
	switch action {
	case "restricted":
		return h.clearTelegramRestrictedMembers(ctx, groupID)
	case "banned", "blocklist":
		return h.clearTelegramBannedMembers(ctx, groupID)
	case "fake":
		return h.removeTelegramFakeAccounts(ctx, groupID)
	case "bots":
		return h.removeTelegramNonAdminBots(ctx, groupID)
	case "deleted":
		return h.removeTelegramDeletedAccounts(ctx, groupID)
	default:
		return 0, errors.New(msgCentralized63BEBC59BF38F3B2)
	}
}

func runTelegramCleanupTargets(ctx context.Context, targets []int64, workerCount int, cleanup func(context.Context, int64) error) (succeeded, failed int) {
	if len(targets) == 0 {
		return 0, 0
	}
	if workerCount < 1 {
		workerCount = 1
	}
	if workerCount > len(targets) {
		workerCount = len(targets)
	}
	jobs := make(chan int64)
	results := make(chan error, len(targets))
	var workers sync.WaitGroup
	workers.Add(workerCount)
	for i := 0; i < workerCount; i++ {
		go func() {
			defer workers.Done()
			for userID := range jobs {
				if err := ctx.Err(); err != nil {
					results <- err
					continue
				}
				results <- cleanup(ctx, userID)
			}
		}()
	}
	for _, userID := range targets {
		jobs <- userID
	}
	close(jobs)
	workers.Wait()
	close(results)
	for err := range results {
		if err != nil {
			failed++
		} else {
			succeeded++
		}
	}
	return succeeded, failed
}

func telegramCleanupAllFailedError(failed int) error {
	if failed == 0 {
		return nil
	}
	return fmt.Errorf(msgCentralized83C08BD02103844F, persianDigits(strconv.Itoa(failed)))
}

func nextTelegramParticipantPageOffset(offset, total, pageCount int) (nextOffset int, done bool, err error) {
	if pageCount == 0 {
		return offset, true, nil
	}
	if total <= 0 {
		return offset, false, errors.New(msgCentralized16EB2A78F42E0823)
	}
	nextOffset = offset + pageCount
	if nextOffset <= offset {
		return offset, false, errors.New(msgCentralized6B2E5B04AF72A8A2)
	}
	if nextOffset >= total || nextOffset >= groupCleanupParticipantMaxCount {
		return nextOffset, true, nil
	}
	if pageCount < groupCleanupParticipantPageSize {
		return offset, false, fmt.Errorf(msgCentralized94339029A3D0DEF0, pageCount, total-nextOffset)
	}
	return nextOffset, false, nil
}

func (h *Handler) fetchTelegramParticipants(ctx context.Context, groupID int64, filter tg.ChannelParticipantsFilterClass) ([]mtprotoGroupParticipant, error) {
	if h.mtproto == nil {
		return nil, errors.New(msgCentralized842B35ED2735472D)
	}
	channelID, err := telegramSupergroupChannelID(groupID)
	if err != nil {
		return nil, err
	}
	api, err := h.mtproto.API()
	if err != nil {
		return nil, fmt.Errorf(msgCentralized9DB74D1277121598, err)
	}
	inputChannel, err := h.mtproto.InputChannel(ctx, channelID)
	if err != nil {
		return nil, fmt.Errorf(msgCentralized2F42D69CFD13ACF1, err)
	}

	records := make(map[int64]mtprotoGroupParticipant)
	offset := 0
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		response, requestErr := api.ChannelsGetParticipants(ctx, &tg.ChannelsGetParticipantsRequest{
			Channel: inputChannel,
			Filter:  filter,
			Offset:  offset,
			Limit:   groupCleanupParticipantPageSize,
			Hash:    0,
		})
		if requestErr != nil {
			return nil, fmt.Errorf(msgCentralized25DD872D49C9E786, requestErr)
		}
		page, ok := response.(*tg.ChannelsChannelParticipants)
		if !ok {
			return nil, fmt.Errorf(msgCentralized208E4514D3EB0EBF)
		}
		if offset == 0 {
			total = page.Count
			if total > groupCleanupParticipantMaxCount {
				return nil, fmt.Errorf(msgCentralizedD08F098661A6F84D, persianDigits(strconv.Itoa(groupCleanupParticipantMaxCount)))
			}
		}
		for _, userClass := range page.Users {
			user, ok := userClass.(*tg.User)
			if !ok || user.ID <= 0 {
				continue
			}
			record := records[user.ID]
			record.UserID = user.ID
			record.Username = user.Username
			record.Name = strings.TrimSpace(user.FirstName + " " + user.LastName)
			record.Bot = user.Bot
			// Rely on Telegram's explicit account flags; do not infer identity
			// status from usernames or display names.
			record.Deleted = user.Deleted
			record.Fake = user.Fake
			record.Scam = user.Scam
			records[user.ID] = record
		}
		for _, participant := range page.Participants {
			id := mtprotoParticipantUserID(participant)
			if id <= 0 {
				continue
			}
			record := records[id]
			record.UserID = id
			switch participant := participant.(type) {
			case *tg.ChannelParticipantAdmin, *tg.ChannelParticipantCreator:
				record.Admin = true
			case *tg.ChannelParticipantBanned:
				record.Left = participant.Left
				record.ViewMessages = participant.BannedRights.ViewMessages
			}
			records[id] = record
		}
		nextOffset, done, pageErr := nextTelegramParticipantPageOffset(offset, total, len(page.Participants))
		if pageErr != nil {
			return nil, pageErr
		}
		if done {
			break
		}
		offset = nextOffset
	}
	result := make([]mtprotoGroupParticipant, 0, len(records))
	for _, record := range records {
		result = append(result, record)
	}
	return result, nil
}

func mtprotoParticipantUserID(participant tg.ChannelParticipantClass) int64 {
	switch participant := participant.(type) {
	case *tg.ChannelParticipant:
		return participant.UserID
	case *tg.ChannelParticipantSelf:
		return participant.UserID
	case *tg.ChannelParticipantAdmin:
		return participant.UserID
	case *tg.ChannelParticipantCreator:
		return participant.UserID
	case *tg.ChannelParticipantBanned:
		return mtprotoPeerUserID(participant.Peer)
	case *tg.ChannelParticipantLeft:
		return mtprotoPeerUserID(participant.Peer)
	default:
		return 0
	}
}

func mtprotoPeerUserID(peer tg.PeerClass) int64 {
	if user, ok := peer.(*tg.PeerUser); ok {
		return user.UserID
	}
	return 0
}

// groupCleanupRestoreRights restores every permission Telegram exposes for
// an ordinary group member. This cleanup is intentionally not tied to the
// group's default permissions and does not read or write the database.
func groupCleanupRestoreRights(_ tele.Rights) tele.Rights {
	return allAllowedMemberRights()
}

func (h *Handler) clearTelegramRestrictedMembers(ctx context.Context, groupID int64) (int, error) {
	participants, err := h.fetchTelegramParticipants(ctx, groupID, &tg.ChannelParticipantsBanned{})
	if err != nil {
		return 0, err
	}
	targets := make([]int64, 0, len(participants))
	for _, participant := range participants {
		if participant.UserID > 0 && !participant.Left && !participant.ViewMessages {
			targets = append(targets, participant.UserID)
		}
	}
	if len(targets) == 0 {
		return 0, errGroupCleanupListEmpty
	}
	rights := groupCleanupRestoreRights(tele.Rights{})
	var skipped atomic.Int64
	count, failed := runTelegramCleanupTargets(ctx, targets, 3, func(ctx context.Context, userID int64) error {
		err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{
			User:   &tele.User{ID: userID},
			Rights: rights,
		})
		if isTelegramParticipantUnchangeable(err) {
			skipped.Add(1)
			if h.log != nil {
				h.log.Info("skip restricted member that Telegram does not allow the bot to change", "group_id", groupID, "user_id", userID, "error", err)
			}
			return nil
		}
		if err != nil && h.log != nil {
			h.log.Warn("restore all Telegram permissions for restricted member", "group_id", groupID, "user_id", userID, "error", err)
		}
		return err
	})
	skippedCount := int(skipped.Load())
	restoredCount := count - skippedCount
	if skippedCount > 0 || failed > 0 {
		return restoredCount, &telegramParticipantCleanupResultError{skipped: skippedCount, failed: failed}
	}
	return restoredCount, nil
}

func (h *Handler) clearTelegramBannedMembers(ctx context.Context, groupID int64) (int, error) {
	participants, err := h.fetchTelegramParticipants(ctx, groupID, &tg.ChannelParticipantsKicked{})
	if err != nil {
		return 0, err
	}
	targets := make([]int64, 0, len(participants))
	for _, participant := range participants {
		if participant.UserID > 0 {
			targets = append(targets, participant.UserID)
		}
	}
	if len(targets) == 0 {
		return 0, errGroupCleanupListEmpty
	}
	var skipped atomic.Int64
	count, failed := runTelegramCleanupTargets(ctx, targets, 3, func(ctx context.Context, userID int64) error {
		unbanErr := h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: userID}, true)
		if isTelegramParticipantUnchangeable(unbanErr) {
			skipped.Add(1)
			if h.log != nil {
				h.log.Info("skip banned participant that Telegram does not allow the bot to unban", "group_id", groupID, "user_id", userID, "error", unbanErr)
			}
			return nil
		}
		if unbanErr != nil && h.log != nil {
			h.log.Warn("remove banned participant from Telegram ban list", "group_id", groupID, "user_id", userID, "error", unbanErr)
		}
		return unbanErr
	})
	skippedCount := int(skipped.Load())
	if skippedCount > 0 || failed > 0 {
		return count - skippedCount, &telegramParticipantCleanupResultError{skipped: skippedCount, failed: failed}
	}
	return count - skippedCount, nil
}

func (h *Handler) removeTelegramNonAdminBots(ctx context.Context, groupID int64) (int, error) {
	participants, err := h.fetchTelegramParticipants(ctx, groupID, &tg.ChannelParticipantsBots{})
	if err != nil {
		return 0, err
	}
	targets := make([]int64, 0, len(participants))
	for _, participant := range participants {
		if participant.UserID > 0 && participant.Bot && !participant.Admin {
			targets = append(targets, participant.UserID)
		}
	}
	if len(targets) == 0 {
		return 0, errGroupCleanupListEmpty
	}
	count, failed := runTelegramCleanupTargets(ctx, targets, 3, func(ctx context.Context, userID int64) error {
		if err := h.removeTelegramParticipant(groupID, userID); err != nil {
			if h.log != nil {
				h.log.Warn("remove non-admin group bot", "group_id", groupID, "user_id", userID, "error", err)
			}
			return err
		}
		return nil
	})
	if failed > 0 {
		return count, telegramCleanupAllFailedError(failed)
	}
	return count, nil
}

func mtprotoGroupParticipantIsFake(participant mtprotoGroupParticipant) bool {
	return participant.Fake || participant.Scam
}

func (h *Handler) removeTelegramFakeAccounts(ctx context.Context, groupID int64) (int, error) {
	participants, err := h.fetchTelegramParticipants(ctx, groupID, &tg.ChannelParticipantsRecent{})
	if err != nil {
		return 0, err
	}
	targets := make([]int64, 0, len(participants))
	for _, participant := range participants {
		if participant.UserID > 0 && mtprotoGroupParticipantIsFake(participant) {
			targets = append(targets, participant.UserID)
		}
	}
	if len(targets) == 0 {
		return 0, errGroupCleanupListEmpty
	}
	count, failed := runTelegramCleanupTargets(ctx, targets, 3, func(ctx context.Context, userID int64) error {
		if err := h.removeTelegramParticipant(groupID, userID); err != nil {
			if h.log != nil {
				h.log.Warn("remove Telegram fake or scam account", "group_id", groupID, "user_id", userID, "error", err)
			}
			return err
		}
		return nil
	})
	if failed > 0 {
		return count, telegramCleanupAllFailedError(failed)
	}
	return count, nil
}

func (h *Handler) removeTelegramDeletedAccounts(ctx context.Context, groupID int64) (int, error) {
	participants, err := h.fetchTelegramParticipants(ctx, groupID, &tg.ChannelParticipantsRecent{})
	if err != nil {
		return 0, err
	}
	targets := make([]int64, 0, len(participants))
	for _, participant := range participants {
		if participant.UserID > 0 && participant.Deleted {
			targets = append(targets, participant.UserID)
		}
	}
	if len(targets) == 0 {
		return 0, errGroupCleanupListEmpty
	}
	count, failed := runTelegramCleanupTargets(ctx, targets, 3, func(ctx context.Context, userID int64) error {
		if err := h.removeTelegramParticipant(groupID, userID); err != nil {
			if h.log != nil {
				h.log.Warn("remove deleted Telegram account", "group_id", groupID, "user_id", userID, "error", err)
			}
			return err
		}
		return nil
	})
	if failed > 0 {
		return count, telegramCleanupAllFailedError(failed)
	}
	return count, nil
}

func (h *Handler) removeTelegramParticipant(groupID, userID int64) error {
	chat := &tele.Chat{ID: groupID}
	user := &tele.User{ID: userID}
	if err := h.bot.Ban(chat, &tele.ChatMember{User: user, RestrictedUntil: tele.Forever()}); err != nil {
		return err
	}
	// Unban immediately after the kick so a removed bot/account can be added
	// again if that is desired by the group owner.
	if err := h.bot.Unban(chat, user, true); err != nil {
		if h.log != nil {
			h.log.Warn("unban kicked cleanup target", "group_id", groupID, "user_id", userID, "error", err)
		}
		return fmt.Errorf(msgCentralizedA97C79359596B8A5, userID, err)
	}
	return nil
}
