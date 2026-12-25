package app

import (
	"context"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"strconv"
	"strings"
	"time"
)

// Source: welcome_media.go
const (
	welcomeMediaSettingKey          = "welcome_media"
	welcomeAutoDeleteEnabledKey     = "welcome_auto_delete_enabled"
	welcomeAutoDeleteSecondsKey     = "welcome_auto_delete_seconds"
	defaultWelcomeAutoDeleteSeconds = 30
	minimumWelcomeAutoDeleteSeconds = 10
	defaultWelcomeCaption           = msgCentralizedE41B55B5FD6DDD94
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
	label := msgCentralized643D13D865643D8D
	if hasMedia {
		label = msgCentralizedD066DF7594CA7353
	}
	add := m.Data(label, "ga:welcome:media:add", "")
	if hasMedia {
		add.Style = tele.ButtonStyleSuccess
	} else {
		add.Style = tele.ButtonStylePrimary
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:welcome:media:settings:back", "")
	back.Style = tele.ButtonStyleDanger
	if hasMedia {
		remove := m.Data(msgCentralized336A06D2F6041AFB, "ga:welcome:media:delete", "")
		remove.Style = tele.ButtonStyleDanger
		m.Inline(m.Row(add), m.Row(remove), m.Row(back))
	} else {
		m.Inline(m.Row(add), m.Row(back))
	}
	return m
}

func welcomeMediaPromptMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	cancel := m.Data(msgPanelButton07, "ga:welcome:media:cancel", "")
	cancel.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:welcome:media:back", "")
	back.Style = tele.ButtonStyleDanger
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	kind, fileID := readWelcomeMedia(ctx, NewModerationRepository(db))
	hasMedia := kind != "" && fileID != ""
	return c.Edit(msgCentralized92013A89833A7E82, &tele.SendOptions{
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	h.setOwnerAction(c.Sender().ID, ownerActionFlow{
		GroupID:         c.Chat().ID,
		Action:          "welcome_media",
		Step:            "await_media",
		PromptMessageID: c.Message().ID,
	})
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(msgCentralizedFA242BE87A5B8DD5, &tele.SendOptions{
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
		return true, c.Send(msgCentralized6483E05F83BFCCC0)
	}
	kind, fileID := welcomeMediaFromMessage(c.Message())
	if isRejectedWelcomeMediaKind(kind) {
		return true, c.Send(msgCentralizedB7B7CC5A116A7F68)
	}
	if kind == "" || fileID == "" {
		return true, c.Send(msgCentralized0CB98EDC8529B54C)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, welcomeMediaSettingKey, kind+"|"+fileID); err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	// Remove the upload prompt (including its Back/Cancel buttons) after media is received.
	if flow.PromptMessageID > 0 {
		h.scheduleGroupMessageDeletion(&tele.Message{ID: flow.PromptMessageID, Chat: c.Chat()}, time.Millisecond)
	}
	h.clearOwnerAction(c.Sender().ID)

	// Remove the owner's uploaded media from the group after it has been saved.
	h.scheduleGroupMessageDeletion(c.Message(), time.Millisecond)

	// Keep the confirmation only momentarily; the welcome preview follows it.
	confirmation, err := h.bot.Send(c.Chat(), msgCentralizedDC5214563F4C5D61)
	if err != nil {
		return true, err
	}
	h.scheduleGroupMessageDeletion(confirmation, time.Millisecond)

	if err := h.sendWelcomeMessage(ctx, c.Chat(), c.Sender(), false); err != nil {
		return true, err
	}
	return true, h.sendNormalWelcomePanel(c)
}

func normalizeWelcomeCommandText(raw string) []string {
	text := strings.ReplaceAll(strings.TrimSpace(raw), "\u200c", "")
	// Normalize alef variants so «خوش‌آمد» and «خوشامد» resolve identically.
	text = strings.ReplaceAll(text, msgCentralizedCE3E9617D2C233E5, msgCentralizedCE2D9417D2B3BD4C)
	text = strings.ReplaceAll(text, msgCentralized69227519B95C44C3, msgCentralizedEE8745E24AAE3048)
	text = strings.ReplaceAll(text, msgCentralizedF960E537F2B3115B, msgCentralized86E1CD2ABC1292C5)
	return strings.Fields(strings.ToLower(text))
}

// parseWelcomeTextCommand maps both Persian and English aliases to the same
// settings operations that are exposed by the Advanced Settings welcome panel.
func parseWelcomeTextCommand(raw string) (action, value string, matched bool) {
	fields := normalizeWelcomeCommandText(raw)
	if len(fields) == 0 {
		return "", "", false
	}
	invalid := func() (string, string, bool) { return "invalid", "", true }

	switch fields[0] {
	case "welcome":
		if len(fields) != 2 {
			return invalid()
		}
		switch fields[1] {
		case "on":
			return "enable", "", true
		case "off":
			return "disable", "", true
		default:
			return invalid()
		}
	case "getwelcome":
		if len(fields) == 1 {
			return "preview", "", true
		}
		return invalid()
	case "setwelcomemedia":
		if len(fields) == 1 {
			return "media_add", "", true
		}
		return invalid()
	case "delwelcomemedia":
		if len(fields) == 1 {
			return "media_remove", "", true
		}
		return invalid()
	case "welcomeautodelete":
		if len(fields) != 2 {
			return invalid()
		}
		switch fields[1] {
		case "on":
			return "auto_delete_on", "", true
		case "off":
			return "auto_delete_off", "", true
		default:
			return invalid()
		}
	case "setwelcomedeletetime":
		if len(fields) == 2 {
			return "delete_time", fields[1], true
		}
		return invalid()
	}

	switch {
	case len(fields) == 2 && fields[0] == msgCentralizedEE8745E24AAE3048:
		switch fields[1] {
		case msgHandleCreatorFeatureButton25:
			return "enable", "", true
		case msgHandleCreatorFeatureButton24:
			return "disable", "", true
		default:
			return invalid()
		}
	case len(fields) == 2 && fields[0] == msgCentralized86E1CD2ABC1292C5 && fields[1] == msgCentralizedEE8745E24AAE3048:
		return "preview", "", true
	case len(fields) == 3 && fields[0] == msgCentralizedD98537905C3E2156 && fields[1] == msgCentralized6B5A1C0FCB5468DD && fields[2] == msgCentralizedEE8745E24AAE3048:
		return "media_add", "", true
	case len(fields) == 3 && fields[0] == msgHandleCreatorFlow17 && fields[1] == msgCentralized6B5A1C0FCB5468DD && fields[2] == msgCentralizedEE8745E24AAE3048:
		return "media_remove", "", true
	case len(fields) == 4 && fields[0] == msgHandleCreatorFlow17 && fields[1] == msgCentralized64ECD5FAAE4262AB && fields[2] == msgCentralizedEE8745E24AAE3048:
		switch fields[3] {
		case msgHandleCreatorFlow32:
			return "auto_delete_on", "", true
		case msgHandleCreatorFlow33:
			return "auto_delete_off", "", true
		default:
			return invalid()
		}
	case len(fields) == 4 && fields[0] == msgCentralized47BE032B58E7F511 && fields[1] == msgHandleCreatorFlow17 && fields[2] == msgCentralizedEE8745E24AAE3048:
		return "delete_time", fields[3], true
	}
	return "", "", false
}

func isWelcomeCommandText(raw string) bool {
	_, _, matched := parseWelcomeTextCommand(raw)
	return matched
}

func clearWelcomeMediaSetting(ctx context.Context, repo *ModerationRepository) error {
	return repo.setGroupSetting(ctx, welcomeMediaSettingKey, "")
}

// handleWelcomeTextCommand applies the group text aliases to the same persisted
// keys used by the existing inline welcome panel.
func (h *Handler) handleWelcomeTextCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	action, value, matched := parseWelcomeTextCommand(c.Message().Text)
	if !matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, msgCentralized49AD9A992227619C)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgGreetingSettingsFailed)
	}
	repo := NewModerationRepository(db)

	switch action {
	case "enable", "disable":
		state := "on"
		message := msgCentralized25610ADCC3E6F125
		if action == "disable" {
			state = "off"
			message = msgCentralizedD573DDA5F0813720
		}
		if err := repo.setGroupSetting(ctx, "welcome_enabled", state); err != nil {
			return true, h.replyGroup(c, msgGreetingSettingsFailed)
		}
		return true, h.replyGroup(c, message)

	case "preview":
		if err := h.sendWelcomeMessage(ctx, c.Chat(), c.Sender(), false); err != nil {
			return true, h.replyGroup(c, msgCentralized607521D849680D0E+html.EscapeString(err.Error()))
		}
		return true, nil

	case "media_add":
		prompt, sendErr := h.bot.Send(c.Chat(),
			msgCentralized7A53DF1393E0023E,
			&tele.SendOptions{ReplyMarkup: welcomeMediaPromptMarkup()})
		if sendErr != nil {
			return true, h.replyGroup(c, msgGreetingSettingsFailed)
		}
		promptID := 0
		if prompt != nil {
			promptID = prompt.ID
		}
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{
			GroupID:         c.Chat().ID,
			Action:          "welcome_media",
			Step:            "await_media",
			PromptMessageID: promptID,
		})
		return true, nil

	case "media_remove":
		_, fileID := readWelcomeMedia(ctx, repo)
		if fileID == "" {
			return true, h.replyGroup(c, msgCentralized5D594EBAE68328E6)
		}
		if err := clearWelcomeMediaSetting(ctx, repo); err != nil {
			return true, h.replyGroup(c, msgGreetingSettingsFailed)
		}
		if flow, ok := h.ownerActionFor(c.Sender().ID); ok && flow.GroupID == c.Chat().ID && flow.Action == "welcome_media" {
			h.clearOwnerAction(c.Sender().ID)
		}
		return true, h.replyGroup(c, msgCentralizedCD3420C86BACE86D)

	case "auto_delete_on", "auto_delete_off":
		state := "on"
		message := msgCentralized7416DF834A714CE9
		if action == "auto_delete_off" {
			state = "off"
			message = msgCentralized7CD522953BC06134
		}
		if err := repo.setGroupSetting(ctx, welcomeAutoDeleteEnabledKey, state); err != nil {
			return true, h.replyGroup(c, msgGreetingSettingsFailed)
		}
		return true, h.replyGroup(c, message)

	case "delete_time":
		seconds, parseErr := strconv.Atoi(normalizeTelegramDigits(value))
		if parseErr != nil || seconds < minimumWelcomeAutoDeleteSeconds || seconds > 5999 {
			return true, h.replyGroup(c, msgCentralizedE9ED0CF3EBD61B2A)
		}
		if err := repo.setGroupSetting(ctx, welcomeAutoDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
			return true, h.replyGroup(c, msgGreetingSettingsFailed)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedF9B36050A033562B,
			formatWelcomeAutoDeleteDuration(seconds), persianDigits(strconv.Itoa(seconds))))

	default:
		return true, h.replyGroup(c, msgCentralizedF59B7923CB34ACCC)
	}
}

