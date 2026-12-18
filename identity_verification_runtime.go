package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"

	tele "gopkg.in/telebot.v4"
)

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
	if err != nil { return identityChallenge{}, err }
	b, err := rand.Int(rand.Reader, big.NewInt(20))
	if err != nil { return identityChallenge{}, err }
	op, err := rand.Int(rand.Reader, big.NewInt(2))
	if err != nil { return identityChallenge{}, err }
	left, right := int(a.Int64())+1, int(b.Int64())+1
	ch := identityChallenge{Left:left, Right:right, Operator:"+"}
	if op.Int64() == 0 {
		if right > left { left, right = right, left }
		ch.Left, ch.Right, ch.Operator = left, right, "−"
		ch.Answer = left-right
	} else {
		ch.Answer = left+right
	}
	return ch, nil
}

func identityChallengeRights() tele.Rights {
	// Keep text enabled only so the member can submit the numeric answer.
	// All media, polls and other message types remain blocked independently.
	return tele.Rights{CanSendMessages:true, Independent:true}
}

func identityChallengeText(ch identityChallenge) string {
	return fmt.Sprintf("🔐 <b>تأیید هویت</b>\n\nبرای اثبات اینکه ربات نیستید، حاصل عبارت زیر را ارسال کنید:\n\n<b>%s %s %s = ؟</b>\n\nپاسخ را فقط به‌صورت عدد در همین گفتگو بفرستید.", persianDigits(strconv.Itoa(ch.Left)), ch.Operator, persianDigits(strconv.Itoa(ch.Right)))
}

func identityGroupChallengeText(ch identityChallenge, user *tele.User) string {
	who := "این کاربر"
	if user != nil && user.Username != "" {
		who = "@" + html.EscapeString(user.Username)
	} else if user != nil {
		who = fmt.Sprintf(`<a href="tg://user?id=%d">این کاربر</a>`, user.ID)
	}
	return strings.Replace(identityChallengeText(ch), "<b>تأیید هویت</b>", "<b>تأیید هویت "+who+"</b>", 1)
}

func ensureIdentityGroupTables(ctx context.Context, db *sql.DB) error {
	if _, ok := identityGroupSchemaReady.Load(db); ok { return nil }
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
		if _, err := db.ExecContext(ctx, q); err != nil { return fmt.Errorf("create identity verification table: %w", err) }
	}
	identityGroupSchemaReady.Store(db, struct{}{})
	return nil
}

func ensureIdentityGateTables(db *sql.DB) error {
	if _, ok := identityGateSchemaReady.Load(db); ok { return nil }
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
		if _, err := db.Exec(q); err != nil { return fmt.Errorf("create identity gate table: %w", err) }
	}
	identityGateSchemaReady.Store(db, struct{}{})
	return nil
}

