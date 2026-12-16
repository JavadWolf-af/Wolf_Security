package main

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"html"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	tele "gopkg.in/telebot.v4"
)

type ownerActionFlow struct {
	GroupID      int64
	Action       string
	Step         string
	PreviousStep string
	Section      string
	Target       Member
}

func (h *Handler) setOwnerAction(userID int64, flow ownerActionFlow) {
	h.ownerActionMu.Lock()
	defer h.ownerActionMu.Unlock()
	h.ownerActions[userID] = flow
}

func (h *Handler) ownerActionFor(userID int64) (ownerActionFlow, bool) {
	h.ownerActionMu.Lock()
	defer h.ownerActionMu.Unlock()
	flow, ok := h.ownerActions[userID]
	return flow, ok
}

func (h *Handler) clearOwnerAction(userID int64) {
	h.ownerActionMu.Lock()
	delete(h.ownerActions, userID)
	h.ownerActionMu.Unlock()
}

func isGroupChat(chat *tele.Chat) bool {
	return chat != nil && (chat.Type == tele.ChatGroup || chat.Type == tele.ChatSuperGroup)
}

func (h *Handler) handleEditedGroupMessage(c tele.Context) error {
	if blocked, err := h.handleGroupIdentityVerification(c); blocked || err != nil { return err }
	// Telegram delivers edits through OnEdited, not OnText/OnMedia.
	// Enforce the edit-specific lock before caching the sender.
	if blocked, err := h.enforceGroupContentLock(c); blocked || err != nil {
		return err
	}
	return h.cacheGroupSender(c)
}

func (h *Handler) cacheGroupSender(c tele.Context) error {
	if blocked, err := h.handleGroupIdentityVerification(c); blocked || err != nil { return err }
	if blocked, err := h.enforceForceAdd(c, true); blocked || err != nil { return err }
	if blocked, err := h.enforceGroupContentLock(c); blocked || err != nil {
		return err
	}
	if !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, registrationErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if registrationErr != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		// An unregistered group is cached only after the creator has explicitly
		// initialized it through a command/help/identity check.
		return nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Warn("cache group message sender", "group_id", c.Chat().ID, "error", err)
		return nil
	}
	u := c.Sender()
	return NewModerationRepository(db).UpsertMember(ctx, Member{
		TelegramID: u.ID,
		Username:   u.Username,
		Name:       strings.TrimSpace(u.FirstName + " " + u.LastName),
	})
}

func (h *Handler) handleGroupMembershipEvent(c tele.Context) error {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := h.owners.FindByGroupChatID(ctx, c.Chat().ID); err != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		return nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Warn("open group database for membership event", "group_id", c.Chat().ID, "error", err)
		return nil
	}
	repo := NewModerationRepository(db)
	if msg.UserLeft != nil && !msg.UserLeft.IsBot {
		if ensureErr := ensureIdentityGroupTables(ctx, db); ensureErr == nil {
			var promptID int64
			_ = db.QueryRowContext(ctx, `SELECT prompt_message_id FROM identity_verification_sessions WHERE user_id=?`, msg.UserLeft.ID).Scan(&promptID)
			_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, msg.UserLeft.ID)
			_, _ = db.ExecContext(ctx, `DELETE FROM identity_verified_members WHERE user_id=?`, msg.UserLeft.ID)
			if promptID > 0 { _ = h.bot.Delete(&tele.Message{ID:int(promptID), Chat:c.Chat()}) }
		}
	}
	cache := func(u *tele.User) {
		if u == nil || u.IsBot {
			return
		}
		if err := repo.UpsertMember(ctx, Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}); err != nil {
			h.log.Warn("cache group membership event", "group_id", c.Chat().ID, "user_id", u.ID, "error", err)
		}
	}
	cache(msg.Sender)
	seen := make(map[int64]struct{})
	joined := make([]*tele.User, 0, len(msg.UsersJoined)+1)
	addJoined := func(u *tele.User) {
		if u == nil || u.IsBot {
			return
		}
		if _, ok := seen[u.ID]; ok {
			return
		}
		seen[u.ID] = struct{}{}
		joined = append(joined, u)
	}
	addJoined(msg.UserJoined)
	for i := range msg.UsersJoined {
		addJoined(&msg.UsersJoined[i])
	}
	for _, u := range joined { cache(u) }
	if msg.UserLeft != nil { cache(msg.UserLeft) }
	return nil
}

