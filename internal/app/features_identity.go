package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Source: identity_verification.go
const (
	identityGroupEnabledKey    = "identity_verification_group_enabled"
	identityIncomingEnabledKey = "identity_verification_incoming_enabled"
	identityVerificationInfo   = msgCentralized1AFD80CBB0516306
	identityIncomingInfo       = msgCentralized66D0CE0B16529174
)

func (h *Handler) showIdentityVerification(c tele.Context) error {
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
	return c.Edit(panelWidthText(identityVerificationInfo), &tele.SendOptions{ReplyMarkup: identityVerificationMarkup(ctx, repo)})
}

func identityVerificationMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	groupOn := advancedSettingOn(ctx, repo, identityGroupEnabledKey)
	incomingOn := advancedSettingOn(ctx, repo, identityIncomingEnabledKey)

	groupLabel := msgCentralizedEBF175ED086E7310
	groupStyle := tele.ButtonStylePrimary
	if groupOn {
		groupLabel = msgCentralizedE88139E4C715AB31
		groupStyle = tele.ButtonStyleSuccess
	}
	group := m.Data(groupLabel, "ga:id:group", "")
	group.Style = groupStyle

	incomingLabel := msgCentralizedF556BE31CBEE6797
	incomingStyle := tele.ButtonStylePrimary
	if incomingOn {
		incomingLabel = msgCentralizedCD9AA2C9788DC17E
		incomingStyle = tele.ButtonStyleSuccess
	}
	incoming := m.Data(incomingLabel, "ga:id:incoming", "")
	incoming.Style = incomingStyle

	rows := []tele.Row{m.Row(group), m.Row(incoming)}
	if incomingOn {
		gate := m.Data(msgCentralized791E03D01078D41E, "ga:id:gate", "")
		gate.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(gate))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:id:advanced", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) toggleIdentityVerification(c tele.Context, key string, showIncomingDetails bool) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if key != identityGroupEnabledKey && key != identityIncomingEnabledKey {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized95FAB53EF48893B5})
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
	value := "on"
	if advancedSettingOn(ctx, repo, key) {
		value = "off"
	}
	if key == identityIncomingEnabledKey && value == "off" {
		if err := h.disableIdentityIncomingGate(ctx, c.Chat().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized3558461907E61FAB})
		}
	}
	if key == identityGroupEnabledKey {
		if err := ensureIdentityGroupTables(ctx, db); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized1FA177F5585B5E22})
		}
		if value == "off" {
			if err := h.disableGroupIdentityVerificationForChat(ctx, c.Chat().ID, db); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE0C1D84986687891})
			}
		}
	}
	if err := repo.setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
	}
	if key == identityGroupEnabledKey && value == "on" {
		_, _ = db.ExecContext(ctx, "DELETE FROM identity_verified_members")
	}
	if value == "on" && showIncomingDetails {
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedB37BB8244196CC51}); err != nil {
			return err
		}
		return c.Edit(panelWidthText(h.identityIncomingInfoText(c.Chat().ID)), &tele.SendOptions{ReplyMarkup: identityIncomingInfoMarkup()})
	}
	if value == "off" && showIncomingDetails {
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized2C4C7733059A15AC}); err != nil {
			return err
		}
		return c.Edit(panelWidthText(identityVerificationInfo), &tele.SendOptions{ReplyMarkup: identityVerificationMarkup(ctx, repo)})
	}
	if value == "on" {
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized6CD9404CC863ABB4}); err != nil {
			return err
		}
	} else {
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralized2808EE026E14016B}); err != nil {
			return err
		}
	}
	return c.Edit(panelWidthText(identityVerificationInfo), &tele.SendOptions{ReplyMarkup: identityVerificationMarkup(ctx, repo)})
}

func (h *Handler) showIdentityIncomingInfo(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	return c.Edit(panelWidthText(h.identityIncomingInfoText(c.Chat().ID)), &tele.SendOptions{ReplyMarkup: identityIncomingInfoMarkup()})
}

func identityIncomingInfoMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:id:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(back))
	return m
}

// Source: identity_verification_runtime.go
const identityGateLifetime = 15 * time.Minute

var identityGroupSchemaReady sync.Map
var identityGateSchemaReady sync.Map

type identityChallenge struct {
	Left     int
	Right    int
	Operator string
	Answer   int
}

func newIdentityChallenge() (identityChallenge, error) {
	a, err := rand.Int(rand.Reader, big.NewInt(20))
	if err != nil {
		return identityChallenge{}, err
	}
	b, err := rand.Int(rand.Reader, big.NewInt(20))
	if err != nil {
		return identityChallenge{}, err
	}
	op, err := rand.Int(rand.Reader, big.NewInt(2))
	if err != nil {
		return identityChallenge{}, err
	}
	left, right := int(a.Int64())+1, int(b.Int64())+1
	ch := identityChallenge{Left: left, Right: right, Operator: "+"}
	if op.Int64() == 0 {
		if right > left {
			left, right = right, left
		}
		ch.Left, ch.Right, ch.Operator = left, right, "−"
		ch.Answer = left - right
	} else {
		ch.Answer = left + right
	}
	return ch, nil
}

func identityChallengeRights() tele.Rights {
	// Keep text enabled only so the member can submit the numeric answer.
	// All media, polls and other message types remain blocked independently.
	return tele.Rights{CanSendMessages: true, Independent: true}
}

func identityChallengeText(ch identityChallenge) string {
	return fmt.Sprintf(msgCentralizedE3160FC10070BEC4, persianDigits(strconv.Itoa(ch.Left)), ch.Operator, persianDigits(strconv.Itoa(ch.Right)))
}

func identityGroupChallengeText(ch identityChallenge, user *tele.User) string {
	who := msgCentralizedE1B8309F9685E772
	if user != nil && user.Username != "" {
		who = "@" + html.EscapeString(user.Username)
	} else if user != nil {
		who = fmt.Sprintf(msgCentralized1029906BD8D655B3, user.ID)
	}
	return strings.Replace(identityChallengeText(ch), msgCentralizedC28AE115FA125B0F, msgCentralizedD89090020B7C5D80+who+"</b>", 1)
}

