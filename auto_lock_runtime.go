package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	autoLockRuntimeStateKey = "auto_lock_runtime_state"
	autoLockRuntimeModeKey  = "auto_lock_runtime_mode"
	autoLockNoticeLead      = 3 * time.Minute
	autoLockOpenMessageTTL  = 10 * time.Minute
	autoLockRuntimeInterval = 10 * time.Second
)

type autoLockRuntimeState struct {
	StartUnix       int64                    `json:"start_unix"`
	EndUnix         int64                    `json:"end_unix"`
	Phase           string                   `json:"phase"`
	AnnouncementID  int                      `json:"announcement_id,omitempty"`
	LockMessageID   int                      `json:"lock_message_id,omitempty"`
	OpenMessageID   int                      `json:"open_message_id,omitempty"`
	OpenDeleteAt    int64                    `json:"open_delete_at,omitempty"`
	OriginalRights  *MutePermissionSnapshot  `json:"original_rights,omitempty"`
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
		return "ارسال پیام"
	case "absolute":
		return "تمام فعالیت‌های اعضا"
	case "text":
		return "ارسال پیام متنی"
	case "media":
		return "ارسال عکس، فیلم، ویس، استیکر، گیف و فایل"
	default:
		return "ارسال پیام"
	}
}

func autoLockAnnouncementText(schedule autoLockSchedule) string {
	return fmt.Sprintf("❄️🧊 همراهان عزیز!\n\n☃️ فقط <b>۳ دقیقه</b> تا شروع محدودیت خودکار گروه باقی مانده است. 💙\n\n🔒 از آن لحظه، <b>%s</b> در گروه غیرفعال خواهد شد.\n\n🤍 ممنون از همراهی شما!", autoLockModePhrase(schedule.Mode))
}

func autoLockLockedText(schedule autoLockSchedule) string {
	return fmt.Sprintf("❄️🔒 گروه با موفقیت قفل شد!\n\n☃️ <b>%s</b> در گروه تا اطلاع ثانوی غیرفعال است. 💙\n\n🕒 شروع قفل: <b>%s</b>\n🕒 پایان قفل: <b>%s</b>\n\n🤍 از همراهی شما سپاسگزاریم.",
		autoLockModePhrase(schedule.Mode),
		autoLockClock(schedule.StartHour, schedule.StartMinute),
		autoLockClock(schedule.EndHour, schedule.EndMinute))
}

const autoLockOpenedText = "❄️🤍 همراهان عزیز، گروه دوباره باز شد!\n\n☃️ محدودیت خودکار به پایان رسید و حالا می‌توانید مثل همیشه در گروه فعالیت کنید. 💙\n\n🧊 گفت‌وگوهای گرم و لحظات خوشی داشته باشید!"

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
