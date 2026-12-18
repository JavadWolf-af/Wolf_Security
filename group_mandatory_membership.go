package main

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	groupMandatoryEnabledKey = "group_mandatory_membership_enabled"
	groupMandatoryChatIDKey = "group_mandatory_membership_chat_id"
	groupMandatoryTitleKey = "group_mandatory_membership_title"
	groupMandatoryUsernameKey = "group_mandatory_membership_username"
	groupMandatoryURLKey = "group_mandatory_membership_url"
	groupMandatoryTypeKey = "group_mandatory_membership_type"
	groupMandatoryDeleteSecondsKey = "group_mandatory_membership_delete_seconds"
)

const groupMandatoryInfo = "• با فعال کردن این قابلیت\n\n⋆ می‌توان گروه یا کانالی در ربات ثبت کرد.\n⋆ ربات کاربران را به عضویت در آن مقصد ملزم می‌کند.\n⋆ کاربران پس از عضویت اجازه چت کردن در گروه را خواهند داشت."

func (h *Handler) showGroupMandatoryMembership(c tele.Context) error {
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
	return c.Edit(panelWidthText(groupMandatoryInfo), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupMandatoryMarkup(ctx, repo)})
}

func groupMandatoryMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	active := advancedSettingOn(ctx, repo, groupMandatoryEnabledKey)
	toggleLabel := "قفل عضویت اجباری : ✘"
	toggleStyle := tele.ButtonStylePrimary
	if active {
		toggleLabel = "قفل عضویت اجباری : ✅"
		toggleStyle = tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:membership:toggle", "")
	toggle.Style = toggleStyle

	destination := advancedSetting(ctx, repo, groupMandatoryTitleKey, "تنظیم نشده")
	destinationButton := m.Data("📮 مقصد : "+destination, "ga:membership:destination", "")
	destinationButton.Style = tele.ButtonStylePrimary

	deleteSeconds, _ := strconv.Atoi(advancedSetting(ctx, repo, groupMandatoryDeleteSecondsKey, "45"))
	if deleteSeconds < 5 { deleteSeconds = 5 }
	if deleteSeconds > 3600 { deleteSeconds = 3600 }
	deleteButton := m.Data(fmt.Sprintf("• زمان حذف شدن پیام ربات : %d ثانیه", deleteSeconds), "ga:membership:noop", "")
	deleteButton.Style = tele.ButtonStylePrimary
	minusFive := m.Data("❮❮", "ga:membership:time:-5", "")
	minusOne := m.Data("❮", "ga:membership:time:-1", "")
	plusOne := m.Data("❯", "ga:membership:time:1", "")
	plusFive := m.Data("❯❯", "ga:membership:time:5", "")
	for _, button := range []tele.Btn{minusFive, minusOne, plusOne, plusFive} { button.Style = tele.ButtonStylePrimary }

	back := m.Data("بازگشت ⤷", "ga:membership:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(destinationButton), m.Row(deleteButton), m.Row(minusFive, minusOne, plusOne, plusFive), m.Row(back))
	return m
}

func (h *Handler) beginGroupMandatoryInput(c tele.Context, action string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: action, Step: "collect"})
	if action == "group_mandatory_destination" {
		botIdentity := ""
		if h.bot.Me != nil && strings.TrimSpace(h.bot.Me.Username) != "" {
			botIdentity = "\nربات: @" + strings.TrimPrefix(h.bot.Me.Username, "@")
		}
		return c.Respond(&tele.CallbackResponse{
			Text: "لطفاً آیدی عددی یا آیدی عمومی گروه/کانال را ارسال کنید.\nمثال: @link4you یا -1001234567890\n⚠️ مقصد خصوصی پشتیبانی نمی‌شود." + botIdentity,
			ShowAlert: true,
		})
	}
	return c.Respond(&tele.CallbackResponse{
		Text: "لطفاً متن دلخواه پیام عضویت اجباری را ارسال کنید.",
		ShowAlert: true,
	})
}

func (h *Handler) toggleGroupMandatoryMembership(c tele.Context) error {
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
	active := advancedSettingOn(ctx, repo, groupMandatoryEnabledKey)
	value := "on"
	notice := "قفل عضویت اجباری فعال شد."
	if active {
		value = "off"
		notice = "قفل عضویت اجباری غیرفعال شد."
	} else if advancedSetting(ctx, repo, groupMandatoryChatIDKey, "") == "" {
		return c.Respond(&tele.CallbackResponse{Text: "ابتدا مقصد عضویت اجباری را تنظیم کنید."})
	}
	if err := repo.setGroupSetting(ctx, groupMandatoryEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: notice}); err != nil {
		return err
	}
	return h.showGroupMandatoryMembership(c)
}

