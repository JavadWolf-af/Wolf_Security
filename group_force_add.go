package main

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	forceAddEnabledKey = "force_add_enabled"
	forceAddRequiredKey = "force_add_required"
	forceAddModeKey = "force_add_mode"
	forceAddDefaultRequired = 3
	forceAddMinimumRequired = 1
	forceAddMaximumRequired = 50
)

func forceAddRequired(ctx context.Context, repo *ModerationRepository) int {
	value, err := strconv.Atoi(advancedSetting(ctx, repo, forceAddRequiredKey, strconv.Itoa(forceAddDefaultRequired)))
	if err != nil || value < forceAddMinimumRequired || value > forceAddMaximumRequired {
		return forceAddDefaultRequired
	}
	return value
}

func forceAddMode(ctx context.Context, repo *ModerationRepository) string {
	mode := advancedSetting(ctx, repo, forceAddModeKey, "all")
	if mode != "media" {
		return "all"
	}
	return mode
}

func forceAddModeNotice(mode string) string {
	if mode == "media" {
		return "حالت اد اجباری برای رسانه فعال شد\nدر این حالت اعضا می توانند آزادانه چت کنند ، اما برای ارسال هر نوع رسانه (استیکر،گیف،عکس،ویدیو،آهنگ و ... )\nباید ابتدا به میزان لازم کاربر به گروه اضافه کنند ."
	}
	return "حالت اد اجباری برای همه پیام ها فعال شد\nازین پس اعضای گروه برای ارسال هر نوع پیام لازم است به تعداد تعیین شده ، کاربر جدید به گروه اضافه کنند ."
}

func forceAddPromptText(required int) string {
	return fmt.Sprintf("🐺 <b>دعوت از دوستان</b>\n\nدوست عزیز، برای ارسال پیام در این گروه ابتدا باید <b>%d نفر</b> از دوستانت را به جمع ما دعوت کنی.\n\n👥 با دعوت اعضای جدید، به رشد و پویایی گروه کمک می کنی.\n\n💚 از همراهی تو ممنونیم!", required)
}

func forceAddCompletionText(mode string, user *tele.User) string {
	name := "دوست عزیز"
	if user != nil {
		name = strings.TrimSpace(user.FirstName + " " + user.LastName)
		if name == "" && user.Username != "" {
			name = "@" + user.Username
		}
	}
	mention := html.EscapeString(name)
	if user != nil && user.ID > 0 {
		mention = fmt.Sprintf("<a href=\"tg://user?id=%d\">%s</a>", user.ID, mention)
	}
	if mode == "media" {
		return fmt.Sprintf("🎉 <b>تبریک %s!</b>\n\n💚 ممنون که با دعوت اعضای جدید به رشد گروه کمک کردی.\n\n🔓 <b>محدودیت ارسال رسانه برداشته شد.</b>\n\n🐺 حالا می تونی عکس، فیلم، گیف، استیکر، آهنگ و سایر رسانه ها رو آزادانه ارسال کنی.\n\nاز حضورت ممنونیم ❤️", mention)
	}
	return fmt.Sprintf("🎉 <b>تبریک %s!</b>\n\n🌟 تعداد اعضای موردنیاز با موفقیت به گروه اضافه شدند.\n\n💚 از اینکه برای بزرگ تر شدن جمع ما تلاش کردی، صمیمانه ممنونیم.\n\n🔓 <b>محدودیت ارسال پیام برداشته شد.</b>\n\n🐺 حالا چت برات باز شده و می تونی آزادانه در گروه صحبت کنی.\n\nاز حضورت ممنونیم ❤️", mention)
}

func forceAddMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	active := advancedSettingOn(ctx, repo, forceAddEnabledKey)
	toggleText := "🔒 قفل اد اجباری : ❌"
	toggleStyle := tele.ButtonStyleDanger
	if active {
		toggleText = "🔒 قفل اد اجباری : ✅"
		toggleStyle = tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleText, "ga:forceadd:toggle", "")
	toggle.Style = toggleStyle

	required := forceAddRequired(ctx, repo)
	count := m.Data(fmt.Sprintf("تعداد اجباری : %d نفر", required), "ga:forceadd:noop", "")
	count.Style = tele.ButtonStylePrimary
	minus := m.Data("➖", "ga:forceadd:count:-1", "")
	plus := m.Data("➕", "ga:forceadd:count:1", "")
	minus.Style, plus.Style = tele.ButtonStylePrimary, tele.ButtonStylePrimary

	modeText := "حالت اجباری : همه پیام ها"
	if forceAddMode(ctx, repo) == "media" {
		modeText = "حالت اجباری : پیام های رسانه"
	}
	mode := m.Data(modeText, "ga:forceadd:mode", "")
	mode.Style = tele.ButtonStylePrimary
	back := m.Data("◀ بازگشت", "ga:forceadd:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(minus, count, plus), m.Row(mode), m.Row(back))
	return m
}

