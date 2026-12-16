package main

import (
	"context"
	"html"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	forceAddEnabledKey  = "force_add_enabled"
	forceAddModeKey     = "force_add_mode"
	forceAddRequiredKey = "force_add_required"
	forceAddDeleteMinutesKey = "force_add_delete_minutes"
	forceAddSeededKey   = "force_add_seeded"
	forceAddDefaultRequired = 3
)

type forceAddRoleCacheEntry struct { isAdmin bool; checkedAt time.Time }

const forceAddInfo = "• با فعال کردن این قابلیت\n★ ربات کاربران گروه را به اد کردن اعضای جدید ملزم می‌کند\n★ تا پس از دعوت تعداد موردنیاز، اجازه چت کردن در گروه را داشته باشند."

func ensureForceAddTables(ctx context.Context, db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS force_add_credits (
			invited_user_id BIGINT NOT NULL PRIMARY KEY,
			inviter_user_id BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_force_add_inviter (inviter_user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS force_add_unlocks (
			inviter_user_id BIGINT NOT NULL PRIMARY KEY,
			unlocked_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, query := range queries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("create force-add table: %w", err)
		}
	}
	return nil
}

// seedForceAddExistingMembers runs only once when the feature is first enabled.
// Existing members are marked as already known so leaving and rejoining cannot
// generate a new invitation credit.
func seedForceAddExistingMembers(ctx context.Context, repo *ModerationRepository, db *sql.DB) error {
	if advancedSettingOn(ctx, repo, forceAddSeededKey) {
		return nil
	}
	if _, err := db.ExecContext(ctx, `INSERT IGNORE INTO force_add_credits (invited_user_id, inviter_user_id)
		SELECT telegram_id, 0 FROM members`); err != nil {
		return fmt.Errorf("seed existing group members: %w", err)
	}
	return repo.setGroupSetting(ctx, forceAddSeededKey, "on")
}

func forceAddDeleteMinutes(ctx context.Context, repo *ModerationRepository) int {
	value, err := strconv.Atoi(advancedSetting(ctx, repo, forceAddDeleteMinutesKey, "1"))
	if err != nil || value < 1 { return 1 }
	if value > 1440 { return 1440 }
	return value
}

func forceAddRequired(ctx context.Context, repo *ModerationRepository) int {
	value, err := strconv.Atoi(advancedSetting(ctx, repo, forceAddRequiredKey, strconv.Itoa(forceAddDefaultRequired)))
	if err != nil || value < 1 {
		return forceAddDefaultRequired
	}
	if value > 50 {
		return 50
	}
	return value
}

func (h *Handler) showForceAdd(c tele.Context) error {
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
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) {
		return c.Edit(panelWidthText(forceAddInfo), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: forceAddIntroMarkup()})
	}
	body := fmt.Sprintf("%s\n\n👥 تعداد دعوت موردنیاز: <b>%d نفر</b>", "🐺 <b>تنظیمات ادد اجباری</b>", forceAddRequired(ctx, repo))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: forceAddMarkup(ctx, repo)})
}

func forceAddIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data("🔒 قفل اد اجباری : ❌", "ga:forceadd:toggle", "")
	toggle.Style = tele.ButtonStylePrimary
	back := m.Data("◀ بازگشت", "ga:forceadd:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func forceAddMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	active := advancedSettingOn(ctx, repo, forceAddEnabledKey)
	label, style := "🔒 قفل اد اجباری : ❌", tele.ButtonStylePrimary
	if active {
		label, style = "🔒 قفل اد اجباری : ✅", tele.ButtonStyleSuccess
	}
	toggle := m.Data(label, "ga:forceadd:toggle", "")
	toggle.Style = style

	count := forceAddRequired(ctx, repo)
	countLabel := m.Data(fmt.Sprintf("👥 تعداد موردنیاز: %d نفر", count), "ga:forceadd:noop", "")
	countLabel.Style = tele.ButtonStylePrimary
	countMinus := m.Data("➖", "ga:forceadd:count:-1", "")
	countPlus := m.Data("➕", "ga:forceadd:count:1", "")
	countMinus.Style, countPlus.Style = tele.ButtonStylePrimary, tele.ButtonStylePrimary

	mode := advancedSetting(ctx, repo, forceAddModeKey, "all")
	modeLabel := "حالت اجباری: همه پیام‌ها"
	if mode == "media" {
		modeLabel = "حالت اجباری: پیام‌های رسانه"
	}
	modeButton := m.Data("🔄 "+modeLabel, "ga:forceadd:mode", "")
	modeButton.Style = tele.ButtonStylePrimary

	deleteMinutes := forceAddDeleteMinutes(ctx, repo)
	deleteLabel := m.Data("🗑 زمان حذف پیام ربات", "ga:forceadd:delete-time:noop", "")
	deleteLabel.Style = tele.ButtonStylePrimary
	deletePlus := m.Data("➕", "ga:forceadd:delete-time:1", "")
	deleteValue := m.Data(persianDigits(strconv.Itoa(deleteMinutes))+" دقیقه", "ga:forceadd:delete-time:noop", "")
	deleteMinus := m.Data("➖", "ga:forceadd:delete-time:-1", "")
	deletePlus.Style, deleteValue.Style, deleteMinus.Style = tele.ButtonStylePrimary, tele.ButtonStylePrimary, tele.ButtonStylePrimary

	back := m.Data("◀ بازگشت", "ga:forceadd:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(
		m.Row(toggle),
		m.Row(countLabel),
		m.Row(countMinus, countPlus),
		m.Row(modeButton),
		m.Row(deleteLabel),
		m.Row(deletePlus, deleteValue, deleteMinus),
		m.Row(back),
	)
	return m
}

