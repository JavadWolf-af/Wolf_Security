package app

import (
	"context"
	"database/sql"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"strconv"
	"strings"
	"time"
)

// Source: user_panel.go
const userPanelCommand = msgCentralized5BFD07218DC432CF

func (h *Handler) handleUserPanelCommand(c tele.Context) (bool, error) {
	if c == nil || c.Message() == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	raw := strings.TrimSpace(c.Message().Text)
	if !strings.HasPrefix(raw, userPanelCommand) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized54CE7866706C734B)
	}
	if role != groupRoleSuperOwner && role != groupRoleGroupOwner && role != groupRoleBotOwner && role != groupRoleAdmin {
		return true, nil
	}
	target, err := h.resolveUserPanelTarget(ctx, c)
	if err != nil {
		return true, h.replyGroup(c, msgCentralizedABFC23074C36D7B6)
	}
	return true, h.sendUserPanel(c, target)
}

func (h *Handler) resolveUserPanelTarget(ctx context.Context, c tele.Context) (Member, error) {
	if msg := c.Message(); msg != nil && msg.ReplyTo != nil && msg.ReplyTo.Sender != nil {
		u := msg.ReplyTo.Sender
		m := Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
		return m, nil
	}
	fields := strings.Fields(strings.TrimSpace(c.Message().Text))
	if len(fields) < 3 {
		return Member{}, sql.ErrNoRows
	}
	value := strings.TrimSpace(fields[2])
	value = strings.TrimPrefix(value, "@")
	value = normalizeTelegramDigits(value)
	if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
		var m Member
		err = h.groupsMember(ctx, c.Chat().ID, id, &m)
		if err != nil {
			return Member{}, err
		}
		return m, nil
	}
	if value == "" {
		return Member{}, sql.ErrNoRows
	}
	var m Member
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return Member{}, err
	}
	err = db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM members WHERE LOWER(username)=LOWER(?) LIMIT 1`, value).Scan(&m.TelegramID, &m.Username, &m.Name)
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

func (h *Handler) groupsMember(ctx context.Context, groupID, userID int64, m *Member) error {
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return err
	}
	err = db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM members WHERE telegram_id=?`, userID).Scan(&m.TelegramID, &m.Username, &m.Name)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	m.TelegramID = userID
	return nil
}

func (h *Handler) userPanelView(c tele.Context, target Member) (string, *tele.ReplyMarkup, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		return "", nil, err
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return "", nil, err
	}
	var warnings int
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM warnings WHERE user_id=?", target.TelegramID).Scan(&warnings)
	var adminCount, specialCount int
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM admins WHERE telegram_id=?", target.TelegramID).Scan(&adminCount)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix>?)", target.TelegramID, time.Now().Unix()).Scan(&specialCount)
	telegramRole := msgReadServerInfo01
	if cm, e := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID}); e == nil && cm != nil {
		switch cm.Role {
		case tele.Creator:
			telegramRole = msgCentralized1C021F397503D9C3
		case tele.Administrator:
			telegramRole = msgCentralizedE9B26127601112CD
		case tele.Member:
			telegramRole = msgCentralizedC6DD0B74F892BC1F
		case tele.Restricted:
			telegramRole = msgCentralized898CECD1E7A502A9
		case tele.Left, tele.Kicked:
			telegramRole = msgCentralizedB8FC390742999168
		}
	}
	roleLabel := map[string]string{
		groupRoleSuperOwner: msgCentralized2546816BA0EE3A38,
		groupRoleGroupOwner: msgCentralized1C021F397503D9C3,
		groupRoleBotOwner:   msgCentralizedF7327418859BD418,
		groupRoleAdmin:      msgCentralized01930814F30F2EA0,
		groupRoleSpecial:    msgCentralized6A0C4E593D388C2E,
		groupRoleMember:     msgCentralizedB9ED8B2D2B4194EC,
	}[role]
	if roleLabel == "" {
		roleLabel = role
	}
	name := strings.TrimSpace(target.Name)
	if name == "" {
		name = msgCreatorDashboard01
	}
	username := msgCreatorDashboard02
	if target.Username != "" {
		username = "@" + strings.TrimPrefix(target.Username, "@")
	}
	body := fmt.Sprintf(msgCentralized6F16E6B376FE670A,
		telegramRole, roleLabel, name, target.TelegramID, username, adminCount, warnings)
	_ = specialCount

	m := &tele.ReplyMarkup{}
	// Keep all five main capabilities visible in the exact requested order.
	// Availability is enforced inside each submenu/action, not by removing
	// entries from the main panel for particular target roles.
	buttons := []tele.Btn{
		m.Data(msgCentralized0A14DC60D584AA4A, "up:locks:"+strconv.FormatInt(target.TelegramID, 10)),
		m.Data(msgCentralized281C62DB66E39D68, "up:moderation:"+strconv.FormatInt(target.TelegramID, 10)),
		m.Data(msgCentralized94CA978E2DC1D0D6, "up:roles:"+strconv.FormatInt(target.TelegramID, 10)),
		m.Data(msgCentralizedF48C89785F2CABC6, "up:access:"+strconv.FormatInt(target.TelegramID, 10)),
		m.Data(msgCentralizedA62F69E3FFE56CD2, "up:admins:"+strconv.FormatInt(target.TelegramID, 10)),
	}
	rows := make([]tele.Row, 0, len(buttons)+1)
	for _, button := range buttons {
		button.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(button))
	}
	closeBtn := m.Data(msgCentralized0A76A6B9E8A52372, "up:close")
	closeBtn.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(closeBtn))
	m.Inline(rows...)
	return body, m, nil
}