func (h *Handler) handleBotGroupAdminUpdate(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || !isGroupChat(update.Chat) ||
		update.NewChatMember == nil || update.NewChatMember.User == nil || h.bot.Me == nil {
		return nil
	}
	if update.NewChatMember.User.ID != h.bot.Me.ID {
		return nil
	}
	newRole := update.NewChatMember.Role
	if newRole != tele.Administrator && newRole != tele.Creator {
		return nil
	}
	oldRole := tele.Left
	if update.OldChatMember != nil {
		oldRole = update.OldChatMember.Role
	}
	if oldRole == tele.Administrator || oldRole == tele.Creator {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := h.groups.Provision(ctx, update.Chat.ID); err != nil {
		h.log.Error("provision group after bot promotion", "group_id", update.Chat.ID, "error", err)
		return nil
	}
	h.log.Info("group storage provisioned after bot became administrator", "group_id", update.Chat.ID)
	return nil
}

var errPrivateInviteNeedsChatID = errors.New("private invite links cannot be resolved to a chat ID by the Telegram Bot API")

type groupReference struct {
	ChatID        int64
	Username      string
	InviteURL     string
	PrivateInvite bool
}

func parseGroupReference(input string) (groupReference, error) {
	input = strings.TrimSpace(strings.Trim(input, "<>"))
	input = strings.TrimRight(input, ".,;!?)]}»")
	if input == "" {
		return groupReference{}, fmt.Errorf("empty group reference")
	}

	if id, err := strconv.ParseInt(input, 10, 64); err == nil {
		if id >= 0 {
			return groupReference{}, fmt.Errorf("group chat ID must be negative")
		}
		return groupReference{ChatID: id}, nil
	}

	if strings.HasPrefix(input, "@") {
		username := strings.TrimPrefix(input, "@")
		if !validGroupUsername(username) {
			return groupReference{}, fmt.Errorf("invalid public group username")
		}
		return groupReference{Username: "@" + username}, nil
	}

	// Also accept Telegram's tg://join?invite=... form.
	if strings.HasPrefix(strings.ToLower(input), "tg://") {
		u, err := url.Parse(input)
		if err != nil {
			return groupReference{}, fmt.Errorf("invalid Telegram URL: %w", err)
		}
		if strings.EqualFold(u.Host, "join") {
			invite := strings.TrimSpace(u.Query().Get("invite"))
			if invite == "" {
				return groupReference{}, fmt.Errorf("missing private invite hash")
			}
			return groupReference{PrivateInvite: true, InviteURL: "https://t.me/+" + invite}, nil
		}
		return groupReference{}, fmt.Errorf("unsupported Telegram URL")
	}

	candidate := input
	if !strings.Contains(candidate, "://") {
		candidate = "https://" + strings.TrimPrefix(candidate, "//")
	}
	u, err := url.Parse(candidate)
	if err != nil {
		return groupReference{}, fmt.Errorf("invalid group link: %w", err)
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "t.me", "www.t.me", "telegram.me", "www.telegram.me":
		// supported Telegram link host
	default:
		// A plain username without @ is also accepted for convenience.
		if !strings.Contains(input, "/") && validGroupUsername(input) {
			return groupReference{Username: "@" + input}, nil
		}
		return groupReference{}, fmt.Errorf("only t.me or telegram.me links are supported")
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return groupReference{}, fmt.Errorf("Telegram link does not contain a group")
	}

	first := parts[0]
	if strings.HasPrefix(first, "+") {
		if len(strings.TrimPrefix(first, "+")) == 0 {
			return groupReference{}, fmt.Errorf("missing private invite hash")
		}
		return groupReference{PrivateInvite: true, InviteURL: "https://t.me/" + first}, nil
	}
	if strings.EqualFold(first, "joinchat") {
		if len(parts) < 2 || parts[1] == "" {
			return groupReference{}, fmt.Errorf("missing private invite hash")
		}
		return groupReference{PrivateInvite: true, InviteURL: "https://t.me/joinchat/" + parts[1]}, nil
	}

	// Telegram private message links have the form t.me/c/<internal-chat-id>/<message-id>.
	// Their Bot API chat ID is the same decimal ID prefixed by -100.
	if strings.EqualFold(first, "c") {
		if len(parts) < 2 || parts[1] == "" {
			return groupReference{}, fmt.Errorf("missing private chat ID in message link")
		}
		if _, err := strconv.ParseUint(parts[1], 10, 64); err != nil {
			return groupReference{}, fmt.Errorf("invalid private chat ID in message link")
		}
		id, err := strconv.ParseInt("-100"+parts[1], 10, 64)
		if err != nil {
			return groupReference{}, fmt.Errorf("private chat ID is out of range")
		}
		return groupReference{ChatID: id}, nil
	}

	// Public preview links may add /s/ before the public username.
	if strings.EqualFold(first, "s") {
		if len(parts) < 2 {
			return groupReference{}, fmt.Errorf("missing public username in Telegram link")
		}
		first = parts[1]
	}
	if !validGroupUsername(first) {
		return groupReference{}, fmt.Errorf("invalid public group username")
	}
	return groupReference{Username: "@" + first}, nil
}

func validGroupUsername(value string) bool {
	if len(value) < 5 || len(value) > 32 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit && c != '_' {
			return false
		}
	}
	return true
}

