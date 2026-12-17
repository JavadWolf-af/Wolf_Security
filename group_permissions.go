package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

type groupPermission struct {
	key   string
	label string
	get   func(tele.Rights) bool
	set   func(*tele.Rights, bool)
}

var groupPermissions = []groupPermission{
	{"messages", "ارسال پیام", func(r tele.Rights) bool { return r.CanSendMessages }, func(r *tele.Rights, v bool) { r.CanSendMessages = v }},
	{"photos", "ارسال عکس", func(r tele.Rights) bool { return r.CanSendPhotos }, func(r *tele.Rights, v bool) { r.CanSendPhotos = v }},
	{"videos", "ارسال ویدیو", func(r tele.Rights) bool { return r.CanSendVideos }, func(r *tele.Rights, v bool) { r.CanSendVideos = v }},
	{"video_notes", "ارسال ویدیوی سلفی", func(r tele.Rights) bool { return r.CanSendVideoNotes }, func(r *tele.Rights, v bool) { r.CanSendVideoNotes = v }},
	{"audios", "ارسال آهنگ", func(r tele.Rights) bool { return r.CanSendAudios }, func(r *tele.Rights, v bool) { r.CanSendAudios = v }},
	{"voice_notes", "ارسال ویس", func(r tele.Rights) bool { return r.CanSendVoiceNotes }, func(r *tele.Rights, v bool) { r.CanSendVoiceNotes = v }},
	{"documents", "ارسال فایل", func(r tele.Rights) bool { return r.CanSendDocuments }, func(r *tele.Rights, v bool) { r.CanSendDocuments = v }},
	{"stickers_gifs", "ارسال استیکر و گیف", func(r tele.Rights) bool { return r.CanSendOther }, func(r *tele.Rights, v bool) { r.CanSendOther = v }},
	{"polls", "ارسال نظرسنجی", func(r tele.Rights) bool { return r.CanSendPolls }, func(r *tele.Rights, v bool) { r.CanSendPolls = v }},
	{"previews", "پیشنهاد لینک‌ها", func(r tele.Rights) bool { return r.CanAddPreviews }, func(r *tele.Rights, v bool) { r.CanAddPreviews = v }},
	{"reactions", "ری‌اکشن به پیام", func(r tele.Rights) bool { return r.CanReactToMessages }, func(r *tele.Rights, v bool) { r.CanReactToMessages = v }},
	{"edit_tag", "ویرایش تگ شخصی", func(r tele.Rights) bool { return r.CanEditTag }, func(r *tele.Rights, v bool) { r.CanEditTag = v }},
	{"change_info", "تغییر اطلاعات گروه", func(r tele.Rights) bool { return r.CanChangeInfo }, func(r *tele.Rights, v bool) { r.CanChangeInfo = v }},
	{"invite_users", "دعوت کاربران", func(r tele.Rights) bool { return r.CanInviteUsers }, func(r *tele.Rights, v bool) { r.CanInviteUsers = v }},
	{"pin_messages", "سنجاق کردن پیام", func(r tele.Rights) bool { return r.CanPinMessages }, func(r *tele.Rights, v bool) { r.CanPinMessages = v }},
}

func findGroupPermission(key string) (groupPermission, bool) {
	for _, permission := range groupPermissions {
		if permission.key == key {
			return permission, true
		}
	}
	return groupPermission{}, false
}

func groupPermissionsMarkup(rights tele.Rights) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(groupPermissions)+1)
	for _, permission := range groupPermissions {
		status := "بسته است"
		if permission.get(rights) {
			status = "باز است"
		}
		button := m.Data(fmt.Sprintf("%s: %s", permission.label, status), "ga:permissions:toggle:"+permission.key, "")
		button.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(button))
	}
	back := m.Data("◀ بازگشت", "ga:permissions:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) loadGroupDefaultPermissions(chatID int64) (tele.Rights, error) {
	chat, err := h.bot.ChatByID(&tele.Chat{ID: chatID})
	if err != nil {
		return tele.Rights{}, fmt.Errorf("دریافت تنظیمات مجوزهای گروه ناموفق بود: %w", err)
	}
	if chat == nil || chat.Permissions == nil {
		return tele.Rights{}, fmt.Errorf("تلگرام وضعیت مجوزهای پیش‌فرض این گروه را برنگرداند.")
	}
	return *chat.Permissions, nil
}

func (h *Handler) showGroupPermissions(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	rights, err := h.loadGroupDefaultPermissions(c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	body := "⚙️ <b>تنظیمات پیشرفته | مجوزهای گروه</b>"
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupPermissionsMarkup(rights)})
}

func (h *Handler) toggleGroupPermission(c tele.Context, key string) error {
	if c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return nil
	}
	permission, ok := findGroupPermission(strings.TrimSpace(key))
	if !ok {
		return c.Respond(&tele.CallbackResponse{Text: "مجوز انتخاب‌شده معتبر نیست.", ShowAlert: true})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	rights, err := h.loadGroupDefaultPermissions(c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	permission.set(&rights, !permission.get(rights))
	// Keep every permission independent: toggling one option must not implicitly
	// change the other media/message permissions.
	rights.Independent = true
	if err := h.bot.SetGroupPermissions(c.Chat(), rights); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "تغییر مجوز در تلگرام ناموفق بود. مطمئن شوید ربات دسترسی لازم را دارد.", ShowAlert: true})
	}
	updated, err := h.loadGroupDefaultPermissions(c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "مجوز تغییر کرد، اما دریافت وضعیت جدید ناموفق بود. صفحه را دوباره باز کنید.", ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit("⚙️ <b>تنظیمات پیشرفته | مجوزهای گروه</b>", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupPermissionsMarkup(updated)})
}
