package app

import (
	"context"
	"database/sql"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"strconv"
	"strings"
	"time"
)

// Source: force_add.go
const (
	forceAddEnabledKey       = "force_add_enabled"
	forceAddModeKey          = "force_add_mode"
	forceAddRequiredKey      = "force_add_required"
	forceAddDeleteMinutesKey = "force_add_delete_minutes"
	forceAddSeededKey        = "force_add_seeded"
	forceAddDefaultRequired  = 3
)

type forceAddRoleCacheEntry struct {
	isAdmin   bool
	checkedAt time.Time
}

const forceAddInfo = msgCentralized62BFB46CEFBFA533

func ensureForceAddTables(ctx context.Context, db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS force_add_credits (
			invited_user_id BIGINT NOT NULL PRIMARY KEY,
			inviter_user_id BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_force_add_inviter (inviter_user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS force_add_unlocks (
			inviter_user_id BIGINT NOT NULL PRIMARY KEY,
			unlocked_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, query := range queries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("create force-add table: %w", err)
		}
	}
	return nil
}

// seedForceAddExistingMembers runs only once when the feature is first enabled.
// Existing members are marked as already known so leaving and rejoining cannot
// generate a new invitation credit.
func seedForceAddExistingMembers(ctx context.Context, repo *ModerationRepository, db *sql.DB) error {
	if advancedSettingOn(ctx, repo, forceAddSeededKey) {
		return nil
	}
	if _, err := db.ExecContext(ctx, `INSERT IGNORE INTO force_add_credits (invited_user_id, inviter_user_id)
		SELECT telegram_id, 0 FROM members`); err != nil {
		return fmt.Errorf("seed existing group members: %w", err)
	}
	return repo.setGroupSetting(ctx, forceAddSeededKey, "on")
}

func forceAddDeleteMinutes(ctx context.Context, repo *ModerationRepository) int {
	value, err := strconv.Atoi(advancedSetting(ctx, repo, forceAddDeleteMinutesKey, "1"))
	if err != nil || value < 1 {
		return 1
	}
	if value > 1440 {
		return 1440
	}
	return value
}

func forceAddRequired(ctx context.Context, repo *ModerationRepository) int {
	value, err := strconv.Atoi(advancedSetting(ctx, repo, forceAddRequiredKey, strconv.Itoa(forceAddDefaultRequired)))
	if err != nil || value < 1 {
		return forceAddDefaultRequired
	}
	if value > 50 {
		return 50
	}
	return value
}

func (h *Handler) showForceAdd(c tele.Context) error {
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
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) {
		return c.Edit(panelWidthText(forceAddInfo), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: forceAddIntroMarkup()})
	}
	body := fmt.Sprintf(msgCentralized50D12BB3A4DD34E8, msgCentralized4060FA0138573711, forceAddRequired(ctx, repo))
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: forceAddMarkup(ctx, repo)})
}

func forceAddIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data(msgCentralized621B4A086B7593D1, "ga:forceadd:toggle", "")
	toggle.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:forceadd:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func forceAddMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	active := advancedSettingOn(ctx, repo, forceAddEnabledKey)
	label, style := msgCentralized621B4A086B7593D1, tele.ButtonStylePrimary
	if active {
		label, style = msgCentralized620A48086B671D38, tele.ButtonStyleSuccess
	}
	toggle := m.Data(label, "ga:forceadd:toggle", "")
	toggle.Style = style

	count := forceAddRequired(ctx, repo)
	countLabel := m.Data(fmt.Sprintf(msgCentralized909AEA310BDC4F6E, count), "ga:forceadd:noop", "")
	countLabel.Style = tele.ButtonStylePrimary
	countMinus := m.Data("➖", "ga:forceadd:count:-1", "")
	countPlus := m.Data("➕", "ga:forceadd:count:1", "")

	mode := advancedSetting(ctx, repo, forceAddModeKey, "all")
	modeLabel := msgCentralizedE92243EF1449C281
	if mode == "media" {
		modeLabel = msgCentralized3DFB1AD0B0931584
	}
	modeButton := m.Data("🔄 "+modeLabel, "ga:forceadd:mode", "")
	modeButton.Style = tele.ButtonStylePrimary

	deleteMinutes := forceAddDeleteMinutes(ctx, repo)
	deleteLabel := m.Data(msgCentralizedA1D54571B9A99D43, "ga:forceadd:delete-time:noop", "")
	deleteLabel.Style = tele.ButtonStylePrimary
	deletePlus := m.Data("➕", "ga:forceadd:delete-time:1", "")
	deleteValue := m.Data(persianDigits(strconv.Itoa(deleteMinutes))+msgCentralizedB25DB010CB940421, "ga:forceadd:delete-time:noop", "")
	deleteMinus := m.Data("➖", "ga:forceadd:delete-time:-1", "")

	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:forceadd:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(
		m.Row(toggle),
		m.Row(countLabel),
		m.Row(countMinus, countPlus),
		m.Row(modeButton),
		m.Row(deleteLabel),
		m.Row(deletePlus, deleteValue, deleteMinus),
		m.Row(back),
	)
	return m
}

func (h *Handler) toggleForceAdd(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	active := advancedSettingOn(ctx, repo, forceAddEnabledKey)
	next := "on"
	notice := msgCentralized02AA1421D3DC5FB3
	if active {
		next, notice = "off", msgCentralizedAC1D379A82249BDE
	} else {
		if h.bot.Me == nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC3520B2230D808F7, ShowAlert: true})
		}
		botMember, memberErr := h.bot.ChatMemberOf(c.Chat(), h.bot.Me)
		if memberErr != nil || botMember == nil || (botMember.Role != tele.Administrator && botMember.Role != tele.Creator) ||
			!botMember.Rights.CanDeleteMessages || !botMember.Rights.CanInviteUsers {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD5140CD2F79CE002, ShowAlert: true})
		}
		if err := ensureForceAddTables(ctx, db); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE2F4AF05D35EE7A4})
		}
		if err := seedForceAddExistingMembers(ctx, repo, db); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB095E4A5AD631B6E})
		}
	}
	if err := repo.setGroupSetting(ctx, forceAddEnabledKey, next); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: notice}); err != nil {
		return err
	}
	return h.showForceAdd(c)
}

