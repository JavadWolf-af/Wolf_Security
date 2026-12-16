package main

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	antiTreasonEnabledKey = "anti_treason_enabled"
	antiTreasonModeKey = "anti_treason_mode"
	antiTreasonActionKey = "anti_treason_action"
	antiTreasonMinutesKey = "anti_treason_minutes"
	antiTreasonLimitKey = "anti_treason_limit"
)

const antiTreasonDescription = "• در این بخش مقام مالک قادر است\n\n⋆ مقدار محروم کردن کاربران را مشخص کند\n⋆ ادمینی که بیش از مقدار اعضا را محروم کند\n~ توسط ربات <b>عزل مقام</b> می‌شوند!"

func antiTreasonValue(ctx context.Context, repo *ModerationRepository, key, fallback string) string {
	return advancedSetting(ctx, repo, key, fallback)
}

func (h *Handler) showAntiTreason(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در دریافت تنظیمات."}) }
	repo := NewModerationRepository(db)
	if advancedSettingOn(ctx, repo, antiTreasonEnabledKey) {
		return c.Edit(panelWidthText(antiTreasonDescription), &tele.SendOptions{ParseMode:tele.ModeHTML, ReplyMarkup:antiTreasonSettingsMarkup(ctx, repo)})
	}
	return c.Edit(panelWidthText(antiTreasonDescription), &tele.SendOptions{ParseMode:tele.ModeHTML, ReplyMarkup:antiTreasonOffMarkup()})
}

func antiTreasonOffMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data("قفل ضد خیانت : غیر فعال", "ga:treason:toggle", "")
	toggle.Style = tele.ButtonStylePrimary
	back := m.Data("◀ بازگشت", "ga:treason:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func antiTreasonSettingsMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 7)
	toggle := m.Data("قفل ضد خیانت : ✅", "ga:treason:toggle", "")
	toggle.Style = tele.ButtonStyleSuccess
	rows = append(rows, m.Row(toggle))

	mode := antiTreasonValue(ctx, repo, antiTreasonModeKey, "simple")
	modeLabel := "حالت تشخیص خیانت : ساده"
	if mode == "smart" { modeLabel = "حالت تشخیص خیانت : هوشمند" }
	modeBtn := m.Data(modeLabel, "ga:treason:mode", "")
	modeBtn.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(modeBtn))

	// A compact switch selector: arrows flank the current action, with no
	// numeric labels, matching the temporary-mute control style.
	action := antiTreasonValue(ctx, repo, antiTreasonActionKey, "ban")
	rows = append(rows, antiTreasonActionRow(m, action))

	minutes, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15"))
	if minutes < 5 { minutes = 15 }
	timeLabel := m.Data(fmt.Sprintf("بر مبنای زمان : %d دقیقه", minutes), "ga:noop", "")
	timeLabel.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(timeLabel))
	rows = append(rows, m.Row(
		m.Data("<<", "ga:treason:time:-5", ""),
		m.Data("<", "ga:treason:time:-1", ""),
		m.Data(">", "ga:treason:time:1", ""),
		m.Data(">>", "ga:treason:time:5", ""),
	))

	limit, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonLimitKey, "3"))
	if limit < 3 { limit = 3 }
	countLabel := m.Data(fmt.Sprintf("تعداد مجاز : %d نفر", limit), "ga:noop", "")
	countLabel.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(countLabel))
	rows = append(rows, m.Row(
		m.Data("<<", "ga:treason:limit:-5", ""),
		m.Data("<", "ga:treason:limit:-1", ""),
		m.Data(">", "ga:treason:limit:1", ""),
		m.Data(">>", "ga:treason:limit:5", ""),
	))
	back := m.Data("◀ بازگشت", "ga:treason:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func antiTreasonActionRow(m *tele.ReplyMarkup, action string) tele.Row {
	label := "🚫 نوع خیانت : بن"
	if action == "mute" {
		label = "⏱ نوع خیانت : سکوت"
	}
	previous := m.Data("<<", "ga:treason:action:previous", "")
	current := m.Data(label, "ga:treason:action", "")
	next := m.Data(">>", "ga:treason:action:next", "")
	current.Style = tele.ButtonStylePrimary
	return m.Row(previous, current, next)
}

