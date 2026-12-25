package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Source: moderation.go
// ==================== moderation.go ====================
func muteSnapshotFromRights(rights tele.Rights) MutePermissionSnapshot {
	return MutePermissionSnapshot{
		CanSendMessages:    rights.CanSendMessages,
		CanSendAudios:      rights.CanSendAudios,
		CanSendDocuments:   rights.CanSendDocuments,
		CanSendPhotos:      rights.CanSendPhotos,
		CanSendVideos:      rights.CanSendVideos,
		CanSendVideoNotes:  rights.CanSendVideoNotes,
		CanSendVoiceNotes:  rights.CanSendVoiceNotes,
		CanSendPolls:       rights.CanSendPolls,
		CanSendOther:       rights.CanSendOther,
		CanAddPreviews:     rights.CanAddPreviews,
		CanReactToMessages: rights.CanReactToMessages,
		CanEditTag:         rights.CanEditTag,
		CanChangeInfo:      rights.CanChangeInfo,
		CanInviteUsers:     rights.CanInviteUsers,
		CanPinMessages:     rights.CanPinMessages,
		CanManageTopics:    rights.CanManageTopics,
	}
}

func rightsFromMuteSnapshot(snapshot MutePermissionSnapshot) tele.Rights {
	return tele.Rights{
		CanSendMessages:    snapshot.CanSendMessages,
		CanSendAudios:      snapshot.CanSendAudios,
		CanSendDocuments:   snapshot.CanSendDocuments,
		CanSendPhotos:      snapshot.CanSendPhotos,
		CanSendVideos:      snapshot.CanSendVideos,
		CanSendVideoNotes:  snapshot.CanSendVideoNotes,
		CanSendVoiceNotes:  snapshot.CanSendVoiceNotes,
		CanSendPolls:       snapshot.CanSendPolls,
		CanSendOther:       snapshot.CanSendOther,
		CanAddPreviews:     snapshot.CanAddPreviews,
		CanReactToMessages: snapshot.CanReactToMessages,
		CanEditTag:         snapshot.CanEditTag,
		CanChangeInfo:      snapshot.CanChangeInfo,
		CanInviteUsers:     snapshot.CanInviteUsers,
		CanPinMessages:     snapshot.CanPinMessages,
		CanManageTopics:    snapshot.CanManageTopics,
		// These permissions are independent in the snapshot; do not let one
		// permission imply or overwrite another during restoration.
		Independent: true,
	}
}

func allAllowedMemberRights() tele.Rights {
	return tele.Rights{
		CanSendMessages: true, CanSendAudios: true, CanSendDocuments: true,
		CanSendPhotos: true, CanSendVideos: true, CanSendVideoNotes: true,
		CanSendVoiceNotes: true, CanSendPolls: true, CanSendOther: true,
		CanAddPreviews: true, CanReactToMessages: true, CanEditTag: true,
		CanChangeInfo: true, CanInviteUsers: true, CanPinMessages: true,
		CanManageTopics: true, Independent: true,
	}
}

func mutedMemberRights() tele.Rights {
	return tele.Rights{Independent: true}
}

type chatPermissions struct {
	CanSendMessages    *bool `json:"can_send_messages"`
	CanSendAudios      *bool `json:"can_send_audios"`
	CanSendDocuments   *bool `json:"can_send_documents"`
	CanSendPhotos      *bool `json:"can_send_photos"`
	CanSendVideos      *bool `json:"can_send_videos"`
	CanSendVideoNotes  *bool `json:"can_send_video_notes"`
	CanSendVoiceNotes  *bool `json:"can_send_voice_notes"`
	CanSendPolls       *bool `json:"can_send_polls"`
	CanSendOther       *bool `json:"can_send_other_messages"`
	CanAddPreviews     *bool `json:"can_add_web_page_previews"`
	CanReactToMessages *bool `json:"can_react_to_messages"`
	CanEditTag         *bool `json:"can_edit_tag"`
	CanChangeInfo      *bool `json:"can_change_info"`
	CanInviteUsers     *bool `json:"can_invite_users"`
	CanPinMessages     *bool `json:"can_pin_messages"`
	CanManageTopics    *bool `json:"can_manage_topics"`
}

type getChatResponse struct {
	Result *struct {
		Permissions *chatPermissions `json:"permissions"`
	} `json:"result"`
}

// decodeDefaultMemberRights decodes the complete Bot API response returned by
// tele.Bot.Raw (which includes the outer {"ok":true,"result":...} envelope).
// It preserves explicit false values and applies only Telegram's documented
// defaults for the three newer optional permission flags.
func decodeDefaultMemberRights(raw []byte) (tele.Rights, error) {
	var response getChatResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return tele.Rights{}, fmt.Errorf(msgDecodeDefaultMemberRights01, err)
	}
	if response.Result == nil {
		return tele.Rights{}, fmt.Errorf(msgDecodeDefaultMemberRights02)
	}
	if response.Result.Permissions == nil {
		// Telegram omits Chat.permissions when the chat has no custom default
		// restrictions. In that case regular members have unrestricted rights.
		return allAllowedMemberRights(), nil
	}
	p := response.Result.Permissions
	sendMessages := boolOrDefault(p.CanSendMessages, false)
	pinMessages := boolOrDefault(p.CanPinMessages, false)
	return tele.Rights{
		CanSendMessages:    sendMessages,
		CanSendAudios:      boolOrDefault(p.CanSendAudios, false),
		CanSendDocuments:   boolOrDefault(p.CanSendDocuments, false),
		CanSendPhotos:      boolOrDefault(p.CanSendPhotos, false),
		CanSendVideos:      boolOrDefault(p.CanSendVideos, false),
		CanSendVideoNotes:  boolOrDefault(p.CanSendVideoNotes, false),
		CanSendVoiceNotes:  boolOrDefault(p.CanSendVoiceNotes, false),
		CanSendPolls:       boolOrDefault(p.CanSendPolls, false),
		CanSendOther:       boolOrDefault(p.CanSendOther, false),
		CanAddPreviews:     boolOrDefault(p.CanAddPreviews, false),
		CanReactToMessages: boolOrDefault(p.CanReactToMessages, sendMessages),
		CanEditTag:         boolOrDefault(p.CanEditTag, pinMessages),
		CanChangeInfo:      boolOrDefault(p.CanChangeInfo, false),
		CanInviteUsers:     boolOrDefault(p.CanInviteUsers, false),
		CanPinMessages:     pinMessages,
		CanManageTopics:    boolOrDefault(p.CanManageTopics, pinMessages),
		Independent:        true,
	}, nil
}

