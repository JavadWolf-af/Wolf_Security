package app

import (
	"context"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Source: media_lock.go
const (
	mediaLockPermanentKey           = "media_lock_permanent"
	mediaLockUntilKey               = "media_lock_until"
	mediaTemporaryCommandMinutesKey = "media_temporary_command_minutes"
)

type mediaLockCommand struct {
	kind    string
	minutes int64
	matched bool
}

func parseMediaDuration(raw string) (int64, bool) {
	f := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	if len(f) == 0 || len(f) > 2 {
		return 0, false
	}
	n, e := strconv.ParseInt(normalizeTelegramDigits(f[0]), 10, 64)
	if e != nil || n <= 0 {
		return 0, false
	}
	unit := "m"
	if len(f) == 2 {
		unit = f[1]
	}
	switch unit {
	case "m", msgCentralized449BACB4AE302BBB, msgCentralizedDC5518ECE4C27FAD:
	case "h", msgCentralizedD04FB27F5889A5DE:
		if n > 8760 {
			return 0, false
		}
		n *= 60
	case "d", msgCentralizedB8E22587EE07EA98:
		if n > 365 {
			return 0, false
		}
		n *= 1440
	default:
		return 0, false
	}
	if n > 525600 {
		return 0, false
	}
	return n, true
}
func parseMediaLockCommand(raw string) mediaLockCommand {
	s := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(normalizeTelegramDigits(raw))), " "))
	switch s {
	case msgCentralizedAD5B6B387C8B7E63, msgCentralizedD02C4FA7B206BD6F, "unlock media", "unlock tmedia":
		return mediaLockCommand{kind: "unlock", matched: true}
	case msgCentralized235E8143282D4560, "lock media":
		return mediaLockCommand{kind: "permanent", matched: true}
	}
	var prefix, kind string
	switch {
	case strings.HasPrefix(s, msgCentralized77D3DE7DD35A0439):
		prefix, kind = msgCentralized77D3DE7DD35A0439, "temporary"
	case strings.HasPrefix(s, "lock tmedia "):
		prefix, kind = "lock tmedia ", "temporary"
	case strings.HasPrefix(s, msgCentralized46E1EF1D44F2DB6C):
		prefix, kind = msgCentralized46E1EF1D44F2DB6C, "timed"
	case strings.HasPrefix(s, "lock media "):
		prefix, kind = "lock media ", "timed"
	default:
		return mediaLockCommand{}
	}
	minutes, ok := parseMediaDuration(strings.TrimSpace(strings.TrimPrefix(s, prefix)))
	if !ok {
		return mediaLockCommand{}
	}
	return mediaLockCommand{kind: kind, minutes: minutes, matched: true}
}
func (h *Handler) handleMediaLockCommand(c tele.Context) (bool, error) {
	if c == nil || c.Message() == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	cmd := parseMediaLockCommand(c.Message().Text)
	if !cmd.matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	role, e := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if e != nil || (role != groupRoleSuperOwner && role != groupRoleGroupOwner && role != groupRoleBotOwner && role != groupRoleAdmin) {
		return true, h.replyGroup(c, msgCentralized9E90B44E127FDF6F)
	}
	if role == groupRoleSuperOwner {
		if e := h.groups.Provision(ctx, c.Chat().ID); e != nil {
			return true, h.replyGroup(c, msgCentralized8F4403DF6B2A1888)
		}
	}
	db, e := h.groups.Open(ctx, c.Chat().ID)
	if e != nil {
		return true, h.replyGroup(c, msgCentralized24CEFE74F38CF983)
	}
	repo := NewModerationRepository(db)
	if cmd.kind == "unlock" {
		for _, kv := range [][2]string{{mediaLockPermanentKey, "off"}, {mediaLockUntilKey, "0"}, {mediaTemporaryCommandMinutesKey, "0"}, {temporaryMediaEnabledKey, "off"}} {
			if e := repo.setGroupSetting(ctx, kv[0], kv[1]); e != nil {
				return true, h.replyGroup(c, msgCentralized60F9AA5D34B30039)
			}
		}
		return true, h.replyGroup(c, msgCentralized4DD3077E05A8BCE7)
	}
	switch cmd.kind {
	case "permanent":
		e = repo.setGroupSetting(ctx, mediaLockPermanentKey, "on")
	case "timed":
		e = repo.setGroupSetting(ctx, mediaLockUntilKey, strconv.FormatInt(time.Now().Add(time.Duration(cmd.minutes)*time.Minute).Unix(), 10))
	case "temporary":
		e = repo.setGroupSetting(ctx, mediaTemporaryCommandMinutesKey, strconv.FormatInt(cmd.minutes, 10))
	}
	if e != nil {
		return true, h.replyGroup(c, msgCentralized60F9AA5D34B30039)
	}
	description := msgCentralized9F2C36CAFD99E5A6
	if cmd.kind == "timed" {
		description = fmt.Sprintf(msgCentralized5CFB466FBB29A8CF, formatWarningMuteDuration(int(cmd.minutes)))
	}
	if cmd.kind == "temporary" {
		description = fmt.Sprintf(msgCentralizedC3BF1DB56C97B9B3, formatWarningMuteDuration(int(cmd.minutes)))
	}
	return true, h.replyGroup(c, msgCentralizedF519B16340A8F39C+description+"\n\n🐺 <b>Wolf Security</b>")
}
func isMediaLockMessage(msg *tele.Message) bool {
	if msg == nil {
		return false
	}
	v := reflect.ValueOf(msg)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	for _, field := range []string{"Photo", "Video", "Audio", "Document", "Animation", "Sticker", "Voice", "VideoNote"} {
		if !fieldIsZero(v, field) {
			return true
		}
	}
	return false
}
func mediaTimedLockActive(ctx context.Context, repo *ModerationRepository, now time.Time) bool {
	value, e := repo.groupSetting(ctx, mediaLockUntilKey)
	if e != nil {
		return false
	}
	until, e := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return e == nil && until > now.Unix()
}
func mediaTemporaryCommandActive(ctx context.Context, repo *ModerationRepository) bool {
	value, e := repo.groupSetting(ctx, mediaTemporaryCommandMinutesKey)
	if e != nil {
		return false
	}
	n, e := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return e == nil && n > 0
}
func (h *Handler) enforceMediaCommandLocks(ctx context.Context, repo *ModerationRepository, c tele.Context) (bool, error) {
	if c == nil || c.Message() == nil || c.Sender() == nil || !isMediaLockMessage(c.Message()) {
		return false, nil
	}
	if advancedSettingOn(ctx, repo, mediaLockPermanentKey) || mediaTimedLockActive(ctx, repo, time.Now()) {
		if e := c.Delete(); e != nil && h.log != nil {
			h.log.Warn("delete media blocked by media lock", "group_id", c.Chat().ID, "message_id", c.Message().ID, "error", e)
		}
		return true, nil
	}
	if mediaTemporaryCommandActive(ctx, repo) {
		minutes, _ := strconv.Atoi(advancedSetting(ctx, repo, mediaTemporaryCommandMinutesKey, "0"))
		if minutes > 0 {
			if e := repo.Schedule(ctx, "delete_message", int64(c.Message().ID), c.Sender().ID, time.Now().Add(time.Duration(minutes)*time.Minute).Unix()); e != nil && h.log != nil {
				h.log.Warn("schedule temporary media deletion", "group_id", c.Chat().ID, "message_id", c.Message().ID, "error", e)
			}
		}
	}
	return false, nil
}