func (h *Handler) showGroupForceAdd(c tele.Context) error {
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
	body := "👥 <b>اد اجباری</b>\n\nبا فعال کردن این قابلیت، اعضای گروه برای ارسال پیام یا رسانه باید تعداد مشخصی عضو جدید به گروه دعوت کنند.\n\n🔗 دعوت مستقیم و لینک اختصاصی هر دو پشتیبانی می شوند."
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: forceAddMarkup(ctx, repo)})
}

func (h *Handler) toggleGroupForceAdd(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	value := "on"
	notice := "قفل اد اجباری فعال شد."
	if advancedSettingOn(ctx, repo, forceAddEnabledKey) {
		value, notice = "off", "قفل اد اجباری غیرفعال شد."
	}
	if err := repo.setGroupSetting(ctx, forceAddEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: notice}); err != nil {
		return err
	}
	return h.showGroupForceAdd(c)
}

func (h *Handler) adjustGroupForceAddCount(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات."})
	}
	repo := NewModerationRepository(db)
	required := forceAddRequired(ctx, repo) + delta
	if required < forceAddMinimumRequired {
		required = forceAddMinimumRequired
	}
	if required > forceAddMaximumRequired {
		required = forceAddMaximumRequired
	}
	if err := repo.setGroupSetting(ctx, forceAddRequiredKey, strconv.Itoa(required)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تعداد ناموفق بود."})
	}
	return h.showGroupForceAdd(c)
}

func (h *Handler) toggleGroupForceAddMode(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات."})
	}
	repo := NewModerationRepository(db)
	mode := "media"
	if forceAddMode(ctx, repo) == "media" {
		mode = "all"
	}
	if err := repo.setGroupSetting(ctx, forceAddModeKey, mode); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره حالت ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: forceAddModeNotice(mode), ShowAlert: true}); err != nil {
		return err
	}
	return h.showGroupForceAdd(c)
}

func (h *Handler) forceAddInviteLink(ctx context.Context, repo *ModerationRepository, groupID, inviterID int64) (string, error) {
	var link string
	err := repo.db.QueryRowContext(ctx, `SELECT invite_link FROM force_add_invite_links WHERE inviter_id=? LIMIT 1`, inviterID).Scan(&link)
	if err == nil && strings.TrimSpace(link) != "" {
		return link, nil
	}
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	created, err := h.bot.CreateInviteLink(&tele.Chat{ID: groupID}, &tele.ChatInviteLink{Name: fmt.Sprintf("WolfAdd-%d", inviterID)})
	if err != nil {
		return "", err
	}
	if created == nil || created.InviteLink == "" {
		return "", fmt.Errorf("Telegram returned an empty invite link")
	}
	_, err = repo.db.ExecContext(ctx, `INSERT INTO force_add_invite_links (invite_link, inviter_id) VALUES (?, ?) ON DUPLICATE KEY UPDATE inviter_id=VALUES(inviter_id)`, created.InviteLink, inviterID)
	if err != nil {
		return "", err
	}
	return created.InviteLink, nil
}

func forceAddIsMediaMessage(msg *tele.Message) bool {
	if msg == nil {
		return false
	}
	return msg.Photo != nil || msg.Video != nil || msg.Audio != nil || msg.Document != nil ||
		msg.Animation != nil || msg.Sticker != nil || msg.Voice != nil || msg.VideoNote != nil ||
		msg.Contact != nil || msg.Location != nil || msg.Venue != nil || msg.Poll != nil ||
		msg.Game != nil || msg.Dice != nil
}

