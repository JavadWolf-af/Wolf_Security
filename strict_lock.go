package main

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

	tele "gopkg.in/telebot.v4"
)

const (
	strictEnabledKey             = "strict_enabled"
	strictPunishmentKey          = "strict_punishment_mode"
	strictTemporaryMuteMinutesKey = "strict_temporary_mute_minutes"
	strictReportDeleteMinutesKey = "strict_report_delete_minutes"

	defaultStrictWarningCount         = defaultWarningCount
	defaultStrictTemporaryMuteMinutes = 5
	defaultStrictReportDeleteMinutes  = 1
	maxStrictWarningCount             = 100
	maxStrictDurationMinutes          = 43200
	maxStrictReportDeleteMinutes      = 1440
)

var strictMessageTypes = []struct {
	Key   string
	Label string
}{
	{"link", "لینک"},
	{"forward", "فوروارد"},
	{"id", "آیدی"},
	{"gif", "گیف"},
	{"video_note", "فیلم سلفی"},
	{"sticker", "استیکر"},
	{"animated_sticker", "استیکر متحرک"},
	{"profanity", "فحاشی"},
	{"voice", "ویس"},
	{"english", "انگلیسی"},
	{"audio", "آهنگ"},
	{"file", "فایل"},
	{"photo", "عکس"},
}

var strictPunishmentModes = []string{"ban", "permanent_mute", "temporary_mute"}

func strictTypeSettingKey(key string) string { return "strict_type_" + key }

func strictPunishmentLabel(mode string) string {
	switch mode {
	case "temporary_mute":
		return "سکوت موقت"
	case "permanent_mute":
		return "سکوت"
	case "ban":
		return "بن"
	default:
		return "سکوت موقت"
	}
}

