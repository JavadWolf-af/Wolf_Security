package main

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	goodbyeMediaSettingKey = "goodbye_media"
	goodbyeAutoDeleteEnabledKey = "goodbye_auto_delete_enabled"
	goodbyeAutoDeleteSecondsKey = "goodbye_auto_delete_seconds"
	defaultGoodbyeAutoDeleteSeconds = 30
	minimumGoodbyeAutoDeleteSeconds = 10
	defaultGoodbyeCaption = "❄️🧊 خداحافظ {نام کاربر} عزیز!\n\n☃️ از گروه {نام گروه} رفتی! 💙\n\n❄️🤍 زمستونت برفی و دلت گرم! 🤍\n\n🗓️ {تاریخ}\n⏰ {ساعت}"
)

func goodbyeMediaFromMessage(msg *tele.Message) (string, string) {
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

func isRejectedGoodbyeMediaKind(kind string) bool {
	return kind == "video" || kind == "video_note"
}

func readGoodbyeMedia(ctx context.Context, repo *ModerationRepository) (string, string) {
	value, err := repo.groupSetting(ctx, goodbyeMediaSettingKey)
	if err != nil {
		return "", ""
	}
	kind, fileID, ok := strings.Cut(value, "|")
	if !ok || kind == "" || fileID == "" {
		return "", ""
	}
	return kind, fileID
}

func goodbyeMediaSettingsMarkup(hasMedia bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	label := "➕ افزودن رسانه"
	if hasMedia {
		label = " افزودن رسانه ✅"
	}
	add := m.Data(label, "ga:goodbye:media:add", "")
	if hasMedia {
		add.Style = tele.ButtonStyleSuccess
	} else {
		add.Style = tele.ButtonStylePrimary
	}
	back := m.Data("بازگشت ⤷", "ga:goodbye:media:settings:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(add), m.Row(back))
	return m
}

func goodbyeMediaPromptMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	cancel := m.Data("لغو", "ga:goodbye:media:cancel", "")
	cancel.Style = tele.ButtonStyleDanger
	back := m.Data("بازگشت ⤷", "ga:goodbye:media:back", "")
	back.Style = tele.ButtonStylePrimary
	m.Inline(m.Row(cancel, back))
	return m
}

func (h *Handler) showGoodbyeMediaSettings(c tele.Context) error {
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
	kind, fileID := readGoodbyeMedia(ctx, NewModerationRepository(db))
	hasMedia := kind != "" && fileID != ""
	return c.Edit("رسانه پیام خداحافظی گروه را از این بخش ثبت کنید.", &tele.SendOptions{
		ReplyMarkup: goodbyeMediaSettingsMarkup(hasMedia),
	})
}

func (h *Handler) beginGoodbyeMediaInput(c tele.Context) error {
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
		Action:  "goodbye_media",
		Step:    "await_media",
		PromptMessageID: c.Message().ID,
	})
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit("رسانه خداحافظی خود را ارسال کنید (عکس، استیکر، گیف و غیره).", &tele.SendOptions{
		ReplyMarkup: goodbyeMediaPromptMarkup(),
	})
}

func (h *Handler) cancelGoodbyeMediaInput(c tele.Context, back bool) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	h.clearOwnerAction(c.Sender().ID)
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	if back {
		return h.showNormalGoodbyePanel(c)
	}
	return h.showGoodbyeMediaSettings(c)
}