func ensureIdentityGroupTables(ctx context.Context, db *sql.DB) error {
	if _, ok := identityGroupSchemaReady.Load(db); ok {
		return nil
	}
	queries := []string{
		`CREATE TABLE IF NOT EXISTS identity_verification_sessions (
			user_id BIGINT NOT NULL PRIMARY KEY,
			permissions_json LONGTEXT NOT NULL,
			answer INT NOT NULL,
			prompt_message_id BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS identity_verified_members (
			user_id BIGINT NOT NULL PRIMARY KEY,
			verified_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, q := range queries {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("create identity verification table: %w", err)
		}
	}
	identityGroupSchemaReady.Store(db, struct{}{})
	return nil
}

func ensureIdentityGateTables(db *sql.DB) error {
	if _, ok := identityGateSchemaReady.Load(db); ok {
		return nil
	}
	queries := []string{
		`CREATE TABLE IF NOT EXISTS identity_gate_challenges (
			user_id BIGINT NOT NULL PRIMARY KEY,
			group_id BIGINT NOT NULL,
			answer INT NOT NULL,
			expires_at BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS identity_gate_invites (
			invite_link VARCHAR(255) NOT NULL PRIMARY KEY,
			group_id BIGINT NOT NULL,
			user_id BIGINT NOT NULL,
			expires_at BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_identity_gate_user (user_id, group_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			return fmt.Errorf("create identity gate table: %w", err)
		}
	}
	identityGateSchemaReady.Store(db, struct{}{})
	return nil
}

func (h *Handler) identityMemberExempt(ctx context.Context, db *sql.DB, groupID int64, user *tele.User) bool {
	if user == nil || user.IsBot || isSuperOwnerID(user.ID, h.cfg.SuperOwnerID) {
		return true
	}
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active && owner.TelegramID == user.ID {
		return true
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM admins WHERE telegram_id = ?) +
		(SELECT COUNT(*) FROM special_members WHERE telegram_id = ? AND (expires_at_unix IS NULL OR expires_at_unix > ?))`,
		user.ID, user.ID, time.Now().Unix()).Scan(&count); err == nil && count > 0 {
		return true
	}
	return false
}

func (h *Handler) handleGroupIdentityVerification(c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if blocked, gateErr := h.enforceGroupMandatoryMembership(c, ctx, db); blocked || gateErr != nil {
		return blocked, gateErr
	}
	if !advancedSettingOn(ctx, repo, identityGroupEnabledKey) {
		return false, nil
	}
	if err := ensureIdentityGroupTables(ctx, db); err != nil {
		h.log.Error("prepare identity verification", "group_id", c.Chat().ID, "error", err)
		return true, nil
	}
	if h.identityMemberExempt(ctx, db, c.Chat().ID, c.Sender()) {
		return false, nil
	}

	var verified int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM identity_verified_members WHERE user_id=?`, c.Sender().ID).Scan(&verified); err == nil && verified > 0 {
		return false, nil
	}

	var storedJSON string
	var answer, promptID int64
	sessionErr := db.QueryRowContext(ctx, `SELECT permissions_json, answer, prompt_message_id FROM identity_verification_sessions WHERE user_id=?`, c.Sender().ID).Scan(&storedJSON, &answer, &promptID)
	if sessionErr == nil {
		if msg.Text != "" {
			value, parseErr := strconv.Atoi(strings.TrimSpace(normalizeTelegramDigits(msg.Text)))
			if parseErr != nil {
				_ = h.bot.Delete(msg)
				if promptID == 0 {
					if ch, genErr := newIdentityChallenge(); genErr == nil {
						if sent, sendErr := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr == nil {
							_, _ = db.ExecContext(ctx, `UPDATE identity_verification_sessions SET answer=?, prompt_message_id=? WHERE user_id=?`, ch.Answer, sent.ID, c.Sender().ID)
						}
					}
				}
				return true, nil
			}
			if int64(value) == answer {
				var snapshot MutePermissionSnapshot
				if err := json.Unmarshal([]byte(storedJSON), &snapshot); err != nil {
					h.log.Error("decode identity permission snapshot", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
					_ = h.bot.Delete(msg)
					return true, nil
				}
				muteSnapshot, muteErr := repo.FindMutePermissionSnapshot(ctx, c.Sender().ID)
				if muteErr != nil {
					h.log.Error("check mute before identity restore", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", muteErr)
					_ = h.bot.Delete(msg)
					return true, nil
				}
				if muteSnapshot == nil {
					if err := h.bot.Restrict(c.Chat(), &tele.ChatMember{User: c.Sender(), Rights: rightsFromMuteSnapshot(snapshot)}); err != nil {
						h.log.Error("restore permissions after identity verification", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
						_ = h.bot.Delete(msg)
						return true, nil
					}
				}
				_, _ = db.ExecContext(ctx, `INSERT INTO identity_verified_members (user_id) VALUES (?) ON DUPLICATE KEY UPDATE verified_at=CURRENT_TIMESTAMP`, c.Sender().ID)
				_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, c.Sender().ID)
				_ = h.bot.Delete(msg)
				if promptID > 0 {
					_ = h.bot.Delete(&tele.Message{ID: int(promptID), Chat: c.Chat()})
				}
				notice, sendErr := h.bot.Send(c.Chat(), msgCentralizedE51E860ADB8CB16B)
				if sendErr == nil {
					h.scheduleGroupMessageDeletion(notice, 30*time.Second)
				}
				return true, nil
			}
			_ = h.bot.Delete(msg)
			ch, genErr := newIdentityChallenge()
			if genErr != nil {
				return true, nil
			}
			sent, sendErr := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML})
			if sendErr != nil {
				return true, nil
			}
			_, _ = db.ExecContext(ctx, `UPDATE identity_verification_sessions SET answer=?, prompt_message_id=? WHERE user_id=?`, ch.Answer, sent.ID, c.Sender().ID)
			if promptID > 0 {
				_ = h.bot.Delete(&tele.Message{ID: int(promptID), Chat: c.Chat()})
			}
			return true, nil
		}
		_ = h.bot.Delete(msg)
		if promptID == 0 {
			if ch, genErr := newIdentityChallenge(); genErr == nil {
				if sent, sendErr := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr == nil {
					_, _ = db.ExecContext(ctx, `UPDATE identity_verification_sessions SET answer=?, prompt_message_id=? WHERE user_id=?`, ch.Answer, sent.ID, c.Sender().ID)
				}
			}
		}
		return true, nil
	}
	if sessionErr != sql.ErrNoRows {
		h.log.Error("read identity verification session", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", sessionErr)
		_ = h.bot.Delete(msg)
		return true, nil
	}

	member, err := h.bot.ChatMemberOf(c.Chat(), c.Sender())
	if err != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked {
		_ = h.bot.Delete(msg)
		return true, nil
	}
	snapshot, err := h.captureOriginalMemberRights(c.Chat().ID, member)
	if err != nil {
		h.log.Error("capture identity permissions", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		_ = h.bot.Delete(msg)
		return true, nil
	}
	ch, err := newIdentityChallenge()
	if err != nil {
		_ = h.bot.Delete(msg)
		return true, nil
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		_ = h.bot.Delete(msg)
		return true, nil
	}
	_, err = db.ExecContext(ctx, `INSERT IGNORE INTO identity_verification_sessions (user_id, permissions_json, answer) VALUES (?, ?, ?)`, c.Sender().ID, string(data), ch.Answer)
	if err != nil {
		_ = h.bot.Delete(msg)
		return true, nil
	}
	if err := h.bot.Restrict(c.Chat(), &tele.ChatMember{User: c.Sender(), RestrictedUntil: tele.Forever(), Rights: identityChallengeRights()}); err != nil {
		_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, c.Sender().ID)
		h.log.Error("restrict unverified group member", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		_ = h.bot.Delete(msg)
		return true, nil
	}
	_ = h.bot.Delete(msg)
	sent, err := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		muteSnapshot, muteErr := repo.FindMutePermissionSnapshot(ctx, c.Sender().ID)
		if muteErr == nil && muteSnapshot == nil {
			_ = h.bot.Restrict(c.Chat(), &tele.ChatMember{User: c.Sender(), Rights: rightsFromMuteSnapshot(snapshot)})
		}
		_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, c.Sender().ID)
		h.log.Error("send identity challenge", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		return true, nil
	}
	_, _ = db.ExecContext(ctx, `UPDATE identity_verification_sessions SET prompt_message_id=? WHERE user_id=?`, sent.ID, c.Sender().ID)
	return true, nil
}

func (h *Handler) disableGroupIdentityVerificationForChat(ctx context.Context, groupID int64, db *sql.DB) error {
	if err := ensureIdentityGroupTables(ctx, db); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT user_id, permissions_json, prompt_message_id FROM identity_verification_sessions`)
	if err != nil {
		return err
	}
	type pending struct {
		userID int64
		data   string
		prompt int64
	}
	var all []pending
	for rows.Next() {
		var item pending
		if err := rows.Scan(&item.userID, &item.data, &item.prompt); err != nil {
			rows.Close()
			return err
		}
		all = append(all, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	repo := NewModerationRepository(db)
	for _, item := range all {
		if item.prompt > 0 {
			_ = h.bot.Delete(&tele.Message{ID: int(item.prompt), Chat: &tele.Chat{ID: groupID}})
		}
		var snapshot MutePermissionSnapshot
		if err := json.Unmarshal([]byte(item.data), &snapshot); err != nil {
			return fmt.Errorf("decode identity permission snapshot for user %d: %w", item.userID, err)
		}
		muted, err := repo.FindMutePermissionSnapshot(ctx, item.userID)
		if err != nil {
			return fmt.Errorf("check mute snapshot for user %d: %w", item.userID, err)
		}
		if muted != nil {
			continue
		}
		if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: item.userID}, Rights: rightsFromMuteSnapshot(snapshot)}); err != nil {
			return fmt.Errorf("restore user %d after disabling identity verification: %w", item.userID, err)
		}
	}
	_, err = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions`)
	return err
}

func (h *Handler) beginIdentityGate(c tele.Context, payload string) error {
	raw := strings.TrimPrefix(payload, "gate_")
	groupID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || groupID >= 0 {
		return c.Send(msgCentralizedB3B86296FED44CEA)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	groupDB, err := h.groups.Open(ctx, groupID)
	if err != nil || !advancedSettingOn(ctx, NewModerationRepository(groupDB), identityIncomingEnabledKey) {
		return c.Send(msgCentralized156A7BDE86F33317)
	}
	if err := ensureIdentityGateTables(h.owners.db); err != nil {
		return c.Send(msgCentralized65067907F64035F3)
	}
	ch, err := newIdentityChallenge()
	if err != nil {
		return c.Send(msgCentralizedA514B3EC224207A3)
	}
	_, err = h.owners.db.ExecContext(ctx, `INSERT INTO identity_gate_challenges (user_id, group_id, answer, expires_at) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE group_id=VALUES(group_id), answer=VALUES(answer), expires_at=VALUES(expires_at)`, c.Sender().ID, groupID, ch.Answer, time.Now().Add(identityGateLifetime).Unix())
	if err != nil {
		return c.Send(msgCentralized16AB229109CCF1F7)
	}
	return c.Send(identityChallengeText(ch), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleIdentityGateAnswer(c tele.Context) (bool, error) {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil || c.Message() == nil {
		return false, nil
	}
	if err := ensureIdentityGateTables(h.owners.db); err != nil {
		return false, nil
	}
	var groupID, answer, expires int64
	err := h.owners.db.QueryRow(`SELECT group_id, answer, expires_at FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID).Scan(&groupID, &answer, &expires)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return true, c.Send(msgCentralizedA73E0534C8CD603A)
	}
	if time.Now().Unix() > expires {
		_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID)
		return true, c.Send(msgCentralized086A5DA199F6F668)
	}
	value, parseErr := strconv.Atoi(strings.TrimSpace(normalizeTelegramDigits(c.Text())))
	if parseErr != nil || int64(value) != answer {
		ch, genErr := newIdentityChallenge()
		if genErr != nil {
			return true, c.Send(msgCentralizedA6FFE88CC55930D0)
		}
		_, _ = h.owners.db.Exec(`UPDATE identity_gate_challenges SET answer=?, expires_at=? WHERE user_id=?`, ch.Answer, time.Now().Add(identityGateLifetime).Unix(), c.Sender().ID)
		return true, c.Send(identityChallengeText(ch), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	groupDB, err := h.groups.Open(ctx, groupID)
	if err != nil || !advancedSettingOn(ctx, NewModerationRepository(groupDB), identityIncomingEnabledKey) {
		_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID)
		return true, c.Send(msgCentralized4D737328847028ED)
	}
	link, err := h.bot.CreateInviteLink(&tele.Chat{ID: groupID}, &tele.ChatInviteLink{JoinRequest: true, ExpireUnixtime: time.Now().Add(identityGateLifetime).Unix(), Name: "Wolf Security identity gate"})
	if err != nil {
		h.log.Error("create identity gate invite", "group_id", groupID, "user_id", c.Sender().ID, "error", err)
		return true, c.Send(msgCentralized3D216974CEB5ABFB)
	}
	_, err = h.owners.db.Exec(`INSERT INTO identity_gate_invites (invite_link, group_id, user_id, expires_at) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE group_id=VALUES(group_id), user_id=VALUES(user_id), expires_at=VALUES(expires_at)`, link.InviteLink, groupID, c.Sender().ID, time.Now().Add(identityGateLifetime).Unix())
	if err != nil {
		_, _ = h.bot.RevokeInviteLink(&tele.Chat{ID: groupID}, link.InviteLink)
		return true, c.Send(msgCentralizedD5B190752D5B5B46)
	}
	_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID)
	return true, c.Send(msgCentralized156363ABF12EB6B2 + link.InviteLink)
}

func (h *Handler) handleIdentityGateJoinRequest(c tele.Context) error {
	req := c.ChatJoinRequest()
	if req == nil || req.Chat == nil || req.Sender == nil || req.InviteLink == nil {
		return nil
	}
	if err := ensureIdentityGateTables(h.owners.db); err != nil {
		return nil
	}
	var groupID, userID, expires int64
	err := h.owners.db.QueryRow(`SELECT group_id, user_id, expires_at FROM identity_gate_invites WHERE invite_link=?`, req.InviteLink.InviteLink).Scan(&groupID, &userID, &expires)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return nil
	}
	if groupID != req.Chat.ID || userID != req.Sender.ID || time.Now().Unix() > expires {
		_ = h.bot.DeclineJoinRequest(req.Chat, req.Sender)
		return nil
	}
	if err := h.bot.ApproveJoinRequest(req.Chat, req.Sender); err != nil {
		h.log.Error("approve identity gate join request", "group_id", groupID, "user_id", userID, "error", err)
		return nil
	}
	if groupDB, openErr := h.groups.Open(context.Background(), groupID); openErr == nil {
		if ensureErr := ensureIdentityGroupTables(context.Background(), groupDB); ensureErr == nil {
			_, _ = groupDB.Exec(`INSERT INTO identity_verified_members (user_id) VALUES (?) ON DUPLICATE KEY UPDATE verified_at=CURRENT_TIMESTAMP`, userID)
		}
	}
	_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_invites WHERE invite_link=?`, req.InviteLink.InviteLink)
	_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_challenges WHERE user_id=?`, userID)
	_, _ = h.bot.RevokeInviteLink(req.Chat, req.InviteLink.InviteLink)
	return nil
}

func (h *Handler) disableIdentityIncomingGate(ctx context.Context, groupID int64) error {
	if err := ensureIdentityGateTables(h.owners.db); err != nil {
		return err
	}
	rows, err := h.owners.db.QueryContext(ctx, `SELECT invite_link FROM identity_gate_invites WHERE group_id=?`, groupID)
	if err != nil {
		return err
	}
	var links []string
	for rows.Next() {
		var link string
		if err := rows.Scan(&link); err != nil {
			rows.Close()
			return err
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, link := range links {
		_, _ = h.bot.RevokeInviteLink(&tele.Chat{ID: groupID}, link)
	}
	if _, err := h.owners.db.ExecContext(ctx, `DELETE FROM identity_gate_invites WHERE group_id=?`, groupID); err != nil {
		return err
	}
	_, err = h.owners.db.ExecContext(ctx, `DELETE FROM identity_gate_challenges WHERE group_id=?`, groupID)
	return err
}

func (h *Handler) identityIncomingInfoText(groupID int64) string {
	if h.bot.Me == nil || strings.TrimSpace(h.bot.Me.Username) == "" {
		return identityIncomingInfo + msgCentralized3628F625834A276E
	}
	link := fmt.Sprintf("https://t.me/%s?start=gate_%d", strings.TrimPrefix(h.bot.Me.Username, "@"), groupID)
	return strings.TrimSuffix(identityIncomingInfo, msgCentralized73F9ED69BD13F337) + link
}