// defaultMemberRights reads the raw getChat payload so optional permission
// fields remain distinguishable from explicit false values.
func (h *Handler) defaultMemberRights(groupID int64) (tele.Rights, error) {
	raw, err := h.bot.Raw("getChat", map[string]int64{"chat_id": groupID})
	if err != nil {
		return tele.Rights{}, fmt.Errorf(msgDefaultMemberRights01, err)
	}
	return decodeDefaultMemberRights(raw)
}

func boolOrDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

// captureMuteSnapshotForMember preserves the pre-captcha permissions when a
// moderator mutes a user who is currently waiting for an identity challenge.
func (h *Handler) captureMuteSnapshotForMember(ctx context.Context, groupID int64, repo *ModerationRepository, member *tele.ChatMember) (MutePermissionSnapshot, error) {
	if member == nil || member.User == nil {
		return MutePermissionSnapshot{}, fmt.Errorf(msgCentralizedC477B6E283566F50)
	}
	if err := ensureIdentityGroupTables(ctx, repo.db); err != nil {
		return MutePermissionSnapshot{}, err
	}
	var encoded string
	err := repo.db.QueryRowContext(ctx, `SELECT permissions_json FROM identity_verification_sessions WHERE user_id=?`, member.User.ID).Scan(&encoded)
	if err == nil {
		var snapshot MutePermissionSnapshot
		if decodeErr := json.Unmarshal([]byte(encoded), &snapshot); decodeErr != nil {
			return MutePermissionSnapshot{}, fmt.Errorf("decode identity permission snapshot: %w", decodeErr)
		}
		return snapshot, nil
	}
	if err != sql.ErrNoRows {
		return MutePermissionSnapshot{}, fmt.Errorf("read identity permission snapshot: %w", err)
	}
	return h.captureOriginalMemberRights(groupID, member)
}

// captureOriginalMemberRights captures the effective rights that must be
// restored after Wolf Security's mute. A Restricted member's rights are the
// exact per-member permissions returned by Telegram, including the legitimate
// case where every permission is false. Never replace an all-false snapshot
// with group defaults: that would silently grant permissions the user did not
// have before the mute. For ordinary members Telegram does not expose a
// per-member rights object, so the group's current default permissions apply.
func originalMemberRightsSnapshot(member *tele.ChatMember, defaults tele.Rights) (MutePermissionSnapshot, error) {
	if member == nil {
		return MutePermissionSnapshot{}, fmt.Errorf(msgCentralizedC477B6E283566F50)
	}
	if member.Role == tele.Restricted {
		// All-false is a valid state, not evidence of an old Wolf mute.
		return muteSnapshotFromRights(member.Rights), nil
	}
	return muteSnapshotFromRights(defaults), nil
}

func (h *Handler) captureOriginalMemberRights(groupID int64, member *tele.ChatMember) (MutePermissionSnapshot, error) {
	if member == nil {
		return MutePermissionSnapshot{}, fmt.Errorf(msgCentralizedC477B6E283566F50)
	}
	if member.Role == tele.Restricted {
		return originalMemberRightsSnapshot(member, tele.Rights{})
	}
	defaults, err := h.defaultMemberRights(groupID)
	if err != nil {
		return MutePermissionSnapshot{}, err
	}
	return originalMemberRightsSnapshot(member, defaults)
}

// Iran uses UTC+03:30 year-round. All user-facing moderation timestamps are
// rendered in this timezone and in the Solar Hijri calendar.
var tehranLocation = time.FixedZone("Asia/Tehran", 3*60*60+30*60)

func formatJalaliDateTime(unix int64) string {
	t := time.Unix(unix, 0).In(tehranLocation)
	jy, jm, jd := gregorianToJalali(t.Year(), int(t.Month()), t.Day())
	value := fmt.Sprintf("%04d/%02d/%02d - %02d:%02d", jy, jm, jd, t.Hour(), t.Minute())
	return persianDigits(value)
}

func gregorianToJalali(gy, gm, gd int) (jy, jm, jd int) {
	gMonthDays := [...]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy - 1600
	gDayNo := 365*gy2 + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400
	gDayNo += gMonthDays[gm-1]
	if gm > 2 && isGregorianLeapYear(gy) {
		gDayNo++
	}
	gDayNo += gd - 1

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

func persianDigits(value string) string {
	return strings.NewReplacer(
		"0", msgPersianDigits01, "1", msgPersianDigits02, "2", msgPersianDigits03, "3", msgPersianDigits04, "4", msgPersianDigits05,
		"5", msgPersianDigits06, "6", msgPersianDigits07, "7", msgPersianDigits08, "8", msgPersianDigits09, "9", msgPersianDigits10,
	).Replace(value)
}

// ==================== membership.go ====================
const mandatoryPromptCooldown = 60 * time.Second

// mandatoryChatURL returns the configured invite URL, or a public t.me link.
func mandatoryChatURL(chat MandatoryChat) string {
	if link := strings.TrimSpace(chat.InviteURL); link != "" {
		return link
	}
	username := strings.TrimPrefix(strings.TrimSpace(chat.Username), "@")
	if username != "" {
		return "https://t.me/" + username
	}
	return ""
}

func mandatoryJoinTitle(chat MandatoryChat) string {
	title := strings.TrimSpace(chat.Title)
	if title == "" {
		title = msgMandatoryJoinTitle01
	}
	return title
}

func mandatoryJoinMarkup(chats []MandatoryChat) *tele.ReplyMarkup {
	markup := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(chats))
	for _, chat := range chats {
		link := mandatoryChatURL(chat)
		if link == "" {
			continue
		}
		label := msgMandatoryJoinMarkup01 + mandatoryJoinTitle(chat)
		if len([]rune(label)) > 60 {
			label = string([]rune(label)[:59]) + "…"
		}
		button := markup.URL(label, link)
		button.Style = tele.ButtonStyleSuccess
		rows = append(rows, markup.Row(button))
	}
	if len(rows) == 0 {
		return nil
	}
	markup.Inline(rows...)
	return markup
}