func (h *Handler) handleGoodbyeMediaInput(c tele.Context) (bool, error) {
	if c.Chat() == nil || c.Sender() == nil || c.Message() == nil {
		return false, nil
	}
	flow, ok := h.ownerActionFor(c.Sender().ID)
	if !ok || flow.Action != "goodbye_media" || flow.GroupID != c.Chat().ID {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return true, c.Send("دسترسی شما برای تنظیم خداحافظی تأیید نشد.")
	}
	kind, fileID := goodbyeMediaFromMessage(c.Message())
	if isRejectedGoodbyeMediaKind(kind) {
		return true, c.Send("ارسال فیلم و ویدئوی گرد برای پیام خداحافظی پذیرفته نیست. لطفاً عکس، استیکر، گیف یا فایل صوتی/سندی ارسال کنید.")
	}
	if kind == "" || fileID == "" {
		return true, c.Send("لطفاً عکس، استیکر، گیف یا فایل صوتی/سندی معتبر ارسال کنید.")
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, goodbyeMediaSettingKey, kind+"|"+fileID); err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	// Remove the upload prompt (including its Back/Cancel buttons) after media is received.
	if flow.PromptMessageID > 0 {
		h.scheduleGroupMessageDeletion(&tele.Message{ID: flow.PromptMessageID, Chat: c.Chat()}, time.Millisecond)
	}
	h.clearOwnerAction(c.Sender().ID)

	// Remove the owner's uploaded media from the group after it has been saved.
	h.scheduleGroupMessageDeletion(c.Message(), time.Millisecond)

	// Keep the confirmation only momentarily; the goodbye preview follows it.
	confirmation, err := h.bot.Send(c.Chat(), " رسانه خداحافظی با موفقیت ذخیره شد. ✅")
	if err != nil {
		return true, err
	}
	h.scheduleGroupMessageDeletion(confirmation, time.Millisecond)

	if err := h.sendGoodbyeMessage(ctx, c.Chat(), c.Sender(), false); err != nil {
		return true, err
	}
	return true, h.sendNormalGoodbyePanel(c)
}

func renderGoodbyeCaption(user *tele.User, chat *tele.Chat, now time.Time) string {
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
		"{تاریخ}", jalaliDate(local),
		"{ساعت}", persianDigits(local.Format("15:04")),
	).Replace(defaultGoodbyeCaption)
	return caption
}

func goodbyeAutoDeleteSeconds(ctx context.Context, repo *ModerationRepository) int {
	seconds, err := strconv.Atoi(advancedSetting(ctx, repo, goodbyeAutoDeleteSecondsKey, strconv.Itoa(defaultGoodbyeAutoDeleteSeconds)))
	if err != nil {
		return defaultGoodbyeAutoDeleteSeconds
	}
	if seconds < minimumGoodbyeAutoDeleteSeconds {
		return minimumGoodbyeAutoDeleteSeconds
	}
	if seconds > 5999 {
		return 5999
	}
	return seconds
}

func formatGoodbyeAutoDeleteDuration(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	minutes := seconds / 60
	remainder := seconds % 60
	return persianDigits(fmt.Sprintf("%02d:%02d", minutes, remainder))
}

func (h *Handler) sendGoodbyeForMember(ctx context.Context, chat *tele.Chat, user *tele.User) error {
	return h.sendGoodbyeMessage(ctx, chat, user, true)
}

// sendGoodbyeMessage is shared by real member goodbyes and the owner's preview,
// so both paths always render and deliver exactly the same configured message.
func (h *Handler) sendGoodbyeMessage(ctx context.Context, chat *tele.Chat, user *tele.User, requireEnabled bool) error {
	if chat == nil || user == nil || user.IsBot {
		return nil
	}
	db, err := h.groups.Open(ctx, chat.ID)
	if err != nil {
		return err
	}
	repo := NewModerationRepository(db)
	if requireEnabled {
		enabled, err := groupGreetingEnabled(ctx, repo, "goodbye_enabled")
		if err != nil || !enabled {
			return err
		}
	}

	caption := renderGoodbyeCaption(user, chat, time.Now())
	kind, fileID := readGoodbyeMedia(ctx, repo)
	var sentMessages []*tele.Message
	send := func(payload interface{}, opts *tele.SendOptions) error {
		message, sendErr := h.bot.Send(chat, payload, opts)
		if sendErr != nil {
			return sendErr
		}
		if message != nil {
			sentMessages = append(sentMessages, message)
		}
		return nil
	}
	if fileID == "" {
		err = send(caption, &tele.SendOptions{ParseMode: tele.ModeHTML})
	} else {
		file := tele.File{FileID: fileID}
		opts := &tele.SendOptions{ParseMode: tele.ModeHTML}
		switch kind {
		case "photo":
			err = send(&tele.Photo{File: file, Caption: caption}, opts)
		case "animation":
			err = send(&tele.Animation{File: file, Caption: caption}, opts)
		case "document":
			err = send(&tele.Document{File: file, Caption: caption}, opts)
		case "audio":
			err = send(&tele.Audio{File: file, Caption: caption}, opts)
		case "voice":
			err = send(&tele.Voice{File: file, Caption: caption}, opts)
		case "sticker":
			// Telegram stickers do not support captions. Keep the original sticker
			// unchanged and send the goodbye text as the following message.
			err = send(&tele.Sticker{File: file}, &tele.SendOptions{})
			if err == nil {
				err = send(caption, opts)
			}
		default:
			// Videos are intentionally not accepted for new goodbye settings.
			// If an old video value exists in the database, send the text only.
			err = send(caption, opts)
		}
	}
	if err != nil {
		return fmt.Errorf("send goodbye message: %w", err)
	}
	// Auto-delete applies to real member goodbyes, not the owner's preview.
	if requireEnabled && advancedSettingOn(ctx, repo, goodbyeAutoDeleteEnabledKey) {
		delay := time.Duration(goodbyeAutoDeleteSeconds(ctx, repo)) * time.Second
		for _, message := range sentMessages {
			h.scheduleGroupMessageDeletion(message, delay)
		}
	}
	return nil
}