func (h *Handler) sendUserPanel(c tele.Context, target Member) error {
	body, markup, err := h.userPanelView(c, target)
	if err != nil {
		return err
	}
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup})
}

func (h *Handler) editUserPanel(c tele.Context, target Member) error {
	body, markup, err := h.userPanelView(c, target)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4E4ADD574EC5E83B, ShowAlert: true})
	}
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup})
}

func (h *Handler) handleUserPanelCallback(c tele.Context, data string) error {
	parts := strings.Split(data, ":")
	if len(parts) < 2 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized9791BFBCADA06843, ShowAlert: true})
	}
	if parts[1] == "close" {
		return c.Edit(msgCentralizedB2E31A09EA8D831C, &tele.SendOptions{ReplyMarkup: nil})
	}
	if c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized6DAF333FA9F8C88E, ShowAlert: true})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	actorRole, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil || (actorRole != groupRoleSuperOwner && actorRole != groupRoleGroupOwner && actorRole != groupRoleBotOwner && actorRole != groupRoleAdmin) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF30B265B9A784FDF, ShowAlert: true})
	}
	if len(parts) < 3 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized37B48189F60A6F6C, ShowAlert: true})
	}
	targetID, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || targetID <= 0 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized37B48189F60A6F6C, ShowAlert: true})
	}
	var target Member
	if err := h.groupsMember(ctx, c.Chat().ID, targetID, &target); err != nil && err != sql.ErrNoRows {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD717B32198C7800C, ShowAlert: true})
	}

	switch parts[1] {
	case "noop":
		return c.Respond()
	case "back":
		return h.editUserPanel(c, target)
	case "locks":
		return h.showUserLockPage(c, targetID, 1)
	case "lockpage":
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized8A49A958B5D5B945, ShowAlert: true})
		}
		page, e := strconv.Atoi(parts[3])
		if e != nil || page < 1 || page > len(lockPages) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized8A49A958B5D5B945, ShowAlert: true})
		}
		return h.showUserLockPage(c, targetID, page)
	case "locktoggle":
		if len(parts) != 5 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized35F178846E967530, ShowAlert: true})
		}
		page, e := strconv.Atoi(parts[4])
		if e != nil || page < 1 || page > len(lockPages) || !isKnownUserLockKey(parts[3]) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized724AE006505C8336, ShowAlert: true})
		}
		err = h.toggleUserLockOverride(ctx, c.Chat().ID, targetID, parts[3], c.Sender().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA1A687F938581912, ShowAlert: true})
		}
		if err := h.showUserLockPage(c, targetID, page); err != nil {
			return err
		}
		return c.Respond()
	case "moderation":
		return h.showUserPanelModeration(c, target)
	case "roles":
		return h.showUserPanelRoles(c, target)
	case "access":
		if len(parts) == 3 {
			return h.showUserPanelAccess(c, target)
		}
		if len(parts) == 4 {
			return h.toggleUserPanelAccess(c, target, parts[3])
		}
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD04E784A2A663475, ShowAlert: true})
	case "moderate":
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized595B7544F5177F50, ShowAlert: true})
		}
		return h.runUserPanelModeration(c, target, parts[3], actorRole)
	case "warn":
		return h.showUserPanelWarningPage(c, target, -1)
	case "warnplus", "warnminus":
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized82495A5044312489, ShowAlert: true})
		}
		count, e := strconv.Atoi(parts[3])
		if e != nil || count < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized82495A5044312489, ShowAlert: true})
		}
		if parts[1] == "warnplus" {
			limit, limitErr := h.userPanelWarningLimit(ctx, c.Chat().ID)
			if limitErr != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized7723E90F17931FA1, ShowAlert: true})
			}
			if count >= limit {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized2C5278A33986DFE1, ShowAlert: true})
			}
			count++
		} else if count > 0 {
			count--
		}
		return h.showUserPanelWarningPage(c, target, count)
	case "warnconfirm":
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized82495A5044312489, ShowAlert: true})
		}
		count, e := strconv.Atoi(parts[3])
		if e != nil || count < 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized82495A5044312489, ShowAlert: true})
		}
		return h.confirmUserPanelWarnings(c, target, count, actorRole)
	case "warnback":
		return h.showUserPanelModeration(c, target)
	case "tmp":
		db, dbErr := h.groups.Open(ctx, c.Chat().ID)
		if dbErr != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized9B5AA37960F0535D, ShowAlert: true})
		}
		if schedule, scheduleErr := NewModerationRepository(db).FindSchedule(ctx, "unmute", target.TelegramID); scheduleErr == nil && schedule != nil {
			req := CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: actorRole, Target: target}
			if _, unmuteErr := h.CoreSystems().Mute.Unmute(ctx, req); unmuteErr != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralizedCA4A4300DE45BC56 + unmuteErr.Error(), ShowAlert: true})
			}
			notice := fmt.Sprintf(msgCentralized7AE6CAF101FF40BC, memberDisplay(target))
			if sendErr := h.sendUserPanelNotice(c, notice); sendErr != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized0B2F81DCC2E11B32, ShowAlert: true})
			}
			if respondErr := c.Respond(&tele.CallbackResponse{Text: notice, ShowAlert: true}); respondErr != nil {
				return respondErr
			}
			return h.showUserPanelModeration(c, target)
		}
		return h.showUserPanelTemporaryMute(c, target, "")
	case "tmpadd":
		if len(parts) != 5 || len(parts[4]) != 1 || parts[4][0] < '0' || parts[4][0] > '9' {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF837292F281C86EF, ShowAlert: true})
		}
		digits := parts[3]
		if len(digits) >= 19 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized669BD05C738F532E, ShowAlert: true})
		}
		if digits == "0" {
			if parts[4] != "0" {
				digits = parts[4]
			}
		} else {
			digits += parts[4]
		}
		if _, e := strconv.ParseInt(digits, 10, 64); e != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized669BD05C738F532E, ShowAlert: true})
		}
		return h.showUserPanelTemporaryMute(c, target, digits)
	case "tmpreset":
		return h.showUserPanelTemporaryMute(c, target, "")
	case "tmpback":
		return h.showUserPanelModeration(c, target)
	case "tmpconfirm":
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized3591C1CE6EADC519, ShowAlert: true})
		}
		return h.confirmUserPanelTemporaryMute(c, target, parts[3], actorRole)
	case "role":
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedCE6113497244714B, ShowAlert: true})
		}
		return h.applyUserPanelRoleAction(c, target, parts[3], actorRole)
	case "admins":
		return h.showUserPanelTelegramAdmin(c, target)
	case "adminright":
		if len(parts) != 4 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized6C8320B20B996CA0, ShowAlert: true})
		}
		return h.toggleUserPanelTelegramAdminRight(c, target, parts[3])
	case "adminpromote":
		return h.promoteUserPanelTelegramAdmin(c, target)
	case "admindemote":
		return h.demoteUserPanelTelegramAdmin(c, target)
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized2C8F29CE58DA3A6C, ShowAlert: true})
	}
}