func (h *Handler) handleGroupMandatoryInput(c tele.Context, flow ownerActionFlow, input string) error {
	if c.Chat() == nil || c.Sender() == nil || flow.GroupID != c.Chat().ID {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return c.Send("⚠️ دسترسی شما برای تغییر این تنظیمات تأیید نشد.")
	}
	input = strings.TrimSpace(input)
	if input == "" {
		return c.Send("⚠️ مقدار خالی قابل قبول نیست. دوباره ارسال کنید.")
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return c.Send("⚠️ خطا در دریافت تنظیمات گروه.")
	}
	repo := NewModerationRepository(db)

	switch flow.Action {
	case "group_mandatory_destination":
		ref, parseErr := parseGroupReference(input)
		if parseErr != nil {
			return c.Send("⚠️ آیدی یا لینک عمومی معتبر نیست. لطفاً دوباره ارسال کنید.")
		}
		if ref.PrivateInvite {
			return c.Send("⚠️ کانال یا گروه خصوصی پشتیبانی نمی‌شود.")
		}
		chat, resolveErr := h.resolveChatInput(input)
		if resolveErr != nil || chat == nil {
			return c.Send("⚠️ مقصد پیدا نشد. آیدی عددی یا آیدی عمومی معتبر را ارسال کنید.")
		}
		if chat.ID == flow.GroupID {
			return c.Send("⚠️ نمی‌توانید همین گروه را به‌عنوان مقصد عضویت اجباری ثبت کنید.")
		}
		if chat.Type != tele.ChatChannel && chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
			return c.Send("⚠️ مقصد باید یک گروه یا کانال تلگرام باشد.")
		}
		if strings.TrimSpace(chat.Username) == "" {
			return c.Send("⚠️ کانال یا گروه خصوصی پشتیبانی نمی‌شود.")
		}
		if h.bot.Me == nil {
			return c.Send("⚠️ اطلاعات ربات در دسترس نیست.")
		}
		botMember, memberErr := h.bot.ChatMemberOf(chat, h.bot.Me)
		if memberErr != nil || botMember == nil || (botMember.Role != tele.Administrator && botMember.Role != tele.Creator) {
			return c.Send("⚠️ ابتدا ربات Wolf Security را در مقصد ادمین کنید تا بتواند عضویت کاربران را بررسی کند.")
		}
		values := map[string]string{
			groupMandatoryChatIDKey: fmt.Sprint(chat.ID),
			groupMandatoryTitleKey: chat.Title,
			groupMandatoryUsernameKey: chat.Username,
			groupMandatoryURLKey: "https://t.me/" + strings.TrimPrefix(chat.Username, "@"),
			groupMandatoryTypeKey: string(chat.Type),
		}
		for key, value := range values {
			if err := repo.setGroupSetting(ctx, key, value); err != nil {
				return c.Send("⚠️ ذخیره مقصد ناموفق بود.")
			}
		}
		h.clearOwnerAction(c.Sender().ID)
		if _, err := h.bot.Send(c.Chat(), " مقصد عضویت اجباری با موفقیت ثبت شد. ✅"); err != nil {
			return err
		}
		return c.Send(panelWidthText(groupMandatoryInfo), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupMandatoryMarkup(ctx, repo)})

	}
	return nil
}