func mandatoryJoinPromptText(chats []MandatoryChat) string {
	var b strings.Builder
	b.WriteString(msgMandatoryJoinPromptText01)
	b.WriteString(msgMandatoryJoinPromptText02)
	for _, chat := range chats {
		fmt.Fprintf(&b, "\n• <b>%s</b>", html.EscapeString(mandatoryJoinTitle(chat)))
		if mandatoryChatURL(chat) == "" {
			b.WriteString(msgMandatoryJoinPromptText03)
		}
	}
	b.WriteString(msgMandatoryJoinPromptText04)
	return b.String()
}

// sendMandatoryJoinPrompt sends the URL keyboard and confirmation Reply Keyboard
// as two messages because Telegram allows only one reply_markup per message.
func (h *Handler) sendMandatoryJoinPrompt(c tele.Context, chats []MandatoryChat) error {
	if err := c.Send(mandatoryJoinPromptText(chats), &tele.SendOptions{
		ParseMode:             tele.ModeHTML,
		ReplyMarkup:           mandatoryJoinMarkup(chats),
		DisableWebPagePreview: true,
	}); err != nil {
		return err
	}
	return c.Send(msgSendMandatoryJoinPrompt01, &tele.SendOptions{
		ReplyMarkup: MandatoryJoinConfirmKeyboard(),
	})
}

func (h *Handler) sendMandatoryJoinPromptToUser(userID int64, chats []MandatoryChat) error {
	user := &tele.User{ID: userID}
	if _, err := h.bot.Send(user, mandatoryJoinPromptText(chats), &tele.SendOptions{
		ParseMode:             tele.ModeHTML,
		ReplyMarkup:           mandatoryJoinMarkup(chats),
		DisableWebPagePreview: true,
	}); err != nil {
		return err
	}
	_, err := h.bot.Send(user, msgSendMandatoryJoinPrompt01, &tele.SendOptions{
		ReplyMarkup: MandatoryJoinConfirmKeyboard(),
	})
	return err
}

func (h *Handler) handleMandatoryJoinConfirm(c tele.Context) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil {
		return nil
	}
	user := c.Sender()
	if user.ID == h.cfg.SuperOwnerID {
		return c.Send(h.creatorDashboard(user), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorPanel()})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := h.owners.RecordStart(ctx, user.ID, user.Username, user.FirstName, user.LastName); err != nil {
		h.log.Error("record user after mandatory confirmation", "user_id", user.ID, "error", err)
	}
	if maintenance, err := h.owners.Setting(ctx, "maintenance_mode"); err == nil && strings.EqualFold(maintenance, "on") {
		return c.Send(msgStart01, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}

	unjoined, err := h.verifyMandatoryMembership(user.ID)
	if err != nil {
		h.log.Error("verify mandatory membership after confirmation", "user_id", user.ID, "error", err)
		return c.Send(msgHandleMandatoryJoinConfirm01)
	}
	if len(unjoined) > 0 {
		return h.sendMandatoryJoinPrompt(c, unjoined)
	}
	if err := c.Send(msgHandleMandatoryJoinConfirm02, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}}); err != nil {
		return err
	}
	return h.sendStartDestination(c, user)
}

func chatMemberIsPresent(member *tele.ChatMember) bool {
	if member == nil {
		return false
	}
	switch member.Role {
	case tele.Creator, tele.Administrator, tele.Member:
		return true
	case tele.Restricted:
		return member.Member
	default:
		return false
	}
}

func (h *Handler) handleMandatoryChatMemberUpdate(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || update.NewChatMember == nil || update.NewChatMember.User == nil {
		return nil
	}
	if err := h.recordForceAddJoin(c); err != nil {
		h.log.Warn("record mandatory-add invitation", "chat_id", update.Chat.ID, "error", err)
	}
	user := update.NewChatMember.User
	if user.IsBot || user.ID <= 0 {
		return nil
	}
	oldPresent := chatMemberIsPresent(update.OldChatMember)
	newPresent := chatMemberIsPresent(update.NewChatMember)
	if oldPresent == newPresent {
		// Permission edits for an existing member do not change membership.
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	required, err := h.owners.IsMemberOfMandatoryChat(ctx, update.Chat.ID)
	if err != nil {
		h.log.Warn("check whether changed chat is mandatory", "chat_id", update.Chat.ID, "error", err)
		return nil
	}
	if !required {
		return nil
	}
	if oldPresent && !newPresent {
		h.queueMandatoryMembershipRecheck(user.ID)
	} else if !oldPresent && newPresent {
		// Joining again resets the reminder cooldown so a later leave can be
		// reported immediately.
		h.mandatoryRecheckMu.Lock()
		delete(h.mandatoryLastPrompt, user.ID)
		h.mandatoryRecheckMu.Unlock()
	}
	return nil
}

func (h *Handler) queueMandatoryMembershipRecheck(userID int64) {
	if userID <= 0 || h.mandatoryRecheckQueue == nil {
		return
	}
	h.mandatoryRecheckMu.Lock()
	if _, exists := h.mandatoryRecheckQueued[userID]; exists {
		h.mandatoryRecheckMu.Unlock()
		return
	}
	h.mandatoryRecheckQueued[userID] = struct{}{}
	select {
	case h.mandatoryRecheckQueue <- userID:
		h.mandatoryRecheckMu.Unlock()
	default:
		delete(h.mandatoryRecheckQueued, userID)
		h.mandatoryRecheckMu.Unlock()
		h.log.Warn("mandatory membership recheck queue is full", "user_id", userID)
	}
}

func (h *Handler) runMandatoryMembershipWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case userID := <-h.mandatoryRecheckQueue:
			h.mandatoryRecheckMu.Lock()
			delete(h.mandatoryRecheckQueued, userID)
			lastPrompt := h.mandatoryLastPrompt[userID]
			if !lastPrompt.IsZero() && time.Since(lastPrompt) < mandatoryPromptCooldown {
				h.mandatoryRecheckMu.Unlock()
				continue
			}
			h.mandatoryLastPrompt[userID] = time.Now()
			h.mandatoryRecheckMu.Unlock()

			unjoined, err := h.verifyMandatoryMembership(userID)
			if err != nil {
				h.log.Warn("worker could not verify mandatory membership", "user_id", userID, "error", err)
				continue
			}
			if len(unjoined) == 0 {
				continue
			}
			if err := h.sendMandatoryJoinPromptToUser(userID, unjoined); err != nil {
				// Telegram does not allow a bot to start a private conversation.
				// If this user has never opened the bot, the /start gate will show
				// the same mandatory-join panel when they first contact it.
				h.log.Warn("could not send mandatory-join reminder to user", "user_id", userID, "error", err)
			}
		}
	}
}