// deleteWelcomeMediaFromPanel removes the same media setting managed by the
// DelWelcomeMedia group command, then refreshes the media sub-panel.
func (h *Handler) deleteWelcomeMediaFromPanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	repo := NewModerationRepository(db)
	if _, fileID := readWelcomeMedia(ctx, repo); fileID == "" {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA2A980991D611C55})
	}
	if err := clearWelcomeMediaSetting(ctx, repo); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedDBB09BAEC72A6107}); err != nil {
		return err
	}
	return h.showWelcomeMediaSettings(c)
}

func renderWelcomeCaption(user *tele.User, chat *tele.Chat, now time.Time) string {
	name := msgCentralizedA825269E7EE72E0A
	if user != nil {
		fullName := strings.TrimSpace(user.FirstName + " " + user.LastName)
		if fullName != "" {
			name = fullName
		} else if user.Username != "" {
			name = "@" + user.Username
		}
	}
	groupName := msgCentralized274B1A8E81A9AFCE
	if chat != nil && strings.TrimSpace(chat.Title) != "" {
		groupName = chat.Title
	}
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("Asia/Tehran", 3*60*60+30*60)
	}
	local := now.In(loc)
	caption := strings.NewReplacer(
		msgCentralized6BD0DCB9BFD299D7, html.EscapeString(name),
		msgCentralizedB97A69A9A4C88D8E, html.EscapeString(groupName),
		msgCentralizedAA99D69DBB668095, jalaliDate(local),
		msgCentralizedCF87BFC925C360B4, persianDigits(local.Format("15:04")),
	).Replace(defaultWelcomeCaption)
	return caption
}