func (h *Handler) toggleForceAdd(c tele.Context) error {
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
	active := advancedSettingOn(ctx, repo, forceAddEnabledKey)
	next := "on"
	notice := "قفل اد اجباری فعال شد."
	if active {
		next, notice = "off", "قفل اد اجباری غیرفعال شد."
	} else {
		if h.bot.Me == nil {
			return c.Respond(&tele.CallbackResponse{Text: "اطلاعات ربات در دسترس نیست.", ShowAlert: true})
		}
		botMember, memberErr := h.bot.ChatMemberOf(c.Chat(), h.bot.Me)
		if memberErr != nil || botMember == nil || (botMember.Role != tele.Administrator && botMember.Role != tele.Creator) ||
			!botMember.Rights.CanDeleteMessages || !botMember.Rights.CanInviteUsers {
			return c.Respond(&tele.CallbackResponse{Text: "برای فعال‌سازی ادد اجباری، ربات باید مدیر گروه باشد و دسترسی «حذف پیام‌ها» و «دعوت کاربران» داشته باشد.", ShowAlert: true})
		}
		if err := ensureForceAddTables(ctx, db); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "آماده‌سازی شمارش دعوت‌ها ناموفق بود."})
		}
		if err := seedForceAddExistingMembers(ctx, repo, db); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ثبت اعضای قبلی گروه ناموفق بود."})
		}
	}
	if err := repo.setGroupSetting(ctx, forceAddEnabledKey, next); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: notice}); err != nil {
		return err
	}
	return h.showForceAdd(c)
}

func (h *Handler) toggleForceAddMode(c tele.Context) error {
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
	next := "media"
	alert := "حالت اد اجباری برای رسانه فعال شد\nدر این حالت اعضا می‌توانند آزادانه چت کنند، اما برای ارسال هر نوع رسانه (استیکر، گیف، عکس، ویدیو، آهنگ و ...) باید ابتدا به میزان لازم کاربر به گروه اضافه کنند."
	if advancedSetting(ctx, repo, forceAddModeKey, "all") == "media" {
		next = "all"
		alert = "حالت اد اجباری برای همه پیام‌ها فعال شد\nاز این پس اعضای گروه برای ارسال هر نوع پیام لازم است به تعداد تعیین‌شده، کاربر جدید به گروه اضافه کنند."
	}
	if err := repo.setGroupSetting(ctx, forceAddModeKey, next); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره حالت ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
		return err
	}
	return h.showForceAdd(c)
}

func (h *Handler) adjustForceAddRequired(c tele.Context, delta int) error {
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
	value := forceAddRequired(ctx, repo) + delta
	if value < 1 { value = 1 }
	if value > 50 { value = 50 }
	if err := repo.setGroupSetting(ctx, forceAddRequiredKey, strconv.Itoa(value)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تعداد ناموفق بود."})
	}
	return h.showForceAdd(c)
}

func forceAddIsMedia(msg *tele.Message) bool {
	if msg == nil { return false }
	return msg.Photo != nil || msg.Video != nil || msg.Animation != nil ||
		msg.Sticker != nil || msg.Audio != nil || msg.Voice != nil ||
		msg.VideoNote != nil || msg.Document != nil || msg.LivePhoto != nil || len(msg.PaidMedia.PaidMedia) > 0
}