// ==================== scheduler.go ====================
func (h *Handler) runScheduledModeration(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			registeredIDs, registeredErr := h.owners.GroupChatIDs(runCtx)
			if registeredErr != nil {
				h.log.Error("load registered groups for scheduled moderation", "error", registeredErr)
			}
			provisionedIDs, provisionedErr := h.groups.ProvisionedChatIDs()
			if provisionedErr != nil {
				h.log.Error("load provisioned groups for scheduled moderation", "error", provisionedErr)
			}
			ids := mergeUniqueGroupIDs(registeredIDs, provisionedIDs)
			if len(ids) == 0 && registeredErr != nil && provisionedErr != nil {
				cancel()
				continue
			}
			for _, groupID := range ids {
				db, openErr := h.groups.Open(runCtx, groupID)
				if openErr != nil {
					continue
				}
				repo := NewModerationRepository(db)
				actions, listErr := repo.DueActions(runCtx, time.Now().Unix(), 100)
				if listErr != nil {
					continue
				}
				for _, action := range actions {
					var actionErr error
					switch action.Type {
					case "delete_message":
						actionErr = h.bot.Delete(&tele.Message{ID: int(action.UserID), Chat: &tele.Chat{ID: groupID}})
					case "unban":
						actionErr = h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: action.UserID}, true)
					case "unmute":
						snapshot, snapshotErr := repo.FindMutePermissionSnapshot(runCtx, action.UserID)
						if snapshotErr != nil {
							actionErr = snapshotErr
							break
						}
						var restoreRights tele.Rights
						if snapshot != nil {
							restoreRights = rightsFromMuteSnapshot(*snapshot)
						} else {
							restoreRights, actionErr = h.defaultMemberRights(groupID)
							if actionErr != nil {
								break
							}
						}
						actionErr = h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: action.UserID}, Rights: restoreRights})
						if actionErr == nil {
							actionErr = repo.DeleteMutePermissionSnapshot(runCtx, action.UserID)
						}
					}
					if actionErr == nil {
						_ = repo.DeleteScheduledByID(runCtx, action.ID)
						_ = repo.Log(runCtx, LogEntry{ActorID: action.ActorID, ActorRole: "scheduler", Action: action.Type, TargetID: action.UserID, Details: "automatic expiration"})
					} else {
						h.log.Warn("scheduled moderation action failed", "group_id", groupID, "action", action.Type, "user_id", action.UserID, "error", actionErr)
					}
				}
			}
			cancel()
		}
	}
}

// Source: anti_tabchi.go
const (
	antiTabchiEnabledKey     = "anti_tabchi_enabled"
	antiTabchiActionKey      = "anti_tabchi_action"
	antiAdvertiserEnabledKey = "anti_advertiser_enabled"
	antiBioLinkEnabledKey    = "anti_bio_link_enabled"
)

var (
	antiTabchiURLPattern        = regexp.MustCompile(`(?i)(?:https?://|www\.|t\.me/|telegram\.me/|@[a-z][a-z0-9_]{4,})[^\s]*`)
	antiTabchiInvitePattern     = regexp.MustCompile(`(?i)(t\.me/\+|t\.me/joinchat|telegram\.me/joinchat|joinchat/)`)
	antiTabchiPromoPattern      = regexp.MustCompile(msgCentralized57B800C4BB29D240)
	antiTabchiBioKeywordPattern = regexp.MustCompile(msgCentralized85DA6179D1C1ADAB)
)

// antiTabchiCommand describes one explicit group command. Each command changes
// exactly one setting; the main switch remains the master execution gate.
type antiTabchiCommand struct {
	SettingKey string
	Label      string
	Enabled    bool
}

func normalizeAntiTabchiCommand(raw string) string {
	raw = normalizeTelegramDigits(strings.TrimSpace(raw))
	raw = strings.NewReplacer(
		msgCentralizedCDED4617D27D54CD, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCDCEAC17D2635190, msgCentralizedCC9C9417D15F0F32,
		"\u200c", "", "\u200d", "", msgCentralized8E18CF0ABD27F66A, "",
	).Replace(raw)
	return strings.Join(strings.Fields(strings.ToLower(raw)), " ")
}