func (h *Handler) toggleForceAddMode(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	next := "media"
	alert := msgCentralizedBBE205246F3082D4
	if advancedSetting(ctx, repo, forceAddModeKey, "all") == "media" {
		next = "all"
		alert = msgCentralized115BF0645594EED9
	}
	if err := repo.setGroupSetting(ctx, forceAddModeKey, next); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized058FA29033384C67})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
		return err
	}
	return h.showForceAdd(c)
}

func (h *Handler) adjustForceAddRequired(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	value := forceAddRequired(ctx, repo) + delta
	if value < 1 {
		value = 1
	}
	if value > 50 {
		value = 50
	}
	if err := repo.setGroupSetting(ctx, forceAddRequiredKey, strconv.Itoa(value)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized47566CB0BCE9175F})
	}
	return h.showForceAdd(c)
}

func forceAddIsMedia(msg *tele.Message) bool {
	if msg == nil {
		return false
	}
	return msg.Photo != nil || msg.Video != nil || msg.Animation != nil ||
		msg.Sticker != nil || msg.Audio != nil || msg.Voice != nil ||
		msg.VideoNote != nil || msg.Document != nil || msg.LivePhoto != nil || len(msg.PaidMedia.PaidMedia) > 0
}

func (h *Handler) forceAddExempt(ctx context.Context, db *sql.DB, groupID int64, user *tele.User) bool {
	if user == nil || user.IsBot || user.ID == h.cfg.SuperOwnerID {
		return true
	}
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.TelegramID == user.ID {
		return true
	}
	repo := NewModerationRepository(db)
	if exempt, err := repo.IsExempt(ctx, user.ID); err == nil && exempt {
		return true
	}
	if botOwner, err := repo.IsBotOwner(ctx, user.ID); err == nil && botOwner {
		return true
	}
	if allowed, err := repo.IsAdmin(ctx, user.ID); err == nil && allowed {
		return true
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix > ?)", user.ID, time.Now().Unix()).Scan(&count); err == nil && count > 0 {
		return true
	}

	// Telegram administrator status alone does not grant a Wolf Security exemption.
	return false
}

func (h *Handler) forceAddInviteLink(ctx context.Context, repo *ModerationRepository, groupID, inviterID int64) (string, error) {
	key := "force_add_invite_" + strconv.FormatInt(inviterID, 10)
	if link := advancedSetting(ctx, repo, key, ""); link != "" {
		return link, nil
	}
	name := "wsa:" + strconv.FormatInt(inviterID, 10)
	created, err := h.bot.CreateInviteLink(&tele.Chat{ID: groupID}, &tele.ChatInviteLink{Name: name})
	if err != nil {
		return "", err
	}
	if created == nil || strings.TrimSpace(created.InviteLink) == "" {
		return "", fmt.Errorf("Telegram returned an empty invite link")
	}
	if err := repo.setGroupSetting(ctx, key, created.InviteLink); err != nil {
		return "", err
	}
	return created.InviteLink, nil
}

func (h *Handler) shouldSendForceAddPrompt(groupID, userID int64) bool {
	key := fmt.Sprintf("%d:%d", groupID, userID)
	h.forceAddPromptMu.Lock()
	defer h.forceAddPromptMu.Unlock()
	if h.forceAddPromptAt == nil {
		h.forceAddPromptAt = make(map[string]time.Time)
	}
	now := time.Now()
	if last := h.forceAddPromptAt[key]; !last.IsZero() && now.Sub(last) < 30*time.Second {
		return false
	}
	h.forceAddPromptAt[key] = now
	return true
}