func (h *Handler) userPanelTargetIdentity(c tele.Context, target Member, includeRoles bool) string {
	name := strings.TrimSpace(target.Name)
	if name == "" {
		name = msgCreatorDashboard01
	}
	username := msgCreatorDashboard02
	if target.Username != "" {
		username = "@" + strings.TrimPrefix(target.Username, "@")
	}
	if !includeRoles {
		return fmt.Sprintf(msgCentralizedC196D90CBD5061EE, target.TelegramID, username)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	botRole, err := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		botRole = msgReadServerInfo01
	}
	botRoleLabel := map[string]string{
		groupRoleSuperOwner: msgCentralized2546816BA0EE3A38,
		groupRoleGroupOwner: msgCentralized1C021F397503D9C3,
		groupRoleBotOwner:   msgCentralizedF7327418859BD418,
		groupRoleAdmin:      msgCentralized0E5B4675BE67503C,
		groupRoleSpecial:    msgCentralized9AFE012DE3914AD3,
		groupRoleMember:     msgCentralizedB9ED8B2D2B4194EC,
	}[botRole]
	if botRoleLabel == "" {
		botRoleLabel = botRole
	}
	telegramRole := msgReadServerInfo01
	if member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID}); memberErr == nil && member != nil {
		switch member.Role {
		case tele.Creator:
			telegramRole = msgCentralized1C021F397503D9C3
		case tele.Administrator:
			telegramRole = msgCentralizedE9B26127601112CD
		case tele.Member:
			telegramRole = msgCentralizedC6DD0B74F892BC1F
		case tele.Restricted:
			telegramRole = msgCentralized898CECD1E7A502A9
		case tele.Left, tele.Kicked:
			telegramRole = msgCentralizedB8FC390742999168
		}
	}
	return fmt.Sprintf(msgCentralizedAD19458CA4B23E85,
		telegramRole, botRoleLabel, name, target.TelegramID, username)
}

func (h *Handler) userPanelWarningLimit(ctx context.Context, groupID int64) (int, error) {
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return 0, err
	}
	value := advancedSetting(ctx, NewModerationRepository(db), warningCountSettingKey, strconv.Itoa(defaultWarningCount))
	limit, err := strconv.Atoi(value)
	if err != nil || limit < 1 {
		return defaultWarningCount, nil
	}
	return limit, nil
}

func formatUserPanelMuteDuration(minutes int64) string {
	if minutes <= 0 {
		return msgCentralizedC8A71D54D239E1F3
	}
	remaining := minutes
	units := []struct {
		size  int64
		label string
	}{
		{365 * 24 * 60, msgCentralizedFB99A6D1CCD758B9},
		{30 * 24 * 60, msgCentralized306DAAE889B9EDAC},
		{24 * 60, msgCentralizedB8E22587EE07EA98},
		{60, msgCentralizedD04FB27F5889A5DE},
		{1, msgCentralized449BACB4AE302BBB},
	}
	parts := make([]string, 0, len(units))
	for _, unit := range units {
		value := remaining / unit.size
		if value > 0 {
			parts = append(parts, persianDigits(strconv.FormatInt(value, 10))+" "+unit.label)
			remaining %= unit.size
		}
	}
	return strings.Join(parts, msgCentralizedA08435DE91864C17)
}

