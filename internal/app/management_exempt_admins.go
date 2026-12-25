package app

import (
	"context"
	"errors"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"strconv"
	"strings"
	"time"
)

// Source: exempt.go
func (r *ModerationRepository) SetExempt(ctx context.Context, member Member, actorID int64) error {
	if member.TelegramID <= 0 || actorID <= 0 {
		return errors.New("invalid exempt member identity")
	}
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	if err := r.UpsertMember(ctx, member); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_exempt_members (telegram_id, username, display_name, added_by)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE username=VALUES(username), display_name=VALUES(display_name), added_by=VALUES(added_by)`,
		member.TelegramID, normalizeUsername(member.Username), strings.TrimSpace(member.Name), actorID)
	return err
}

func (r *ModerationRepository) RemoveExempt(ctx context.Context, userID int64) (bool, error) {
	if userID <= 0 {
		return false, errors.New("invalid exempt member identity")
	}
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return false, err
	}
	result, err := r.db.ExecContext(ctx, `DELETE FROM group_exempt_members WHERE telegram_id=?`, userID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func (r *ModerationRepository) IsExempt(ctx context.Context, userID int64) (bool, error) {
	if userID <= 0 {
		return false, errors.New("invalid exempt member identity")
	}
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return false, err
	}
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_exempt_members WHERE telegram_id=?`, userID).Scan(&count)
	return count > 0, err
}