func (h *Handler) enforceForceAdd(c tele.Context, mediaOnly bool) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil ||
		!isGroupChat(c.Chat()) || c.Sender().IsBot {
		return false, nil
	}
	if !h.groups.IsProvisioned(c.Chat().ID) {
		if _, ownerErr := h.owners.FindByGroupChatID(context.Background(), c.Chat().ID); ownerErr != nil {
			return false, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) {
		return false, nil
	}
	mode := advancedSetting(ctx, repo, forceAddModeKey, "all")
	if mode == "media" && (!mediaOnly || !forceAddIsMedia(c.Message())) {
		return false, nil
	}
	if h.forceAddExempt(ctx, db, c.Chat().ID, c.Sender()) {
		return false, nil
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS force_add_unlocks (
		inviter_user_id BIGINT NOT NULL PRIMARY KEY,
		unlocked_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return false, err
	}
	var unlocked int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM force_add_unlocks WHERE inviter_user_id=?", c.Sender().ID).Scan(&unlocked); err != nil {
		return false, err
	}
	if unlocked > 0 {
		return false, nil
	}
	_ = h.bot.Delete(c.Message())
	if !h.shouldSendForceAddPrompt(c.Chat().ID, c.Sender().ID) {
		return true, nil
	}
	link, linkErr := h.forceAddInviteLink(ctx, repo, c.Chat().ID, c.Sender().ID)
	required := forceAddRequired(ctx, repo)
	message := fmt.Sprintf(msgCentralizedBEFDCAE571C11681, required)
	if linkErr == nil {
		message += msgCentralized28DB3A0D836C7815 + html.EscapeString(link) + "</code>\n\n"
	} else {
		h.log.Warn("create force-add invite link", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", linkErr)
		message += msgCentralizedC79F4F8C134A04E6
	}
	message += msgCentralized83D8EE2505CB92DF
	sent, sendErr := h.bot.Send(c.Chat(), message, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if sendErr != nil {
		return true, sendErr
	}
	if sent != nil {
		deleteAfter := time.Duration(forceAddDeleteMinutes(ctx, repo)) * time.Minute
		time.AfterFunc(deleteAfter, func() {
			if err := h.bot.Delete(sent); err != nil {
				h.log.Warn("delete force-add prompt", "group_id", c.Chat().ID, "message_id", sent.ID, "error", err)
			}
		})
	}
	return true, nil
}

// recordForceAddJoin credits a genuinely new member. A personal invite link is
// identified by its name; direct additions use the actor in ChatMemberUpdate.
func (h *Handler) recordForceAddJoin(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || !isGroupChat(update.Chat) ||
		update.NewChatMember == nil || update.NewChatMember.User == nil {
		return nil
	}
	user := update.NewChatMember.User
	if user.IsBot || user.ID <= 0 || chatMemberIsPresent(update.OldChatMember) || !chatMemberIsPresent(update.NewChatMember) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if !h.groups.IsProvisioned(update.Chat.ID) {
		if _, ownerErr := h.owners.FindByGroupChatID(ctx, update.Chat.ID); ownerErr != nil {
			return nil
		}
	}
	db, err := h.groups.Open(ctx, update.Chat.ID)
	if err != nil {
		return nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, forceAddEnabledKey) {
		return nil
	}
	if err := ensureForceAddTables(ctx, db); err != nil {
		return err
	}

	var inviterID int64
	if update.InviteLink != nil && strings.HasPrefix(update.InviteLink.Name, "wsa:") {
		inviterID, _ = strconv.ParseInt(strings.TrimPrefix(update.InviteLink.Name, "wsa:"), 10, 64)
	} else if update.Sender != nil && update.Sender.ID != user.ID {
		inviterID = update.Sender.ID
	}
	if inviterID <= 0 || inviterID == user.ID || inviterID == h.cfg.SuperOwnerID {
		return nil
	}

	result, err := db.ExecContext(ctx, "INSERT IGNORE INTO force_add_credits (invited_user_id, inviter_user_id) VALUES (?, ?)", user.ID, inviterID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return err
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM force_add_credits WHERE inviter_user_id=?", inviterID).Scan(&count); err != nil {
		return err
	}
	if count < forceAddRequired(ctx, repo) {
		return nil
	}
	result, err = db.ExecContext(ctx, "INSERT IGNORE INTO force_add_unlocks (inviter_user_id) VALUES (?)", inviterID)
	if err != nil {
		return err
	}
	affected, err = result.RowsAffected()
	if err != nil || affected == 0 {
		return err
	}
	mention := fmt.Sprintf(msgCentralized992E834C5BF897E2, inviterID)
	if inviter, err := h.owners.FindBotUserByTelegramID(ctx, inviterID); err == nil {
		name := strings.TrimSpace(inviter.FirstName + " " + inviter.LastName)
		if name != "" {
			mention = "<a href=\"tg://user?id=" + strconv.FormatInt(inviterID, 10) + "\">" + html.EscapeString(name) + "</a>"
		}
	}
	message := fmt.Sprintf(msgCentralizedB3FBA48C063DC5FE, mention)
	sent, sendErr := h.bot.Send(update.Chat, message, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if sendErr == nil && sent != nil {
		deleteAfter := time.Duration(forceAddDeleteMinutes(ctx, repo)) * time.Minute
		time.AfterFunc(deleteAfter, func() { _ = h.bot.Delete(sent) })
	}
	return sendErr
}

func parseForceAddNumber(value string) (int, error) {
	value = strings.TrimSpace(normalizeTelegramDigits(value))
	if n, err := strconv.Atoi(value); err == nil {
		return n, nil
	}
	numbers := map[string]int{
		msgCentralizedE2E681781D03C18C: 1, msgCentralizedF538A8F22052B898: 1, msgCentralized4AE1C27B29E85AE0: 2, msgCentralizedCE28E87B7C0155A7: 3, msgCentralized8FE3A3912A6B6140: 4, msgCentralizedF25A3DBE387CCF0B: 5,
		msgCentralizedA1CD0B7B62954975: 6, msgCentralized7F90731FC647892D: 7, msgCentralizedF5918421B08DEEC2: 8, msgCentralized0521337A74D12768: 9, msgCentralized4AEBF47B29F1045B: 10,
		msgCentralized89227F6DD2365056: 11, msgCentralized8553BAC13BB4F2ED: 12, msgCentralizedEEA0FBC4B7283C8C: 13, msgCentralized961096D185340696: 14, msgCentralized2E27B90130236F3E: 15,
		msgCentralizedB828EE6686717860: 16, msgCentralizedF43FF8FDE55A405B: 17, msgCentralized5F0602381C71B46A: 18, msgCentralized7405E078A2954841: 19, msgCentralizedBC5C31F8C759F0E2: 20,
		msgCentralizedCC943E7B7AA950D8: 30, msgCentralized7EE960DA151B5748: 40, msgCentralized779FCFA4C3BCA5E1: 50,
	}
	n, ok := numbers[value]
	if !ok {
		return 0, fmt.Errorf(msgCentralizedA4B0C12A28B2713A)
	}
	return n, nil
}

// handleForceAddCommand keeps the text commands and the advanced-settings panel
// on the same group settings keys.
func (h *Handler) handleForceAddCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	fields := strings.Fields(strings.TrimSpace(c.Text()))
	if len(fields) == 0 {
		return false, nil
	}
	command := strings.ToLower(strings.TrimSpace(fields[0]))
	isEnable := len(fields) == 3 && fields[0] == msgCentralizedF6DD0C7AF62654EB && fields[1] == msgCentralized8795806E590B1470 && fields[2] == msgHandleCreatorFlow32
	isDisable := len(fields) == 3 && fields[0] == msgCentralizedF6DD0C7AF62654EB && fields[1] == msgCentralized8795806E590B1470 && fields[2] == msgHandleCreatorFlow33
	isCount := len(fields) == 3 && fields[0] == msgCentralized0E7A81ECF6032C57 && fields[1] == msgCentralized8795806E590B1470
	isDeleteTime := len(fields) == 4 && fields[0] == msgCentralized47BE032B58E7F511 && fields[1] == msgCentralizedF6DD0C7AF62654EB && fields[2] == msgCentralized8795806E590B1470
	isMode := len(fields) == 3 && fields[0] == msgCentralized25733B6E3FDBE242 && fields[1] == msgCentralized8795806E590B1470
	isEnglishEnable := command == "forceadd" && len(fields) == 2 && strings.EqualFold(fields[1], "on")
	isEnglishDisable := command == "forceadd" && len(fields) == 2 && strings.EqualFold(fields[1], "off")
	isEnglishCount := strings.EqualFold(command, "setforceadd") && len(fields) == 2
	isEnglishDeleteTime := strings.EqualFold(command, "forceaddtime") && len(fields) == 2
	isEnglishMode := strings.EqualFold(command, "forceaddstatus") && len(fields) == 2
	if !(isEnable || isDisable || isCount || isDeleteTime || isMode || isEnglishEnable || isEnglishDisable || isEnglishCount || isEnglishDeleteTime || isEnglishMode) {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, msgCentralized6DE2A9F126C072BE)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized6A538EDA768D69C6)
	}
	repo := NewModerationRepository(db)

	if isEnable || isEnglishEnable {
		if h.bot.Me == nil {
			return true, h.replyGroup(c, msgCentralized290E8DF25D7BF71B)
		}
		botMember, memberErr := h.bot.ChatMemberOf(c.Chat(), h.bot.Me)
		if memberErr != nil || botMember == nil || (botMember.Role != tele.Administrator && botMember.Role != tele.Creator) ||
			!botMember.Rights.CanDeleteMessages || !botMember.Rights.CanInviteUsers {
			return true, h.replyGroup(c, msgCentralizedA10CBC74B775A3E7)
		}
		if err := ensureForceAddTables(ctx, db); err != nil {
			return true, h.replyGroup(c, msgCentralized0D99628DD5216B38)
		}
		if err := seedForceAddExistingMembers(ctx, repo, db); err != nil {
			return true, h.replyGroup(c, msgCentralized5102F741A5936862)
		}
		if err := repo.setGroupSetting(ctx, forceAddEnabledKey, "on"); err != nil {
			return true, h.replyGroup(c, msgCentralizedEA9B42BEC1DA500D)
		}
		return true, h.replyGroup(c, msgCentralized1ACCD17F34ED764B)
	}
	if isDisable || isEnglishDisable {
		if err := repo.setGroupSetting(ctx, forceAddEnabledKey, "off"); err != nil {
			return true, h.replyGroup(c, msgCentralizedEA9B42BEC1DA500D)
		}
		return true, h.replyGroup(c, msgCentralized6B30C1EB754DCE46)
	}
	if isCount || isEnglishCount {
		raw := fields[2]
		if isEnglishCount {
			raw = fields[1]
		}
		value, parseErr := parseForceAddNumber(raw)
		if parseErr != nil || value < 1 || value > 50 {
			return true, h.replyGroup(c, msgCentralizedCC8DD3FA13DB80AF)
		}
		if err := repo.setGroupSetting(ctx, forceAddRequiredKey, strconv.Itoa(value)); err != nil {
			return true, h.replyGroup(c, msgCentralized4B9540E529C51FF8)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized5B885A1A4F3FD123, persianDigits(strconv.Itoa(value))))
	}
	if isDeleteTime || isEnglishDeleteTime {
		raw := fields[3]
		if isEnglishDeleteTime {
			raw = fields[1]
		}
		value, parseErr := parseForceAddNumber(raw)
		if parseErr != nil || value < 1 || value > 1440 {
			return true, h.replyGroup(c, msgCentralizedA1D40A8977316410)
		}
		if err := repo.setGroupSetting(ctx, forceAddDeleteMinutesKey, strconv.Itoa(value)); err != nil {
			return true, h.replyGroup(c, msgCentralized94AFB25D4ADBDFD5)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedDE8DF97E952D09E3, persianDigits(strconv.Itoa(value))))
	}
	rawMode := fields[2]
	if isEnglishMode {
		rawMode = fields[1]
	}
	mode := ""
	if rawMode == msgCentralized5087C51FA821A348 || strings.EqualFold(rawMode, "all") {
		mode = "all"
	} else if rawMode == msgCentralized6B5A1C0FCB5468DD || strings.EqualFold(rawMode, "media") {
		mode = "media"
	}
	if mode == "" {
		return true, h.replyGroup(c, msgCentralized9D951122E9BFE169)
	}
	if err := repo.setGroupSetting(ctx, forceAddModeKey, mode); err != nil {
		return true, h.replyGroup(c, msgCentralizedAE388872D258D048)
	}
	if mode == "all" {
		return true, h.replyGroup(c, msgCentralized1FBEB01D6E0D4AA1)
	}
	return true, h.replyGroup(c, msgCentralized538CB9F70147DB2C)
}