func strictSettingsMarkup(enabledTypes map[string]bool, punishment string, muteMinutes, reportMinutes int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	lock := m.Data("قفل سخت‌گیرانه ✅", "ga:strict:close", "")
	lock.Style = tele.ButtonStylePrimary

	button := func(key, label string) tele.Btn {
		if enabledTypes[key] {
			label = label + " ✅"
		}
		b := m.Data(label, "ga:strict:type:"+key, "")
		if enabledTypes[key] {
			b.Style = tele.ButtonStyleSuccess
		}
		return b
	}

	link := button("link", "لینک")
	forward := button("forward", "فوروارد")
	id := button("id", "آیدی")
	gif := button("gif", "گیف")
	videoNote := button("video_note", "فیلم سلفی")
	sticker := button("sticker", "استیکر")
	animatedSticker := button("animated_sticker", "استیکر متحرک")
	profanity := button("profanity", "فحاشی")
	voice := button("voice", "ویس")
	english := button("english", "انگلیسی")
	audio := button("audio", "آهنگ")
	file := button("file", "فایل")
	photo := button("photo", "عکس")

	mode := m.Data("حالت مجازات: "+strictPunishmentLabel(punishment), "ga:strict:punishment:next", "")
	mode.Style = tele.ButtonStylePrimary

	rows := []tele.Row{
		m.Row(lock),
		m.Row(link, forward),
		m.Row(id, gif),
		m.Row(videoNote, sticker),
		m.Row(animatedSticker),
		m.Row(profanity, voice),
		m.Row(english, audio),
		m.Row(file, photo),
		m.Row(mode),
	}
	if punishment == "temporary_mute" {
		plus := m.Data("➕", "ga:strict:mute-time:1", "")
		value := m.Data("مدت سکوت: "+formatWarningMuteDuration(muteMinutes), "ga:strict:noop", "")
		value.Style = tele.ButtonStylePrimary
		minus := m.Data("➖", "ga:strict:mute-time:-1", "")
		rows = append(rows, m.Row(plus, value, minus))
	}
	report := m.Data("زمان حذف پیام گزارش ربات: "+persianDigits(strconv.Itoa(reportMinutes))+" دقیقه", "ga:strict:noop", "")
	report.Style = tele.ButtonStylePrimary
	minusMore := m.Data("❮❮", "ga:strict:report-time:-10", "")
	minus := m.Data("❮", "ga:strict:report-time:-1", "")
	plus := m.Data("❯", "ga:strict:report-time:1", "")
	plusMore := m.Data("❯❯", "ga:strict:report-time:10", "")
	back := m.Data("بازگشت ⤷", "ga:strict:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(report), m.Row(minusMore, minus, plus, plusMore), m.Row(back))
	m.Inline(rows...)
	return m
}

func strictIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	open := m.Data("✘ قفل سخت‌گیرانه", "ga:strict:open", "")
	open.Style = tele.ButtonStylePrimary
	back := m.Data("بازگشت ⤷", "ga:strict:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(open), m.Row(back))
	return m
}

type strictChatCommand struct {
	Action      string
	Key         string
	Mode        string
	MuteMinutes int
}

var strictChatMessageTypes = []struct {
	Key     string
	Persian []string
	English []string
}{
	{"link", []string{"لینک"}, []string{"link"}},
	{"forward", []string{"فوروارد", "فروارد"}, []string{"forward"}},
	{"gif", []string{"گیف"}, []string{"gif"}},
	{"id", []string{"آیدی", "ایدی"}, []string{"id"}},
	{"sticker", []string{"استیکر"}, []string{"sticker"}},
	{"video_note", []string{"فیلم سلفی"}, []string{"videonote", "video note"}},
	{"animated_sticker", []string{"استیکر متحرک"}, []string{"animatedsticker", "animated sticker"}},
	{"voice", []string{"ویس"}, []string{"voice"}},
	{"profanity", []string{"فحاشی", "فحش"}, []string{"profanity", "badword"}},
	{"audio", []string{"آهنگ"}, []string{"audio"}},
	{"english", []string{"انگلیسی"}, []string{"english"}},
	{"photo", []string{"عکس"}, []string{"photo"}},
	{"file", []string{"فایل"}, []string{"file", "document"}},
}

func normalizeStrictChatCommand(raw string) string {
	raw = strings.TrimSpace(normalizeTelegramDigits(strings.ToLower(raw)))
	raw = strings.NewReplacer("\u200c", "", "\u200f", "", "\u200e", "", "ـ", "", "ي", "ی", "ك", "ک").Replace(raw)
	return strings.Join(strings.Fields(raw), " ")
}

func parseStrictChatCommand(raw string) (strictChatCommand, bool) {
	command := normalizeStrictChatCommand(raw)
	switch command {
	case "قفل سختگیرانه", "قفل سخت گیرانه", "strict on":
		return strictChatCommand{Action: "master_on"}, true
	case "بازکردن سختگیرانه", "باز کردن سختگیرانه", "بازکردن سخت گیرانه", "باز کردن سخت گیرانه", "strict off":
		return strictChatCommand{Action: "master_off"}, true
	case "وضعیت سختگیرانه سکوت", "strictmode mute":
		return strictChatCommand{Action: "punishment", Mode: "temporary_mute", MuteMinutes: 30}, true
	case "وضعیت سختگیرانه بن", "strictmode ban":
		return strictChatCommand{Action: "punishment", Mode: "ban"}, true
	}

	fields := strings.Fields(command)
	if len(fields) == 4 && fields[0] == "وضعیت" && fields[1] == "سختگیرانه" && fields[2] == "سکوت" {
		minutes, err := strconv.Atoi(fields[3])
		if err == nil && minutes >= 1 && minutes <= maxStrictDurationMinutes {
			return strictChatCommand{Action: "punishment", Mode: "temporary_mute", MuteMinutes: minutes}, true
		}
		return strictChatCommand{}, false
	}
	if len(fields) == 2 && fields[0] == "strictmute" {
		minutes, err := strconv.Atoi(fields[1])
		if err == nil && minutes >= 1 && minutes <= maxStrictDurationMinutes {
			return strictChatCommand{Action: "punishment", Mode: "temporary_mute", MuteMinutes: minutes}, true
		}
		return strictChatCommand{}, false
	}

	typePrefixes := []struct {
		Prefix string
		Action string
	}{
		{"قفل سختگیرانه ", "type_on"},
		{"قفل سخت گیرانه ", "type_on"},
		{"باز کردن قفل سختگیرانه ", "type_off"},
		{"بازکردن قفل سختگیرانه ", "type_off"},
		{"باز کردن قفل سخت گیرانه ", "type_off"},
		{"بازکردن قفل سخت گیرانه ", "type_off"},
		{"lock strict ", "type_on"},
		{"unlock strict ", "type_off"},
	}
	for _, prefix := range typePrefixes {
		if !strings.HasPrefix(command, prefix.Prefix) {
			continue
		}
		target := strings.TrimSpace(strings.TrimPrefix(command, prefix.Prefix))
		for _, item := range strictChatMessageTypes {
			for _, alias := range item.Persian {
				if target == normalizeStrictChatCommand(alias) {
					return strictChatCommand{Action: prefix.Action, Key: item.Key}, true
				}
			}
			for _, alias := range item.English {
				if target == normalizeStrictChatCommand(alias) {
					return strictChatCommand{Action: prefix.Action, Key: item.Key}, true
				}
			}
		}
		return strictChatCommand{}, false
	}
	return strictChatCommand{}, false
}

func strictCommandConfirmation(message string) string {
	return strings.TrimSpace(message)
}

func (h *Handler) handleStrictCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseStrictChatCommand(c.Message().Text)
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, strictCommandConfirmation("⛔ فقط مالک سازنده، مالک گروه و مالک ربات می‌توانند تنظیمات سختگیرانه را تغییر دهند."))
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, strictCommandConfirmation("❌ دسترسی به تنظیمات گروه ناموفق بود."))
	}
	repo := NewModerationRepository(db)

	var response string
	switch command.Action {
	case "master_on", "master_off":
		value, state := "on", "فعال"
		if command.Action == "master_off" {
			value, state = "off", "غیرفعال"
		}
		if err := repo.setGroupSetting(ctx, strictEnabledKey, value); err != nil {
			return true, h.replyGroup(c, strictCommandConfirmation("❌ ذخیره وضعیت قفل سختگیرانه ناموفق بود."))
		}
		if command.Action == "master_on" {
			response = "🎉 قفل سختگیرانه فعال گردید 🧊"
		} else {
			response = "🔒 قفل سختگیرانه غیرفعال شد."
		}
	case "type_on", "type_off":
		value, state := "on", "فعال"
		if command.Action == "type_off" {
			value, state = "off", "غیرفعال"
		}
		if err := repo.setGroupSetting(ctx, strictTypeSettingKey(command.Key), value); err != nil {
			return true, h.replyGroup(c, strictCommandConfirmation("❌ ذخیره وضعیت گزینه سختگیرانه ناموفق بود."))
		}
		label := command.Key
		for _, item := range strictMessageTypes {
			if item.Key == command.Key {
				label = item.Label
				break
			}
		}
		if command.Action == "type_on" {
			response = fmt.Sprintf("🎉 قفل سختگیرانه %s فعال گردید 🧊", label)
		} else {
			response = fmt.Sprintf("🔒 قفل سختگیرانه %s غیرفعال شد.", label)
		}
	case "punishment":
		if err := repo.setGroupSetting(ctx, strictPunishmentKey, command.Mode); err != nil {
			return true, h.replyGroup(c, strictCommandConfirmation("❌ ذخیره حالت مجازات سختگیرانه ناموفق بود."))
		}
		if command.Mode == "temporary_mute" {
			if err := repo.setGroupSetting(ctx, strictTemporaryMuteMinutesKey, strconv.Itoa(command.MuteMinutes)); err != nil {
				return true, h.replyGroup(c, strictCommandConfirmation("❌ ذخیره مدت سکوت سختگیرانه ناموفق بود."))
			}
			response = fmt.Sprintf("🔇 حالت مجازات سختگیرانه روی سکوت موقت تنظیم شد.\n⏱ مدت سکوت: %s دقیقه", persianDigits(strconv.Itoa(command.MuteMinutes)))
		} else {
			response = "⛔ حالت مجازات سختگیرانه روی بن تنظیم شد."
		}
	}
	return true, h.replyGroup(c, strictCommandConfirmation(response))
}

