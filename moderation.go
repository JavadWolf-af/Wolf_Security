package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"strings"
	"time"
)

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
	if member == nil || member.User == nil { return MutePermissionSnapshot{}, fmt.Errorf("دریافت وضعیت عضویت کاربر از تلگرام ناموفق بود") }
	if err := ensureIdentityGroupTables(ctx, repo.db); err != nil { return MutePermissionSnapshot{}, err }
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
		return MutePermissionSnapshot{}, fmt.Errorf("دریافت وضعیت عضویت کاربر از تلگرام ناموفق بود")
	}
	if member.Role == tele.Restricted {
		// All-false is a valid state, not evidence of an old Wolf mute.
		return muteSnapshotFromRights(member.Rights), nil
	}
	return muteSnapshotFromRights(defaults), nil
}

func (h *Handler) captureOriginalMemberRights(groupID int64, member *tele.ChatMember) (MutePermissionSnapshot, error) {
	if member == nil {
		return MutePermissionSnapshot{}, fmt.Errorf("دریافت وضعیت عضویت کاربر از تلگرام ناموفق بود")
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
