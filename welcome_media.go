package main

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	welcomeMediaSettingKey = "welcome_media"
	defaultWelcomeCaption = "❄️🧊 سلام {نام کاربر} عزیز!\n\n☃️ به گروه {نام گروه} خوش اومدی! 💙\n\n❄️🤍 زمستونت برفی و دلت گرم! 🤍❄️\n\n🗓️ {تاریخ}\n⏰ {ساعت}"
)

func welcomeMediaFromMessage(msg *tele.Message) (string, string) {
	if msg == nil {
		return "", ""
	}
	switch {
	case msg.Photo != nil:
		return "photo", msg.Photo.FileID
	case msg.Animation != nil:
		return "animation", msg.Animation.FileID
	case msg.Sticker != nil:
		return "sticker", msg.Sticker.FileID
	case msg.Video != nil:
		return "video", msg.Video.FileID
	case msg.Document != nil:
		return "document", msg.Document.FileID
	case msg.Audio != nil:
		return "audio", msg.Audio.FileID
	case msg.Voice != nil:
		return "voice", msg.Voice.FileID
	case msg.VideoNote != nil:
		return "video_note", msg.VideoNote.FileID
	default:
		return "", ""
	}
}

func readWelcomeMedia(ctx context.Context, repo *ModerationRepository) (string, string) {
	value, err := repo.groupSetting(ctx, welcomeMediaSettingKey)
	if err != nil {
		return "", ""
	}
	kind, fileID, ok := strings.Cut(value, "|")
	if !ok || kind == "" || fileID == "" {
		return "", ""
	}
	return kind, fileID
}

func welcomeMediaSettingsMarkup(hasMedia bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	label := "➕ افزودن رسانه"
	if hasMedia {
		label = "✓ افزودن رسانه"
	}
	add := m.Data(label, "ga:welcome:media:add", "")
	if hasMedia {
		add.Style = tele.ButtonStyleSuccess
	} else {
		add.Style = tele.ButtonStylePrimary
	}
	back := m.Data("◀ بازگشت", "ga:welcome:media:settings:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(add), m.Row(back))
	return m
}

func welcomeMediaPromptMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	cancel := m.Data("لغو", "ga:welcome:media:cancel", "")
	cancel.Style = tele.ButtonStyleDanger
	back := m.Data("◀ بازگشت", "ga:welcome:media:back", "")
	back.Style = tele.ButtonStylePrimary
	m.Inline(m.Row(cancel, back))
	return m
}

func (h *Handler) showWelcomeMediaSettings(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	kind, fileID := readWelcomeMedia(ctx, NewModerationRepository(db))
	hasMedia := kind != "" && fileID != ""
	return c.Edit("رسانه پیام خوش‌آمدگویی گروه را از این بخش ثبت کنید.", &tele.SendOptions{
		ReplyMarkup: welcomeMediaSettingsMarkup(hasMedia),
	})
}

func (h *Handler) beginWelcomeMediaInput(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	h.setOwnerAction(c.Sender().ID, ownerActionFlow{
		GroupID: c.Chat().ID,
		Action:  "welcome_media",
		Step:    "await_media",
	})
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit("رسانه خوش‌آمدگویی خود را ارسال کنید (عکس، استیکر، گیف و غیره).", &tele.SendOptions{
		ReplyMarkup: welcomeMediaPromptMarkup(),
	})
}

func (h *Handler) cancelWelcomeMediaInput(c tele.Context, back bool) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	h.clearOwnerAction(c.Sender().ID)
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	if back {
		return h.showNormalWelcomePanel(c)
	}
	return h.showWelcomeMediaSettings(c)
}

func (h *Handler) handleWelcomeMediaInput(c tele.Context) (bool, error) {
	if c.Chat() == nil || c.Sender() == nil || c.Message() == nil {
		return false, nil
	}
	flow, ok := h.ownerActionFor(c.Sender().ID)
	if !ok || flow.Action != "welcome_media" || flow.GroupID != c.Chat().ID {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return true, c.Send("دسترسی شما برای تنظیم خوش‌آمدگویی تأیید نشد.")
	}
	kind, fileID := welcomeMediaFromMessage(c.Message())
	if kind == "" || fileID == "" {
		return true, c.Send("لطفاً یک عکس، استیکر، گیف، ویدئو یا فایل رسانه‌ای معتبر ارسال کنید.")
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, welcomeMediaSettingKey, kind+"|"+fileID); err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	h.clearOwnerAction(c.Sender().ID)
	if _, err := c.Send("✅ رسانه خوش‌آمدگویی با موفقیت ذخیره شد."); err != nil {
		return true, err
	}
	if err := sendWelcomeMediaPreview(c, kind, fileID); err != nil {
		return true, err
	}
	return true, h.sendNormalWelcomePanel(c)
}