func (h *Handler) strictSettings(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, func(){}, nil, fmt.Errorf("invalid callback context")
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, func(){}, nil, err
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, func(){}, nil, err
	}
	return ctx, cancel, NewModerationRepository(db), nil
}

func strictSettingsValues(ctx context.Context, repo *ModerationRepository) (map[string]bool, string, int, int) {
	enabled := make(map[string]bool, len(strictMessageTypes))
	for _, item := range strictMessageTypes {
		enabled[item.Key] = advancedSettingOn(ctx, repo, strictTypeSettingKey(item.Key))
	}
	mode := advancedSetting(ctx, repo, strictPunishmentKey, "temporary_mute")
	if mode != "temporary_mute" && mode != "permanent_mute" && mode != "ban" {
		// تنظیم قدیمی «اخطار» به سکوت موقت تبدیل می‌شود تا قفل فعال بی‌مجازات نماند.
		mode = "temporary_mute"
	}
	muteMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, strictTemporaryMuteMinutesKey, strconv.Itoa(defaultStrictTemporaryMuteMinutes)))
	if err != nil || muteMinutes < 1 || muteMinutes > maxStrictDurationMinutes {
		muteMinutes = defaultStrictTemporaryMuteMinutes
	}
	reportMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, strictReportDeleteMinutesKey, strconv.Itoa(defaultStrictReportDeleteMinutes)))
	if err != nil || reportMinutes < 1 || reportMinutes > maxStrictReportDeleteMinutes {
		reportMinutes = defaultStrictReportDeleteMinutes
	}
	return enabled, mode, muteMinutes, reportMinutes
}