func (h *Handler) resolveKnownGroupUsername(
	ctx context.Context,
	repo *ModerationRepository,
	groupID int64,
	username string,
) (Member, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username == "" {
		return Member{}, ErrMemberNotFound
	}

	if member, err := repo.FindMemberByUsername(ctx, username); err == nil {
		return member, nil
	}

	if admins, err := h.bot.AdminsOf(&tele.Chat{ID: groupID}); err == nil {
		for _, admin := range admins {
			if admin.User == nil || !strings.EqualFold(admin.User.Username, username) {
				continue
			}

			user := admin.User
			member := Member{
				TelegramID: user.ID,
				Username:   user.Username,
				Name:       strings.TrimSpace(user.FirstName + " " + user.LastName),
			}
			_ = repo.UpsertMember(ctx, member)
			return member, nil
		}
	}

	if h.owners != nil {
		if user, err := h.owners.FindBotUserByUsername(ctx, username); err == nil {
			member := Member{
				TelegramID: user.TelegramID,
				Username:   user.Username,
				Name:       strings.TrimSpace(user.FirstName + " " + user.LastName),
			}
			_ = repo.UpsertMember(ctx, member)
			return member, nil
		}
	}

	return Member{}, ErrMemberNotFound
}

func (h *Handler) handleGroupText(c tele.Context) error {
	msg := c.Message()
	if msg == nil || c.Chat() == nil || c.Sender() == nil || c.Sender().IsBot {
		return nil
	}
	if blocked, err := h.enforceForceAdd(c, false); blocked || err != nil {
		return err
	}
	if flow, ok := h.ownerActionFor(c.Sender().ID); ok && flow.GroupID == c.Chat().ID {
		switch flow.Action {
		case "filter_words":
			return h.handleFilterWordInput(c, flow, msg.Text)
		case "filter_remove":
			return h.handleFilterWordRemoveInput(c, flow, msg.Text)
		case "exempt_members":
			return h.handleExemptMemberInput(c, flow, msg.Text)
		case "group_mandatory_destination", "group_mandatory_text":
			return h.handleGroupMandatoryInput(c, flow, msg.Text)
		}
	}
	if strings.TrimSpace(msg.Text) == "پنل" || strings.TrimSpace(msg.Text) == "/panel" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return h.replyGroup(c, "⚠️ این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید.")
		}
		return c.Send(panelWidthText("• لطفاً بخش مورد نظر را انتخاب کنید:"), &tele.SendOptions{ReplyMarkup: groupPanelInline()})
	}
	blocked, err := h.enforceGroupContentLock(c)
	if blocked || err != nil {
		return err
	}
	return nil
}

func isSuperOwnerID(actorID, superOwnerID int64) bool {
	return actorID > 0 && superOwnerID > 0 && actorID == superOwnerID
}