func (h *Handler) adjustForceAddDeleteTime(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	value := forceAddDeleteMinutes(ctx, repo) + delta
	if value < 1 {
		value = 1
	}
	if value > 1440 {
		value = 1440
	}
	if err := repo.setGroupSetting(ctx, forceAddDeleteMinutesKey, strconv.Itoa(value)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
	}
	return h.showForceAdd(c)
}

// Source: group_mandatory_membership.go
const (
	groupMandatoryEnabledKey       = "group_mandatory_membership_enabled"
	groupMandatoryChatIDKey        = "group_mandatory_membership_chat_id"
	groupMandatoryTitleKey         = "group_mandatory_membership_title"
	groupMandatoryUsernameKey      = "group_mandatory_membership_username"
	groupMandatoryURLKey           = "group_mandatory_membership_url"
	groupMandatoryTypeKey          = "group_mandatory_membership_type"
	groupMandatoryDeleteSecondsKey = "group_mandatory_membership_delete_seconds"
)

const groupMandatoryInfo = msgCentralized7EA919DF982FAF89

const (
	groupMandatoryDefaultDeleteSeconds = 45
	groupMandatoryMinDeleteSeconds     = 5
	groupMandatoryMaxDeleteSeconds     = 3600
)

type groupMandatoryPendingJoin struct {
	GroupChatID     int64
	PromptMessageID int64
}

func canManageGroupMandatoryMembership(role string) bool {
	return role == groupRoleGroupOwner || role == groupRoleBotOwner || role == groupRoleSuperOwner
}

func normalizeGroupMandatoryCommand(raw string) string {
	raw = strings.ReplaceAll(strings.TrimSpace(normalizeTelegramDigits(raw)), "\u200c", "")
	return strings.Join(strings.Fields(raw), " ")
}