func (h *Handler) showStrictEntry(c tele.Context) error {
	ctx, cancel, repo, err := h.strictSettings(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	active := advancedSettingOn(ctx, repo, strictEnabledKey)
	cancel()
	if active {
		return h.showStrictSettings(c)
	}
	return h.showStrictIntro(c)
}

func (h *Handler) showStrictIntro(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	return c.Edit("در این بخش شما قادر هستید برای ارسال انواع پیام مجازات تعیین کنید.", &tele.SendOptions{ReplyMarkup: strictIntroMarkup()})
}

func (h *Handler) showStrictSettings(c tele.Context) error {
	ctx, cancel, repo, err := h.strictSettings(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دریافت تنظیمات سخت‌گیرانه ناموفق بود."})
	}
	defer cancel()
	enabled, mode, muteMinutes, reportMinutes := strictSettingsValues(ctx, repo)
	return c.Edit("در این بخش شما قادر هستید برای ارسال انواع پیام مجازات تعیین کنید.", &tele.SendOptions{
		ReplyMarkup: strictSettingsMarkup(enabled, mode, muteMinutes, reportMinutes),
	})
}

func strictMessageCategories(msg *tele.Message) map[string]bool {
	categories := make(map[string]bool)
	if msg == nil {
		return categories
	}
	for _, item := range groupMessageLockKeys(msg) {
		switch item.Key {
		case "link", "hyperlink":
			categories["link"] = true
		case "forward":
			categories["forward"] = true
		case "username", "mention":
			categories["id"] = true
		case "gif":
			categories["gif"] = true
		case "video_note":
			categories["video_note"] = true
		case "sticker":
			if !hasAnimatedSticker(reflectValueOfMessage(msg)) {
				categories["sticker"] = true
			}
		case "animated_sticker":
			categories["animated_sticker"] = true
		case "profanity":
			categories["profanity"] = true
		case "voice":
			categories["voice"] = true
		case "audio":
			categories["audio"] = true
		case "file":
			categories["file"] = true
		case "photo":
			categories["photo"] = true
		}
	}
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	if containsEnglishLetters(text) {
		categories["english"] = true
	}
	return categories
}

func reflectValueOfMessage(msg *tele.Message) reflect.Value {
	return reflect.ValueOf(msg).Elem()
}

func containsEnglishLetters(value string) bool {
	for _, r := range value {
		if r <= unicode.MaxASCII && ((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return true
		}
	}
	return false
}

func (h *Handler) strictMemberIsExempt(ctx context.Context, repo *ModerationRepository, groupID int64, sender *tele.User) bool {
	if sender == nil || sender.IsBot || isSuperOwnerID(sender.ID, h.cfg.SuperOwnerID) {
		return true
	}
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err == nil && owner.Active && owner.TelegramID == sender.ID {
		return true
	}
	if admin, err := repo.IsAdmin(ctx, sender.ID); err == nil && admin {
		return true
	}
	if member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, sender); err == nil && (member.Role == tele.Administrator || member.Role == tele.Creator) {
		return true
	}
	var count int
	if err := repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix>UNIX_TIMESTAMP())`, sender.ID).Scan(&count); err == nil && count > 0 {
		return true
	}
	if err := repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM exempt_members WHERE telegram_id=?`, sender.ID).Scan(&count); err == nil && count > 0 {
		return true
	}
	return false
}