func parseAntiTabchiCommand(raw string) (antiTabchiCommand, bool) {
	command := normalizeAntiTabchiCommand(raw)
	commands := map[string]antiTabchiCommand{
		msgCentralized29602D8AC62B3C6E: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5, Enabled: true},
		msgCentralizedE297B39E71A4792A: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5, Enabled: true},
		msgCentralized7D988674ACC4B3F8: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5, Enabled: true},
		msgCentralizedB67C778BC7FC5667: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5},
		msgCentralizedA491FC89F88FECE3: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5},
		msgCentralizedFA265585C0890385: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5},
		msgCentralizedE9C6E61028179869: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5},
		msgCentralizedDCFD4D4454673C55: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5},
		msgCentralized7C77CFD410842CA1: {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5},
		msgCentralizedB2A86A7A58AFAD6A: {SettingKey: antiAdvertiserEnabledKey, Label: msgCentralizedEDD9CB51D92DFAA9, Enabled: true},
		msgCentralized4A7C0739F3DB0B2D: {SettingKey: antiAdvertiserEnabledKey, Label: msgCentralizedEDD9CB51D92DFAA9},
		msgCentralizedB1A16B65773BC029: {SettingKey: antiAdvertiserEnabledKey, Label: msgCentralizedEDD9CB51D92DFAA9},
		msgCentralized749DAC6DCE3A080B: {SettingKey: antiBioLinkEnabledKey, Label: msgCentralized9CF6E9205C2AEA96, Enabled: true},
		msgCentralizedF73C8E73EA633ECC: {SettingKey: antiBioLinkEnabledKey, Label: msgCentralized9CF6E9205C2AEA96},
		msgCentralized33367DD0A0246158: {SettingKey: antiBioLinkEnabledKey, Label: msgCentralized9CF6E9205C2AEA96},
		"lock tabchi":                  {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5, Enabled: true},
		"unlock tabchi":                {SettingKey: antiTabchiEnabledKey, Label: msgCentralizedAAF21A4BD72524C5},
		"lock advertiser":              {SettingKey: antiAdvertiserEnabledKey, Label: msgCentralizedEDD9CB51D92DFAA9, Enabled: true},
		"unlock advertiser":            {SettingKey: antiAdvertiserEnabledKey, Label: msgCentralizedEDD9CB51D92DFAA9},
		"lock bio":                     {SettingKey: antiBioLinkEnabledKey, Label: msgCentralized9CF6E9205C2AEA96, Enabled: true},
		"unlock bio":                   {SettingKey: antiBioLinkEnabledKey, Label: msgCentralized9CF6E9205C2AEA96},
		"lock bio link":                {SettingKey: antiBioLinkEnabledKey, Label: msgCentralized9CF6E9205C2AEA96, Enabled: true},
		"unlock bio link":              {SettingKey: antiBioLinkEnabledKey, Label: msgCentralized9CF6E9205C2AEA96},
	}
	result, ok := commands[command]
	return result, ok
}

// handleAntiTabchiCommand is the text-command counterpart of the panel. It
// persists only the selected switch and posts a short-lived group notice.
func (h *Handler) handleAntiTabchiCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseAntiTabchiCommand(c.Message().Text)
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, c.Send(msgCentralizedC1FEE5D1F9A1FDCD)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, c.Send(msgCentralized24CEFE74F38CF983)
	}
	repo := NewModerationRepository(db)
	value, state := "off", msgHandleCreatorFlow33
	if command.Enabled {
		value, state = "on", msgHandleCreatorFlow32
	}
	if err := repo.setGroupSetting(ctx, command.SettingKey, value); err != nil {
		return true, c.Send(msgCentralized3B9AF81EDD105E57)
	}
	if command.SettingKey == antiTabchiEnabledKey && command.Enabled &&
		advancedSetting(ctx, repo, antiTabchiActionKey, "") == "" {
		if err := repo.setGroupSetting(ctx, antiTabchiActionKey, "mute"); err != nil {
			return true, c.Send(msgCentralized3156E6F31B47184E)
		}
	}
	detail := msgCentralized44E8C8A59D92B04B
	if command.Enabled {
		detail = msgCentralizedB9B7F9EE2F398D35
	}
	notice := msgCentralized6E26FF16725A1DAD + command.Label + " " + state + msgCentralized2B986FD694FA0637 + detail + "\n\n🐺 Wolf Security"
	return true, h.sendAntiTabchiNotice(c.Chat(), notice)
}

func antiTabchiMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	enabled := advancedSettingOn(ctx, repo, antiTabchiEnabledKey)
	adEnabled := advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey)
	bioEnabled := advancedSettingOn(ctx, repo, antiBioLinkEnabledKey)
	main := m.Data(msgCentralized29602D8AC62B3C6E, "ga:anti-tabchi:toggle", "")
	ad := m.Data(msgCentralized47E53908DA33D4BE, "ga:anti-tabchi:advertiser", "")
	bio := m.Data(msgCentralized749DAC6DCE3A080B, "ga:anti-tabchi:bio", "")
	if enabled {
		main.Text = msgCentralizedC638DF4834A78A0F
		main.Style = tele.ButtonStyleSuccess
	} else {
		main.Style = tele.ButtonStylePrimary
	}
	if adEnabled {
		ad.Text = msgCentralizedC8D48A4EF2811EDF
		ad.Style = tele.ButtonStyleSuccess
	} else {
		ad.Style = tele.ButtonStylePrimary
	}
	if bioEnabled {
		bio.Text = msgCentralized8EDA43E7F5A4345A
		bio.Style = tele.ButtonStyleSuccess
	} else {
		bio.Style = tele.ButtonStylePrimary
	}
	rows := []tele.Row{m.Row(main), m.Row(ad, bio)}
	if enabled {
		action := advancedSetting(ctx, repo, antiTabchiActionKey, "mute")
		label := msgCentralized854E18D4348C2740
		if action == "ban" {
			label = msgCentralized7417FD5FC1B95725
		}
		btn := m.Data(label, "ga:anti-tabchi:action", "")
		btn.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(btn))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:anti-tabchi:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) showAntiTabchi(c tele.Context) error {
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
	body := msgCentralizedAA59E21A1C7403D2 +
		msgCentralized1A9BC9EA41E411AC +
		msgCentralizedA2C7095CA26FA263 +
		msgCentralized152BECA0BAA0E625 +
		msgCentralized92DBDB63FE039E6B
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: antiTabchiMarkup(ctx, repo)})
}