func mergeUniqueGroupIDs(groups ...[]int64) []int64 {
	seen := make(map[int64]struct{})
	result := make([]int64, 0)
	for _, ids := range groups {
		for _, id := range ids {
			if id == 0 {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			result = append(result, id)
		}
	}
	return result
}

func parseGroupModerationCommand(raw string) (string, []string, bool) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return "", nil, false
	}
	joined := strings.Join(fields, " ")
	aliases := []struct {
		text      string
		canonical string
	}{
		{msgOwnerActionGuide10, msgOwnerActionGuide10},
		{msgOwnerActionGuide24, msgOwnerActionGuide24},
		{msgParseGroupModerationCommand01, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand02, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand03, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand04, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand05, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand06, msgOwnerActionGuide62},
		{msgOwnerActionGuide62, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand07, msgOwnerActionGuide62},
		{msgOwnerActionGuide76, msgOwnerActionGuide76},
		{msgParseGroupModerationCommand08, msgOwnerActionGuide76},
		{msgParseGroupModerationCommand09, msgOwnerActionGuide86},
		{msgOwnerActionGuide86, msgOwnerActionGuide86},
		{msgOwnerActionGuide04, msgOwnerActionGuide04},
		{msgOwnerActionGuide08, msgOwnerActionGuide08},
		{msgOwnerActionGuide14, msgOwnerActionGuide14},
		{msgOwnerActionGuide22, msgOwnerActionGuide22},
		{msgHandleGroupText05, msgHandleGroupText05},
		{msgHandleGroupText02, msgHandleGroupText02},
		{msgHandleGroupText01, msgHandleGroupText01},
		{msgOwnerActionGuide54, msgOwnerActionGuide54},
		{msgOwnerActionGuide56, msgOwnerActionGuide56},
		{msgHandleGroupText04, msgHandleGroupText04},
		{msgOwnerActionGuide58, msgOwnerActionGuide58},
		{msgOwnerActionGuide72, msgOwnerActionGuide72},
	}
	for _, item := range aliases {
		if joined == item.text {
			return item.canonical, nil, true
		}
		if strings.HasPrefix(joined, item.text+" ") {
			args := strings.Fields(strings.TrimSpace(strings.TrimPrefix(joined, item.text)))
			return item.canonical, args, true
		}
	}
	return "", nil, false
}

func (h *Handler) groupActorRole(ctx context.Context, repo *ModerationRepository, registered Owner, actorID int64) (string, bool, error) {
	// Super-owner authorization is based only on the configured numeric ID.
	// It does not depend on group-owner registration or Telegram administrator role.
	if isSuperOwnerID(actorID, h.cfg.SuperOwnerID) {
		return "creator", true, nil
	}
	if !registered.Active {
		return "", false, nil
	}
	if actorID == registered.TelegramID {
		return "owner", true, nil
	}
	isAdmin, err := repo.IsAdmin(ctx, actorID)
	if err != nil {
		return "", false, err
	}
	if isAdmin {
		return "admin", true, nil
	}
	return "", false, nil
}