// parseGroupMandatoryMembershipCommand recognizes every supported command,
// including incomplete forms so they can receive a useful syntax response.
func parseGroupMandatoryMembershipCommand(raw string) (action, argument string, matched bool) {
	normalized := normalizeGroupMandatoryCommand(raw)
	if normalized == "" {
		return "", "", false
	}
	lower := strings.ToLower(normalized)
	fields := strings.Fields(normalized)
	lowerFields := strings.Fields(lower)
	if len(fields) == 0 {
		return "", "", false
	}
	first := lowerFields[0]
	remainder := ""
	if len(fields) > 1 {
		remainder = strings.TrimSpace(normalized[len(fields[0]):])
	}

	switch first {
	case "forcejoin":
		if len(lowerFields) == 2 {
			switch lowerFields[1] {
			case "on", "enable":
				return "enable", "", true
			case "off", "disable":
				return "disable", "", true
			}
		}
		return "invalid", "", true
	case "setforcejoin":
		if remainder != "" {
			return "set_destination", remainder, true
		}
		return "invalid", "", true
	case "changeforcejoin":
		if remainder != "" {
			return "change_destination", remainder, true
		}
		return "invalid", "", true
	case "delforcejoin":
		if len(fields) == 1 {
			return "delete_destination", "", true
		}
		return "invalid", "", true
	case "forcejoinstatus":
		if len(fields) == 1 {
			return "status", "", true
		}
		return "invalid", "", true
	case "forcejointime":
		if len(fields) == 2 {
			return "set_delete_time", fields[1], true
		}
		return "invalid", "", true
	}

	prefixes := []struct {
		prefix string
		action string
	}{
		{msgCentralizedD3D0D671B456118B, "set_destination"},
		{msgCentralizedEB474F7A880BFE77, "change_destination"},
		{msgCentralizedCE741EF4728EEA3E, "delete_destination"},
		{msgCentralized74470AEABC5A3F38, "status"},
		{msgCentralized2BDF050393D54F31, "set_delete_time"},
	}
	for _, item := range prefixes {
		if normalized == item.prefix {
			if item.action == "delete_destination" || item.action == "status" {
				return item.action, "", true
			}
			return "invalid", "", true
		}
		if strings.HasPrefix(normalized, item.prefix+" ") {
			arg := strings.TrimSpace(strings.TrimPrefix(normalized, item.prefix))
			if item.action == "delete_destination" || item.action == "status" {
				return "invalid", "", true
			}
			return item.action, arg, true
		}
	}
	if len(fields) >= 2 && fields[0] == msgCentralized65C2BFBAA7F6FB5E && fields[1] == msgCentralized8795806E590B1470 {
		if len(fields) == 3 && fields[2] == msgHandleCreatorFlow32 {
			return "enable", "", true
		}
		if len(fields) == 3 && fields[2] == msgHandleCreatorFlow33 {
			return "disable", "", true
		}
		return "invalid", "", true
	}
	return "", "", false
}

func isGroupMandatoryMembershipCommandText(raw string) bool {
	_, _, matched := parseGroupMandatoryMembershipCommand(raw)
	return matched
}