func (h *Handler) handleAntiTabchiCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	if data == "ga:anti-tabchi:back" {
		return h.showAdvancedSettings(c)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB734529E7E0854DA})
	}
	repo := NewModerationRepository(db)
	switch data {
	case "ga:anti-tabchi:toggle":
		value := "on"
		if advancedSettingOn(ctx, repo, antiTabchiEnabledKey) {
			value = "off"
		} else if advancedSetting(ctx, repo, antiTabchiActionKey, "") == "" {
			if err = repo.setGroupSetting(ctx, antiTabchiActionKey, "mute"); err != nil {
				break
			}
		}
		err = repo.setGroupSetting(ctx, antiTabchiEnabledKey, value)
	case "ga:anti-tabchi:advertiser":
		value := "on"
		if advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey) {
			value = "off"
		}
		err = repo.setGroupSetting(ctx, antiAdvertiserEnabledKey, value)
	case "ga:anti-tabchi:bio":
		value := "on"
		if advancedSettingOn(ctx, repo, antiBioLinkEnabledKey) {
			value = "off"
		}
		err = repo.setGroupSetting(ctx, antiBioLinkEnabledKey, value)
	case "ga:anti-tabchi:action":
		value := "ban"
		if advancedSetting(ctx, repo, antiTabchiActionKey, "mute") == "ban" {
			value = "mute"
		}
		err = repo.setGroupSetting(ctx, antiTabchiActionKey, value)
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized9791BFBCADA06843})
	}
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
	}
	if err := c.Respond(); err != nil {
		return err
	}
	return h.showAntiTabchi(c)
}

