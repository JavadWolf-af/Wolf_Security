package app

import (
	"context"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"strconv"
	"strings"
	"time"
)

// Source: group_permissions.go
type groupPermission struct {
	key   string
	label string
	get   func(tele.Rights) bool
	set   func(*tele.Rights, bool)
}

var groupPermissions = []groupPermission{
	{"messages", msgCentralized5E88CC0ACC416E45, func(r tele.Rights) bool { return r.CanSendMessages }, func(r *tele.Rights, v bool) { r.CanSendMessages = v }},
	{"photos", msgCentralized98A24EA9516A2580, func(r tele.Rights) bool { return r.CanSendPhotos }, func(r *tele.Rights, v bool) { r.CanSendPhotos = v }},
	{"videos", msgCentralizedC25606E5DD2DBEFA, func(r tele.Rights) bool { return r.CanSendVideos }, func(r *tele.Rights, v bool) { r.CanSendVideos = v }},
	{"video_notes", msgCentralizedFAAE4E9F2DBC7BC8, func(r tele.Rights) bool { return r.CanSendVideoNotes }, func(r *tele.Rights, v bool) { r.CanSendVideoNotes = v }},
	{"audios", msgCentralized717DF91440016AA3, func(r tele.Rights) bool { return r.CanSendAudios }, func(r *tele.Rights, v bool) { r.CanSendAudios = v }},
	{"voice_notes", msgCentralizedBD1AAA3D95C7ECDA, func(r tele.Rights) bool { return r.CanSendVoiceNotes }, func(r *tele.Rights, v bool) { r.CanSendVoiceNotes = v }},
	{"documents", msgCentralized6437D5919FCDBF4B, func(r tele.Rights) bool { return r.CanSendDocuments }, func(r *tele.Rights, v bool) { r.CanSendDocuments = v }},
	{"stickers_gifs", msgCentralized6699475C31450957, func(r tele.Rights) bool { return r.CanSendOther }, func(r *tele.Rights, v bool) { r.CanSendOther = v }},
	{"polls", msgCentralized5ECCCB4AD2A1A559, func(r tele.Rights) bool { return r.CanSendPolls }, func(r *tele.Rights, v bool) { r.CanSendPolls = v }},
	{"previews", msgCentralizedF7B78F60D415D639, func(r tele.Rights) bool { return r.CanAddPreviews }, func(r *tele.Rights, v bool) { r.CanAddPreviews = v }},
	{"reactions", msgCentralized68D6706FF97DED13, func(r tele.Rights) bool { return r.CanReactToMessages }, func(r *tele.Rights, v bool) { r.CanReactToMessages = v }},
	{"edit_tag", msgCentralized3D9A43F047FEA61F, func(r tele.Rights) bool { return r.CanEditTag }, func(r *tele.Rights, v bool) { r.CanEditTag = v }},
	{"change_info", msgCentralizedF473DB5D609CC51E, func(r tele.Rights) bool { return r.CanChangeInfo }, func(r *tele.Rights, v bool) { r.CanChangeInfo = v }},
	{"invite_users", msgCentralizedFB330524DAE22DA4, func(r tele.Rights) bool { return r.CanInviteUsers }, func(r *tele.Rights, v bool) { r.CanInviteUsers = v }},
	{"pin_messages", msgCentralized5373C16353537A30, func(r tele.Rights) bool { return r.CanPinMessages }, func(r *tele.Rights, v bool) { r.CanPinMessages = v }},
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
		status := msgCentralizedC66FA9BCA3E5E5CF
		if permission.get(rights) {
			status = msgCentralizedEA5E3259E14848C8
		}
		button := m.Data(fmt.Sprintf("%s: %s", permission.label, status), "ga:permissions:toggle:"+permission.key, "")
		button.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(button))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:permissions:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) loadGroupDefaultPermissions(chatID int64) (tele.Rights, error) {
	chat, err := h.bot.ChatByID(chatID)
	if err != nil {
		return tele.Rights{}, fmt.Errorf(msgCentralizedB1618C6C0FF5257F, err)
	}
	if chat == nil || chat.Permissions == nil {
		return tele.Rights{}, fmt.Errorf(msgCentralized7C3D251015261D53)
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	rights, err := h.loadGroupDefaultPermissions(c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	body := msgCentralized1C91FFB4DF59A457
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized526436B8C387497C, ShowAlert: true})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized074DF2B3FA7DB795, ShowAlert: true})
	}
	updated, err := h.loadGroupDefaultPermissions(c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4B68413FE6BD64AB, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(msgCentralized1C91FFB4DF59A457, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupPermissionsMarkup(updated)})
}