// Source: strict_lock.go
const (
	strictEnabledKey              = "strict_enabled"
	strictPunishmentKey           = "strict_punishment_mode"
	strictTemporaryMuteMinutesKey = "strict_temporary_mute_minutes"
	strictReportDeleteMinutesKey  = "strict_report_delete_minutes"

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
	{"link", msgCentralized424324FC76C7837E},
	{"forward", msgCentralized2907542A95BD340C},
	{"id", msgCentralizedC92C50699E149886},
	{"gif", msgCentralized6C05BB2E45074F95},
	{"video_note", msgCentralized0108EA0090A074CB},
	{"sticker", msgCentralized3F9B00ED96AFBB53},
	{"animated_sticker", msgCentralizedD62CDF7BCED0FA47},
	{"profanity", msgCentralized735276DB8CFB513A},
	{"voice", msgCentralized72020E656A94F37C},
	{"english", msgCentralized4445C2273CB50448},
	{"audio", msgCentralized28C2352D66327B0D},
	{"file", msgCentralized20EFCC8C184DAF21},
	{"photo", msgCentralized3AFE16EF2D35BB7A},
}

var strictPunishmentModes = []string{"ban", "permanent_mute", "temporary_mute"}

func strictTypeSettingKey(key string) string { return "strict_type_" + key }