func (h *Handler) parseCommandTarget(ctx context.Context, repo *ModerationRepository, msg *tele.Message, command string, args []string) (Member, int64, string, error) {
	isDurationCommand := command == msgOwnerActionGuide14 || command == msgOwnerActionGuide54 || command == msgOwnerActionGuide56 || command == msgHandleGroupText04 || command == msgOwnerActionGuide58 || command == msgOwnerActionGuide72
	var target Member
	var minutes int64
	var reason string

	// A reply is always the primary target. Do not fall through to argument
	// parsing merely because the command contains no username/ID: that was the
	// source of the misleading "reply or ID" error for reply-based commands.
	if msg != nil && msg.ReplyTo == nil && h != nil && h.log != nil {
		chatID := int64(0)
		if msg.Chat != nil {
			chatID = msg.Chat.ID
		}
		h.log.Warn("moderation command arrived without Telegram reply_to payload", "message_id", msg.ID, "chat_id", chatID, "command", command)
	}
	if msg != nil && msg.ReplyTo != nil {
		if u := msg.ReplyTo.Sender; u != nil && u.ID > 0 {
			target = Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
			if isDurationCommand {
				for _, arg := range args {
					if n, ok := parsePositiveMinutes(arg); ok {
						minutes = n
						break
					}
				}
			}
			if command == msgHandleGroupText05 {
				reason = strings.TrimSpace(strings.Join(args, " "))
			}
			return target, minutes, reason, nil
		}
		// Telegram supplied a reply object but did not include a user sender.
		// This occurs for channel/anonymous senders and truncated reply payloads;
		// never guess a user from the replied-to message ID. Log enough metadata
		// to distinguish this from Telegram omitting reply_to entirely.
		if h != nil && h.log != nil {
			chatID := int64(0)
			if msg.Chat != nil {
				chatID = msg.Chat.ID
			}
			h.log.Warn("moderation reply has no user sender", "message_id", msg.ID, "reply_message_id", msg.ReplyTo.ID, "chat_id", chatID, "command", command)
		}
		return target, 0, "", errors.New(msgParseCommandTarget07)
	}

	work := append([]string(nil), args...)
	if len(work) == 0 {
		return target, 0, "", errors.New(msgParseCommandTarget01)
	}

	// For timed commands without a reply, the supported form is:
	// command <minutes> <target>. With a username, the duration may appear
	// before or after it. With two numeric values, the first is the duration.
	if isDurationCommand && len(work) >= 2 {
		usernameIndex := -1
		for i, token := range work {
			if strings.HasPrefix(token, "@") || (!isNumericToken(token) && validGroupUsername(token)) {
				usernameIndex = i
				break
			}
		}
		if usernameIndex >= 0 {
			for i, token := range work {
				if i == usernameIndex {
					continue
				}
				if n, ok := parsePositiveMinutes(token); ok {
					minutes = n
					work = append(work[:i], work[i+1:]...)
					break
				}
			}
		} else if n, ok := parsePositiveMinutes(work[0]); ok {
			minutes = n
			work = work[1:]
		}
	}

	var targetToken string
	if command == msgHandleGroupText05 {
		// With a reply, every argument is the reason. Without a reply, accept
		// `اخطار <reason> @username` and `اخطار <numeric-id> <reason>`.
		if len(work) == 0 {
			return target, 0, "", errors.New(msgParseCommandTarget02)
		}
		targetIndex := -1
		for i, token := range work {
			if strings.HasPrefix(token, "@") {
				targetIndex = i
				break
			}
		}
		if targetIndex < 0 {
			for i, token := range work {
				if isNumericToken(token) {
					targetIndex = i
					break
				}
			}
		}
		if targetIndex < 0 && len(work) == 1 && validGroupUsername(work[0]) {
			targetIndex = 0
		}
		if targetIndex < 0 {
			return target, 0, "", errors.New(msgParseCommandTarget03)
		}
		targetToken = work[targetIndex]
		reasonParts := append([]string(nil), work[:targetIndex]...)
		reasonParts = append(reasonParts, work[targetIndex+1:]...)
		reason = strings.TrimSpace(strings.Join(reasonParts, " "))
	} else {
		if len(work) == 0 {
			return target, minutes, "", errors.New(msgParseCommandTarget04)
		}
		targetToken = strings.TrimSpace(work[len(work)-1])
	}

	if strings.HasPrefix(targetToken, "@") || validGroupUsername(targetToken) && !isNumericToken(targetToken) {
		username := strings.TrimPrefix(targetToken, "@")
		m, err := repo.FindMemberByUsername(ctx, username)
		if err != nil {
			known, lookupErr := h.owners.FindBotUserByUsername(ctx, username)
			if lookupErr != nil {
				return target, 0, "", errors.New(msgParseCommandTarget05)
			}
			m = Member{TelegramID: known.TelegramID, Username: known.Username, Name: strings.TrimSpace(known.FirstName + " " + known.LastName)}
			_ = repo.UpsertMember(ctx, m)
		}
		target = m
	} else {
		id, ok := parsePositiveMinutes(targetToken)
		if !ok {
			return target, 0, "", errors.New(msgParseCommandTarget06)
		}
		target = Member{TelegramID: id}
		if m, lookupErr := repo.FindMemberByID(ctx, id); lookupErr == nil {
			target = m
		}
	}
	return target, minutes, reason, nil
}