func (h *Handler) forceAddExempt(ctx context.Context, repo *ModerationRepository, groupID int64, user *tele.User) bool {
	if user == nil || user.IsBot || isSuperOwnerID(user.ID, h.cfg.SuperOwnerID) {
		return true
	}
	if admin, err := repo.IsAdmin(ctx, user.ID); err == nil && admin {
		return true
	}
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active && owner.TelegramID == user.ID {
		return true
	}
	return false
}

func (h *Handler) enforceGroupForceAdd(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || !isGroupChat(c.Chat()) || c.Message() == nil || c.Sender() == nil || c.Sender().IsBot {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) || h.forceAddExempt(ctx, repo, c.Chat().ID, c.Sender()) {
		return false, nil
	}
	mode := forceAddMode(ctx, repo)
	if mode == "media" && !forceAddIsMediaMessage(c.Message()) {
		return false, nil
	}
	required := forceAddRequired(ctx, repo)
	var invited int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM force_add_invited_members WHERE inviter_id=?`, c.Sender().ID).Scan(&invited); err != nil {
		h.log.Warn("count forced-add invitations", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		return false, nil
	}
	if invited >= required {
		return false, nil
	}
	_ = c.Delete()
	message := forceAddPromptText(required)
	markup := &tele.ReplyMarkup{}
	if link, linkErr := h.forceAddInviteLink(ctx, repo, c.Chat().ID, c.Sender().ID); linkErr == nil {
		button := markup.URL("🔗 لینک دعوت اختصاصی من", link)
		button.Style = tele.ButtonStyleSuccess
		markup.Inline(markup.Row(button))
	} else if h.log != nil {
		h.log.Warn("create forced-add invite link", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", linkErr)
	}
	sent, sendErr := h.bot.Send(c.Chat(), message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup, ReplyTo: c.Message()})
	if sendErr != nil {
		return true, sendErr
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
	return true, nil
}

func (h *Handler) handleGroupForceAddChatMemberUpdate(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || !isGroupChat(update.Chat) ||
		update.NewChatMember == nil || update.NewChatMember.User == nil {
		return nil
	}
	user := update.NewChatMember.User
	if user.IsBot || user.ID <= 0 || !chatMemberIsPresent(update.NewChatMember) || chatMemberIsPresent(update.OldChatMember) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, update.Chat.ID)
	if err != nil {
		return nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) {
		return nil
	}
	var inviterID int64
	if update.InviteLink != nil {
		_ = db.QueryRowContext(ctx, `SELECT inviter_id FROM force_add_invite_links WHERE invite_link=?`, update.InviteLink.InviteLink).Scan(&inviterID)
	}
	if inviterID == 0 && update.Sender != nil && update.Sender.ID != user.ID && !update.Sender.IsBot {
		inviterID = update.Sender.ID
	}
	if inviterID <= 0 || inviterID == user.ID {
		return nil
	}
	result, err := db.ExecContext(ctx, `INSERT IGNORE INTO force_add_invited_members (invited_user_id, inviter_id) VALUES (?, ?)`, user.ID, inviterID)
	if err != nil {
		h.log.Warn("record forced-add invitation", "group_id", update.Chat.ID, "inviter_id", inviterID, "member_id", user.ID, "error", err)
		return nil
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil
	}
	required := forceAddRequired(ctx, repo)
	var invited int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM force_add_invited_members WHERE inviter_id=?`, inviterID).Scan(&invited); err != nil || invited < required {
		return nil
	}
	completion, err := db.ExecContext(ctx, `INSERT IGNORE INTO force_add_completions (inviter_id) VALUES (?)`, inviterID)
	if err != nil {
		h.log.Warn("record forced-add completion", "group_id", update.Chat.ID, "inviter_id", inviterID, "error", err)
		return nil
	}
	justCompleted, _ := completion.RowsAffected()
	if justCompleted == 0 {
		return nil
	}
	mode := forceAddMode(ctx, repo)
	inviter := &tele.User{ID: inviterID}
	var displayName, username string
	if err := db.QueryRowContext(ctx, `SELECT display_name, username FROM members WHERE telegram_id=?`, inviterID).Scan(&displayName, &username); err == nil {
		inviter.FirstName = displayName
		inviter.Username = username
	}
	text := forceAddCompletionText(mode, inviter)
	sent, sendErr := h.bot.Send(update.Chat, text, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if sendErr != nil {
		h.log.Warn("send forced-add completion message", "group_id", update.Chat.ID, "inviter_id", inviterID, "error", sendErr)
		return nil
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
	return nil
}