func (h *Handler) ensureGroupMandatoryPendingTable(ctx context.Context) error {
	if h == nil || h.owners == nil || h.owners.db == nil {
		return fmt.Errorf("master database is unavailable")
	}
	_, err := h.owners.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS group_mandatory_pending (
		group_chat_id BIGINT NOT NULL,
		target_chat_id BIGINT NOT NULL,
		user_id BIGINT NOT NULL,
		prompt_message_id BIGINT NOT NULL DEFAULT 0,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		PRIMARY KEY (group_chat_id, user_id),
		INDEX idx_group_mandatory_pending_target_user (target_chat_id, user_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

func (h *Handler) saveGroupMandatoryPending(ctx context.Context, groupID, targetID, userID int64, prompt *tele.Message) error {
	if err := h.ensureGroupMandatoryPendingTable(ctx); err != nil {
		return err
	}
	promptID := int64(0)
	if prompt != nil {
		promptID = int64(prompt.ID)
	}
	_, err := h.owners.db.ExecContext(ctx, `INSERT INTO group_mandatory_pending
		(group_chat_id, target_chat_id, user_id, prompt_message_id)
		VALUES (?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE target_chat_id=VALUES(target_chat_id),
			prompt_message_id=VALUES(prompt_message_id), updated_at=CURRENT_TIMESTAMP`,
		groupID, targetID, userID, promptID)
	return err
}

func (h *Handler) deleteGroupMandatoryPending(ctx context.Context, groupID, userID int64) error {
	if err := h.ensureGroupMandatoryPendingTable(ctx); err != nil {
		return err
	}
	_, err := h.owners.db.ExecContext(ctx,
		"DELETE FROM group_mandatory_pending WHERE group_chat_id=? AND user_id=?", groupID, userID)
	return err
}

func (h *Handler) deleteGroupMandatoryPendingForGroup(ctx context.Context, groupID int64) error {
	if err := h.ensureGroupMandatoryPendingTable(ctx); err != nil {
		return err
	}
	_, err := h.owners.db.ExecContext(ctx,
		"DELETE FROM group_mandatory_pending WHERE group_chat_id=?", groupID)
	return err
}

func (h *Handler) saveGroupMandatoryDestination(ctx context.Context, groupID int64, repo *ModerationRepository, input string) (string, error) {
	ref, err := parseGroupReference(input)
	if err != nil {
		return "", fmt.Errorf(msgCentralizedD3523B97C7CC5695)
	}
	if ref.PrivateInvite {
		return "", fmt.Errorf(msgCentralized4420F20B13DF8FC9)
	}
	chat, err := h.resolveChatInput(input)
	if err != nil || chat == nil {
		return "", fmt.Errorf(msgCentralizedB23614377ED450D5)
	}
	if chat.ID == groupID {
		return "", fmt.Errorf(msgCentralized69E7D69F88B85C4E)
	}
	if chat.Type != tele.ChatChannel && chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
		return "", fmt.Errorf(msgCentralized0653E8D3CBD1088E)
	}
	if strings.TrimSpace(chat.Username) == "" {
		return "", fmt.Errorf(msgCentralized3AB9BACB56B64BF9)
	}
	if h.bot.Me == nil {
		return "", fmt.Errorf(msgCentralizedCA171D85AB5E185B)
	}
	botMember, memberErr := h.bot.ChatMemberOf(chat, h.bot.Me)
	if memberErr != nil || botMember == nil || (botMember.Role != tele.Administrator && botMember.Role != tele.Creator) {
		return "", fmt.Errorf(msgCentralized6CA9515923169598)
	}

	values := map[string]string{
		groupMandatoryChatIDKey:   fmt.Sprint(chat.ID),
		groupMandatoryTitleKey:    chat.Title,
		groupMandatoryUsernameKey: chat.Username,
		groupMandatoryURLKey:      "https://t.me/" + strings.TrimPrefix(chat.Username, "@"),
		groupMandatoryTypeKey:     string(chat.Type),
	}
	for key, value := range values {
		if err := repo.setGroupSetting(ctx, key, value); err != nil {
			return "", fmt.Errorf(msgCentralized9E3F97684DFAB692)
		}
	}
	return chat.Title, nil
}

func clearGroupMandatoryDestination(ctx context.Context, repo *ModerationRepository) error {
	if err := repo.setGroupSetting(ctx, groupMandatoryEnabledKey, "off"); err != nil {
		return err
	}
	_, err := repo.db.ExecContext(ctx, `DELETE FROM group_settings
		WHERE setting_key IN (?, ?, ?, ?, ?)`,
		groupMandatoryChatIDKey, groupMandatoryTitleKey, groupMandatoryUsernameKey,
		groupMandatoryURLKey, groupMandatoryTypeKey)
	return err
}

func groupMandatoryDeleteSeconds(ctx context.Context, repo *ModerationRepository) int {
	value, err := strconv.Atoi(advancedSetting(ctx, repo, groupMandatoryDeleteSecondsKey, strconv.Itoa(groupMandatoryDefaultDeleteSeconds)))
	if err != nil || value < groupMandatoryMinDeleteSeconds {
		return groupMandatoryDefaultDeleteSeconds
	}
	if value > groupMandatoryMaxDeleteSeconds {
		return groupMandatoryMaxDeleteSeconds
	}
	return value
}

func groupMandatoryStatusText(ctx context.Context, repo *ModerationRepository) string {
	destinationID := advancedSetting(ctx, repo, groupMandatoryChatIDKey, "")
	seconds := groupMandatoryDeleteSeconds(ctx, repo)
	state := msgHandleCreatorFlow33
	if advancedSettingOn(ctx, repo, groupMandatoryEnabledKey) {
		state = msgHandleCreatorFlow32
	}
	if destinationID == "" {
		return fmt.Sprintf(msgCentralized6098BBA7F7B71215, state, persianDigits(strconv.Itoa(seconds)))
	}
	title := html.EscapeString(advancedSetting(ctx, repo, groupMandatoryTitleKey, msgCentralizedAF40F31E58D4268C))
	link := advancedSetting(ctx, repo, groupMandatoryURLKey, "")
	kind := msgCentralized274B1A8E81A9AFCE
	if advancedSetting(ctx, repo, groupMandatoryTypeKey, "") == string(tele.ChatChannel) {
		kind = msgCentralized55B5817EF7375B04
	}
	return fmt.Sprintf(msgCentralizedD0D5B2941BC6EA35,
		title, kind, html.EscapeString(destinationID), html.EscapeString(link), state, persianDigits(strconv.Itoa(seconds)))
}

func (h *Handler) handleGroupMandatoryMembershipCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	action, argument, matched := parseGroupMandatoryMembershipCommand(c.Message().Text)
	if !matched {
		return false, nil
	}
	if action == "invalid" {
		return true, h.replyGroup(c, msgCentralized053785A01D583370)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if roleErr != nil {
		return true, h.replyGroup(c, msgCentralizedC86D188C971FF4BD)
	}
	if !canManageGroupMandatoryMembership(role) {
		return true, h.replyGroup(c, msgCentralizedF605B624632D0B0E)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized6A538EDA768D69C6)
	}
	repo := NewModerationRepository(db)

	switch action {
	case "enable", "disable":
		value, message := "off", msgCentralizedE2E20F8E0E191376
		if action == "enable" {
			if advancedSetting(ctx, repo, groupMandatoryChatIDKey, "") == "" {
				return true, h.replyGroup(c, msgCentralized2B57DFAAC69E856D)
			}
			value, message = "on", msgCentralizedF57659C960851888
		}
		if err := repo.setGroupSetting(ctx, groupMandatoryEnabledKey, value); err != nil {
			return true, h.replyGroup(c, msgCentralized4E5B4FC050C73070)
		}
		return true, h.replyGroup(c, message)
	case "set_destination", "change_destination":
		if argument == "" {
			return true, h.replyGroup(c, msgCentralized2612B08FE98C3207)
		}
		title, saveErr := h.saveGroupMandatoryDestination(ctx, c.Chat().ID, repo, argument)
		if saveErr != nil {
			return true, h.replyGroup(c, "⚠️ "+saveErr.Error()+".")
		}
		h.clearOwnerAction(c.Sender().ID)
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedFA026A8EE7C80CD7, html.EscapeString(title), map[bool]string{true: msgCentralized53C5CC6B59E8EB06, false: msgCentralized7C6AF968E06DE492}[action == "change_destination"]))
	case "delete_destination":
		if advancedSetting(ctx, repo, groupMandatoryChatIDKey, "") == "" {
			return true, h.replyGroup(c, msgCentralized873C6618501596F6)
		}
		if err := clearGroupMandatoryDestination(ctx, repo); err != nil {
			return true, h.replyGroup(c, msgCentralizedD0FFDDC75727DB48)
		}
		if err := h.deleteGroupMandatoryPendingForGroup(ctx, c.Chat().ID); err != nil && h.log != nil {
			h.log.Warn("clear pending group mandatory joins", "group_id", c.Chat().ID, "error", err)
		}
		return true, h.replyGroup(c, msgCentralizedF842EBA5C73CD318)
	case "status":
		return true, h.replyGroup(c, groupMandatoryStatusText(ctx, repo))
	case "set_delete_time":
		seconds, parseErr := strconv.Atoi(normalizeTelegramDigits(argument))
		if parseErr != nil || seconds < groupMandatoryMinDeleteSeconds || seconds > groupMandatoryMaxDeleteSeconds {
			return true, h.replyGroup(c, msgCentralized3173BE384103CA10)
		}
		if err := repo.setGroupSetting(ctx, groupMandatoryDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
			return true, h.replyGroup(c, msgCentralized94AFB25D4ADBDFD5)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedAF9C2B3457ED6F00, persianDigits(strconv.Itoa(seconds))))
	default:
		return true, h.replyGroup(c, msgCentralized2CFC3D679AD4F92A)
	}
}