// previewGoodbyeMessage sends one real goodbye message to the current group.
// It uses the same sender as member joins, but does not require the feature to
// be enabled so the preview remains usable while configuring the panel.
func (h *Handler) previewGoodbyeMessage(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.sendGoodbyeMessage(ctx, c.Chat(), c.Sender(), false)
}


func goodbyeIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	button := m.Data("✘ خداحافظی", "ga:goodbye:intro:enable", "")
	button.Style = tele.ButtonStylePrimary
	back := m.Data("بازگشت ⤷", "ga:goodbye:intro:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(button), m.Row(back))
	return m
}

func (h *Handler) showGoodbyeSettingsEntry(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."}) }
	enabled, err := groupGreetingEnabled(ctx, NewModerationRepository(db), "goodbye_enabled")
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed}) }
	if enabled { return h.showGoodbyePanel(c) }
	return c.Edit("• در این بخش شما قادر هستید\nخداحافظی را بر اساس سلیقه خود تنظیم کنید!", &tele.SendOptions{ReplyMarkup: goodbyeIntroMarkup()})
}

func (h *Handler) enableGoodbye(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."}) }
	if err := NewModerationRepository(db).setGroupSetting(ctx, "goodbye_enabled", "on"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
	return h.showGoodbyePanel(c)
}

func (h *Handler) disableGoodbye(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."}) }
	if err := NewModerationRepository(db).setGroupSetting(ctx, "goodbye_enabled", "off"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
	return c.Edit("• در این بخش شما قادر هستید\nخداحافظی را بر اساس سلیقه خود تنظیم کنید!", &tele.SendOptions{ReplyMarkup: goodbyeIntroMarkup()})
}

func goodbyeMarkup(enabled, hasMedia, autoDeleteEnabled bool, autoDeleteSeconds int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data(" خداحافظی ✅", "ga:goodbye:toggle", "")
	toggle.Style = tele.ButtonStyleSuccess
	editLabel, editStyle := "✏️ تنظیم پیام خداحافظی", tele.ButtonStylePrimary
	if hasMedia { editLabel, editStyle = " تنظیم پیام خداحافظی ✅", tele.ButtonStyleSuccess }
	edit := m.Data(editLabel, "ga:goodbye:media:open", "")
	edit.Style = editStyle
	preview := m.Data("👁 مشاهده پیام خداحافظی", "ga:goodbye:preview", "")
	preview.Style = tele.ButtonStylePrimary
	autoLabel, autoStyle := "✘ حذف خودکار خداحافظی: غیرفعال", tele.ButtonStylePrimary
	if autoDeleteEnabled { autoLabel, autoStyle = " حذف خودکار خداحافظی: فعال ✅", tele.ButtonStyleSuccess }
	auto := m.Data(autoLabel, "ga:goodbye:auto-delete:toggle", "")
	auto.Style = autoStyle
	back := m.Data("بازگشت ⤷", "ga:goodbye:intro:back", "")
	back.Style = tele.ButtonStyleDanger
	if autoDeleteEnabled {
		timeButton := m.Data("⏱ زمان حذف: "+formatGoodbyeAutoDeleteDuration(autoDeleteSeconds), "ga:goodbye:auto-delete:noop", "")
		timeButton.Style = tele.ButtonStylePrimary
		minusMinute := m.Data("❮❮", "ga:goodbye:auto-delete:time:-60", "")
		minusSecond := m.Data("❮", "ga:goodbye:auto-delete:time:-1", "")
		plusSecond := m.Data("❯", "ga:goodbye:auto-delete:time:1", "")
		plusMinute := m.Data("❯❯", "ga:goodbye:auto-delete:time:60", "")
		for _, button := range []tele.Btn{minusMinute, minusSecond, plusSecond, plusMinute} { button.Style = tele.ButtonStylePrimary }
		m.Inline(m.Row(toggle), m.Row(edit), m.Row(preview), m.Row(auto), m.Row(timeButton), m.Row(minusMinute, minusSecond, plusSecond, plusMinute), m.Row(back))
	} else {
		m.Inline(m.Row(toggle), m.Row(edit), m.Row(preview), m.Row(auto), m.Row(back))
	}
	return m
}

func (h *Handler) showGoodbyePanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."}) }
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "goodbye_enabled")
	if err != nil { return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed}) }
	_, fileID := readGoodbyeMedia(ctx, repo)
	body := "<b>متن پیش‌فرض خداحافظی</b>\n\n" + defaultGoodbyeCaption
	if fileID != "" { body += "\n\n<i>رسانه خداحافظی ثبت شده است.</i>" }
	return c.Edit(panelWidthTextWithWidth(body, 52), &tele.SendOptions{ParseMode: tele.ModeHTML,
		ReplyMarkup: goodbyeMarkup(enabled, fileID != "", advancedSettingOn(ctx, repo, goodbyeAutoDeleteEnabledKey), goodbyeAutoDeleteSeconds(ctx, repo))})
}