func strictPunishmentLabel(mode string) string {
	switch mode {
	case "temporary_mute":
		return msgCentralized46797E37892080EE
	case "permanent_mute":
		return msgCentralizedE34BCD88B0D309D3
	case "ban":
		return msgCentralized70C9BF7B42C0BFF3
	default:
		return msgCentralized46797E37892080EE
	}
}

func strictSettingsMarkup(enabledTypes map[string]bool, punishment string, muteMinutes, reportMinutes int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	lock := m.Data(msgCentralized5007E297B5B36E9A, "ga:strict:close", "")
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

	link := button("link", msgCentralized424324FC76C7837E)
	forward := button("forward", msgCentralized2907542A95BD340C)
	id := button("id", msgCentralizedC92C50699E149886)
	gif := button("gif", msgCentralized6C05BB2E45074F95)
	videoNote := button("video_note", msgCentralized0108EA0090A074CB)
	sticker := button("sticker", msgCentralized3F9B00ED96AFBB53)
	animatedSticker := button("animated_sticker", msgCentralizedD62CDF7BCED0FA47)
	profanity := button("profanity", msgCentralized735276DB8CFB513A)
	voice := button("voice", msgCentralized72020E656A94F37C)
	english := button("english", msgCentralized4445C2273CB50448)
	audio := button("audio", msgCentralized28C2352D66327B0D)
	file := button("file", msgCentralized20EFCC8C184DAF21)
	photo := button("photo", msgCentralized3AFE16EF2D35BB7A)

	mode := m.Data(msgCentralized2B3B8D752C4F985C+strictPunishmentLabel(punishment), "ga:strict:punishment:next", "")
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
		value := m.Data(msgCentralizedB14516676FBDD83F+formatWarningMuteDuration(muteMinutes), "ga:strict:noop", "")
		value.Style = tele.ButtonStylePrimary
		minus := m.Data("➖", "ga:strict:mute-time:-1", "")
		rows = append(rows, m.Row(plus, value, minus))
	}
	report := m.Data(msgCentralizedB3B5D9114EC3844A+persianDigits(strconv.Itoa(reportMinutes))+msgCentralizedB25DB010CB940421, "ga:strict:noop", "")
	report.Style = tele.ButtonStylePrimary
	minusMore := m.Data("❮❮", "ga:strict:report-time:-10", "")
	minus := m.Data("❮", "ga:strict:report-time:-1", "")
	plus := m.Data("❯", "ga:strict:report-time:1", "")
	plusMore := m.Data("❯❯", "ga:strict:report-time:10", "")
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:strict:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(report), m.Row(minusMore, minus, plus, plusMore), m.Row(back))
	m.Inline(rows...)
	return m
}

func strictIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	open := m.Data(msgCentralized7AF2A33E4356760B, "ga:strict:open", "")
	open.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:strict:back", "")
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
	{"link", []string{msgCentralized424324FC76C7837E}, []string{"link"}},
	{"forward", []string{msgCentralized2907542A95BD340C, msgCentralized2A852C7A06E163CC}, []string{"forward"}},
	{"gif", []string{msgCentralized6C05BB2E45074F95}, []string{"gif"}},
	{"id", []string{msgCentralizedC92C50699E149886, msgCentralized1E1DA221EC5C78ED}, []string{"id"}},
	{"sticker", []string{msgCentralized3F9B00ED96AFBB53}, []string{"sticker"}},
	{"video_note", []string{msgCentralized0108EA0090A074CB}, []string{"videonote", "video note"}},
	{"animated_sticker", []string{msgCentralizedD62CDF7BCED0FA47}, []string{"animatedsticker", "animated sticker"}},
	{"voice", []string{msgCentralized72020E656A94F37C}, []string{"voice"}},
	{"profanity", []string{msgCentralized735276DB8CFB513A, msgCentralized20A0A309949E0A25}, []string{"profanity", "badword"}},
	{"audio", []string{msgCentralized28C2352D66327B0D}, []string{"audio"}},
	{"english", []string{msgCentralized4445C2273CB50448}, []string{"english"}},
	{"photo", []string{msgCentralized3AFE16EF2D35BB7A}, []string{"photo"}},
	{"file", []string{msgCentralized20EFCC8C184DAF21}, []string{"file", "document"}},
}