func (h *Handler) sendAntiTabchiNotice(chat *tele.Chat, body string) error {
	if chat == nil {
		return nil
	}
	msg, err := h.bot.Send(chat, ensureRTL(body), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(msg, 30*time.Second)
	return nil
}

func (h *Handler) ensureAntiTabchiTables(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS anti_tabchi_tracked_messages (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
		user_id BIGINT NOT NULL,
		message_id BIGINT NOT NULL,
		message_text TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE KEY uq_anti_tabchi_message (message_id),
		INDEX idx_anti_tabchi_user_time (user_id, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

func antiTabchiScore(text string, advertiserLock bool) (int, string) {
	normalized := normalizeFilterText(text)
	if normalized == "" {
		return 0, ""
	}
	score, reason := 0, ""
	if antiTabchiInvitePattern.MatchString(normalized) {
		score, reason = 4, msgCentralized4BC5618E4DA31718
	}
	urls := antiTabchiURLPattern.FindAllString(normalized, -1)
	if len(urls) >= 2 {
		score += 2
		reason = msgCentralizedDB209B3865B820FC
	}
	if len(urls) > 0 && antiTabchiPromoPattern.MatchString(normalized) {
		score += 3
		reason = msgCentralized595F7F70845839EF
	}
	if advertiserLock && len(urls) > 0 {
		score += 2
		if reason == "" {
			reason = msgCentralizedBE84656E03746539
		}
	}
	return score, reason
}

func (h *Handler) antiTabchiExempt(ctx context.Context, groupID, userID int64, repo *ModerationRepository) bool {
	if isSuperOwnerID(userID, h.cfg.SuperOwnerID) {
		return true
	}
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active && owner.TelegramID == userID {
		return true
	}
	if ok, err := repo.IsBotOwner(ctx, userID); err == nil && ok {
		return true
	}
	if ok, err := repo.IsAdmin(ctx, userID); err == nil && ok {
		return true
	}
	// Special users are intentionally subject to anti-tabchi enforcement.
	return false
}

func (h *Handler) trackAntiTabchiMessage(ctx context.Context, db *sql.DB, userID int64, msg *tele.Message) error {
	if msg == nil {
		return nil
	}
	body := strings.TrimSpace(msg.Text)
	if body == "" {
		body = strings.TrimSpace(msg.Caption)
	}
	_, err := db.ExecContext(ctx, `INSERT INTO anti_tabchi_tracked_messages (user_id,message_id,message_text)
		VALUES (?,?,?) ON DUPLICATE KEY UPDATE message_text=VALUES(message_text)`, userID, msg.ID, body)
	return err
}

func (h *Handler) deleteTrackedAntiTabchiAds(ctx context.Context, db *sql.DB, chat *tele.Chat, userID int64) {
	rows, err := db.QueryContext(ctx, `SELECT message_id,message_text FROM anti_tabchi_tracked_messages WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil {
		h.log.Warn("read anti-tabchi messages", "error", err)
		return
	}
	type item struct {
		id   int
		body string
	}
	var all []item
	for rows.Next() {
		var x item
		if rows.Scan(&x.id, &x.body) == nil {
			all = append(all, x)
		}
	}
	_ = rows.Close()
	for _, x := range all {
		if score, _ := antiTabchiScore(x.body, true); score >= 4 {
			if err := h.bot.Delete(&tele.Message{ID: x.id, Chat: chat}); err != nil {
				h.log.Debug("delete anti-tabchi message", "message_id", x.id, "error", err)
			}
		}
	}
	_, _ = db.ExecContext(ctx, `DELETE FROM anti_tabchi_tracked_messages WHERE user_id=? AND created_at < DATE_SUB(NOW(), INTERVAL 2 DAY)`, userID)
}

func (h *Handler) notifyAntiTabchiOwner(ctx context.Context, chat *tele.Chat, reason string) {
	if chat == nil {
		return
	}
	owner, err := h.owners.FindByGroupChatID(ctx, chat.ID)
	if err != nil || !owner.Active || owner.TelegramID <= 0 {
		return
	}
	member, err := h.bot.ChatMemberOf(chat, &tele.User{ID: owner.TelegramID})
	if err != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked {
		return
	}
	name := strings.TrimSpace(owner.FirstName + " " + owner.LastName)
	if name == "" {
		name = msgCentralized1C021F397503D9C3
	}
	body := "⚠️ <a href=\"tg://user?id=" + strconv.FormatInt(owner.TelegramID, 10) + "\">" + html.EscapeString(name) + msgCentralized3983B182E208DB58 + html.EscapeString(reason) + "\n\n🐺 Wolf Security"
	_ = h.sendAntiTabchiNotice(chat, body)
}

func (h *Handler) enforceAntiTabchi(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) || c.Sender().IsBot {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, antiTabchiEnabledKey) {
		return false, nil
	}
	if h.antiTabchiExempt(ctx, c.Chat().ID, c.Sender().ID, repo) {
		return false, nil
	}
	body := strings.TrimSpace(c.Message().Text)
	if body == "" {
		body = strings.TrimSpace(c.Message().Caption)
	}
	if err := h.ensureAntiTabchiTables(ctx, db); err != nil {
		h.log.Warn("prepare anti-tabchi tracking", "error", err)
		return false, nil
	}
	_ = h.trackAntiTabchiMessage(ctx, db, c.Sender().ID, c.Message())
	// The bio keyword is recognized, but the Bot API does not expose group
	// members' bios. Therefore the bio-specific check itself takes no action;
	// the independent advertiser detector below may still inspect this message.
	_ = advancedSettingOn(ctx, repo, antiBioLinkEnabledKey) && antiTabchiBioKeywordPattern.MatchString(body)
	score, reason := antiTabchiScore(body, advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey))
	if score < 4 {
		return false, nil
	}
	target := Member{TelegramID: c.Sender().ID, Username: c.Sender().Username, Name: strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName)}
	action := advancedSetting(ctx, repo, antiTabchiActionKey, "mute")
	if action == "ban" {
		_, err = h.applyBan(ctx, c.Chat().ID, repo, 0, "anti_tabchi", target, 0)
	} else {
		_, err = h.applyMute(ctx, c.Chat().ID, repo, 0, "anti_tabchi", target, 0)
	}
	if err != nil {
		h.log.Warn("anti-tabchi moderation failed", "group_id", c.Chat().ID, "user_id", target.TelegramID, "reason", reason, "error", err)
		h.notifyAntiTabchiOwner(ctx, c.Chat(), err.Error())
		return false, nil
	}
	h.deleteTrackedAntiTabchiAds(ctx, db, c.Chat(), target.TelegramID)
	actionText := msgCentralizedA44AAACED80B9E40
	if action == "ban" {
		actionText = msgCentralized4841229280204288
	}
	name := target.Name
	if name == "" && target.Username != "" {
		name = "@" + target.Username
	}
	if name == "" {
		name = msgCentralized31CB42A0C38077A3
	}
	notice := msgCentralized4DF15A8A62037D46 + html.EscapeString(name) + msgCentralized67D02494A2293AA9 + actionText + "\n\n🐺 Wolf Security"
	_ = h.sendAntiTabchiNotice(c.Chat(), notice)
	return true, nil
}

// Source: anti_treason.go
const (
	antiTreasonEnabledKey = "anti_treason_enabled"
	antiTreasonModeKey    = "anti_treason_mode"
	antiTreasonActionKey  = "anti_treason_action"
	antiTreasonMinutesKey = "anti_treason_minutes"
	antiTreasonLimitKey   = "anti_treason_limit"
)

const antiTreasonDescription = msgCentralized79AAC623C31720D8

func antiTreasonValue(ctx context.Context, repo *ModerationRepository, key, fallback string) string {
	return advancedSetting(ctx, repo, key, fallback)
}

func (h *Handler) showAntiTreason(c tele.Context) error {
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized726505CD01B434BF})
	}
	repo := NewModerationRepository(db)
	if advancedSettingOn(ctx, repo, antiTreasonEnabledKey) {
		return c.Edit(panelWidthText(antiTreasonDescription), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: antiTreasonSettingsMarkup(ctx, repo)})
	}
	return c.Edit(panelWidthText(antiTreasonDescription), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: antiTreasonOffMarkup()})
}

func antiTreasonOffMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data(msgCentralized72634F6780EEDB2A, "ga:treason:toggle", "")
	toggle.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:treason:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func antiTreasonSettingsMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 7)
	toggle := m.Data(msgCentralized55E9188D10B2D60D, "ga:treason:toggle", "")
	toggle.Style = tele.ButtonStyleSuccess
	rows = append(rows, m.Row(toggle))

	mode := antiTreasonValue(ctx, repo, antiTreasonModeKey, "simple")
	modeLabel := msgCentralized30F7B27CC7AC6533
	if mode == "smart" {
		modeLabel = msgCentralized286CD558D7DD95AA
	}
	modeBtn := m.Data(modeLabel, "ga:treason:mode", "")
	modeBtn.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(modeBtn))

	// One stateful switch button, styled like the temporary-mute action.
	action := antiTreasonValue(ctx, repo, antiTreasonActionKey, "ban")
	actionLabel := msgCentralized29616F0E74C1E94A
	if action == "mute" {
		actionLabel = msgCentralizedF316189668017A58
	}
	actionBtn := m.Data(actionLabel, "ga:treason:action", "")
	actionBtn.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(actionBtn))

	minutes, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15"))
	if minutes < 5 {
		minutes = 15
	}
	timeLabel := m.Data(fmt.Sprintf(msgCentralized1EAEC8D04D79624F, minutes), "ga:noop", "")
	timeLabel.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(timeLabel))
	rows = append(rows, m.Row(
		m.Data("❮❮", "ga:treason:time:-5", ""),
		m.Data("❮", "ga:treason:time:-1", ""),
		m.Data("❯", "ga:treason:time:1", ""),
		m.Data("❯❯", "ga:treason:time:5", ""),
	))

	limit, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonLimitKey, "3"))
	if limit < 3 {
		limit = 3
	}
	countLabel := m.Data(fmt.Sprintf(msgCentralizedFB8D2B3FB7DD341E, limit), "ga:noop", "")
	countLabel.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(countLabel))
	rows = append(rows, m.Row(
		m.Data("❮❮", "ga:treason:limit:-5", ""),
		m.Data("❮", "ga:treason:limit:-1", ""),
		m.Data("❯", "ga:treason:limit:1", ""),
		m.Data("❯❯", "ga:treason:limit:5", ""),
	))
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:treason:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) handleAntiTreasonCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	if data == "ga:treason:back" {
		return h.showAdvancedSettings(c)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized726505CD01B434BF})
	}
	repo := NewModerationRepository(db)
	switch data {
	case "ga:treason:toggle":
		value := "on"
		if advancedSettingOn(ctx, repo, antiTreasonEnabledKey) {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, antiTreasonEnabledKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
		}
		if value == "on" {
			for key, fallback := range map[string]string{antiTreasonModeKey: "simple", antiTreasonActionKey: "ban", antiTreasonMinutesKey: "15", antiTreasonLimitKey: "3"} {
				if advancedSetting(ctx, repo, key, "") == "" {
					if err := repo.setGroupSetting(ctx, key, fallback); err != nil {
						return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
					}
				}
			}
		}
	case "ga:treason:mode":
		value := "smart"
		if antiTreasonValue(ctx, repo, antiTreasonModeKey, "simple") == "smart" {
			value = "simple"
		}
		if err := repo.setGroupSetting(ctx, antiTreasonModeKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
		}
	case "ga:treason:action":
		value := "mute"
		if antiTreasonValue(ctx, repo, antiTreasonActionKey, "ban") == "mute" {
			value = "ban"
		}
		if err := repo.setGroupSetting(ctx, antiTreasonActionKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
		}
	default:
		if len(data) > len("ga:treason:time:") && data[:len("ga:treason:time:")] == "ga:treason:time:" {
			delta, parseErr := strconv.Atoi(data[len("ga:treason:time:"):])
			if parseErr != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
			}
			value, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15"))
			value += delta
			if value < 5 {
				value = 5
			}
			if value > 1440 {
				value = 1440
			}
			if err := repo.setGroupSetting(ctx, antiTreasonMinutesKey, strconv.Itoa(value)); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
			}
		} else if len(data) > len("ga:treason:limit:") && data[:len("ga:treason:limit:")] == "ga:treason:limit:" {
			delta, parseErr := strconv.Atoi(data[len("ga:treason:limit:"):])
			if parseErr != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized11704CC3D3099A85})
			}
			value, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonLimitKey, "3"))
			if value < 3 {
				value = 3
			}
			newValue := value + delta
			if newValue < 3 {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized59DDF86FD0C4529C, ShowAlert: true})
			}
			if newValue > 1000 {
				newValue = 1000
			}
			if err := repo.setGroupSetting(ctx, antiTreasonLimitKey, strconv.Itoa(newValue)); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized47566CB0BCE9175F})
			}
			change := delta
			if newValue-value != delta {
				change = newValue - value
			}
			changeText := fmt.Sprintf(msgCentralized3483A6DB78951FC3, change)
			if change < 0 {
				changeText = fmt.Sprintf(msgCentralized427DC6C978F0ECF3, -change)
			}
			minutes, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15"))
			if minutes < 5 {
				minutes = 15
			}
			actionName := msgCentralized4307EF561EC6BBE4
			alertText := fmt.Sprintf(msgCentralizedEC1E290629904E2E, persianDigits(changeText), persianDigits(strconv.Itoa(newValue)), persianDigits(strconv.Itoa(minutes)), actionName)
			if err := c.Respond(&tele.CallbackResponse{Text: alertText, ShowAlert: true}); err != nil {
				return err
			}
			// Refresh the settings message immediately so the updated count is visible.
			return h.showAntiTreason(c)
		} else {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized0F46898E3E72429A})
		}
	}
	return h.showAntiTreason(c)
}

func ensureAntiTreasonTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS anti_treason_actions (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
		admin_id BIGINT NOT NULL,
		target_id BIGINT NOT NULL,
		action_type VARCHAR(16) NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		INDEX idx_anti_treason_window (admin_id, created_at),
		INDEX idx_anti_treason_target (admin_id, target_id, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

func (h *Handler) recordAntiTreasonAction(ctx context.Context, groupID, adminID, targetID int64, action string) {
	if h == nil || h.bot == nil || adminID <= 0 || targetID <= 0 || adminID == targetID {
		return
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, antiTreasonEnabledKey) {
		return
	}
	if antiTreasonValue(ctx, repo, antiTreasonActionKey, "ban") != action {
		return
	}
	actor, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: adminID})
	if err != nil || actor.Role != tele.Administrator {
		return
	}
	if isSuperOwnerID(adminID, h.cfg.SuperOwnerID) {
		return
	}
	if owner, ownerErr := h.owners.FindByGroupChatID(ctx, groupID); ownerErr == nil && owner.TelegramID == adminID {
		return
	}
	if err := ensureAntiTreasonTable(ctx, db); err != nil {
		h.log.Error("create anti-treason table", "group_id", groupID, "error", err)
		return
	}
	minutes, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonMinutesKey, "15"))
	if minutes < 5 {
		minutes = 15
	}
	limit, _ := strconv.Atoi(antiTreasonValue(ctx, repo, antiTreasonLimitKey, "3"))
	if limit < 3 {
		limit = 3
	}
	mode := antiTreasonValue(ctx, repo, antiTreasonModeKey, "simple")
	if mode == "smart" {
		var exists int
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM anti_treason_actions WHERE admin_id=? AND target_id=? AND action_type=? AND created_at >= DATE_SUB(NOW(), INTERVAL ? MINUTE)`, adminID, targetID, action, minutes).Scan(&exists)
		if exists > 0 {
			return
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO anti_treason_actions (admin_id,target_id,action_type) VALUES (?,?,?)`, adminID, targetID, action); err != nil {
		h.log.Error("record anti-treason action", "group_id", groupID, "admin_id", adminID, "error", err)
		return
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM anti_treason_actions WHERE admin_id=? AND action_type=? AND created_at >= DATE_SUB(NOW(), INTERVAL ? MINUTE)`, adminID, action, minutes).Scan(&count); err != nil {
		return
	}
	if count <= limit {
		return
	}
	if err := h.bot.Promote(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: adminID}, Rights: tele.NoRights()}); err != nil {
		h.log.Error("anti-treason demotion failed", "group_id", groupID, "admin_id", adminID, "error", err)
		return
	}
	_, _ = db.ExecContext(ctx, `DELETE FROM anti_treason_actions WHERE admin_id=?`, adminID)
	note, sendErr := h.bot.Send(&tele.Chat{ID: groupID}, fmt.Sprintf(msgCentralized46E941DE11419C9E, adminID), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if sendErr == nil {
		h.scheduleGroupMessageDeletion(note, 30*time.Second)
	}
}