func antiTreasonCountChangeAlert(change, allowed, minutes int) string {
	changeText := fmt.Sprintf("%d نفر افزایش یافت", change)
	if change < 0 {
		changeText = fmt.Sprintf("%d نفر کاهش یافت", -change)
	}
	return fmt.Sprintf(
		"تعداد مجاز مسدودی %s ! ادمین گروه مجاز میباشد حداکثر %s نفر را در بازه ی زمانی %s دقیقه بن یا سکوت نماید",
		persianDigits(changeText),
		persianDigits(strconv.Itoa(allowed)),
		persianDigits(strconv.Itoa(minutes)),
	)
}

func (h *Handler) handleAntiTreasonCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."})
	}
	if data == "ga:treason:back" { return h.showAdvancedSettings(c) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:"خطا در دریافت تنظیمات."}) }
	repo := NewModerationRepository(db)
	switch data {
	case "ga:treason:toggle":
		value := "on"
		if advancedSettingOn(ctx, repo, antiTreasonEnabledKey) { value = "off" }
		if err := repo.setGroupSetting(ctx, antiTreasonEnabledKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text:"ذخیره تنظیمات ناموفق بود."})
		}
		if value == "on" {
			for key, fallback := range map[string]string{antiTreasonModeKey:"simple", antiTreasonActionKey:"ban", antiTreasonMinutesKey:"15", antiTreasonLimitKey:"3"} {
				if advancedSetting(ctx, repo, key, "") == "" {
					if err := repo.setGroupSetting(ctx, key, fallback); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره تنظیمات ناموفق بود."}) }
				}
			}
		}
	case "ga:treason:mode":
		value := "smart"
		if antiTreasonValue(ctx, repo, antiTreasonModeKey, "simple") == "smart" { value = "simple" }
		if err := repo.setGroupSetting(ctx, antiTreasonModeKey, value); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره تنظیمات ناموفق بود."}) }
	case "ga:treason:action", "ga:treason:action:previous", "ga:treason:action:next":
		value := "mute"
		if antiTreasonValue(ctx, repo, antiTreasonActionKey, "ban") == "mute" { value = "ban" }
		if err := repo.setGroupSetting(ctx, antiTreasonActionKey, value); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره تنظیمات ناموفق بود."}) }
	default:
		if len(data) > len("ga:treason:time:") && data[:len("ga:treason:time:")] == "ga:treason:time:" {
			delta, parseErr := strconv.Atoi(data[len("ga:treason:time:"):])
			if parseErr != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) { return c.Respond(&tele.CallbackResponse{Text:"مقدار زمان نامعتبر است."}) }
			value, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15"))
			value += delta
			if value < 5 { value = 5 }; if value > 1440 { value = 1440 }
			if err := repo.setGroupSetting(ctx, antiTreasonMinutesKey, strconv.Itoa(value)); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره زمان ناموفق بود."}) }
		} else if len(data) > len("ga:treason:limit:") && data[:len("ga:treason:limit:")] == "ga:treason:limit:" {
			delta, parseErr := strconv.Atoi(data[len("ga:treason:limit:"):])
			if parseErr != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) { return c.Respond(&tele.CallbackResponse{Text:"مقدار تعداد نامعتبر است."}) }
			value, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonLimitKey, "3"))
			if value < 3 { value = 3 }
			newValue := value + delta
			if newValue < 3 {
				return c.Respond(&tele.CallbackResponse{Text:"حداقل ۳ نفر می‌باشد", ShowAlert:true})
			}
			if newValue > 1000 { newValue = 1000 }
			if err := repo.setGroupSetting(ctx, antiTreasonLimitKey, strconv.Itoa(newValue)); err != nil { return c.Respond(&tele.CallbackResponse{Text:"ذخیره تعداد ناموفق بود."}) }
			change := newValue - value
			minutes, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15"))
			if minutes < 5 { minutes = 15 }
			alertText := antiTreasonCountChangeAlert(change, newValue, minutes)
			if err := c.Respond(&tele.CallbackResponse{Text:alertText, ShowAlert:true}); err != nil {
				return err
			}
			// Refresh the settings message immediately so the updated count is visible.
			return h.showAntiTreason(c)
		} else {
			return c.Respond(&tele.CallbackResponse{Text:"دستور نامعتبر است."})
		}
	}
	return h.showAntiTreason(c)
}

func ensureAntiTreasonTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS anti_treason_actions (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
		admin_id BIGINT NOT NULL,
		target_id BIGINT NOT NULL,
		action_type VARCHAR(16) NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		INDEX idx_anti_treason_window (admin_id, created_at),
		INDEX idx_anti_treason_target (admin_id, target_id, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

func (h *Handler) recordAntiTreasonAction(ctx context.Context, groupID, adminID, targetID int64, action string) {
	if h == nil || h.bot == nil || adminID <= 0 || targetID <= 0 || adminID == targetID { return }
	db, err := h.groups.Open(ctx, groupID); if err != nil { return }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, antiTreasonEnabledKey) { return }
	if antiTreasonValue(ctx, repo, antiTreasonActionKey, "ban") != action { return }
	actor, err := h.bot.ChatMemberOf(&tele.Chat{ID:groupID}, &tele.User{ID:adminID})
	if err != nil || actor.Role != tele.Administrator { return }
	if isSuperOwnerID(adminID, h.cfg.SuperOwnerID) { return }
	if owner, ownerErr := h.owners.FindByGroupChatID(ctx, groupID); ownerErr == nil && owner.TelegramID == adminID { return }
	if err := ensureAntiTreasonTable(ctx, db); err != nil { h.log.Error("create anti-treason table", "group_id", groupID, "error", err); return }
	minutes, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15")); if minutes < 5 { minutes = 15 }
	limit, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonLimitKey, "3")); if limit < 3 { limit = 3 }
	mode := antiTreasonValue(ctx, repo, antiTreasonModeKey, "simple")
	if mode == "smart" {
		var exists int
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM anti_treason_actions WHERE admin_id=? AND target_id=? AND action_type=? AND created_at >= DATE_SUB(NOW(), INTERVAL ? MINUTE)`, adminID, targetID, action, minutes).Scan(&exists)
		if exists > 0 { return }
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO anti_treason_actions (admin_id,target_id,action_type) VALUES (?,?,?)`, adminID, targetID, action); err != nil {
		h.log.Error("record anti-treason action", "group_id", groupID, "admin_id", adminID, "error", err); return
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM anti_treason_actions WHERE admin_id=? AND action_type=? AND created_at >= DATE_SUB(NOW(), INTERVAL ? MINUTE)`, adminID, action, minutes).Scan(&count); err != nil { return }
	if count <= limit { return }
	if err := h.bot.Promote(&tele.Chat{ID:groupID}, &tele.ChatMember{User:&tele.User{ID:adminID}, Rights:tele.NoRights()}); err != nil {
		h.log.Error("anti-treason demotion failed", "group_id", groupID, "admin_id", adminID, "error", err)
		return
	}
	_, _ = db.ExecContext(ctx, `DELETE FROM anti_treason_actions WHERE admin_id=?`, adminID)
	note, sendErr := h.bot.Send(&tele.Chat{ID:groupID}, fmt.Sprintf("🛡️ ادمین <a href=\"tg://user?id=%d\">کاربر</a> به دلیل عبور از سقف محروم‌سازی، توسط ربات <b>عزل مقام</b> شد.", adminID), &tele.SendOptions{ParseMode:tele.ModeHTML})
	if sendErr == nil { h.scheduleGroupMessageDeletion(note, 30*time.Second) }
}