func (h *Handler) identityMemberExempt(ctx context.Context, db *sql.DB, groupID int64, user *tele.User) bool {
	if user == nil || user.IsBot || isSuperOwnerID(user.ID, h.cfg.SuperOwnerID) { return true }
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active && owner.TelegramID == user.ID { return true }
	var count int
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM admins WHERE telegram_id = ?) +
		(SELECT COUNT(*) FROM special_members WHERE telegram_id = ? AND (expires_at_unix IS NULL OR expires_at_unix > ?))`,
		user.ID, user.ID, time.Now().Unix()).Scan(&count); err == nil && count > 0 { return true }
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID:groupID}, user)
	return err == nil && member != nil && (member.Role == tele.Creator || member.Role == tele.Administrator)
}

func (h *Handler) handleGroupIdentityVerification(c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot { return false, nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil { return false, nil }
	repo := NewModerationRepository(db)
	if blocked, gateErr := h.enforceGroupMandatoryMembership(c, ctx, db); blocked || gateErr != nil {
		return blocked, gateErr
	}
	if !advancedSettingOn(ctx, repo, identityGroupEnabledKey) { return false, nil }
	if err := ensureIdentityGroupTables(ctx, db); err != nil {
		h.log.Error("prepare identity verification", "group_id", c.Chat().ID, "error", err)
		return true, nil
	}
	if h.identityMemberExempt(ctx, db, c.Chat().ID, c.Sender()) { return false, nil }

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
						if sent, sendErr := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode:tele.ModeHTML}); sendErr == nil {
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
					if err := h.bot.Restrict(c.Chat(), &tele.ChatMember{User:c.Sender(), Rights:rightsFromMuteSnapshot(snapshot)}); err != nil {
						h.log.Error("restore permissions after identity verification", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
						_ = h.bot.Delete(msg)
						return true, nil
					}
				}
				_, _ = db.ExecContext(ctx, `INSERT INTO identity_verified_members (user_id) VALUES (?) ON DUPLICATE KEY UPDATE verified_at=CURRENT_TIMESTAMP`, c.Sender().ID)
				_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, c.Sender().ID)
				_ = h.bot.Delete(msg)
				if promptID > 0 { _ = h.bot.Delete(&tele.Message{ID:int(promptID), Chat:c.Chat()}) }
				notice, sendErr := h.bot.Send(c.Chat(), " هویت شما تأیید شد. اکنون می‌توانید طبق دسترسی‌های قبلی خود در گروه فعالیت کنید. ✅")
				if sendErr == nil { h.scheduleGroupMessageDeletion(notice, 30*time.Second) }
				return true, nil
			}
			_ = h.bot.Delete(msg)
			ch, genErr := newIdentityChallenge()
			if genErr != nil { return true, nil }
			sent, sendErr := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode:tele.ModeHTML})
			if sendErr != nil { return true, nil }
			_, _ = db.ExecContext(ctx, `UPDATE identity_verification_sessions SET answer=?, prompt_message_id=? WHERE user_id=?`, ch.Answer, sent.ID, c.Sender().ID)
			if promptID > 0 { _ = h.bot.Delete(&tele.Message{ID:int(promptID), Chat:c.Chat()}) }
			return true, nil
		}
		_ = h.bot.Delete(msg)
		if promptID == 0 {
			if ch, genErr := newIdentityChallenge(); genErr == nil {
				if sent, sendErr := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode:tele.ModeHTML}); sendErr == nil {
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
	if err != nil { _ = h.bot.Delete(msg); return true, nil }
	data, err := json.Marshal(snapshot)
	if err != nil { _ = h.bot.Delete(msg); return true, nil }
	_, err = db.ExecContext(ctx, `INSERT IGNORE INTO identity_verification_sessions (user_id, permissions_json, answer) VALUES (?, ?, ?)`, c.Sender().ID, string(data), ch.Answer)
	if err != nil { _ = h.bot.Delete(msg); return true, nil }
	if err := h.bot.Restrict(c.Chat(), &tele.ChatMember{User:c.Sender(), RestrictedUntil:tele.Forever(), Rights:identityChallengeRights()}); err != nil {
		_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, c.Sender().ID)
		h.log.Error("restrict unverified group member", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		_ = h.bot.Delete(msg)
		return true, nil
	}
	_ = h.bot.Delete(msg)
	sent, err := h.bot.Send(c.Chat(), identityGroupChallengeText(ch, c.Sender()), &tele.SendOptions{ParseMode:tele.ModeHTML})
	if err != nil {
		muteSnapshot, muteErr := repo.FindMutePermissionSnapshot(ctx, c.Sender().ID)
		if muteErr == nil && muteSnapshot == nil { _ = h.bot.Restrict(c.Chat(), &tele.ChatMember{User:c.Sender(), Rights:rightsFromMuteSnapshot(snapshot)}) }
		_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, c.Sender().ID)
		h.log.Error("send identity challenge", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		return true, nil
	}
	_, _ = db.ExecContext(ctx, `UPDATE identity_verification_sessions SET prompt_message_id=? WHERE user_id=?`, sent.ID, c.Sender().ID)
	return true, nil
}

func (h *Handler) disableGroupIdentityVerificationForChat(ctx context.Context, groupID int64, db *sql.DB) error {
	if err := ensureIdentityGroupTables(ctx, db); err != nil { return err }
	rows, err := db.QueryContext(ctx, `SELECT user_id, permissions_json, prompt_message_id FROM identity_verification_sessions`)
	if err != nil { return err }
	type pending struct { userID int64; data string; prompt int64 }
	var all []pending
	for rows.Next() {
		var item pending
		if err := rows.Scan(&item.userID, &item.data, &item.prompt); err != nil { rows.Close(); return err }
		all = append(all, item)
	}
	if err := rows.Err(); err != nil { rows.Close(); return err }
	rows.Close()
	repo := NewModerationRepository(db)
	for _, item := range all {
		if item.prompt > 0 { _ = h.bot.Delete(&tele.Message{ID:int(item.prompt), Chat:&tele.Chat{ID:groupID}}) }
		var snapshot MutePermissionSnapshot
		if err := json.Unmarshal([]byte(item.data), &snapshot); err != nil {
			return fmt.Errorf("decode identity permission snapshot for user %d: %w", item.userID, err)
		}
		muted, err := repo.FindMutePermissionSnapshot(ctx, item.userID)
		if err != nil { return fmt.Errorf("check mute snapshot for user %d: %w", item.userID, err) }
		if muted != nil { continue }
		if err := h.bot.Restrict(&tele.Chat{ID:groupID}, &tele.ChatMember{User:&tele.User{ID:item.userID}, Rights:rightsFromMuteSnapshot(snapshot)}); err != nil {
			return fmt.Errorf("restore user %d after disabling identity verification: %w", item.userID, err)
		}
	}
	_, err = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions`)
	return err
}