func (h *Handler) toggleGoodbyeAutoDelete(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:msgGreetingSettingsFailed}) }
	repo := NewModerationRepository(db)
	value := "on"
	if advancedSettingOn(ctx, repo, goodbyeAutoDeleteEnabledKey) { value = "off" }
	if err := repo.setGroupSetting(ctx, goodbyeAutoDeleteEnabledKey, value); err != nil { return c.Respond(&tele.CallbackResponse{Text:msgGreetingSettingsFailed}) }
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
	return h.showGoodbyePanel(c)
}

func (h *Handler) adjustGoodbyeAutoDeleteTime(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Respond(&tele.CallbackResponse{Text:"دسترسی ندارید."}) }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Respond(&tele.CallbackResponse{Text:msgGreetingSettingsFailed}) }
	repo := NewModerationRepository(db)
	seconds := goodbyeAutoDeleteSeconds(ctx, repo) + delta
	if seconds < minimumGoodbyeAutoDeleteSeconds {
		return c.Respond(&tele.CallbackResponse{Text:"حداقل زمان حذف خودکار خداحافظی ۱۰ ثانیه است.", ShowAlert:true})
	}
	if seconds > 5999 { seconds = 5999 }
	if err := repo.setGroupSetting(ctx, goodbyeAutoDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text:msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil { return err }
	return h.showGoodbyePanel(c)
}


func (h *Handler) showNormalGoodbyePanel(c tele.Context) error {
	return h.showGoodbyePanel(c)
}

func (h *Handler) sendNormalGoodbyePanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return c.Send("دسترسی ندارید.") }
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return c.Send("خطا در دریافت تنظیمات گروه.") }
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "goodbye_enabled")
	if err != nil { return c.Send(msgGreetingSettingsFailed) }
	_, fileID := readGoodbyeMedia(ctx, repo)
	body := "<b>متن پیش‌فرض خداحافظی</b>\n\n" + defaultGoodbyeCaption
	if fileID != "" { body += "\n\n<i>رسانه خداحافظی ثبت شده است.</i>" }
	return c.Send(panelWidthTextWithWidth(body, 52), &tele.SendOptions{ParseMode: tele.ModeHTML,
		ReplyMarkup: goodbyeMarkup(enabled, fileID != "", advancedSettingOn(ctx, repo, goodbyeAutoDeleteEnabledKey), goodbyeAutoDeleteSeconds(ctx, repo))})
}