// enforceGroupMandatoryMembership blocks ordinary members from chatting until
// they join the configured public group or channel. Telegram admins and the
// configured group owner retain their management access.
func (h *Handler) enforceGroupMandatoryMembership(c tele.Context, ctx context.Context, db *sql.DB) (bool, error) {
	if c == nil || c.Message() == nil || !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, groupMandatoryEnabledKey) {
		return false, nil
	}
	if h.identityMemberExempt(ctx, db, c.Chat().ID, c.Sender()) {
		return false, nil
	}
	rawID := advancedSetting(ctx, repo, groupMandatoryChatIDKey, "")
	targetID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || targetID == 0 {
		h.log.Warn("mandatory membership is enabled without a valid destination", "group_id", c.Chat().ID)
		return false, nil
	}
	target := &tele.Chat{ID: targetID}
	member, err := h.bot.ChatMemberOf(target, c.Sender())
	if err != nil || member == nil {
		h.log.Warn("check mandatory group membership", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "destination_id", targetID, "error", err)
		return false, nil
	}
	if member.Role != tele.Left && member.Role != tele.Kicked {
		return false, nil
	}
	_ = h.bot.Delete(c.Message())
	title := advancedSetting(ctx, repo, groupMandatoryTitleKey, "کانال یا گروه")
	deleteSeconds, _ := strconv.Atoi(advancedSetting(ctx, repo, groupMandatoryDeleteSecondsKey, "45"))
	if deleteSeconds < 5 { deleteSeconds = 45 }
	url := advancedSetting(ctx, repo, groupMandatoryURLKey, "")
	if url == "" {
		return true, nil
	}
	message := "🛡️ <b>احراز عضویت</b>\n\n<b>دسترسی شما موقتاً محدود شده است.</b>\n\nبرای فعال‌سازی امکان ارسال پیام، عضویت در کانال یا گروه تعیین‌شده توسط مدیر الزامی است.\n\nپس از عضویت، دکمهٔ «بررسی و تأیید عضویت» را انتخاب کنید."
	markup := &tele.ReplyMarkup{}
	join := markup.URL("📮 عضویت در "+title, url)
	join.Style = tele.ButtonStylePrimary
	verify := markup.Data("🔄 بررسی و تأیید عضویت", "ga:membership:verify", "")
	verify.Style = tele.ButtonStyleSuccess
	markup.Inline(markup.Row(join), markup.Row(verify))
	if sent, sendErr := h.bot.Send(c.Chat(), message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup}); sendErr != nil {
		h.log.Warn("send mandatory membership prompt", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", sendErr)
	} else if sent != nil {
		time.AfterFunc(time.Duration(deleteSeconds)*time.Second, func() {
			if deleteErr := h.bot.Delete(sent); deleteErr != nil {
				h.log.Warn("delete mandatory membership prompt", "group_id", c.Chat().ID, "message_id", sent.ID, "error", deleteErr)
			}
		})
	}
	return true, nil
}


func (h *Handler) verifyGroupMandatoryMembership(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}

	chat := c.Chat()
	// Stop Telegram's callback spinner, then replace the old membership prompt
	// with a normal bot message in the group chat.
	_ = c.Respond()
	if prompt := c.Message(); prompt != nil {
		if err := h.bot.Delete(prompt); err != nil {
			h.log.Warn("delete mandatory membership prompt after verification", "group_id", chat.ID, "message_id", prompt.ID, "error", err)
		}
	}

	sendResult := func(message string, markup *tele.ReplyMarkup) error {
		if _, err := h.bot.Send(chat, message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup}); err != nil {
			h.log.Warn("send mandatory membership verification result", "group_id", chat.ID, "user_id", c.Sender().ID, "error", err)
			return err
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, chat.ID)
	if err != nil {
		return sendResult("⚠️ در حال حاضر امکان بررسی عضویت وجود ندارد. لطفاً کمی بعد دوباره تلاش کنید.", nil)
	}

	repo := NewModerationRepository(db)
	rawID := advancedSetting(ctx, repo, groupMandatoryChatIDKey, "")
	targetID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || targetID == 0 {
		return sendResult("⚠️ مقصد عضویت اجباری هنوز به‌درستی تنظیم نشده است. لطفاً با مدیر گروه تماس بگیرید.", nil)
	}

	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: targetID}, c.Sender())
	if err != nil || member == nil {
		return sendResult("⚠️ بررسی عضویت با خطا روبه‌رو شد. لطفاً کمی بعد دوباره تلاش کنید.", nil)
	}

	if member.Role == tele.Left || member.Role == tele.Kicked {
		title := advancedSetting(ctx, repo, groupMandatoryTitleKey, "کانال یا گروه")
		url := advancedSetting(ctx, repo, groupMandatoryURLKey, "")
		message := "⚠️ <b>عضویت شما هنوز تأیید نشده است.</b>\n\nابتدا در مقصد عضویت شوید و سپس دوباره دکمهٔ بررسی را انتخاب کنید."
		markup := &tele.ReplyMarkup{}
		if url != "" {
			join := markup.URL("📮 عضویت در "+title, url)
			join.Style = tele.ButtonStylePrimary
			verify := markup.Data("🔄 بررسی و تأیید عضویت", "ga:membership:verify", "")
			verify.Style = tele.ButtonStyleSuccess
			markup.Inline(markup.Row(join), markup.Row(verify))
			return sendResult(message, markup)
		}
		return sendResult(message, nil)
	}

	return sendResult(" <b>عضویت شما با موفقیت تأیید شد.</b> ✅\n\nاکنون می‌توانید در این گروه پیام ارسال کنید.", nil)
}

func (h *Handler) adjustGroupMandatoryDeleteTime(c tele.Context, delta int) error {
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
	seconds, _ := strconv.Atoi(advancedSetting(ctx, repo, groupMandatoryDeleteSecondsKey, "45"))
	seconds += delta
	if seconds < 5 { seconds = 5 }
	if seconds > 3600 { seconds = 3600 }
	if err := repo.setGroupSetting(ctx, groupMandatoryDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره زمان ناموفق بود."})
	}
	return h.showGroupMandatoryMembership(c)
}