func sendWelcomeMediaPreview(c tele.Context, kind, fileID string) error {
	caption := renderWelcomeCaption(c.Sender(), c.Chat(), time.Now())
	file := tele.File{FileID: fileID}
	opts := &tele.SendOptions{ParseMode: tele.ModeHTML}
	switch kind {
	case "photo":
		_, err := c.Send(&tele.Photo{File: file, Caption: caption}, opts); return err
	case "animation":
		_, err := c.Send(&tele.Animation{File: file, Caption: caption}, opts); return err
	case "video":
		_, err := c.Send(&tele.Video{File: file, Caption: caption}, opts); return err
	case "document":
		_, err := c.Send(&tele.Document{File: file, Caption: caption}, opts); return err
	case "audio":
		_, err := c.Send(&tele.Audio{File: file, Caption: caption}, opts); return err
	case "voice":
		_, err := c.Send(&tele.Voice{File: file, Caption: caption}, opts); return err
	case "sticker":
		if _, err := c.Send(&tele.Sticker{File: file}); err != nil { return err }
		_, err := c.Send(caption, opts); return err
	case "video_note":
		if _, err := c.Send(&tele.VideoNote{File: file}); err != nil { return err }
		_, err := c.Send(caption, opts); return err
	default:
		_, err := c.Send(caption, opts); return err
	}
}

func renderWelcomeCaption(user *tele.User, chat *tele.Chat, now time.Time) string {
	name := "دوست عزیز"
	if user != nil {
		fullName := strings.TrimSpace(user.FirstName + " " + user.LastName)
		if fullName != "" {
			name = fullName
		} else if user.Username != "" {
			name = "@" + user.Username
		}
	}
	groupName := "گروه"
	if chat != nil && strings.TrimSpace(chat.Title) != "" {
		groupName = chat.Title
	}
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("Asia/Tehran", 3*60*60+30*60)
	}
	local := now.In(loc)
	caption := strings.NewReplacer(
		"{نام کاربر}", html.EscapeString(name),
		"{نام گروه}", html.EscapeString(groupName),
		"{تاریخ}", local.Format("2006/01/02"),
		"{ساعت}", local.Format("15:04"),
	).Replace(defaultWelcomeCaption)
	return caption
}

func (h *Handler) sendWelcomeForMember(ctx context.Context, chat *tele.Chat, user *tele.User) error {
	if chat == nil || user == nil || user.IsBot {
		return nil
	}
	db, err := h.groups.Open(ctx, chat.ID)
	if err != nil {
		return err
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "welcome_enabled")
	if err != nil || !enabled {
		return err
	}
	caption := renderWelcomeCaption(user, chat, time.Now())
	kind, fileID := readWelcomeMedia(ctx, repo)
	if fileID == "" {
		_, err = h.bot.Send(chat, caption)
		return err
	}
	file := tele.File{FileID: fileID}
	opts := &tele.SendOptions{ParseMode: tele.ModeHTML}
	switch kind {
	case "photo":
		_, err = h.bot.Send(chat, &tele.Photo{File: file, Caption: caption}, opts)
	case "animation":
		_, err = h.bot.Send(chat, &tele.Animation{File: file, Caption: caption}, opts)
	case "video":
		_, err = h.bot.Send(chat, &tele.Video{File: file, Caption: caption}, opts)
	case "document":
		_, err = h.bot.Send(chat, &tele.Document{File: file, Caption: caption}, opts)
	case "audio":
		_, err = h.bot.Send(chat, &tele.Audio{File: file, Caption: caption}, opts)
	case "voice":
		_, err = h.bot.Send(chat, &tele.Voice{File: file, Caption: caption}, opts)
	case "sticker":
		_, err = h.bot.Send(chat, &tele.Sticker{File: file})
		if err == nil {
			_, err = h.bot.Send(chat, caption, opts)
		}
	case "video_note":
		_, err = h.bot.Send(chat, &tele.VideoNote{File: file})
		if err == nil {
			_, err = h.bot.Send(chat, caption, opts)
		}
	default:
		_, err = h.bot.Send(chat, caption, opts)
	}
	if err != nil {
		return fmt.Errorf("send welcome message: %w", err)
	}
	return nil
}