// jalaliDate converts a Gregorian date to the Solar Hijri calendar and formats
// it with Persian digits. The conversion uses the 33-year Jalali leap cycle.
func jalaliDate(t time.Time) string {
	jy, jm, jd := gregorianToJalali(t.Year(), int(t.Month()), t.Day())
	return persianDigits(fmt.Sprintf("%04d/%02d/%02d", jy, jm, jd))
}

func welcomeAutoDeleteSeconds(ctx context.Context, repo *ModerationRepository) int {
	seconds, err := strconv.Atoi(advancedSetting(ctx, repo, welcomeAutoDeleteSecondsKey, strconv.Itoa(defaultWelcomeAutoDeleteSeconds)))
	if err != nil {
		return defaultWelcomeAutoDeleteSeconds
	}
	if seconds < minimumWelcomeAutoDeleteSeconds {
		return minimumWelcomeAutoDeleteSeconds
	}
	if seconds > 5999 {
		return 5999
	}
	return seconds
}

func formatWelcomeAutoDeleteDuration(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	minutes := seconds / 60
	remainder := seconds % 60
	return persianDigits(fmt.Sprintf("%02d:%02d", minutes, remainder))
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
			// unchanged and send the welcome text as the following message.
			err = send(&tele.Sticker{File: file}, &tele.SendOptions{})
			if err == nil {
				err = send(caption, opts)
			}
		default:
			// Videos are intentionally not accepted for new welcome settings.
			// If an old video value exists in the database, send the text only.
			err = send(caption, opts)
		}
	}
	if err != nil {
		return fmt.Errorf("send welcome message: %w", err)
	}
	// Auto-delete applies to real member welcomes, not the owner's preview.
	if requireEnabled && advancedSettingOn(ctx, repo, welcomeAutoDeleteEnabledKey) {
		delay := time.Duration(welcomeAutoDeleteSeconds(ctx, repo)) * time.Second
		for _, message := range sentMessages {
			h.scheduleGroupMessageDeletion(message, delay)
		}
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.sendWelcomeMessage(ctx, c.Chat(), c.Sender(), false)
}