func (r *ModerationRepository) ListExemptMembers(ctx context.Context, limit int) ([]Member, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `SELECT telegram_id, username, display_name FROM group_exempt_members ORDER BY created_at, telegram_id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []Member
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.TelegramID, &member.Username, &member.Name); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (r *ModerationRepository) ClearExemptMembers(ctx context.Context) (int64, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return 0, err
	}
	result, err := r.db.ExecContext(ctx, `DELETE FROM group_exempt_members`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func normalizeExemptCommand(raw string) string {
	raw = normalizeGroupAdminListCommand(raw)
	return strings.Join(strings.Fields(raw), " ")
}

func isExemptCommandText(raw string) bool {
	fields := strings.Fields(normalizeExemptCommand(raw))
	if len(fields) == 0 {
		return false
	}
	switch strings.ToLower(fields[0]) {
	case "setexempt", "remexempt", "exemptlist":
		return true
	case "clean":
		return len(fields) >= 2 && strings.EqualFold(fields[1], "exemptlist")
	case msgCentralizedB8FDC9C9E26322D7:
		return true
	case msgHandleCreatorFlow17, msgCentralized06D85FFD7A306F16, msgCentralized7CE75E558A5AE5E1, msgCentralizedD214754422BE9F2D:
		if len(fields) < 2 {
			return false
		}
		return (fields[0] == msgHandleCreatorFlow17 && fields[1] == msgCentralizedB8FDC9C9E26322D7) ||
			((fields[0] == msgCentralized06D85FFD7A306F16 || fields[0] == msgCentralized7CE75E558A5AE5E1) && fields[1] == msgCentralizedB8FDC9C9E26322D7) ||
			(fields[0] == msgCentralizedD214754422BE9F2D && len(fields) >= 3 && fields[1] == msgCentralized06D85FFD7A306F16 && fields[2] == msgCentralizedB8FDC9C9E26322D7)
	default:
		return false
	}
}

func (h *Handler) handleExemptCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	raw := strings.TrimSpace(normalizeTelegramDigits(c.Message().Text))
	if !isExemptCommandText(raw) {
		return false, nil
	}
	// A bare Persian "معاف" is meaningful only as a reply command.
	// Without a reply or an explicit target, leave the message completely untouched.
	commandFields := strings.Fields(raw)
	if len(commandFields) == 1 && commandFields[0] == msgCentralizedB8FDC9C9E26322D7 && c.Message().ReplyTo == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return true, nil
	}
	switch role {
	case groupRoleAdmin, groupRoleBotOwner, groupRoleGroupOwner, groupRoleSuperOwner:
	default:
		return true, nil
	}
	if !h.groups.IsProvisioned(c.Chat().ID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized6B70A5AC18198D59)
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized94E86D82B075B144)
	}
	repo := NewModerationRepository(db)
	fields := strings.Fields(raw)
	command := strings.ToLower(fields[0])
	isSet := command == msgCentralizedB8FDC9C9E26322D7 || command == "setexempt"
	isRemove := (command == msgHandleCreatorFlow17 && len(fields) >= 2 && fields[1] == msgCentralizedB8FDC9C9E26322D7) || command == "remexempt"
	isList := ((command == msgCentralized06D85FFD7A306F16 || command == msgCentralized7CE75E558A5AE5E1) && len(fields) >= 2 && fields[1] == msgCentralizedB8FDC9C9E26322D7) || command == "exemptlist"
	isClean := (command == msgCentralizedD214754422BE9F2D && len(fields) >= 3 && fields[1] == msgCentralized06D85FFD7A306F16 && fields[2] == msgCentralizedB8FDC9C9E26322D7) ||
		(command == "clean" && len(fields) >= 2 && strings.EqualFold(fields[1], "exemptlist"))
	if isList {
		members, listErr := repo.ListExemptMembers(ctx, 500)
		if listErr != nil {
			return true, h.replyGroup(c, msgCentralizedA850E1CBEF5D015A)
		}
		var b strings.Builder
		b.WriteString(msgCentralized4B592F39FCE33785)
		if len(members) == 0 {
			b.WriteString(msgCentralized4F4F8B858ABD5D1B)
		} else {
			for _, member := range members {
				fmt.Fprintf(&b, "🛡️ %s ﹏ <code>%d</code>\n", groupListMemberLabel(member.Name, member.Username, member.TelegramID), member.TelegramID)
			}
		}
		b.WriteString(msgCentralizedCCC6DF667FF457D5)
		sent, sendErr := h.bot.Send(c.Chat(), rightAlignGroupAdminList(ensureRTL(b.String())), &tele.SendOptions{ParseMode: tele.ModeHTML})
		if sendErr != nil {
			return true, sendErr
		}
		h.scheduleGroupMessageDeletion(sent, groupAdminListDeleteAfter)
		return true, nil
	}
	if isClean {
		count, clearErr := repo.ClearExemptMembers(ctx)
		if clearErr != nil {
			return true, h.replyGroup(c, msgCentralized642735B113EC4C97)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized9606D885601D10BF, persianDigits(strconv.FormatInt(count, 10))))
	}
	if !isSet && !isRemove {
		return true, nil
	}
	targetToken := ""
	if len(fields) >= 2 && (isSet || command == "remexempt") {
		targetToken = fields[1]
	} else if len(fields) >= 3 && isRemove {
		targetToken = fields[2]
	}
	var target Member
	if reply := c.Message().ReplyTo; reply != nil && reply.Sender != nil {
		user := reply.Sender
		target = Member{TelegramID: user.ID, Username: user.Username, Name: strings.TrimSpace(user.FirstName + " " + user.LastName)}
	} else if targetToken != "" {
		if id, parseErr := strconv.ParseInt(normalizeTelegramDigits(targetToken), 10, 64); parseErr == nil && id > 0 {
			target, err = repo.FindMemberByID(ctx, id)
			if err != nil {
				target = Member{TelegramID: id}
			}
		} else {
			target, err = h.resolveKnownGroupUsername(ctx, repo, c.Chat().ID, strings.TrimPrefix(targetToken, "@"))
			if err != nil {
				return true, h.replyGroup(c, msgCentralized6DBA84FEE90FBE87)
			}
		}
	} else {
		return true, h.replyGroup(c, msgCentralized56193B8024FD52DA)
	}
	if target.TelegramID <= 0 {
		return true, h.replyGroup(c, msgCentralized1DD1021D7C19A651)
	}
	if isSet {
		if err := repo.SetExempt(ctx, target, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralizedEEFBCB9369542CB8)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized38B28013E6BD24D5, htmlEscapeMember(target)))
	}
	removed, removeErr := repo.RemoveExempt(ctx, target.TelegramID)
	if removeErr != nil {
		return true, h.replyGroup(c, msgCentralized17F2DBDEC5DE2377)
	}
	if !removed {
		return true, h.replyGroup(c, msgCentralized90883BA94F8018BD)
	}
	return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedEE14DA715DEF4DE3, htmlEscapeMember(target)))
}

// Source: group_admin_list.go
const groupAdminListDeleteAfter = 60 * time.Second

func normalizeGroupAdminListCommand(raw string) string {
	raw = strings.TrimSpace(normalizeTelegramDigits(raw))
	raw = strings.NewReplacer(msgCentralizedCDED4617D27D54CD, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCDCEAC17D2635190, msgCentralizedCC9C9417D15F0F32, "\u200c", " ", "\u200d", "", msgCentralized8E18CF0ABD27F66A, "").Replace(raw)
	return strings.Join(strings.Fields(strings.ToLower(raw)), " ")
}

func isGroupAdminListCommand(raw string) bool {
	switch normalizeGroupAdminListCommand(raw) {
	case msgCentralized2814C05E0531A08F, msgCentralized5363FD15442D7368, msgCentralizedDDFC07692F36B329, msgCentralized362C15CA20BCA4EA,
		msgCentralizedA1429AB267CF1083, msgCentralizedFB45D3E1DFCAA977, msgCentralizedD0D78C1C3DA2D16E, msgCentralizedF396964C9C6203B0:
		return true
	default:
		return false
	}
}

// groupListMemberLabel follows the requested identity priority: display name,
// mention, username, and finally numeric Telegram ID.
func groupListMemberLabel(name, username string, userID int64) string {
	if name = strings.TrimSpace(name); name != "" {
		return html.EscapeString(name)
	}
	if userID > 0 {
		return fmt.Sprintf(msgCentralizedEBF961E257D5F0BA, userID)
	}
	if username = strings.TrimSpace(strings.TrimPrefix(username, "@")); username != "" {
		return "@" + html.EscapeString(username)
	}
	if userID != 0 {
		return html.EscapeString(strconv.FormatInt(userID, 10))
	}
	return msgCentralized92EB7F3F2FCDE208
}

func telegramAdminDisplayName(user *tele.User) string {
	if user == nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimSpace(user.FirstName) + " " + strings.TrimSpace(user.LastName))
}

// rightAlignGroupAdminList adds a right-to-left mark to every paragraph so
// Telegram keeps headings, member rows, separators, and the footer right-aligned.
func rightAlignGroupAdminList(message string) string {
	lines := strings.Split(message, "\n")
	paragraphs := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		paragraphs = append(paragraphs, "\u200f"+line)
	}
	// Use a blank line between visible rows for consistent spacing in Telegram.
	return strings.Join(paragraphs, "\n\n")
}

func (h *Handler) handleGroupAdminListCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	if !isGroupAdminListCommand(c.Message().Text) {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return true, nil
	}
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner:
		// Only the three owner roles may inspect the management lists.
	default:
		// Unauthorized list requests are intentionally silent.
		return true, nil
	}

	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralizedD91F2191AE8D0E19)
	}
	repo := NewModerationRepository(db)
	botAdmins, err := repo.ListAdmins(ctx, 100)
	if err != nil {
		return true, h.replyGroup(c, msgCentralizedF93D585043B81AE8)
	}
	telegramAdmins, err := h.bot.AdminsOf(c.Chat())
	if err != nil {
		return true, h.replyGroup(c, msgCentralizedE805292D592E61F3)
	}

	var b strings.Builder
	b.WriteString(msgCentralizedA1CC8482402C14AF)
	b.WriteString(msgCentralized6C249632D56D4EA8)

	// Always render the group owner first, independently of Telegram's order.
	ownerShown := false
	for _, admin := range telegramAdmins {
		if admin.User != nil && !admin.User.IsBot && admin.Role == tele.Creator {
			fmt.Fprintf(&b, "👑 %s ﹏ <code>%d</code>\n", groupListMemberLabel(telegramAdminDisplayName(admin.User), admin.User.Username, admin.User.ID), admin.User.ID)
			ownerShown = true
			break
		}
	}
	adminIndex := 0
	for _, admin := range telegramAdmins {
		if admin.User == nil || admin.User.IsBot || admin.Role == tele.Creator {
			continue
		}
		adminIndex++
		user := admin.User
		fmt.Fprintf(&b, "👮 %s ﹏ <code>%d</code>\n", groupListMemberLabel(telegramAdminDisplayName(user), user.Username, user.ID), user.ID)
	}
	if !ownerShown {
		b.WriteString(msgCentralized1982A99B6747F202)
	}
	if adminIndex == 0 {
		b.WriteString(msgCentralized5731791EBC532900)
	}

	b.WriteString("\n\u200E✎﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏\n")
	b.WriteString(msgCentralized857DD4F54FC7FA46)
	if len(botAdmins) == 0 {
		b.WriteString(msgCentralizedD47B509B4079EB97)
	} else {
		for _, member := range botAdmins {
			fmt.Fprintf(&b, "🤖 %s ﹏ <code>%d</code>\n", groupListMemberLabel(member.Name, member.Username, member.TelegramID), member.TelegramID)
		}
	}
	b.WriteString(msgCentralized2D50CA5D4C3EE6E8)
	b.WriteString("\n🐺 <b>WOLF SECURITY</b>")

	sent, err := h.bot.Send(c.Chat(), rightAlignGroupAdminList(ensureRTL(b.String())), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		return true, err
	}
	h.scheduleGroupMessageDeletion(sent, groupAdminListDeleteAfter)
	h.scheduleGroupMessageDeletion(c.Message(), groupAdminListDeleteAfter)
	return true, nil
}

// Source: user_panel_telegram_admin.go
type telegramAdminRight struct {
	Key   string
	Label string
	Get   func(tele.Rights) bool
	Set   func(*tele.Rights, bool)
}

var userPanelTelegramAdminRights = []telegramAdminRight{
	{Key: "change_info", Label: msgCentralizedF473DB5D609CC51E, Get: func(r tele.Rights) bool { return r.CanChangeInfo }, Set: func(r *tele.Rights, v bool) { r.CanChangeInfo = v }},
	{Key: "delete_messages", Label: msgCentralizedB1D6586FF7ED34DB, Get: func(r tele.Rights) bool { return r.CanDeleteMessages }, Set: func(r *tele.Rights, v bool) { r.CanDeleteMessages = v }},
	{Key: "restrict_members", Label: msgCentralized187B8C848DCB7479, Get: func(r tele.Rights) bool { return r.CanRestrictMembers }, Set: func(r *tele.Rights, v bool) { r.CanRestrictMembers = v }},
	{Key: "invite_users", Label: msgCentralizedFB330524DAE22DA4, Get: func(r tele.Rights) bool { return r.CanInviteUsers }, Set: func(r *tele.Rights, v bool) { r.CanInviteUsers = v }},
	{Key: "post_stories", Label: msgCentralizedD6FE9336F7A09C88, Get: func(r tele.Rights) bool { return r.CanPostStories }, Set: func(r *tele.Rights, v bool) { r.CanPostStories = v }},
	{Key: "edit_stories", Label: msgCentralizedB9C8D0DBED4623E4, Get: func(r tele.Rights) bool { return r.CanEditStories }, Set: func(r *tele.Rights, v bool) { r.CanEditStories = v }},
	{Key: "delete_stories", Label: msgCentralizedEF6CF8F0CFEF1B0A, Get: func(r tele.Rights) bool { return r.CanDeleteStories }, Set: func(r *tele.Rights, v bool) { r.CanDeleteStories = v }},
	{Key: "pin_messages", Label: msgCentralized5373C16353537A30, Get: func(r tele.Rights) bool { return r.CanPinMessages }, Set: func(r *tele.Rights, v bool) { r.CanPinMessages = v }},
	{Key: "promote_members", Label: msgCentralized2881F7F66017B87A, Get: func(r tele.Rights) bool { return r.CanPromoteMembers }, Set: func(r *tele.Rights, v bool) { r.CanPromoteMembers = v }},
	{Key: "manage_video_chats", Label: msgCentralized9B3EA72D4451BC1F, Get: func(r tele.Rights) bool { return r.CanManageVideoChats }, Set: func(r *tele.Rights, v bool) { r.CanManageVideoChats = v }},
}

func findUserPanelTelegramAdminRight(key string) (telegramAdminRight, bool) {
	for _, right := range userPanelTelegramAdminRights {
		if right.Key == key {
			return right, true
		}
	}
	return telegramAdminRight{}, false
}

func (h *Handler) authorizeUserPanelTelegramAdmin(c tele.Context, target Member) error {
	if c == nil || c.Chat() == nil || c.Sender() == nil {
		return fmt.Errorf(msgCentralized9791BFBCADA06843)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	actorRole, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return fmt.Errorf(msgCentralized0206D3779FD8AF13)
	}
	if actorRole != groupRoleSuperOwner && actorRole != groupRoleGroupOwner && actorRole != groupRoleBotOwner {
		return fmt.Errorf(msgCentralizedB1493670BB6EE727)
	}
	targetRole, err := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
	if err != nil {
		return fmt.Errorf(msgCentralized11A0BF2A98ABC429)
	}
	if targetRole != groupRoleAdmin && targetRole != groupRoleBotOwner {
		return fmt.Errorf(msgCentralizedE841D5BC00238143)
	}
	return nil
}

func (h *Handler) showUserPanelTelegramAdmin(c tele.Context, target Member) error {
	if err := h.authorizeUserPanelTelegramAdmin(c, target); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	member, err := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
	if err != nil || member == nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized83BC61671BAF6D1D, ShowAlert: true})
	}
	if member.Role == tele.Creator {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF9BAE335B9991650, ShowAlert: true})
	}
	isAdmin := member.Role == tele.Administrator
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(userPanelTelegramAdminRights)+4)
	for _, right := range userPanelTelegramAdminRights {
		enabled := isAdmin && right.Get(member.Rights)
		label := "❌ : " + right.Label
		style := tele.ButtonStyleDanger
		if enabled {
			label = "✅ : " + right.Label
			style = tele.ButtonStyleSuccess
		}
		btn := m.Data(label, "up:adminright:"+strconv.FormatInt(target.TelegramID, 10)+":"+right.Key)
		btn.Style = style
		rows = append(rows, m.Row(btn))
	}
	anonymous := msgCentralizedA376A4063CE3669D
	if isAdmin && member.Anonymous {
		anonymous = msgCentralizedFE97508E430BBA99
	}
	status := m.Data(anonymous, "up:noop:"+strconv.FormatInt(target.TelegramID, 10))
	status.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(status))
	adminStatus := msgCentralized435B412C3187A6F5
	if isAdmin {
		adminStatus = msgCentralized4196B7DC38738632
	}
	adminBtn := m.Data(adminStatus, "up:noop:"+strconv.FormatInt(target.TelegramID, 10))
	adminBtn.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(adminBtn))
	promote := m.Data(msgCentralized4027C1CC27B912E6, "up:adminpromote:"+strconv.FormatInt(target.TelegramID, 10))
	promote.Style = tele.ButtonStyleSuccess
	demote := m.Data(msgCentralized7EF4591F2C838799, "up:admindemote:"+strconv.FormatInt(target.TelegramID, 10))
	demote.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(promote, demote))
	back := m.Data(msgCentralized4407DE32C051F2AD, "up:back:"+strconv.FormatInt(target.TelegramID, 10))
	back.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	body := h.userPanelTargetIdentity(c, target, false) + msgCentralized1FABB6A9630DCC4C
	return c.Edit(body, &tele.SendOptions{ReplyMarkup: m})
}

func (h *Handler) toggleUserPanelTelegramAdminRight(c tele.Context, target Member, key string) error {
	right, ok := findUserPanelTelegramAdminRight(key)
	if !ok {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized30017F9169F8D353, ShowAlert: true})
	}
	if err := h.authorizeUserPanelTelegramAdmin(c, target); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	member, err := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
	if err != nil || member == nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized6BFE49B19AB4A799, ShowAlert: true})
	}
	if member.Role == tele.Creator {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized23C665BC10D7B193, ShowAlert: true})
	}
	if member.Role != tele.Administrator {
		member.Rights = tele.NoRights()
	}
	right.Set(&member.Rights, !right.Get(member.Rights))
	if err := h.bot.Promote(c.Chat(), member); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized85A6E04A893152DB, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedEF2CFF7F7E4E9A43, ShowAlert: true}); err != nil {
		return err
	}
	return h.showUserPanelTelegramAdmin(c, target)
}

func (h *Handler) promoteUserPanelTelegramAdmin(c tele.Context, target Member) error {
	if err := h.authorizeUserPanelTelegramAdmin(c, target); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	member, err := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
	if err != nil || member == nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA9D70C902AD25B56, ShowAlert: true})
	}
	if member.Role == tele.Creator {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedCF226FEEDA5D25DE, ShowAlert: true})
	}
	member.Rights = tele.NoRights()
	for _, right := range userPanelTelegramAdminRights {
		right.Set(&member.Rights, true)
	}
	if err := h.bot.Promote(c.Chat(), member); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4E659EBE2A8B49AE + err.Error(), ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedCF2750A8ADC135B6, ShowAlert: true}); err != nil {
		return err
	}
	return h.showUserPanelTelegramAdmin(c, target)
}

func (h *Handler) demoteUserPanelTelegramAdmin(c tele.Context, target Member) error {
	if err := h.authorizeUserPanelTelegramAdmin(c, target); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	member, err := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
	if err != nil || member == nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA9D70C902AD25B56, ShowAlert: true})
	}
	if member.Role == tele.Creator {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5EFBE15B791064A2, ShowAlert: true})
	}
	if member.Role != tele.Administrator {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized410A19CC991676A8, ShowAlert: true})
	}
	member.Rights = tele.NoRights()
	if err := h.bot.Promote(c.Chat(), member); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized01A538EDC327ACF9 + err.Error(), ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized8768A70E0EB6C997, ShowAlert: true}); err != nil {
		return err
	}
	return h.showUserPanelTelegramAdmin(c, target)
}