func normalizeTelegramDigits(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parsePositiveMinutes(value string) (int64, bool) {
	value = strings.TrimSpace(normalizeTelegramDigits(value))
	n, err := strconv.ParseInt(value, 10, 64)
	return n, err == nil && n > 0
}

func isNumericToken(value string) bool {
	_, err := strconv.ParseInt(strings.TrimSpace(normalizeTelegramDigits(value)), 10, 64)
	return err == nil
}

func minutesFromNow(minutes int64) (int64, error) {
	now := time.Now().Unix()
	if minutes <= 0 || minutes > (math.MaxInt64-now)/60 {
		return 0, fmt.Errorf("invalid duration")
	}
	return now + minutes*60, nil
}

func (h *Handler) applyBan(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member, minutes int64) (string, error) {
	var until int64
	if minutes > 0 {
		var err error
		until, err = minutesFromNow(minutes)
		if err != nil {
			return "", fmt.Errorf(msgApplyBan01)
		}
	}
	if err := h.ensureTargetCanBeModerated(groupID, target.TelegramID); err != nil {
		return "", err
	}

	// A permanent ban cancels a prior auto-unban. Restore the previous timer
	// if Telegram rejects the permanent ban request.
	var previous *ScheduledAction
	if minutes == 0 {
		var err error
		previous, err = repo.FindSchedule(ctx, "unban", target.TelegramID)
		if err != nil {
			return "", fmt.Errorf(msgApplyBan02, err)
		}
		if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
			return "", fmt.Errorf(msgApplyBan03, err)
		}
	}

	if err := h.bot.Ban(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever()}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf(msgApplyBan04, err)
	}
	if minutes > 0 {
		if err := repo.Schedule(ctx, "unban", target.TelegramID, actorID, until); err != nil {
			_ = h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true)
			return "", fmt.Errorf(msgApplyBan05, err)
		}
		h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "ban")
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_ban", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return messageTemporaryBan(memberDisplay(target), minutes, formatJalaliDateTime(until)), nil
	}

	h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "ban")
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "permanent_ban", TargetID: target.TelegramID, Username: target.Username, Details: "permanent"})
	return messageUserBanned(memberDisplay(target)), nil
}

func (h *Handler) applyMute(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member, minutes int64) (string, error) {
	var until int64
	if minutes > 0 {
		var err error
		until, err = minutesFromNow(minutes)
		if err != nil {
			return "", fmt.Errorf(msgApplyMute01)
		}
	}
	if err := h.ensureTargetCanBeModerated(groupID, target.TelegramID); err != nil {
		return "", err
	}

	// Keep the first pre-mute permissions. Repeated mute commands must never
	// replace the original snapshot with the already-restricted permissions.
	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyMute02, err)
	}
	createdSnapshot := false
	if snapshot == nil {
		member, memberErr := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID})
		if memberErr != nil {
			return "", fmt.Errorf(msgApplyMute03, memberErr)
		}
		original, captureErr := h.captureMuteSnapshotForMember(ctx, groupID, repo, member)
		if captureErr != nil {
			return "", captureErr
		}
		if err := repo.SaveMutePermissionSnapshot(ctx, target.TelegramID, original); err != nil {
			return "", fmt.Errorf(msgApplyMute04, err)
		}
		createdSnapshot = true
		// Re-read the canonical row in case two moderation commands raced.
		snapshot, err = repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
		if err != nil || snapshot == nil {
			if err == nil {
				err = fmt.Errorf("snapshot was not available after saving")
			}
			return "", fmt.Errorf(msgApplyMute05, err)
		}
	}

	var previous *ScheduledAction
	if minutes == 0 {
		previous, err = repo.FindSchedule(ctx, "unmute", target.TelegramID)
		if err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf(msgApplyMute06, err)
		}
		if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf(msgApplyMute07, err)
		}
	}

	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{
		User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever(), Rights: mutedMemberRights(),
	}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		if createdSnapshot {
			_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
		}
		return "", fmt.Errorf(msgApplyMute08, err)
	}
	if minutes > 0 {
		if err := repo.Schedule(ctx, "unmute", target.TelegramID, actorID, until); err != nil {
			// If the timer cannot be persisted, immediately restore the exact
			// pre-mute rights instead of falling back to tele.NoRestrictions().
			restoreErr := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{
				User: &tele.User{ID: target.TelegramID}, Rights: rightsFromMuteSnapshot(*snapshot),
			})
			if restoreErr == nil {
				_ = repo.CancelSchedule(ctx, "unmute", target.TelegramID)
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
				return "", fmt.Errorf(msgApplyMute09, err)
			}
			return "", fmt.Errorf(msgApplyMute10, err, restoreErr)
		}
		h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "mute")
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_mute", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return messageTemporaryMute(memberDisplay(target), minutes, formatJalaliDateTime(until)), nil
	}

	h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "mute")
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "permanent_mute", TargetID: target.TelegramID, Username: target.Username, Details: "permanent"})
	return messageUserMuted(memberDisplay(target)), nil
}