func (h *Handler) beginIdentityGate(c tele.Context, payload string) error {
	raw := strings.TrimPrefix(payload, "gate_")
	groupID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || groupID >= 0 { return c.Send("⚠️ لینک درگاه ورودی نامعتبر است.") }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	groupDB, err := h.groups.Open(ctx, groupID)
	if err != nil || !advancedSettingOn(ctx, NewModerationRepository(groupDB), identityIncomingEnabledKey) {
		return c.Send("⚠️ درگاه ورودی این گروه در دسترس نیست یا غیرفعال شده است.")
	}
	if err := ensureIdentityGateTables(h.owners.db); err != nil { return c.Send("⚠️ آماده‌سازی درگاه ورودی ناموفق بود.") }
	ch, err := newIdentityChallenge()
	if err != nil { return c.Send("⚠️ ساخت پرسش تأیید هویت ناموفق بود.") }
	_, err = h.owners.db.ExecContext(ctx, `INSERT INTO identity_gate_challenges (user_id, group_id, answer, expires_at) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE group_id=VALUES(group_id), answer=VALUES(answer), expires_at=VALUES(expires_at)`, c.Sender().ID, groupID, ch.Answer, time.Now().Add(identityGateLifetime).Unix())
	if err != nil { return c.Send("⚠️ ذخیره درخواست تأیید هویت ناموفق بود.") }
	return c.Send(identityChallengeText(ch), &tele.SendOptions{ParseMode:tele.ModeHTML})
}