func (h *Handler) forceAddExempt(ctx context.Context, db *sql.DB, groupID int64, user *tele.User) bool {
	if user == nil || user.IsBot || user.ID == h.cfg.SuperOwnerID { return true }
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.TelegramID == user.ID { return true }
	repo := NewModerationRepository(db)
	if allowed, err := repo.IsAdmin(ctx, user.ID); err == nil && allowed { return true }
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix > ?)", user.ID, time.Now().Unix()).Scan(&count); err == nil && count > 0 { return true }

	key := fmt.Sprintf("%d:%d", groupID, user.ID)
	h.forceAddPromptMu.Lock()
	if cached, ok := h.forceAddRoleCache[key]; ok && time.Since(cached.checkedAt) < time.Minute {
		h.forceAddPromptMu.Unlock()
		return cached.isAdmin
	}
	h.forceAddPromptMu.Unlock()

	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, user)
	isAdmin := err == nil && member != nil && (member.Role == tele.Creator || member.Role == tele.Administrator)
	h.forceAddPromptMu.Lock()
	if h.forceAddRoleCache == nil { h.forceAddRoleCache = make(map[string]forceAddRoleCacheEntry) }
	h.forceAddRoleCache[key] = forceAddRoleCacheEntry{isAdmin: isAdmin, checkedAt: time.Now()}
	h.forceAddPromptMu.Unlock()
	return isAdmin
}

func (h *Handler) forceAddInviteLink(ctx context.Context, repo *ModerationRepository, groupID, inviterID int64) (string, error) {
	key := "force_add_invite_" + strconv.FormatInt(inviterID, 10)
	if link := advancedSetting(ctx, repo, key, ""); link != "" { return link, nil }
	name := "wsa:" + strconv.FormatInt(inviterID, 10)
	created, err := h.bot.CreateInviteLink(&tele.Chat{ID: groupID}, &tele.ChatInviteLink{Name: name})
	if err != nil { return "", err }
	if created == nil || strings.TrimSpace(created.InviteLink) == "" {
		return "", fmt.Errorf("Telegram returned an empty invite link")
	}
	if err := repo.setGroupSetting(ctx, key, created.InviteLink); err != nil { return "", err }
	return created.InviteLink, nil
}

func (h *Handler) shouldSendForceAddPrompt(groupID, userID int64) bool {
	key := fmt.Sprintf("%d:%d", groupID, userID)
	h.forceAddPromptMu.Lock()
	defer h.forceAddPromptMu.Unlock()
	if h.forceAddPromptAt == nil { h.forceAddPromptAt = make(map[string]time.Time) }
	now := time.Now()
	if last := h.forceAddPromptAt[key]; !last.IsZero() && now.Sub(last) < 30*time.Second { return false }
	h.forceAddPromptAt[key] = now
	return true
}