func (h *Handler) applyUnban(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member) (string, error) {
	previous, err := repo.FindSchedule(ctx, "unban", target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyUnban01, err)
	}
	if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
		return "", fmt.Errorf(msgApplyUnban02, err)
	}
	if err := h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf(msgApplyUnban03, err)
	}
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "unban", TargetID: target.TelegramID, Username: target.Username, Details: "manual unban"})
	return messageUserUnbanned(memberDisplay(target)), nil
}

func (h *Handler) applyUnmute(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member) (string, error) {
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID})
	if err != nil {
		return "", errors.New(msgTargetMembershipUnknown)
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return "", errors.New(msgTargetNotInGroup)
	}
	if member.Role == tele.Creator || member.Role == tele.Administrator {
		return "", errors.New(msgApplyUnmute01)
	}

	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyUnmute02, err)
	}
	if snapshot == nil {
		// Never guess from current group defaults: they may have changed since
		// the mute, and doing so could grant or remove permissions incorrectly.
		return "", errors.New(msgApplyUnmute03)
	}
	restoreRights := rightsFromMuteSnapshot(*snapshot)

	previous, err := repo.FindSchedule(ctx, "unmute", target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyUnmute04, err)
	}
	if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
		return "", fmt.Errorf(msgApplyUnmute05, err)
	}
	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, Rights: restoreRights}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf(msgApplyUnmute06, err)
	}
	if err := repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID); err != nil {
		return "", fmt.Errorf(msgApplyUnmute07, err)
	}
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "unmute", TargetID: target.TelegramID, Username: target.Username, Details: "restored saved pre-mute permissions"})
	return messageUserUnmuted(memberDisplay(target)), nil
}

func (h *Handler) ensureTargetCanBeModerated(groupID, targetID int64) error {
	if targetID <= 0 {
		return errors.New(msgEnsureTargetCanBeModerated01)
	}
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: targetID})
	if err != nil {
		return errors.New(msgTargetMembershipUnknown)
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return errors.New(msgTargetNotInGroup)
	}
	if member.Role == tele.Creator || member.Role == tele.Administrator {
		return errors.New(msgEnsureTargetCanBeModerated02)
	}
	return nil
}

func (h *Handler) ensureTargetIsGroupMember(groupID, targetID int64) error {
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: targetID})
	if err != nil {
		return errors.New(msgTargetMembershipUnknown)
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return errors.New(msgTargetNotInGroup)
	}
	return nil
}

func (h *Handler) logGroupAction(ctx context.Context, repo *ModerationRepository, actorID int64, role, action string, target Member, details string) {
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: action, TargetID: target.TelegramID, Username: target.Username, Details: details})
}

func (h *Handler) replyGroup(c tele.Context, message string) error {
	message = ensureRTL(message)
	sent, err := h.bot.Send(c.Chat(), message, &tele.SendOptions{ReplyTo: c.Message(), ParseMode: tele.ModeHTML})
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
	return nil
}

// ensureRTL adds Unicode's right-to-left mark. Telegram does not expose a
// text-align option for messages, so this is the reliable direction hint.
func ensureRTL(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	if strings.HasPrefix(value, "\u200f") {
		return value
	}
	return "\u200f" + value
}