func (h *Handler) enforceStrictContent(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := h.owners.FindByGroupChatID(ctx, c.Chat().ID); err != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		return false, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, strictEnabledKey) || h.strictMemberIsExempt(ctx, repo, c.Chat().ID, c.Sender()) {
		return false, nil
	}
	enabled, mode, muteMinutes, reportMinutes := strictSettingsValues(ctx, repo)
	categories := strictMessageCategories(c.Message())
	matched := ""
	for _, item := range strictMessageTypes {
		if enabled[item.Key] && categories[item.Key] {
			matched = item.Label
			break
		}
	}
	if matched == "" {
		return false, nil
	}
	member := Member{
		TelegramID: c.Sender().ID,
		Username:   c.Sender().Username,
		Name:       strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName),
	}
	_ = repo.UpsertMember(ctx, member)
	deleteErr := c.Delete()
	actorID := int64(0)
	if h.bot.Me != nil {
		actorID = h.bot.Me.ID
	}
	var response string
	switch mode {
	case "temporary_mute":
		response, err = h.applyMute(ctx, c.Chat().ID, repo, actorID, "strict", member, int64(muteMinutes))
	case "permanent_mute":
		response, err = h.applyMute(ctx, c.Chat().ID, repo, actorID, "strict", member, 0)
	case "ban":
		response, err = h.applyBan(ctx, c.Chat().ID, repo, actorID, "strict", member, 0)
	}
	if err != nil {
		response = "✘ اجرای مجازات سخت‌گیرانه ناموفق بود: " + err.Error()
	}
	if deleteErr != nil {
		response += "\n⚠️ ربات نتوانست پیام متخلف را حذف کند؛ مجوز حذف پیام‌ها را بررسی کنید."
	}
	if response != "" {
		sent, sendErr := h.bot.Send(c.Chat(), response)
		if sendErr == nil {
			h.scheduleGroupMessageDeletion(sent, time.Duration(reportMinutes)*time.Minute)
		} else if h.log != nil {
			h.log.Warn("send strict moderation report", "group_id", c.Chat().ID, "user_id", member.TelegramID, "error", sendErr)
		}
	}
	return true, nil
}