// Source: goodbye_media.go
const (
	goodbyeMediaSettingKey          = "goodbye_media"
	goodbyeAutoDeleteEnabledKey     = "goodbye_auto_delete_enabled"
	goodbyeAutoDeleteSecondsKey     = "goodbye_auto_delete_seconds"
	defaultGoodbyeAutoDeleteSeconds = 30
	minimumGoodbyeAutoDeleteSeconds = 10
	defaultGoodbyeCaption           = msgCentralizedF3C0AF7B83BA5537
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
	label := msgCentralized643D13D865643D8D
	if hasMedia {
		label = msgCentralizedD066DF7594CA7353
	}
	add := m.Data(label, "ga:goodbye:media:add", "")
	if hasMedia {
		add.Style = tele.ButtonStyleSuccess
	} else {
		add.Style = tele.ButtonStylePrimary
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:goodbye:media:settings:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(add), m.Row(back))
	return m
}

func goodbyeMediaPromptMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	cancel := m.Data(msgPanelButton07, "ga:goodbye:media:cancel", "")
	cancel.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:goodbye:media:back", "")
	back.Style = tele.ButtonStyleDanger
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	kind, fileID := readGoodbyeMedia(ctx, NewModerationRepository(db))
	hasMedia := kind != "" && fileID != ""
	return c.Edit(msgCentralizedC0E9389D0AC2EC00, &tele.SendOptions{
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	h.setOwnerAction(c.Sender().ID, ownerActionFlow{
		GroupID:         c.Chat().ID,
		Action:          "goodbye_media",
		Step:            "await_media",
		PromptMessageID: c.Message().ID,
	})
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(msgCentralizedA817D26A666C642F, &tele.SendOptions{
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
		return true, c.Send(msgCentralized86FDB94A9A1FDF94)
	}
	kind, fileID := goodbyeMediaFromMessage(c.Message())
	if isRejectedGoodbyeMediaKind(kind) {
		return true, c.Send(msgCentralizedF8E6E1D7B44991C2)
	}
	if kind == "" || fileID == "" {
		return true, c.Send(msgCentralized0CB98EDC8529B54C)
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
	confirmation, err := h.bot.Send(c.Chat(), msgCentralized78B69356A177F913)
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
	name := msgCentralizedA825269E7EE72E0A
	if user != nil {
		fullName := strings.TrimSpace(user.FirstName + " " + user.LastName)
		if fullName != "" {
			name = fullName
		} else if user.Username != "" {
			name = "@" + user.Username
		}
	}
	groupName := msgCentralized274B1A8E81A9AFCE
	if chat != nil && strings.TrimSpace(chat.Title) != "" {
		groupName = chat.Title
	}
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("Asia/Tehran", 3*60*60+30*60)
	}
	local := now.In(loc)
	caption := strings.NewReplacer(
		msgCentralized6BD0DCB9BFD299D7, html.EscapeString(name),
		msgCentralizedB97A69A9A4C88D8E, html.EscapeString(groupName),
		msgCentralizedAA99D69DBB668095, jalaliDate(local),
		msgCentralizedCF87BFC925C360B4, persianDigits(local.Format("15:04")),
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.sendGoodbyeMessage(ctx, c.Chat(), c.Sender(), false)
}

func goodbyeIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	button := m.Data(msgCentralized15BECA320B0A1C58, "ga:goodbye:intro:enable", "")
	button.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:goodbye:intro:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(button), m.Row(back))
	return m
}

func (h *Handler) showGoodbyeSettingsEntry(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	enabled, err := groupGreetingEnabled(ctx, NewModerationRepository(db), "goodbye_enabled")
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if enabled {
		return h.showGoodbyePanel(c)
	}
	return c.Edit(msgCentralized11E0608BEF8688B5, &tele.SendOptions{ReplyMarkup: goodbyeIntroMarkup()})
}

func (h *Handler) enableGoodbye(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "goodbye_enabled", "on"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showGoodbyePanel(c)
}

func (h *Handler) disableGoodbye(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "goodbye_enabled", "off"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(msgCentralized11E0608BEF8688B5, &tele.SendOptions{ReplyMarkup: goodbyeIntroMarkup()})
}

func goodbyeMarkup(enabled, hasMedia, autoDeleteEnabled bool, autoDeleteSeconds int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data(msgCentralizedB71D75B83DF5C6F9, "ga:goodbye:toggle", "")
	toggle.Style = tele.ButtonStyleSuccess
	editLabel, editStyle := msgCentralizedAD09E673C5DE7C85, tele.ButtonStylePrimary
	if hasMedia {
		editLabel, editStyle = msgCentralized9257FD3D4DA0FF10, tele.ButtonStyleSuccess
	}
	edit := m.Data(editLabel, "ga:goodbye:media:open", "")
	edit.Style = editStyle
	preview := m.Data(msgCentralized45FE7F24CFE2A342, "ga:goodbye:preview", "")
	preview.Style = tele.ButtonStylePrimary
	autoLabel, autoStyle := msgCentralizedA9D5D82607B3628A, tele.ButtonStylePrimary
	if autoDeleteEnabled {
		autoLabel, autoStyle = msgCentralizedF8B361CE80358CE4, tele.ButtonStyleSuccess
	}
	auto := m.Data(autoLabel, "ga:goodbye:auto-delete:toggle", "")
	auto.Style = autoStyle
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:goodbye:intro:back", "")
	back.Style = tele.ButtonStyleDanger
	if autoDeleteEnabled {
		timeButton := m.Data(msgCentralized128C2B0B4D75F7DC+formatGoodbyeAutoDeleteDuration(autoDeleteSeconds), "ga:goodbye:auto-delete:noop", "")
		timeButton.Style = tele.ButtonStylePrimary
		minusMinute := m.Data("❮❮", "ga:goodbye:auto-delete:time:-60", "")
		minusSecond := m.Data("❮", "ga:goodbye:auto-delete:time:-1", "")
		plusSecond := m.Data("❯", "ga:goodbye:auto-delete:time:1", "")
		plusMinute := m.Data("❯❯", "ga:goodbye:auto-delete:time:60", "")

		m.Inline(m.Row(toggle), m.Row(edit), m.Row(preview), m.Row(auto), m.Row(timeButton), m.Row(minusMinute, minusSecond, plusSecond, plusMinute), m.Row(back))
	} else {
		m.Inline(m.Row(toggle), m.Row(edit), m.Row(preview), m.Row(auto), m.Row(back))
	}
	return m
}

func (h *Handler) showGoodbyePanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "goodbye_enabled")
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	_, fileID := readGoodbyeMedia(ctx, repo)
	body := msgCentralized4253A9F5473DFC00 + defaultGoodbyeCaption
	if fileID != "" {
		body += msgCentralized921EEEE48A06F5F6
	}
	return c.Edit(panelWidthTextWithWidth(body, 52), &tele.SendOptions{ParseMode: tele.ModeHTML,
		ReplyMarkup: goodbyeMarkup(enabled, fileID != "", advancedSettingOn(ctx, repo, goodbyeAutoDeleteEnabledKey), goodbyeAutoDeleteSeconds(ctx, repo))})
}