func (h *Handler) scheduleGroupMessageDeletion(message *tele.Message, delay time.Duration) {
	if h == nil || h.bot == nil || message == nil || delay <= 0 {
		return
	}
	time.AfterFunc(delay, func() {
		if err := h.bot.Delete(message); err != nil && h.log != nil {
			h.log.Warn("auto-delete group message failed",
				"group_id", message.Chat.ID, "message_id", message.ID, "error", err)
		}
	})
}

func formatModerationMembers(title string, members []Member) string {
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(title) + "</b>")
	if len(members) == 0 {
		b.WriteString(msgFormatModerationMembers01)
		return b.String()
	}
	for i, m := range members {
		fmt.Fprintf(&b, "\n\n%d. %s\n🆔 <code>%d</code>", i+1, html.EscapeString(memberDisplay(m)), m.TelegramID)
		if m.Username != "" {
			fmt.Fprintf(&b, "\n🔗 @%s", html.EscapeString(m.Username))
		}
		if m.ExpiresAtUnix != nil {
			fmt.Fprintf(&b, msgFormatModerationMembers02, formatJalaliDateTime(*m.ExpiresAtUnix))
		} else if strings.Contains(title, msgFormatModerationMembers03) {
			b.WriteString(msgFormatModerationMembers04)
		}
	}
	return b.String()
}

func memberDisplay(m Member) string {
	if strings.TrimSpace(m.Name) != "" {
		return strings.TrimSpace(m.Name)
	}
	if m.Username != "" {
		return "@" + strings.TrimPrefix(m.Username, "@")
	}
	return fmt.Sprintf(msgMemberDisplay01, m.TelegramID)
}

func (r *ModerationRepository) groupSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := r.db.QueryRowContext(ctx, `SELECT setting_value FROM group_settings WHERE setting_key = ?`, key).Scan(&value)
	return value, err
}

func (r *ModerationRepository) setGroupSetting(ctx context.Context, key, value string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_settings (setting_key, setting_value) VALUES (?, ?) ON DUPLICATE KEY UPDATE setting_value = VALUES(setting_value)`, key, value)
	return err
}

func groupGreetingEnabled(ctx context.Context, repo *ModerationRepository, key string) (bool, error) {
	value, err := repo.groupSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !strings.EqualFold(strings.TrimSpace(value), "off"), nil
}

func (h *Handler) verifyGroupBotRights(groupID int64) error {
	me := h.bot.Me
	if me == nil {
		return fmt.Errorf("bot identity is unavailable")
	}
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, me)
	if err != nil {
		return err
	}
	if member.Role != tele.Administrator && member.Role != tele.Creator {
		return fmt.Errorf("bot is not an administrator")
	}
	if !member.Rights.CanDeleteMessages || !member.Rights.CanRestrictMembers {
		return fmt.Errorf("missing can_delete_messages or can_restrict_members")
	}
	return nil
}

func (h *Handler) registerPrivateGroupFromGroup(c tele.Context) error {
	if c.Chat() == nil || (c.Chat().Type != tele.ChatGroup && c.Chat().Type != tele.ChatSuperGroup) || c.Sender() == nil {
		return c.Send(msgRegisterPrivateGroupFromGroup01)
	}
	flow, ok := h.creatorFlowFor(h.cfg.SuperOwnerID)
	if !ok || flow.Step != flowOwnerAwaitPrivateGroup {
		return c.Send(msgRegisterPrivateGroupFromGroup02)
	}
	ownerID, err := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
	if err != nil || ownerID <= 0 {
		return c.Send(msgRegisterPrivateGroupFromGroup03)
	}
	if c.Sender().ID != ownerID {
		return c.Send(msgRegisterPrivateGroupFromGroup04)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := h.saveOwnerForChat(ctx, flow.Values, c.Chat()); err != nil {
		return h.ownerRegistrationError(c, c.Chat().ID, err)
	}
	h.clearCreatorFlow(h.cfg.SuperOwnerID)
	return c.Send(fmt.Sprintf(msgRegisterPrivateGroupFromGroup05, html.EscapeString(c.Chat().Title), c.Chat().ID, ownerID), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

// handleGroupServiceMessage processes Telegram service messages through the
// same group-lock enforcement and sender-cache path as other group messages.
// This handler is registered for service-message updates by panels.go.
func (h *Handler) handleGroupServiceMessage(c tele.Context) error {
	return h.cacheGroupSender(c)
}