var userPanelBotCapabilities = []struct {
	Key   string
	Label string
}{
	{"ban", msgCentralizedDD3893B6E4778326},
	{"mute", msgCentralizedFAAE53B36D918DD6},
	{"warn", msgCentralizedBDF05AD93ADC3D4E},
	{"settings", msgCentralized4274C6CE40EEADA6},
	{"cleanup", msgCentralizedF101F22481EB0902},
	{"exempt", msgCentralized8676061645255DE8},
	{"pin", msgCentralized04B64691F096D826},
	{"bot_link_change", msgCentralized80B7C9325A9BE190},
	{"add_special", msgCentralized23BE24F9AAC550C1},
	{"bot_link", msgCentralized551FFCC1E35F06F1},
	{"entertainment", msgCentralized2AA3016DD3968A11},
	{"echo", msgCentralizedF1D3F1D0A7623D9C},
}

func (h *Handler) showUserPanelModeration(c tele.Context, target Member) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC9947746939621A7, ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	warnings, err := h.CoreSystems().Warnings.Count(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized1BE4EF045966281B, ShowAlert: true})
	}
	banState := msgReadServerInfo01
	if cm, e := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID}); e == nil && cm != nil {
		if cm.Role == tele.Kicked {
			banState = msgHandleCreatorFlow32
		} else {
			banState = msgHandleCreatorFlow33
		}
	}
	muteState := msgHandleCreatorFlow33
	if snapshot, e := repo.FindMutePermissionSnapshot(ctx, target.TelegramID); e == nil && snapshot != nil {
		muteState = msgHandleCreatorFlow32
	}
	temporaryMuteState := msgHandleCreatorFlow33
	if schedule, e := repo.FindSchedule(ctx, "unmute", target.TelegramID); e == nil && schedule != nil {
		temporaryMuteState = msgHandleCreatorFlow32
	}
	body := h.userPanelTargetIdentity(c, target, true)
	body += fmt.Sprintf(msgCentralizedDA53137E7A460F05,
		banState, muteState, persianDigits(strconv.Itoa(warnings)))
	m := &tele.ReplyMarkup{}
	id := strconv.FormatInt(target.TelegramID, 10)
	ban := m.Data(msgCentralized70C9BF7B42C0BFF3, "up:moderate:"+id+":ban")
	ban.Style = tele.ButtonStylePrimary
	if banState == msgHandleCreatorFlow32 {
		ban.Style = tele.ButtonStyleSuccess
	}
	mute := m.Data(msgCentralizedE34BCD88B0D309D3, "up:moderate:"+id+":mute")
	mute.Style = tele.ButtonStylePrimary
	if muteState == msgHandleCreatorFlow32 {
		mute.Style = tele.ButtonStyleSuccess
	}
	temporary := m.Data(msgCentralized46797E37892080EE, "up:tmp:"+id)
	temporary.Style = tele.ButtonStylePrimary
	if temporaryMuteState == msgHandleCreatorFlow32 {
		temporary.Style = tele.ButtonStyleSuccess
	}
	warning := m.Data(msgCentralizedFC000598A01A609D, "up:warn:"+id)
	warning.Style = tele.ButtonStylePrimary
	m.Inline(
		m.Row(ban),
		m.Row(mute),
		m.Row(temporary),
		m.Row(warning),
		m.Row(m.Data(msgCentralized4407DE32C051F2AD, "up:back:"+id)),
	)
	return c.Edit(body, &tele.SendOptions{ReplyMarkup: m})
}

func (h *Handler) showUserPanelWarningPage(c tele.Context, target Member, desired int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	current, err := h.CoreSystems().Warnings.Count(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized1BE4EF045966281B, ShowAlert: true})
	}
	limit, err := h.userPanelWarningLimit(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized7723E90F17931FA1, ShowAlert: true})
	}
	if desired < 0 {
		desired = current
	}
	if desired > limit && desired > current {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized41923C41FF0BEDEF, ShowAlert: true})
	}
	body := fmt.Sprintf(msgCentralized73E206CF86F71CA5,
		memberDisplay(target), persianDigits(strconv.Itoa(current)), persianDigits(strconv.Itoa(limit)))
	m := &tele.ReplyMarkup{}
	id := strconv.FormatInt(target.TelegramID, 10)
	less := m.Data("−", "up:warnminus:"+id+":"+strconv.Itoa(desired))
	count := m.Data(persianDigits(strconv.Itoa(desired)), "up:noop:"+id)
	more := m.Data("+", "up:warnplus:"+id+":"+strconv.Itoa(desired))
	less.Style, count.Style, more.Style = tele.ButtonStyleSuccess, tele.ButtonStyleSuccess, tele.ButtonStyleSuccess
	confirm := m.Data(msgCentralized86CE6BAEDD965927, "up:warnconfirm:"+id+":"+strconv.Itoa(desired))
	confirm.Style = tele.ButtonStyleSuccess
	back := m.Data(msgCentralized4407DE32C051F2AD, "up:warnback:"+id)
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(less, count, more), m.Row(confirm), m.Row(back))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: m})
}