func (h *Handler) toggleGoodbyeAutoDelete(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	repo := NewModerationRepository(db)
	value := "on"
	if advancedSettingOn(ctx, repo, goodbyeAutoDeleteEnabledKey) {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, goodbyeAutoDeleteEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showGoodbyePanel(c)
}

func (h *Handler) adjustGoodbyeAutoDeleteTime(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	repo := NewModerationRepository(db)
	seconds := goodbyeAutoDeleteSeconds(ctx, repo) + delta
	if seconds < minimumGoodbyeAutoDeleteSeconds {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized667E6A7A139CD67B, ShowAlert: true})
	}
	if seconds > 5999 {
		seconds = 5999
	}
	if err := repo.setGroupSetting(ctx, goodbyeAutoDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showGoodbyePanel(c)
}

func (h *Handler) showNormalGoodbyePanel(c tele.Context) error {
	return h.showGoodbyePanel(c)
}

func (h *Handler) sendNormalGoodbyePanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Send(msgCentralized305A5A79097C6155)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Send(msgCentralized5630B5D06605E10C)
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "goodbye_enabled")
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	_, fileID := readGoodbyeMedia(ctx, repo)
	body := msgCentralized4253A9F5473DFC00 + defaultGoodbyeCaption
	if fileID != "" {
		body += msgCentralized921EEEE48A06F5F6
	}
	return c.Send(panelWidthTextWithWidth(body, 52), &tele.SendOptions{ParseMode: tele.ModeHTML,
		ReplyMarkup: goodbyeMarkup(enabled, fileID != "", advancedSettingOn(ctx, repo, goodbyeAutoDeleteEnabledKey), goodbyeAutoDeleteSeconds(ctx, repo))})
}