func (h *Handler) handleStrictCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	switch {
	case data == "ga:strict:open":
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		defer cancel()
		if err := repo.setGroupSetting(ctx, strictEnabledKey, "on"); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "فعال‌سازی قفل سخت‌گیرانه ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case data == "ga:strict:close":
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		defer cancel()
		if err := repo.setGroupSetting(ctx, strictEnabledKey, "off"); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "غیرفعال‌سازی قفل سخت‌گیرانه ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictIntro(c)
	case data == "ga:strict:back":
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showAdvancedSettings(c)
	case data == "ga:strict:noop":
		return c.Respond(&tele.CallbackResponse{})
	case strings.HasPrefix(data, "ga:strict:type:"):
		key := strings.TrimPrefix(data, "ga:strict:type:")
		valid := false
		for _, item := range strictMessageTypes {
			if item.Key == key {
				valid = true
				break
			}
		}
		if !valid {
			return c.Respond(&tele.CallbackResponse{Text: "نوع پیام نامعتبر است."})
		}
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		defer cancel()
		value := "on"
		if advancedSettingOn(ctx, repo, strictTypeSettingKey(key)) {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, strictTypeSettingKey(key), value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره نوع پیام ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case data == "ga:strict:punishment:next":
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		defer cancel()
		current := advancedSetting(ctx, repo, strictPunishmentKey, "temporary_mute")
		next := "temporary_mute"
		for i, mode := range strictPunishmentModes {
			if mode == current {
				next = strictPunishmentModes[(i+1)%len(strictPunishmentModes)]
				break
			}
		}
		if err := repo.setGroupSetting(ctx, strictPunishmentKey, next); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره حالت مجازات ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case strings.HasPrefix(data, "ga:strict:mute-time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:strict:mute-time:"))
		if err != nil || (delta != -1 && delta != 1) {
			return c.Respond(&tele.CallbackResponse{Text: "تغییر مدت سکوت نامعتبر است."})
		}
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		defer cancel()
		value, err := strconv.Atoi(advancedSetting(ctx, repo, strictTemporaryMuteMinutesKey, strconv.Itoa(defaultStrictTemporaryMuteMinutes)))
		if err != nil || value < 1 {
			value = defaultStrictTemporaryMuteMinutes
		}
		value += delta
		if value < 1 {
			return c.Respond(&tele.CallbackResponse{Text: "مدت سکوت نمی‌تواند کمتر از یک دقیقه باشد.", ShowAlert: true})
		}
		if value > maxStrictDurationMinutes {
			value = maxStrictDurationMinutes
		}
		if err := repo.setGroupSetting(ctx, strictTemporaryMuteMinutesKey, strconv.Itoa(value)); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره مدت سکوت ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case strings.HasPrefix(data, "ga:strict:report-time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:strict:report-time:"))
		if err != nil || (delta != -10 && delta != -1 && delta != 1 && delta != 10) {
			return c.Respond(&tele.CallbackResponse{Text: "تغییر زمان حذف گزارش نامعتبر است."})
		}
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		defer cancel()
		value, err := strconv.Atoi(advancedSetting(ctx, repo, strictReportDeleteMinutesKey, strconv.Itoa(defaultStrictReportDeleteMinutes)))
		if err != nil || value < 1 {
			value = defaultStrictReportDeleteMinutes
		}
		value += delta
		if value < 1 {
			return c.Respond(&tele.CallbackResponse{Text: "زمان حذف پیام گزارش نمی‌تواند کمتر از یک دقیقه باشد.", ShowAlert: true})
		}
		if value > maxStrictReportDeleteMinutes {
			value = maxStrictReportDeleteMinutes
		}
		if err := repo.setGroupSetting(ctx, strictReportDeleteMinutesKey, strconv.Itoa(value)); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره زمان حذف گزارش ناموفق بود."})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	}
	return c.Respond(&tele.CallbackResponse{Text: "درخواست سخت‌گیرانه نامعتبر است."})
}