func (h *Handler) confirmUserPanelWarnings(c tele.Context, target Member, desired int, actorRole string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := h.authorizeWarningTarget(ctx, c.Chat().ID, c.Sender().ID, target.TelegramID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedBAD5CA4B0564C110, ShowAlert: true})
	}
	current, err := h.CoreSystems().Warnings.Count(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized1BE4EF045966281B, ShowAlert: true})
	}
	limit, err := h.userPanelWarningLimit(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized7723E90F17931FA1, ShowAlert: true})
	}
	if desired < 0 || desired > limit {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFADE71A323BC8783, ShowAlert: true})
	}
	delta := desired - current
	if delta > 1000 || delta < -1000 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF30E3EA864A64B9A, ShowAlert: true})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized26D4C87C6251A322, ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	if delta > 0 {
		// Reuse the same warning threshold and configured punishment behavior
		// as the documented group warning command.
		for i := 0; i < delta; i++ {
			if err := h.applyGuideWarning(ctx, c, repo, target); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized4130EAA7AD01938A + err.Error(), ShowAlert: true})
			}
		}
	} else if delta < 0 {
		for i := 0; i > delta; i-- {
			if _, err := h.CoreSystems().Warnings.RemoveOne(ctx, c.Chat().ID, target.TelegramID); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized1028D7135EEFF8F1 + err.Error(), ShowAlert: true})
			}
		}
		_ = h.sendUserPanelNotice(c, fmt.Sprintf(msgCentralizedAF56132FF0657ED7, memberDisplay(target)))
	}
	return h.showUserPanelModeration(c, target)
}

func (h *Handler) showUserPanelTemporaryMute(c tele.Context, target Member, digits string) error {
	if digits == "" {
		digits = "0"
	}
	minutes, _ := strconv.ParseInt(normalizeTelegramDigits(digits), 10, 64)
	body := fmt.Sprintf(msgCentralized18167ABA3C95F718,
		memberDisplay(target), persianDigits(digits), formatUserPanelMuteDuration(minutes))
	m := &tele.ReplyMarkup{}
	id := strconv.FormatInt(target.TelegramID, 10)
	rows := make([]tele.Row, 0, 6)
	for start := 0; start <= 6; start += 3 {
		rows = append(rows, m.Row(
			m.Data(strconv.Itoa(start), "up:tmpadd:"+id+":"+digits+":"+strconv.Itoa(start)),
			m.Data(strconv.Itoa(start+1), "up:tmpadd:"+id+":"+digits+":"+strconv.Itoa(start+1)),
			m.Data(strconv.Itoa(start+2), "up:tmpadd:"+id+":"+digits+":"+strconv.Itoa(start+2)),
		))
	}
	rows = append(rows, m.Row(
		m.Data("9", "up:tmpadd:"+id+":"+digits+":9"),
		m.Data(msgCentralizedAF3EEB5D10F3CD5D, "up:tmpreset:"+id),
	))
	confirm := m.Data(msgCentralized86CE6BAEDD965927, "up:tmpconfirm:"+id+":"+digits)
	confirm.Style = tele.ButtonStyleSuccess
	back := m.Data(msgCentralized4407DE32C051F2AD, "up:tmpback:"+id)
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(confirm), m.Row(back))
	m.Inline(rows...)
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: m})
}
func (h *Handler) confirmUserPanelTemporaryMute(c tele.Context, target Member, digits, actorRole string) error {
	minutes, err := strconv.ParseInt(normalizeTelegramDigits(digits), 10, 64)
	if err != nil || minutes <= 0 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized119DFB642299D79D, ShowAlert: true})
	}
	if _, err := minutesFromNow(minutes); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4099DD24D9EBE134, ShowAlert: true})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized2E8E94981A5B0FBD, ShowAlert: true})
	}
	response, err := h.applyMute(ctx, c.Chat().ID, NewModerationRepository(db), c.Sender().ID, actorRole, target, minutes)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedDF0AD07CC1298B75 + err.Error(), ShowAlert: true})
	}
	_ = h.sendUserPanelNotice(c, response)
	return h.showUserPanelModeration(c, target)
}

func (h *Handler) runUserPanelModeration(c tele.Context, target Member, action, actorRole string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized26D4C87C6251A322, ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	req := CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: actorRole, Target: target}
	var notice string
	switch action {
	case "ban":
		if membershipErr := h.ensureTargetCanBeModerated(c.Chat().ID, target.TelegramID); membershipErr != nil {
			return c.Respond(&tele.CallbackResponse{Text: membershipErr.Error(), ShowAlert: true})
		}
		if member, e := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID}); e == nil && member != nil &&
			(member.Role == tele.Creator || member.Role == tele.Administrator) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized2EE2CD73EA2AA139, ShowAlert: true})
		}
		member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
		if memberErr == nil && member != nil && member.Role == tele.Kicked {
			if err := h.CoreSystems().Ban.Unban(ctx, req); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized32264B04B7DE2B26 + err.Error(), ShowAlert: true})
			}
			notice = fmt.Sprintf(msgCentralizedFCEEEBB2FA0D37B8, memberDisplay(target))
		} else {
			if _, err := h.CoreSystems().Ban.Ban(ctx, req); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized452A170533FC7324 + err.Error(), ShowAlert: true})
			}
			notice = fmt.Sprintf(msgCentralizedBA3A63250DADF009, memberDisplay(target))
		}
	case "mute":
		muted := false
		if snapshot, e := repo.FindMutePermissionSnapshot(ctx, target.TelegramID); e == nil && snapshot != nil {
			muted = true
		}
		if muted {
			if _, err := h.CoreSystems().Mute.Unmute(ctx, req); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE8B67E0FC45E2840 + err.Error(), ShowAlert: true})
			}
			notice = fmt.Sprintf(msgCentralized80A4973FF17286EF, memberDisplay(target))
		} else {
			if _, err := h.CoreSystems().Mute.Mute(ctx, req); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized3BCEFFCE11D052D7 + err.Error(), ShowAlert: true})
			}
			notice = fmt.Sprintf(msgCentralizedB8C6D20014B78E49, memberDisplay(target))
		}
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5C33DC743DDD1456, ShowAlert: true})
	}
	if err := h.sendUserPanelNotice(c, notice); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized2BCEA6E5D3FDB9DA, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: notice, ShowAlert: true}); err != nil {
		return err
	}
	return h.showUserPanelModeration(c, target)
}