func (h *Handler) deleteGroupMandatoryDestination(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized726505CD01B434BF})
	}
	repo := NewModerationRepository(db)
	if advancedSetting(ctx, repo, groupMandatoryChatIDKey, "") == "" {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE4E7F8E16CDCBD47})
	}
	if err := clearGroupMandatoryDestination(ctx, repo); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4EA7AE82C7F50316})
	}
	if err := h.deleteGroupMandatoryPendingForGroup(ctx, c.Chat().ID); err != nil && h.log != nil {
		h.log.Warn("clear pending group mandatory joins", "group_id", c.Chat().ID, "error", err)
	}
	if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized2336A0F5D2A36B0F}); err != nil {
		return err
	}
	return h.showGroupMandatoryMembership(c)
}

func (h *Handler) showGroupMandatoryMembership(c tele.Context) error {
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
	return c.Edit(panelWidthText(groupMandatoryInfo), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupMandatoryMarkup(ctx, repo)})
}

func groupMandatoryMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	active := advancedSettingOn(ctx, repo, groupMandatoryEnabledKey)
	toggleLabel := msgCentralized3653B69156697716
	toggleStyle := tele.ButtonStylePrimary
	if active {
		toggleLabel = msgCentralized3649C0915661338F
		toggleStyle = tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:membership:toggle", "")
	toggle.Style = toggleStyle

	destination := advancedSetting(ctx, repo, groupMandatoryTitleKey, msgCentralizedD4A6765E3FF706F6)
	destinationButton := m.Data(msgCentralized5EE74604859AF3C8+destination, "ga:membership:destination", "")
	destinationButton.Style = tele.ButtonStylePrimary
	deleteDestination := m.Data(msgCentralized4CFFF3F0CBB6FD0C, "ga:membership:delete-destination", "")
	deleteDestination.Style = tele.ButtonStyleDanger

	deleteSeconds := groupMandatoryDeleteSeconds(ctx, repo)
	deleteButton := m.Data(fmt.Sprintf(msgCentralized9231D893CF36D12C, deleteSeconds), "ga:membership:noop", "")
	deleteButton.Style = tele.ButtonStylePrimary
	minusFive := m.Data("❮❮", "ga:membership:time:-5", "")
	minusOne := m.Data("❮", "ga:membership:time:-1", "")
	plusOne := m.Data("❯", "ga:membership:time:1", "")
	plusFive := m.Data("❯❯", "ga:membership:time:5", "")

	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:membership:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(destinationButton, deleteDestination), m.Row(deleteButton), m.Row(minusFive, minusOne, plusOne, plusFive), m.Row(back))
	return m
}

func (h *Handler) beginGroupMandatoryInput(c tele.Context, action string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	if action != "group_mandatory_destination" {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized90B91EDD600C1090})
	}
	h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: action, Step: "collect"})
	return c.Respond(&tele.CallbackResponse{
		Text:      msgCentralizedD2EF313C5B463E7D,
		ShowAlert: true,
	})
}

func (h *Handler) toggleGroupMandatoryMembership(c tele.Context) error {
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
	active := advancedSettingOn(ctx, repo, groupMandatoryEnabledKey)
	value := "on"
	notice := msgCentralizedC37F3241FA56DF30
	if active {
		value = "off"
		notice = msgCentralizedC567D7E6D96CEEB7
	} else if advancedSetting(ctx, repo, groupMandatoryChatIDKey, "") == "" {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFB16E2203AA1896E})
	}
	if err := repo.setGroupSetting(ctx, groupMandatoryEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: notice}); err != nil {
		return err
	}
	return h.showGroupMandatoryMembership(c)
}

func (h *Handler) handleGroupMandatoryInput(c tele.Context, flow ownerActionFlow, input string) error {
	if c.Chat() == nil || c.Sender() == nil || flow.GroupID != c.Chat().ID {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return c.Send(msgCentralized892BC378314B1299)
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return c.Send(msgCentralized90F374E24C975255)
	}
	repo := NewModerationRepository(db)
	if flow.Action != "group_mandatory_destination" {
		h.clearOwnerAction(c.Sender().ID)
		return c.Send(msgCentralizedEC4F3E620995F7CB)
	}
	title, saveErr := h.saveGroupMandatoryDestination(ctx, flow.GroupID, repo, input)
	if saveErr != nil {
		return c.Send("⚠️ " + saveErr.Error() + ".")
	}
	h.clearOwnerAction(c.Sender().ID)
	if _, err := h.bot.Send(c.Chat(), msgCentralized9477AEF0EF0C1154); err != nil {
		return err
	}
	return c.Send(panelWidthText(groupMandatoryInfo+msgCentralizedC1DC31ABDBB6E7EE+html.EscapeString(title)+"</b>"), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupMandatoryMarkup(ctx, repo)})
}