func normalizeStrictChatCommand(raw string) string {
	raw = strings.TrimSpace(normalizeTelegramDigits(strings.ToLower(raw)))
	raw = strings.NewReplacer("\u200c", "", "\u200f", "", "\u200e", "", msgCentralizedCDCB4617D2606E67, "", msgCentralizedCDED4617D27D54CD, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCDCEAC17D2635190, msgCentralizedCC9C9417D15F0F32).Replace(raw)
	return strings.Join(strings.Fields(raw), " ")
}

func parseStrictChatCommand(raw string) (strictChatCommand, bool) {
	command := normalizeStrictChatCommand(raw)
	switch command {
	case msgCentralized4A2B62EB7AADEB35, msgCentralizedCA12901BC63CE75F, "strict on":
		return strictChatCommand{Action: "master_on"}, true
	case msgCentralized8703C38CFCAAF8BA, msgCentralized8414EB9562F8A9EE, msgCentralized745F9E9918777B62, msgCentralized66B726B4C9AE0AEE, "strict off":
		return strictChatCommand{Action: "master_off"}, true
	case msgCentralizedF04759E8C1B711F1, "strictmode mute":
		return strictChatCommand{Action: "punishment", Mode: "temporary_mute", MuteMinutes: 30}, true
	case msgCentralized0756F45778145DA5, "strictmode ban":
		return strictChatCommand{Action: "punishment", Mode: "ban"}, true
	}

	fields := strings.Fields(command)
	if len(fields) == 4 && fields[0] == msgCentralized25733B6E3FDBE242 && fields[1] == msgCentralizedCA61455CE0935070 && fields[2] == msgCentralizedE34BCD88B0D309D3 {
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
		{msgCentralizedB59D9D21758117B7, "type_on"},
		{msgCentralized9A792C31D9832685, "type_on"},
		{msgCentralizedA1305B3382F3D8FD, "type_off"},
		{msgCentralizedD24E9A080B5856F9, "type_off"},
		{msgCentralized8B34E7C09CACE807, "type_off"},
		{msgCentralizedCEECE7137A9EB99B, "type_off"},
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
		return true, h.replyGroup(c, strictCommandConfirmation(msgCentralized69BDA86DA122B54F))
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, strictCommandConfirmation(msgCentralized24CEFE74F38CF983))
	}
	repo := NewModerationRepository(db)

	var response string
	switch command.Action {
	case "master_on", "master_off":
		value := "on"
		if command.Action == "master_off" {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, strictEnabledKey, value); err != nil {
			return true, h.replyGroup(c, strictCommandConfirmation(msgCentralized3EC904F71D231304))
		}
		if command.Action == "master_on" {
			response = msgCentralized4BA1E5E80FEB39E9
		} else {
			response = msgCentralizedA363EA3664163CD0
		}
	case "type_on", "type_off":
		value := "on"
		if command.Action == "type_off" {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, strictTypeSettingKey(command.Key), value); err != nil {
			return true, h.replyGroup(c, strictCommandConfirmation(msgCentralizedBA09BD9A8BD1621D))
		}
		label := command.Key
		for _, item := range strictMessageTypes {
			if item.Key == command.Key {
				label = item.Label
				break
			}
		}
		if command.Action == "type_on" {
			response = fmt.Sprintf(msgCentralizedCA41013219428A35, label)
		} else {
			response = fmt.Sprintf(msgCentralizedB71016EA307176E2, label)
		}
	case "punishment":
		if err := repo.setGroupSetting(ctx, strictPunishmentKey, command.Mode); err != nil {
			return true, h.replyGroup(c, strictCommandConfirmation(msgCentralized87703794B8AC8555))
		}
		if command.Mode == "temporary_mute" {
			if err := repo.setGroupSetting(ctx, strictTemporaryMuteMinutesKey, strconv.Itoa(command.MuteMinutes)); err != nil {
				return true, h.replyGroup(c, strictCommandConfirmation(msgCentralized2811427E7A941ECA))
			}
			response = fmt.Sprintf(msgCentralizedE3E583D612BA4CBB, persianDigits(strconv.Itoa(command.MuteMinutes)))
		} else {
			response = msgCentralized7B433BC7500A1208
		}
	}
	return true, h.replyGroup(c, strictCommandConfirmation(response))
}