func (h *Handler) handleIdentityGateAnswer(c tele.Context) (bool, error) {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil || c.Message() == nil { return false, nil }
	if err := ensureIdentityGateTables(h.owners.db); err != nil { return false, nil }
	var groupID, answer, expires int64
	err := h.owners.db.QueryRow(`SELECT group_id, answer, expires_at FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID).Scan(&groupID, &answer, &expires)
	if err == sql.ErrNoRows { return false, nil }
	if err != nil { return true, c.Send("⚠️ دریافت وضعیت تأیید هویت ناموفق بود.") }
	if time.Now().Unix() > expires {
		_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID)
		return true, c.Send("⌛ زمان این پرسش تمام شده است. دوباره از لینک درگاه گروه وارد شوید.")
	}
	value, parseErr := strconv.Atoi(strings.TrimSpace(normalizeTelegramDigits(c.Text())))
	if parseErr != nil || int64(value) != answer {
		ch, genErr := newIdentityChallenge()
		if genErr != nil { return true, c.Send("⚠️ ساخت پرسش جدید ناموفق بود.") }
		_, _ = h.owners.db.Exec(`UPDATE identity_gate_challenges SET answer=?, expires_at=? WHERE user_id=?`, ch.Answer, time.Now().Add(identityGateLifetime).Unix(), c.Sender().ID)
		return true, c.Send(identityChallengeText(ch), &tele.SendOptions{ParseMode:tele.ModeHTML})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	groupDB, err := h.groups.Open(ctx, groupID)
	if err != nil || !advancedSettingOn(ctx, NewModerationRepository(groupDB), identityIncomingEnabledKey) {
		_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID)
		return true, c.Send("⚠️ درگاه ورودی این گروه غیرفعال شده است.")
	}
	link, err := h.bot.CreateInviteLink(&tele.Chat{ID:groupID}, &tele.ChatInviteLink{JoinRequest:true, ExpireUnixtime:time.Now().Add(identityGateLifetime).Unix(), Name:"Wolf Security identity gate"})
	if err != nil {
		h.log.Error("create identity gate invite", "group_id", groupID, "user_id", c.Sender().ID, "error", err)
		return true, c.Send("⚠️ ساخت لینک ورود ناموفق بود. لطفاً پاسخ را دوباره ارسال کنید.")
	}
	_, err = h.owners.db.Exec(`INSERT INTO identity_gate_invites (invite_link, group_id, user_id, expires_at) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE group_id=VALUES(group_id), user_id=VALUES(user_id), expires_at=VALUES(expires_at)`, link.InviteLink, groupID, c.Sender().ID, time.Now().Add(identityGateLifetime).Unix())
	if err != nil {
		_, _ = h.bot.RevokeInviteLink(&tele.Chat{ID:groupID}, link.InviteLink)
		return true, c.Send("⚠️ ثبت لینک ورود ناموفق بود.")
	}
	_, _ = h.owners.db.Exec(`DELETE FROM identity_gate_challenges WHERE user_id=?`, c.Sender().ID)
	return true, c.Send(" هویت شما تأیید شد. برای ارسال درخواست ورود به گروه، روی لینک زیر بزنید: ✅\n"+link.InviteLink)
}

func (h *Handler) handleIdentityGateJoinRequest(c tele.Context) error {
	req := c.ChatJoinRequest()
	if req == nil || req.Chat == nil || req.Sender == nil || req.InviteLink == nil { return nil }
	if err := ensureIdentityGateTables(h.owners.db); err != nil { return nil }
	var groupID, userID, expires int64
	err := h.owners.db.QueryRow(`SELECT group_id, user_id, expires_at FROM identity_gate_invites WHERE invite_link=?`, req.InviteLink.InviteLink).Scan(&groupID, &userID, &expires)
	if err == sql.ErrNoRows { return nil }
	if err != nil { return nil }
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
	if err := ensureIdentityGateTables(h.owners.db); err != nil { return err }
	rows, err := h.owners.db.QueryContext(ctx, `SELECT invite_link FROM identity_gate_invites WHERE group_id=?`, groupID)
	if err != nil { return err }
	var links []string
	for rows.Next() {
		var link string
		if err := rows.Scan(&link); err != nil { rows.Close(); return err }
		links = append(links, link)
	}
	if err := rows.Err(); err != nil { rows.Close(); return err }
	rows.Close()
	for _, link := range links { _, _ = h.bot.RevokeInviteLink(&tele.Chat{ID:groupID}, link) }
	if _, err := h.owners.db.ExecContext(ctx, `DELETE FROM identity_gate_invites WHERE group_id=?`, groupID); err != nil { return err }
	_, err = h.owners.db.ExecContext(ctx, `DELETE FROM identity_gate_challenges WHERE group_id=?`, groupID)
	return err
}

func (h *Handler) identityIncomingInfoText(groupID int64) string {
	if h.bot.Me == nil || strings.TrimSpace(h.bot.Me.Username) == "" {
		return identityIncomingInfo + "\n\n⚠️ نام کاربری ربات برای ساخت لینک در دسترس نیست."
	}
	link := fmt.Sprintf("https://t.me/%s?start=gate_%d", strings.TrimPrefix(h.bot.Me.Username, "@"), groupID)
	return strings.TrimSuffix(identityIncomingInfo, "لینک اختصاصی پس از راه‌اندازی فرایند کپچا در این قسمت نمایش داده می‌شود.") + link
}