// enforceGroupMandatoryMembership blocks ordinary members from chatting until
// they join the configured public group or channel. Telegram admins and the
// configured group owner retain their management access.
func (h *Handler) enforceGroupMandatoryMembership(c tele.Context, ctx context.Context, db *sql.DB) (bool, error) {
	if c == nil || c.Message() == nil || !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, groupMandatoryEnabledKey) {
		return false, nil
	}
	if exempt, exemptErr := repo.IsExempt(ctx, c.Sender().ID); exemptErr == nil && exempt {
		return false, nil
	}
	if botOwner, ownerErr := repo.IsBotOwner(ctx, c.Sender().ID); ownerErr == nil && botOwner {
		return false, nil
	}
	if h.identityMemberExempt(ctx, db, c.Chat().ID, c.Sender()) {
		return false, nil
	}
	rawID := advancedSetting(ctx, repo, groupMandatoryChatIDKey, "")
	targetID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || targetID == 0 {
		h.log.Warn("mandatory membership is enabled without a valid destination", "group_id", c.Chat().ID)
		return false, nil
	}
	target := &tele.Chat{ID: targetID}
	member, err := h.bot.ChatMemberOf(target, c.Sender())
	if err != nil || member == nil {
		h.log.Warn("check mandatory group membership", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "destination_id", targetID, "error", err)
		return false, nil
	}
	if isTelegramChatMemberPresent(member) {
		return false, nil
	}
	_ = h.bot.Delete(c.Message())
	title := advancedSetting(ctx, repo, groupMandatoryTitleKey, msgCentralized7A01784C2F446C76)
	deleteSeconds := groupMandatoryDeleteSeconds(ctx, repo)
	url := advancedSetting(ctx, repo, groupMandatoryURLKey, "")
	if url == "" {
		return true, nil
	}
	message := msgCentralized1C7303589C266665
	markup := &tele.ReplyMarkup{}
	join := markup.URL(msgCentralizedB853C50A812D9000+title, url)
	join.Style = tele.ButtonStylePrimary
	markup.Inline(markup.Row(join))
	if sent, sendErr := h.bot.Send(c.Chat(), message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup}); sendErr != nil {
		h.log.Warn("send mandatory membership prompt", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", sendErr)
	} else if sent != nil {
		if pendingErr := h.saveGroupMandatoryPending(ctx, c.Chat().ID, targetID, c.Sender().ID, sent); pendingErr != nil {
			h.log.Warn("save pending mandatory join", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", pendingErr)
		}
		time.AfterFunc(time.Duration(deleteSeconds)*time.Second, func() {
			if deleteErr := h.bot.Delete(sent); deleteErr != nil {
				h.log.Warn("delete mandatory membership prompt", "group_id", c.Chat().ID, "message_id", sent.ID, "error", deleteErr)
			}
		})
	}
	return true, nil
}

func isTelegramChatMemberPresent(member *tele.ChatMember) bool {
	if member == nil {
		return false
	}
	switch member.Role {
	case tele.Left, tele.Kicked:
		return false
	case tele.Restricted:
		return member.Member
	default:
		return true
	}
}

// handleGroupMandatoryMembershipUpdate completes pending group gates when
// Telegram reports that the user joined the configured destination.
func (h *Handler) handleGroupMandatoryMembershipUpdate(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || update.NewChatMember == nil || update.NewChatMember.User == nil {
		return nil
	}
	if h.bot.Me != nil && update.NewChatMember.User.ID == h.bot.Me.ID {
		_ = h.handleBotGroupAdminUpdate(c)
		return nil
	}
	user := update.NewChatMember.User
	if user.IsBot || !isTelegramChatMemberPresent(update.NewChatMember) {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := h.ensureGroupMandatoryPendingTable(ctx); err != nil {
		if h.log != nil {
			h.log.Warn("prepare pending mandatory joins", "error", err)
		}
		return nil
	}
	rows, err := h.owners.db.QueryContext(ctx, `SELECT group_chat_id, prompt_message_id
		FROM group_mandatory_pending WHERE target_chat_id=? AND user_id=?`, update.Chat.ID, user.ID)
	if err != nil {
		if h.log != nil {
			h.log.Warn("find pending mandatory joins", "target_chat_id", update.Chat.ID, "user_id", user.ID, "error", err)
		}
		return nil
	}
	pending := make([]groupMandatoryPendingJoin, 0)
	for rows.Next() {
		var item groupMandatoryPendingJoin
		if scanErr := rows.Scan(&item.GroupChatID, &item.PromptMessageID); scanErr != nil {
			if h.log != nil {
				h.log.Warn("read pending mandatory join", "error", scanErr)
			}
			continue
		}
		pending = append(pending, item)
	}
	_ = rows.Close()

	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" && user.Username != "" {
		name = "@" + strings.TrimPrefix(user.Username, "@")
	}
	if name == "" {
		name = fmt.Sprintf(msgGroupStatsUnknownMemberName, user.ID)
	}
	for _, item := range pending {
		db, openErr := h.groups.Open(ctx, item.GroupChatID)
		if openErr != nil {
			if h.log != nil {
				h.log.Warn("open source group for mandatory join", "group_id", item.GroupChatID, "error", openErr)
			}
			continue
		}
		repo := NewModerationRepository(db)
		currentTarget := advancedSetting(ctx, repo, groupMandatoryChatIDKey, "")
		if currentTarget != strconv.FormatInt(update.Chat.ID, 10) || !advancedSettingOn(ctx, repo, groupMandatoryEnabledKey) {
			_ = h.deleteGroupMandatoryPending(ctx, item.GroupChatID, user.ID)
			continue
		}
		if item.PromptMessageID > 0 {
			_ = h.bot.Delete(&tele.Message{ID: int(item.PromptMessageID), Chat: &tele.Chat{ID: item.GroupChatID}})
		}
		destination := html.EscapeString(advancedSetting(ctx, repo, groupMandatoryTitleKey, msgCentralized96ACD60EBE588769))
		body := fmt.Sprintf(msgCentralizedAC5B85433F6682C7,
			html.EscapeString(name), destination)
		sent, sendErr := h.bot.Send(&tele.Chat{ID: item.GroupChatID}, body, &tele.SendOptions{ParseMode: tele.ModeHTML})
		if sendErr != nil {
			if h.log != nil {
				h.log.Warn("send automatic mandatory join confirmation", "group_id", item.GroupChatID, "user_id", user.ID, "error", sendErr)
			}
		} else if sent != nil {
			h.scheduleGroupMessageDeletion(sent, 30*time.Second)
		}
		_ = h.deleteGroupMandatoryPending(ctx, item.GroupChatID, user.ID)
	}
	return nil
}

func (h *Handler) adjustGroupMandatoryDeleteTime(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized726505CD01B434BF})
	}
	repo := NewModerationRepository(db)
	seconds := groupMandatoryDeleteSeconds(ctx, repo) + delta
	if seconds < groupMandatoryMinDeleteSeconds {
		seconds = groupMandatoryMinDeleteSeconds
	}
	if seconds > groupMandatoryMaxDeleteSeconds {
		seconds = groupMandatoryMaxDeleteSeconds
	}
	if err := repo.setGroupSetting(ctx, groupMandatoryDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
	}
	return h.showGroupMandatoryMembership(c)
}