func (h *Handler) sendUserPanelNotice(c tele.Context, body string) error {
	if strings.TrimSpace(body) == "" {
		return nil
	}
	msg, err := h.bot.Send(c.Chat(), body)
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(msg, 30*time.Second)
	return nil
}

func (h *Handler) showUserPanelRoles(c tele.Context, target Member) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized7C55BB483595927A, ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	role, err := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized7C55BB483595927A, ShowAlert: true})
	}
	isAdmin, err := repo.IsAdmin(ctx, target.TelegramID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA33CA1D7563BF80C, ShowAlert: true})
	}
	var specialCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix>?)`, target.TelegramID, time.Now().Unix()).Scan(&specialCount); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized9E300534702AB816, ShowAlert: true})
	}
	isSpecial := specialCount > 0
	isBotOwner := role == groupRoleBotOwner

	body := h.userPanelTargetIdentity(c, target, true) + msgCentralizedA32806BD55567274
	m := &tele.ReplyMarkup{}
	id := strconv.FormatInt(target.TelegramID, 10)
	rows := make([]tele.Row, 0, 4)
	add := func(label, action string, enabled bool) {
		style := tele.ButtonStylePrimary
		if enabled {
			style = tele.ButtonStyleSuccess
		}
		btn := m.Data(label, "up:role:"+id+":"+action)
		btn.Style = style
		rows = append(rows, m.Row(btn))
	}
	if isSpecial {
		add(msgCentralized2BB9257C2385DA26, "special_up", true)
	} else {
		add(msgCentralized0E4B0940B6690737, "special_up", false)
	}
	if isAdmin {
		add(msgCentralized3CA9441CF1FDD34C, "admin_up", true)
	} else {
		add(msgCentralized302308428797FC74, "admin_up", false)
	}
	actorRole, _ := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if actorRole == groupRoleSuperOwner || actorRole == groupRoleGroupOwner {
		if isBotOwner {
			add(msgCentralized7FF40724EF29E864, "bot_owner_up", true)
		} else {
			add(msgCentralized16DE898E79514BBC, "bot_owner_up", false)
		}
	}
	back := m.Data(msgCentralized4407DE32C051F2AD, "up:back:"+id)
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	// Keep this submenu compact; do not pad the text to the width of other panels.
	return c.Edit(body, &tele.SendOptions{ReplyMarkup: m})
}

func (h *Handler) applyUserPanelRoleAction(c tele.Context, target Member, action, actorRole string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized26D4C87C6251A322, ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	targetRole, err := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized7C55BB483595927A, ShowAlert: true})
	}
	ownerAction := action == "bot_owner_up" || action == "bot_owner_down"
	if ownerAction {
		if err := h.authorizeBotOwnerManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized53D307C294A27F3B, ShowAlert: true})
		}
	} else if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized289FF04D3EAF633A, ShowAlert: true})
	}
	if targetRole == groupRoleSuperOwner || targetRole == groupRoleGroupOwner {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized840D7DE87A0E6215, ShowAlert: true})
	}
	if !canModerateRole(actorRole, targetRole) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized1DFE0B8502C504D3, ShowAlert: true})
	}

	popup := ""
	switch action {
	case "special_up":
		if targetRole == groupRoleSpecial {
			if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized47D8032330D84A9F + err.Error(), ShowAlert: true})
			}
			popup = msgCentralized2A93E27DB7C5A9BC
		} else {
			if targetRole == groupRoleAdmin {
				if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
					return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA19B3D5902A8709E + err.Error(), ShowAlert: true})
				}
			}
			if targetRole == groupRoleBotOwner {
				if err := repo.RemoveBotOwner(ctx, target.TelegramID); err != nil {
					return c.Respond(&tele.CallbackResponse{Text: msgCentralized991F0E4EE05DC7B6 + err.Error(), ShowAlert: true})
				}
				if isAdmin, checkErr := repo.IsAdmin(ctx, target.TelegramID); checkErr != nil {
					return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA33CA1D7563BF80C, ShowAlert: true})
				} else if isAdmin {
					if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
						return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFA514A535D9E3773 + err.Error(), ShowAlert: true})
					}
				}
			}
			if err := repo.AddSpecial(ctx, target, nil); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF9F4653A015D3D27 + err.Error(), ShowAlert: true})
			}
			popup = msgCentralizedE3B509EDECAE8A2C
		}
	case "admin_up":
		if targetRole == groupRoleAdmin {
			if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized64EF074C08C929B2 + err.Error(), ShowAlert: true})
			}
			popup = msgCentralized388BBABB9CD7A93B
		} else {
			if targetRole == groupRoleSpecial {
				if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
					return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE462160CB979A79F + err.Error(), ShowAlert: true})
				}
			}
			if targetRole == groupRoleBotOwner {
				if err := repo.RemoveBotOwner(ctx, target.TelegramID); err != nil {
					return c.Respond(&tele.CallbackResponse{Text: msgCentralized991F0E4EE05DC7B6 + err.Error(), ShowAlert: true})
				}
			}
			if err := repo.AddAdmin(ctx, target); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized914D5FE445BFDB7A + err.Error(), ShowAlert: true})
			}
			popup = msgCentralized7BCF4600F4E07BF3
		}
	case "bot_owner_up":
		if targetRole == groupRoleBotOwner {
			if err := repo.RemoveBotOwner(ctx, target.TelegramID); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD1D8D81F0A8E81EA + err.Error(), ShowAlert: true})
			}
			popup = msgCentralized44D41ECCD8195343
		} else {
			if targetRole == groupRoleAdmin {
				if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
					return c.Respond(&tele.CallbackResponse{Text: msgCentralized64EF074C08C929B2 + err.Error(), ShowAlert: true})
				}
			}
			if targetRole == groupRoleSpecial {
				if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
					return c.Respond(&tele.CallbackResponse{Text: msgCentralized47D8032330D84A9F + err.Error(), ShowAlert: true})
				}
			}
			if err := repo.AddBotOwner(ctx, target, c.Sender().ID); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized817C98FFB8C7B1E2 + err.Error(), ShowAlert: true})
			}
			popup = msgCentralizedD859BCF8F79709DB
		}
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE1524CF964CFF88D, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: popup, ShowAlert: true}); err != nil {
		return err
	}
	return h.showUserPanelRoles(c, target)
}

func (h *Handler) showUserPanelAccess(c tele.Context, target Member) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	actorRole, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if roleErr != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0206D3779FD8AF13, ShowAlert: true})
	}
	if actorRole != groupRoleSuperOwner && actorRole != groupRoleGroupOwner && actorRole != groupRoleBotOwner {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized846459B3B6B15A24, ShowAlert: true})
	}
	targetRole, targetRoleErr := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
	if targetRoleErr != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized11A0BF2A98ABC429, ShowAlert: true})
	}
	if targetRole != groupRoleAdmin && targetRole != groupRoleBotOwner {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized61ADB57D14AD0540, ShowAlert: true})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized063981F239563700, ShowAlert: true})
	}
	if err := seedBotAdminCapabilities(ctx, db, target.TelegramID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC3657784945F7B75, ShowAlert: true})
	}
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(userPanelBotCapabilities)+1)
	for _, capability := range userPanelBotCapabilities {
		enabled, err := readBotAdminCapability(ctx, db, target.TelegramID, capability.Key)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE230E51624202D17, ShowAlert: true})
		}
		label := "❌ " + capability.Label
		style := tele.ButtonStyleDanger
		if enabled {
			label = "✅ " + capability.Label
			style = tele.ButtonStyleSuccess
		}
		btn := m.Data(label, "up:access:"+strconv.FormatInt(target.TelegramID, 10)+":"+capability.Key)
		btn.Style = style
		rows = append(rows, m.Row(btn))
	}
	back := m.Data(msgCentralized4407DE32C051F2AD, "up:back:"+strconv.FormatInt(target.TelegramID, 10))
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	body := h.userPanelTargetIdentity(c, target, false) + msgCentralizedB235B311C68100A7
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: m})
}

func (h *Handler) toggleUserPanelAccess(c tele.Context, target Member, key string) error {
	valid := false
	for _, capability := range userPanelBotCapabilities {
		if capability.Key == key {
			valid = true
			break
		}
	}
	if !valid {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized30017F9169F8D353, ShowAlert: true})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	actorRole, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if roleErr != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0206D3779FD8AF13, ShowAlert: true})
	}
	if actorRole != groupRoleSuperOwner && actorRole != groupRoleGroupOwner && actorRole != groupRoleBotOwner {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized846459B3B6B15A24, ShowAlert: true})
	}
	targetRole, targetRoleErr := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
	if targetRoleErr != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized11A0BF2A98ABC429, ShowAlert: true})
	}
	if targetRole != groupRoleAdmin && targetRole != groupRoleBotOwner {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized61ADB57D14AD0540, ShowAlert: true})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized2E8E94981A5B0FBD, ShowAlert: true})
	}
	if err := seedBotAdminCapabilities(ctx, db, target.TelegramID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC3657784945F7B75, ShowAlert: true})
	}
	enabled, err := readBotAdminCapability(ctx, db, target.TelegramID, key)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized186F725E43A11DB3, ShowAlert: true})
	}
	if err := setBotAdminCapability(ctx, db, target.TelegramID, key, !enabled, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB438DCDC950B1685, ShowAlert: true})
	}
	label := msgHandleCreatorFlow33
	if !enabled {
		label = msgHandleCreatorFlow32
	}
	if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedFE3AEA44825CAFFF + label + msgCentralized32A295CA983BEEFA, ShowAlert: true}); err != nil {
		return err
	}
	return h.showUserPanelAccess(c, target)
}

func ensureUserLockOverridesTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS user_lock_overrides (
		user_id BIGINT NOT NULL, lock_key VARCHAR(64) NOT NULL, is_enabled TINYINT(1) NOT NULL,
		updated_by BIGINT NOT NULL DEFAULT 0,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		PRIMARY KEY (user_id, lock_key)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

func isKnownUserLockKey(key string) bool {
	for _, page := range lockPages {
		for _, option := range page {
			if option.Key == key {
				return true
			}
		}
	}
	return false
}

func effectiveUserLockSetting(groupEnabled, overrideEnabled, hasOverride bool) bool {
	if hasOverride {
		return overrideEnabled
	}
	return groupEnabled
}

func readUserLockOverride(ctx context.Context, db *sql.DB, userID int64, key string) (bool, bool, error) {
	if err := ensureUserLockOverridesTable(ctx, db); err != nil {
		return false, false, err
	}
	var enabled bool
	err := db.QueryRowContext(ctx, `SELECT is_enabled FROM user_lock_overrides WHERE user_id=? AND lock_key=?`, userID, key).Scan(&enabled)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return enabled, true, nil
}

func (h *Handler) toggleUserLockOverride(ctx context.Context, groupID, userID int64, key string, actorID int64) error {
	if userID <= 0 || !isKnownUserLockKey(key) {
		return fmt.Errorf("invalid user lock target")
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return err
	}
	if err := ensureUserLockOverridesTable(ctx, db); err != nil {
		return err
	}
	current, exists, err := readUserLockOverride(ctx, db, userID, key)
	if err != nil {
		return err
	}
	if !exists {
		groupValue, groupErr := NewModerationRepository(db).groupSetting(ctx, "lock_"+key)
		current = groupErr == nil && strings.EqualFold(groupValue, "on")
	}
	_, err = db.ExecContext(ctx, `INSERT INTO user_lock_overrides (user_id, lock_key, is_enabled, updated_by)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE is_enabled=VALUES(is_enabled), updated_by=VALUES(updated_by)`,
		userID, key, !current, actorID)
	return err
}

var userPanelLockRows = [][]lockOption{
	{{"hyperlink", msgCentralizedE8672955DCF3FEE1}, {"link", msgCentralized424324FC76C7837E}},
	{{"username", msgCentralized9BAD363049A82BFD}, {"hashtag", msgCentralizedEA5A673F13FFE7B9}},
	{{"persian", msgCentralizedDE0ED5AB1A936C27}, {"english", msgCentralized4445C2273CB50448}},
	{{"emoji", msgCentralized944F8692DA84E6FA}},
	{{"file", msgCentralized20EFCC8C184DAF21}, {"emoji", msgCentralized95C08773BDF51363}},
	{{"glass_button", msgCentralized1BDACCD728342E11}, {"forward", msgCentralized2907542A95BD340C}},
	{{"edit_media", msgCentralized6D3F4ECBA4A8805B}, {"edit_message", msgCentralized2EB405506C6558D1}},
	{{"video", msgCentralized24F2F1367F5F544B}, {"photo", msgCentralized3AFE16EF2D35BB7A}},
	{{"animated_sticker", msgCentralizedD62CDF7BCED0FA47}},
	{{"sticker", msgCentralized3F9B00ED96AFBB53}, {"gif", msgCentralized6C05BB2E45074F95}},
	{{"voice", msgCentralized72020E656A94F37C}, {"game", msgCentralizedF9CD1792ED201C14}},
	{{"audio", msgCentralized28C2352D66327B0D}, {"video_note", msgCentralized0108EA0090A074CB}},
}

func (h *Handler) showUserLockPage(c tele.Context, userID int64, page int) error {
	if page != 1 {
		page = 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized879E78A29010113A, ShowAlert: true})
	}
	if err := ensureUserLockOverridesTable(ctx, db); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized03BBCED2FC09E60D, ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(userPanelLockRows)+1)
	for _, optionRow := range userPanelLockRows {
		row := make([]tele.Btn, 0, len(optionRow))
		for _, item := range optionRow {
			groupValue, groupErr := repo.groupSetting(ctx, "lock_"+item.Key)
			groupEnabled := groupErr == nil && strings.EqualFold(groupValue, "on")
			overrideEnabled, hasOverride, readErr := readUserLockOverride(ctx, db, userID, item.Key)
			if readErr != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized6FD4B9AFD1DFF88D, ShowAlert: true})
			}
			enabled := effectiveUserLockSetting(groupEnabled, overrideEnabled, hasOverride)
			label := item.Label
			if enabled {
				label += "✅"
			}
			btn := m.Data(label, "up:locktoggle:"+strconv.FormatInt(userID, 10)+":"+item.Key+":1")
			if enabled {
				btn.Style = tele.ButtonStyleSuccess
			} else {
				btn.Style = tele.ButtonStylePrimary
			}
			row = append(row, btn)
		}
		rows = append(rows, m.Row(row...))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "up:back:"+strconv.FormatInt(userID, 10))
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return c.Edit(panelWidthText(msgCentralized5BEDCA4421DFF71E), &tele.SendOptions{ReplyMarkup: m})
}