// Source: group_settings_summary.go
func (h *Handler) handleGroupSettingsCommand(c tele.Context) (bool, error) {
	if c == nil || c.Message() == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command := strings.TrimSpace(c.Message().Text)
	if command != msgCentralizedF576296FF7DA709D && !strings.EqualFold(command, "Settings") {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil || (role != groupRoleSuperOwner && role != groupRoleGroupOwner && role != groupRoleBotOwner) {
		return false, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized6A538EDA768D69C6)
	}
	repo := NewModerationRepository(db)
	var b strings.Builder
	b.WriteString(msgCentralized665E10DA6C4BA5CC)
	var activeLocks []string
	for _, page := range lockPages {
		for _, item := range page {
			if isGroupLockOn(ctx, repo, item.Key) {
				activeLocks = append(activeLocks, "✅ "+item.Label)
			}
		}
	}
	if advancedSettingOn(ctx, repo, mediaLockPermanentKey) || mediaTimedLockActive(ctx, repo, time.Now()) || mediaTemporaryCommandActive(ctx, repo) || advancedSettingOn(ctx, repo, temporaryMediaEnabledKey) {
		activeLocks = append(activeLocks, msgCentralized30BDBD1D3D294618)
	}
	b.WriteString(msgCentralized5FC1EECC03A7C76D)
	if len(activeLocks) == 0 {
		b.WriteString(msgCentralized55706FB67CD5344F)
	} else {
		for _, item := range activeLocks {
			b.WriteString("├ " + item + "\n")
		}
	}
	b.WriteString(msgCentralized2D1C5F549C1D0B2A)
	if enabled, e := groupGreetingEnabled(ctx, repo, "welcome_enabled"); e == nil && enabled {
		b.WriteString(msgCentralized047EC17A4BFCEFDD)
	}
	b.WriteString(msgCentralized1064E0B5D4D9401D)
	mode := advancedSetting(ctx, repo, warningModeSettingKey, "")
	if mode == "kick" || mode == "permanent_mute" || mode == "temporary_mute" {
		count, e := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
		if e != nil || count < 1 {
			count = defaultWarningCount
		}
		label := map[string]string{"kick": msgCentralizedF47D7B792AADE5CE, "permanent_mute": msgCentralized349EAB386225E3E8, "temporary_mute": msgCentralized46797E37892080EE}[mode]
		b.WriteString(fmt.Sprintf(msgCentralizedEA7A27D3E9244119, label, persianDigits(strconv.Itoa(count))))
		if mode == "temporary_mute" {
			minutes, e := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
			if e != nil || minutes < 1 {
				minutes = defaultWarningTemporaryMuteMinutes
			}
			b.WriteString(fmt.Sprintf(msgCentralized2EA3F78003025B20, formatWarningMuteDuration(minutes)))
		}
	}
	var filterCount int
	if e := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM group_filter_words WHERE is_active=1").Scan(&filterCount); e == nil && filterCount > 0 {
		b.WriteString(fmt.Sprintf(msgCentralized0EE54EEFCAB9885E, persianDigits(strconv.Itoa(filterCount))))
	}
	b.WriteString(msgCentralized14AD118FD64ECA3C + strconv.FormatInt(c.Chat().ID, 10) + "</code>\n━━━━━━━━━━━━━━━━━━\n<b>🐺 Wolf Security</b>")
	return true, h.replyGroup(c, b.String())
}