func (h *Handler) enforceForceAdd(c tele.Context, mediaOnly bool) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil ||
		!isGroupChat(c.Chat()) || c.Sender().IsBot { return false, nil }
	if !h.groups.IsProvisioned(c.Chat().ID) {
		if _, ownerErr := h.owners.FindByGroupChatID(context.Background(), c.Chat().ID); ownerErr != nil { return false, nil }
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return false, nil }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) { return false, nil }
	mode := advancedSetting(ctx, repo, forceAddModeKey, "all")
	if mode == "media" && (!mediaOnly || !forceAddIsMedia(c.Message())) { return false, nil }
	if h.forceAddExempt(ctx, db, c.Chat().ID, c.Sender()) { return false, nil }
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS force_add_unlocks (
		inviter_user_id BIGINT NOT NULL PRIMARY KEY,
		unlocked_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil { return false, err }
	var unlocked int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM force_add_unlocks WHERE inviter_user_id=?", c.Sender().ID).Scan(&unlocked); err != nil { return false, err }
	if unlocked > 0 { return false, nil }
	_ = h.bot.Delete(c.Message())
	if !h.shouldSendForceAddPrompt(c.Chat().ID, c.Sender().ID) { return true, nil }
	link, linkErr := h.forceAddInviteLink(ctx, repo, c.Chat().ID, c.Sender().ID)
	required := forceAddRequired(ctx, repo)
	message := fmt.Sprintf("🌟 <b>به جمع دوستان گروه اضافه کن!</b>\n\n🐺 دوست عزیز، برای ارسال پیام در این گروه ابتدا باید <b>%d نفر</b> از دوستانت را به جمع ما دعوت کنی.\n\n👥 با دعوت اعضای جدید به رشد و پویایی گروه کمک می‌کنی.\n\n", required)
	if linkErr == nil {
		message += "🔗 <b>لینک اختصاصی دعوت تو:</b>\n<code>" + html.EscapeString(link) + "</code>\n\n"
	} else {
		h.log.Warn("create force-add invite link", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", linkErr)
		message += "برای دعوت دوستان، آن‌ها را مستقیماً به گروه اضافه کن.\n\n"
	}
	message += "💚 بعد از ورود تعداد موردنیاز اعضای جدید، امکان ارسال پیام برایت آزاد می‌شود.\nاز همراهی تو ممنونیم ❤️"
	sent, sendErr := h.bot.Send(c.Chat(), message, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if sendErr != nil { return true, sendErr }
	if sent != nil {
		deleteAfter := time.Duration(forceAddDeleteMinutes(ctx, repo)) * time.Minute
		time.AfterFunc(deleteAfter, func() {
			if err := h.bot.Delete(sent); err != nil {
				h.log.Warn("delete force-add prompt", "group_id", c.Chat().ID, "message_id", sent.ID, "error", err)
			}
		})
	}
	return true, nil
}

// recordForceAddJoin credits a genuinely new member. A personal invite link is
// identified by its name; direct additions use the actor in ChatMemberUpdate.
func (h *Handler) recordForceAddJoin(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || !isGroupChat(update.Chat) ||
		update.NewChatMember == nil || update.NewChatMember.User == nil { return nil }
	user := update.NewChatMember.User
	if user.IsBot || user.ID <= 0 || chatMemberIsPresent(update.OldChatMember) || !chatMemberIsPresent(update.NewChatMember) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if !h.groups.IsProvisioned(update.Chat.ID) {
		if _, ownerErr := h.owners.FindByGroupChatID(ctx, update.Chat.ID); ownerErr != nil { return nil }
	}
	db, err := h.groups.Open(ctx, update.Chat.ID)
	if err != nil { return nil }
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) { return nil }
	if err := ensureForceAddTables(ctx, db); err != nil { return err }

	var inviterID int64
	if update.InviteLink != nil && strings.HasPrefix(update.InviteLink.Name, "wsa:") {
		inviterID, _ = strconv.ParseInt(strings.TrimPrefix(update.InviteLink.Name, "wsa:"), 10, 64)
	} else if update.Sender != nil && update.Sender.ID != user.ID {
		inviterID = update.Sender.ID
	}
	if inviterID <= 0 || inviterID == user.ID || inviterID == h.cfg.SuperOwnerID { return nil }

	result, err := db.ExecContext(ctx, "INSERT IGNORE INTO force_add_credits (invited_user_id, inviter_user_id) VALUES (?, ?)", user.ID, inviterID)
	if err != nil { return err }
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 { return err }
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM force_add_credits WHERE inviter_user_id=?", inviterID).Scan(&count); err != nil { return err }
	if count < forceAddRequired(ctx, repo) { return nil }
	result, err = db.ExecContext(ctx, "INSERT IGNORE INTO force_add_unlocks (inviter_user_id) VALUES (?)", inviterID)
	if err != nil { return err }
	affected, err = result.RowsAffected()
	if err != nil || affected == 0 { return err }
	mention := fmt.Sprintf("<a href=\"tg://user?id=%d\">کاربر</a>", inviterID)
	if inviter, err := h.owners.FindBotUserByTelegramID(ctx, inviterID); err == nil {
		name := strings.TrimSpace(inviter.FirstName + " " + inviter.LastName)
		if name != "" { mention = "<a href=\"tg://user?id=" + strconv.FormatInt(inviterID, 10) + "\">" + html.EscapeString(name) + "</a>" }
	}
	message := fmt.Sprintf("🎉 <b>تبریک! دعوت با موفقیت تکمیل شد</b>\n\n🌟 %s تعداد اعضای موردنیاز را با موفقیت به گروه دعوت کردی.\n\n💚 از اینکه برای بزرگ‌تر شدن جمع ما تلاش کردی، صمیمانه ممنونیم.\n\n🔓 <b>محدودیت ارسال پیام برداشته شد.</b>\n\n🐺 حالا چت برات باز شده و می‌تونی آزادانه در گروه صحبت کنی.\n\n<b>از حضورت ممنونیم ❤️</b>", mention)
	sent, sendErr := h.bot.Send(update.Chat, message, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if sendErr == nil && sent != nil {
		deleteAfter := time.Duration(forceAddDeleteMinutes(ctx, repo)) * time.Minute
		time.AfterFunc(deleteAfter, func() { _ = h.bot.Delete(sent) })
	}
	return sendErr
}


func (h *Handler) adjustForceAddDeleteTime(c tele.Context, delta int) error {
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
	value := forceAddDeleteMinutes(ctx, repo) + delta
	if value < 1 { value = 1 }
	if value > 1440 { value = 1440 }
	if err := repo.setGroupSetting(ctx, forceAddDeleteMinutesKey, strconv.Itoa(value)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره زمان ناموفق بود."})
	}
	return h.showForceAdd(c)
}
