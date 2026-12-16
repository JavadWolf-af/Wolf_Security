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

func isRejectedWelcomeMediaKind(kind string) bool {
	return kind == "video" || kind == "video_note"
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
	if isRejectedWelcomeMediaKind(kind) {
		return true, c.Send("ارسال فیلم و ویدئوی گرد برای پیام خوش‌آمدگویی پذیرفته نیست. لطفاً عکس، استیکر، گیف یا فایل صوتی/سندی ارسال کنید.")
	}
	if kind == "" || fileID == "" {
		return true, c.Send("لطفاً عکس، استیکر، گیف یا فایل صوتی/سندی معتبر ارسال کنید.")
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, welcomeMediaSettingKey, kind+"|"+fileID); err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	h.clearOwnerAction(c.Sender().ID)
	if err := c.Send("✅ رسانه خوش‌آمدگویی با موفقیت ذخیره شد."); err != nil {
		return true, err
	}
	if err := h.sendWelcomeMessage(ctx, c.Chat(), c.Sender(), false); err != nil {
		return true, err
	}
	return true, h.sendNormalWelcomePanel(c)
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
		"{تاریخ}", jalaliDate(local),
		"{ساعت}", persianDigits(local.Format("15:04")),
	).Replace(defaultWelcomeCaption)
	return caption
}

// jalaliDate converts a Gregorian date to the Solar Hijri calendar and formats
// it with Persian digits. The conversion uses the 33-year Jalali leap cycle.
func jalaliDate(t time.Time) string {
	jy, jm, jd := gregorianToJalali(t.Year(), int(t.Month()), t.Day())
	return persianDigits(fmt.Sprintf("%04d/%02d/%02d", jy, jm, jd))
}

func persianDigits(value string) string {
	return strings.NewReplacer(
		"0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴",
		"5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹",
	).Replace(value)
}

func gregorianToJalali(gy, gm, gd int) (jy, jm, jd int) {
	gDaysInMonth := [...]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	gy -= 1600
	gm--
	gd--
	gDayNo := 365*gy + (gy+3)/4 - (gy+99)/100 + (gy+399)/400
	for i := 0; i < gm; i++ {
		gDayNo += gDaysInMonth[i]
	}
	if gm > 1 && isGregorianLeapYear(gy+1600) {
		gDayNo++
	}
	gDayNo += gd

	jDayNo := gDayNo - 79
	jNp := jDayNo / 12053
	jDayNo %= 12053
	jy = 979 + 33*jNp + 4*(jDayNo/1461)
	jDayNo %= 1461
	if jDayNo >= 366 {
		jy += (jDayNo - 1) / 365
		jDayNo = (jDayNo - 1) % 365
	}
	if jDayNo < 186 {
		jm = 1 + jDayNo/31
		jd = 1 + jDayNo%31
	} else {
		jm = 7 + (jDayNo-186)/30
		jd = 1 + (jDayNo-186)%30
	}
	return
}

func isGregorianLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func (h *Handler) sendWelcomeForMember(ctx context.Context, chat *tele.Chat, user *tele.User) error {
	return h.sendWelcomeMessage(ctx, chat, user, true)
}

// sendWelcomeMessage is shared by real member welcomes and the owner's preview,
// so both paths always render and deliver exactly the same configured message.
func (h *Handler) sendWelcomeMessage(ctx context.Context, chat *tele.Chat, user *tele.User, requireEnabled bool) error {
	if chat == nil || user == nil || user.IsBot {
		return nil
	}
	db, err := h.groups.Open(ctx, chat.ID)
	if err != nil {
		return err
	}
	repo := NewModerationRepository(db)
	if requireEnabled {
		enabled, err := groupGreetingEnabled(ctx, repo, "welcome_enabled")
		if err != nil || !enabled {
			return err
		}
	}

	caption := renderWelcomeCaption(user, chat, time.Now())
	kind, fileID := readWelcomeMedia(ctx, repo)
	if fileID == "" {
		_, err = h.bot.Send(chat, caption, &tele.SendOptions{ParseMode: tele.ModeHTML})
		return err
	}
	file := tele.File{FileID: fileID}
	opts := &tele.SendOptions{ParseMode: tele.ModeHTML}
	switch kind {
	case "photo":
		_, err = h.bot.Send(chat, &tele.Photo{File: file, Caption: caption}, opts)
	case "animation":
		_, err = h.bot.Send(chat, &tele.Animation{File: file, Caption: caption}, opts)
	case "document":
		_, err = h.bot.Send(chat, &tele.Document{File: file, Caption: caption}, opts)
	case "audio":
		_, err = h.bot.Send(chat, &tele.Audio{File: file, Caption: caption}, opts)
	case "voice":
		_, err = h.bot.Send(chat, &tele.Voice{File: file, Caption: caption}, opts)
	case "sticker":
		// Telegram stickers do not support captions. Keep the original sticker
		// unchanged and send the welcome text as the following message.
		_, err = h.bot.Send(chat, &tele.Sticker{File: file})
		if err == nil {
			_, err = h.bot.Send(chat, caption, opts)
		}
	default:
		// Videos are intentionally not accepted for new welcome settings.
		// If an old video value exists in the database, send the text only.
		_, err = h.bot.Send(chat, caption, opts)
	}
	if err != nil {
		return fmt.Errorf("send welcome message: %w", err)
	}
	return nil
}

// previewWelcomeMessage sends one real welcome message to the current group.
// It uses the same sender as member joins, but does not require the feature to
// be enabled so the preview remains usable while configuring the panel.
func (h *Handler) previewWelcomeMessage(c tele.Context) error {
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
	return h.sendWelcomeMessage(ctx, c.Chat(), c.Sender(), false)
}