func (h *Handler) strictSettings(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, func() {}, nil, fmt.Errorf("invalid callback context")
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, func() {}, nil, err
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, func() {}, nil, err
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	return c.Edit(msgCentralized2FCE2361968BC4B9, &tele.SendOptions{ReplyMarkup: strictIntroMarkup()})
}

func (h *Handler) showStrictSettings(c tele.Context) error {
	ctx, cancel, repo, err := h.strictSettings(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedCA62B2BEA3DE094C})
	}
	defer cancel()
	enabled, mode, muteMinutes, reportMinutes := strictSettingsValues(ctx, repo)
	return c.Edit(msgCentralized2FCE2361968BC4B9, &tele.SendOptions{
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
		response = msgCentralizedAC73BB5ADCDF555E + err.Error()
	}
	if deleteErr != nil {
		response += msgCentralized3A5959F40F0E2361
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
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		defer cancel()
		if err := repo.setGroupSetting(ctx, strictEnabledKey, "on"); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized7FA6FD6A80AB2B92})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case data == "ga:strict:close":
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		defer cancel()
		if err := repo.setGroupSetting(ctx, strictEnabledKey, "off"); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF0E49A39AFF48123})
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
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD97BC025F19C34FE})
		}
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		defer cancel()
		value := "on"
		if advancedSettingOn(ctx, repo, strictTypeSettingKey(key)) {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, strictTypeSettingKey(key), value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized5C165F674A84CF42})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case data == "ga:strict:punishment:next":
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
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
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE0DCB0A519B21E76})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case strings.HasPrefix(data, "ga:strict:mute-time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:strict:mute-time:"))
		if err != nil || (delta != -1 && delta != 1) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized702B43A0F0E481EA})
		}
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		defer cancel()
		value, err := strconv.Atoi(advancedSetting(ctx, repo, strictTemporaryMuteMinutesKey, strconv.Itoa(defaultStrictTemporaryMuteMinutes)))
		if err != nil || value < 1 {
			value = defaultStrictTemporaryMuteMinutes
		}
		value += delta
		if value < 1 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF91229A1B375BF77, ShowAlert: true})
		}
		if value > maxStrictDurationMinutes {
			value = maxStrictDurationMinutes
		}
		if err := repo.setGroupSetting(ctx, strictTemporaryMuteMinutesKey, strconv.Itoa(value)); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFCD1EFE286B5D42D})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	case strings.HasPrefix(data, "ga:strict:report-time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:strict:report-time:"))
		if err != nil || (delta != -10 && delta != -1 && delta != 1 && delta != 10) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF9D52876DF2D9F2D})
		}
		ctx, cancel, repo, err := h.strictSettings(c)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		defer cancel()
		value, err := strconv.Atoi(advancedSetting(ctx, repo, strictReportDeleteMinutesKey, strconv.Itoa(defaultStrictReportDeleteMinutes)))
		if err != nil || value < 1 {
			value = defaultStrictReportDeleteMinutes
		}
		value += delta
		if value < 1 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized56C71695C6649274, ShowAlert: true})
		}
		if value > maxStrictReportDeleteMinutes {
			value = maxStrictReportDeleteMinutes
		}
		if err := repo.setGroupSetting(ctx, strictReportDeleteMinutesKey, strconv.Itoa(value)); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized30E233772620E4C8})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showStrictSettings(c)
	}
	return c.Respond(&tele.CallbackResponse{Text: msgCentralized2C78289F3363E846})
}
