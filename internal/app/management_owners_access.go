package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Source: access_control.go
var groupAccessSchemaReady sync.Map

const (
	groupRoleMember     = "member"
	groupRoleSpecial    = "special"
	groupRoleAdmin      = "admin"
	groupRoleBotOwner   = "bot_owner"
	groupRoleGroupOwner = "group_owner"
	groupRoleSuperOwner = "super_owner"
)

func ensureGroupAccessTables(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("group database is unavailable")
	}
	if _, ok := groupAccessSchemaReady.Load(db); ok {
		return nil
	}
	queries := []string{
		`CREATE TABLE IF NOT EXISTS group_bot_owners (
			telegram_id BIGINT PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			added_by BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_group_bot_owners_username (username)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_exempt_members (
			telegram_id BIGINT PRIMARY KEY,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			added_by BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			INDEX idx_group_exempt_members_username (username)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_owner_silences (
			telegram_id BIGINT PRIMARY KEY,
			actor_id BIGINT NOT NULL,
			expires_at_unix BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_message_silences (
			telegram_id BIGINT PRIMARY KEY,
			actor_id BIGINT NOT NULL,
			expires_at_unix BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, query := range queries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("ensure group access schema: %w", err)
		}
	}
	groupAccessSchemaReady.Store(db, struct{}{})
	return nil
}

func (r *ModerationRepository) AddBotOwner(ctx context.Context, member Member, actorID int64) error {
	if member.TelegramID <= 0 || actorID <= 0 {
		return errors.New("invalid bot owner identity")
	}
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	if err := r.UpsertMember(ctx, member); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_bot_owners (telegram_id, username, display_name, added_by)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE username=VALUES(username), display_name=VALUES(display_name), added_by=VALUES(added_by)`,
		member.TelegramID, strings.TrimPrefix(member.Username, "@"), member.Name, actorID)
	return err
}

func (r *ModerationRepository) FindBotOwnerByUsername(ctx context.Context, username string) (Member, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return Member{}, err
	}
	var member Member
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id, username, display_name FROM group_bot_owners WHERE LOWER(username)=LOWER(?) LIMIT 1`, strings.TrimPrefix(strings.TrimSpace(username), "@")).Scan(&member.TelegramID, &member.Username, &member.Name)
	return member, err
}

func (r *ModerationRepository) RemoveBotOwner(ctx context.Context, userID int64) error {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM group_bot_owners WHERE telegram_id=?`, userID)
	return err
}

func (r *ModerationRepository) IsBotOwner(ctx context.Context, userID int64) (bool, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return false, err
	}
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_bot_owners WHERE telegram_id=?`, userID).Scan(&count)
	return count > 0, err
}

func (r *ModerationRepository) ClearBotOwners(ctx context.Context) (int64, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return 0, err
	}
	result, err := r.db.ExecContext(ctx, `DELETE FROM group_bot_owners`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (r *ModerationRepository) ListBotOwners(ctx context.Context, limit int) ([]Member, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `SELECT telegram_id, username, display_name FROM group_bot_owners ORDER BY created_at, telegram_id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Member
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.TelegramID, &member.Username, &member.Name); err != nil {
			return nil, err
		}
		result = append(result, member)
	}
	return result, rows.Err()
}

func (r *ModerationRepository) DeleteDepartedGroupRoles(ctx context.Context, userID int64) error {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	for _, table := range []string{"admins", "special_members", "group_bot_owners"} {
		if _, err := r.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE telegram_id=?", userID); err != nil {
			return fmt.Errorf("remove departed member role from %s: %w", table, err)
		}
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM group_owner_silences WHERE telegram_id=?`, userID)
	return err
}

func (r *ModerationRepository) SetGroupOwnerSilence(ctx context.Context, userID, actorID, expiresAt int64) error {
	if userID <= 0 || actorID <= 0 || expiresAt < 0 {
		return errors.New("invalid group owner silence")
	}
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_owner_silences (telegram_id, actor_id, expires_at_unix)
		VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE actor_id=VALUES(actor_id), expires_at_unix=VALUES(expires_at_unix)`,
		userID, actorID, expiresAt)
	return err
}

func (r *ModerationRepository) ClearGroupOwnerSilence(ctx context.Context, userID int64) error {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM group_owner_silences WHERE telegram_id=?`, userID)
	return err
}

func (r *ModerationRepository) IsGroupOwnerSilenced(ctx context.Context, userID int64) (bool, error) {
	if err := ensureGroupAccessTables(ctx, r.db); err != nil {
		return false, err
	}
	var expiresAt int64
	err := r.db.QueryRowContext(ctx, `SELECT expires_at_unix FROM group_owner_silences WHERE telegram_id=?`, userID).Scan(&expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if expiresAt > 0 && expiresAt <= time.Now().Unix() {
		_, _ = r.db.ExecContext(ctx, `DELETE FROM group_owner_silences WHERE telegram_id=?`, userID)
		return false, nil
	}
	return true, nil
}

func roleRank(role string) int {
	switch role {
	case groupRoleSuperOwner:
		return 6
	case groupRoleGroupOwner:
		return 5
	case groupRoleBotOwner:
		return 4
	case groupRoleAdmin:
		return 3
	case groupRoleSpecial:
		return 2
	default:
		return 1
	}
}

func canModerateRole(actorRole, targetRole string) bool {
	if actorRole != groupRoleSuperOwner && actorRole != groupRoleGroupOwner &&
		actorRole != groupRoleBotOwner && actorRole != groupRoleAdmin {
		return false
	}
	return actorRole != targetRole && roleRank(actorRole) > roleRank(targetRole)
}

func (h *Handler) authorizeRoleManagement(ctx context.Context, groupID, actorID int64) error {
	return h.authorizeBotCommand(ctx, groupID, actorID, botCommandCapabilityRoleManagement)
}

func (h *Handler) authorizeBotOwnerManagement(ctx context.Context, groupID, actorID int64) error {
	return h.authorizeBotCommand(ctx, groupID, actorID, botCommandCapabilityBotOwnerManagement)
}

func (h *Handler) authorizeModerationActionTarget(ctx context.Context, groupID, actorID, targetID int64, capability botCommandCapability, allowPeerMute bool) error {
	if targetID <= 0 || actorID == targetID {
		return errors.New("invalid moderation target")
	}
	targetRole, err := h.groupRole(ctx, groupID, targetID)
	if err != nil {
		return err
	}
	if actorID <= 0 {
		if targetRole != groupRoleMember {
			return errors.New("automatic moderation cannot target a group office-holder")
		}
		return nil
	}
	actorRole, err := h.groupRole(ctx, groupID, actorID)
	if err != nil {
		return err
	}
	if actorRole == groupRoleAdmin {
		allowed, permissionErr := h.botAdminHasCapability(ctx, groupID, actorID, capability)
		if permissionErr != nil {
			return permissionErr
		}
		if !allowed {
			return errors.New("the required bot admin capability is not enabled")
		}
	} else if err := h.authorizeBotCommand(ctx, groupID, actorID, botCommandCapabilityModeration); err != nil {
		return err
	}
	// The explicitly requested BotAdmin-to-BotAdmin exception applies only
	// to mute/unmute and never to ban or warning operations.
	if allowPeerMute && actorRole == groupRoleAdmin && targetRole == groupRoleAdmin {
		return nil
	}
	if !canModerateRole(actorRole, targetRole) {
		return errors.New("you cannot moderate a member with an equal or higher access level")
	}
	return nil
}

func (h *Handler) authorizeBanTarget(ctx context.Context, groupID, actorID, targetID int64) error {
	return h.authorizeModerationActionTarget(ctx, groupID, actorID, targetID, botCommandCapabilityBan, false)
}

func (h *Handler) authorizeMuteTarget(ctx context.Context, groupID, actorID, targetID int64) error {
	return h.authorizeModerationActionTarget(ctx, groupID, actorID, targetID, botCommandCapabilityMute, true)
}

func (h *Handler) authorizeWarningTarget(ctx context.Context, groupID, actorID, targetID int64) error {
	return h.authorizeModerationActionTarget(ctx, groupID, actorID, targetID, botCommandCapabilityWarn, false)
}

func (h *Handler) authorizeModerationTarget(ctx context.Context, groupID, actorID, targetID int64) error {
	// Legacy generic moderation calls are treated as ban-level actions.
	return h.authorizeBanTarget(ctx, groupID, actorID, targetID)
}
func setGroupMessageSilence(ctx context.Context, db *sql.DB, userID, actorID, expiresAt int64) error {
	if userID <= 0 || actorID <= 0 || expiresAt < 0 {
		return errors.New("invalid group message silence")
	}
	if err := ensureGroupAccessTables(ctx, db); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "INSERT INTO group_message_silences (telegram_id, actor_id, expires_at_unix) VALUES (?, ?, ?) "+
		"ON DUPLICATE KEY UPDATE actor_id=VALUES(actor_id), expires_at_unix=VALUES(expires_at_unix)", userID, actorID, expiresAt)
	return err
}

func clearGroupMessageSilence(ctx context.Context, db *sql.DB, userID int64) (bool, error) {
	if userID <= 0 {
		return false, errors.New("invalid group message silence target")
	}
	if err := ensureGroupAccessTables(ctx, db); err != nil {
		return false, err
	}
	result, err := db.ExecContext(ctx, "DELETE FROM group_message_silences WHERE telegram_id=?", userID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func (h *Handler) enforceGroupOwnerSilence(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	if err := ensureGroupAccessTables(ctx, db); err != nil {
		if h.log != nil {
			h.log.Warn("ensure group silence schema", "group_id", c.Chat().ID, "error", err)
		}
		return false, nil
	}

	owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if ownerErr == nil && owner.Active && owner.TelegramID == c.Sender().ID {
		silenced, silenceErr := NewModerationRepository(db).IsGroupOwnerSilenced(ctx, c.Sender().ID)
		if silenceErr != nil {
			return false, silenceErr
		}
		if silenced {
			if err := h.bot.Delete(c.Message()); err != nil && h.log != nil {
				h.log.Warn("delete message from silenced group owner", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
			}
			return true, nil
		}
	}

	var expiresAt int64
	silenceErr := db.QueryRowContext(ctx, "SELECT expires_at_unix FROM group_message_silences WHERE telegram_id=?", c.Sender().ID).Scan(&expiresAt)
	if silenceErr == sql.ErrNoRows {
		return false, nil
	}
	if silenceErr != nil {
		return false, silenceErr
	}
	if expiresAt > 0 && expiresAt <= time.Now().Unix() {
		_, _ = db.ExecContext(ctx, "DELETE FROM group_message_silences WHERE telegram_id=?", c.Sender().ID)
		return false, nil
	}
	if err := h.bot.Delete(c.Message()); err != nil && h.log != nil {
		h.log.Warn("delete message from muted Telegram admin", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
	}
	return true, nil
}

func isBotOwnerListCommand(raw string) bool {
	switch normalizeGroupAdminListCommand(raw) {
	case msgCentralizedC4E0B1B56E078295, msgCentralized3EE2F295EF9173E3, msgCentralized2935E41D4F63D03C, msgCentralized6DE4833B50BEF49C, "ownerlist":
		return true
	default:
		return false
	}
}

func isCleanBotOwnerListCommand(raw string) bool {
	switch normalizeGroupAdminListCommand(raw) {
	case msgCentralized55703C3C9025EAF3, msgCentralizedDBD8AB38B28121D9, "clean ownerlist":
		return true
	default:
		return false
	}
}

func (h *Handler) handleBotOwnerCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) || c.Message() == nil {
		return false, nil
	}
	raw := strings.TrimSpace(c.Message().Text)
	isList := isBotOwnerListCommand(raw)
	isClean := isCleanBotOwnerListCommand(raw)
	fields := strings.Fields(strings.TrimSpace(normalizeTelegramDigits(raw)))
	isSetOrRemove := len(fields) >= 2 && (fields[0] == msgCentralizedD98537905C3E2156 || fields[0] == msgHandleCreatorFlow17) && fields[1] == msgCentralized00D54E220675C984
	if !isList && !isClean && !isSetOrRemove {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeBotOwnerManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		if isClean {
			return true, h.replyGroup(c, msgCentralized70A8535F28D5F6E6)
		}
		return true, h.replyGroup(c, msgCentralizedD904F02BA6FC39AC)
	}
	if !h.groups.IsProvisioned(c.Chat().ID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized7B65040BEFFB4F9A)
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized0C7EA0237BBC5B91)
	}
	repo := NewModerationRepository(db)
	if isList {
		owners, err := repo.ListBotOwners(ctx, 500)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedBCA220499EAD169E)
		}
		var b strings.Builder
		b.WriteString(msgCentralized5394DC33E9916A76)
		b.WriteString(msgCentralizedA934734F6BC016CD)
		groupOwner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
		if ownerErr == nil && groupOwner.Active {
			name := strings.TrimSpace(groupOwner.FirstName + " " + groupOwner.LastName)
			fmt.Fprintf(&b, "👑 %s ﹏ <code>%d</code>\n", groupListMemberLabel(name, groupOwner.Username, groupOwner.TelegramID), groupOwner.TelegramID)
		} else {
			b.WriteString(msgCentralized7F1D924FA8598CD0)
		}
		b.WriteString("\n✎﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏\n")
		b.WriteString(msgCentralizedB41826E466CE9291)
		if len(owners) == 0 {
			b.WriteString(msgCentralized1FC96C7384AB8634)
		} else {
			for _, member := range owners {
				fmt.Fprintf(&b, "👑 %s ﹏ <code>%d</code>\n", groupListMemberLabel(member.Name, member.Username, member.TelegramID), member.TelegramID)
			}
		}
		b.WriteString(msgCentralizedCCC6DF667FF457D5)
		sent, err := h.bot.Send(c.Chat(), rightAlignGroupAdminList(ensureRTL(b.String())), &tele.SendOptions{ParseMode: tele.ModeHTML})
		if err != nil {
			return true, err
		}
		h.scheduleGroupMessageDeletion(sent, groupAdminListDeleteAfter)
		return true, nil
	}
	if isClean {
		n, err := repo.ClearBotOwners(ctx)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedEA1EEE687B22A22C)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedD67BBE7F3315E8FD, persianDigits(strconv.FormatInt(n, 10))))
	}
	if len(fields) < 2 {
		return true, h.replyGroup(c, msgCentralizedA0DD6E68E0A00978)
	}
	var target Member
	if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
		u := c.Message().ReplyTo.Sender
		target = Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
	} else if len(fields) >= 3 {
		token := strings.TrimSpace(fields[2])
		if id, parseErr := strconv.ParseInt(normalizeTelegramDigits(token), 10, 64); parseErr == nil && id > 0 {
			target, err = repo.FindMemberByID(ctx, id)
			if err != nil {
				target = Member{TelegramID: id}
			}
			if target.TelegramID == 0 {
				target.TelegramID = id
			}
		} else {
			target, err = h.resolveKnownGroupUsername(ctx, repo, c.Chat().ID, strings.TrimPrefix(token, "@"))
			if err != nil {
				return true, h.replyGroup(c, msgCentralized97107CD2B2371351)
			}
		}
	} else {
		return true, h.replyGroup(c, msgCentralized81A9F7AABAFD069B)
	}
	if target.TelegramID <= 0 {
		return true, h.replyGroup(c, msgCentralized1DD1021D7C19A651)
	}
	if target.TelegramID == h.cfg.SuperOwnerID {
		return true, h.replyGroup(c, msgCentralized039E865F20F95F39)
	}
	if owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID); ownerErr == nil && owner.TelegramID == target.TelegramID {
		return true, h.replyGroup(c, msgCentralizedFCC3E0334D8231C1)
	}
	if fields[0] == msgCentralizedD98537905C3E2156 {
		member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
		if memberErr != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
			return true, h.replyGroup(c, msgCentralized77DF9450D7A82E31)
		}
		if err := repo.AddBotOwner(ctx, target, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized96868FFAFF1E405F)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized0B264CE2B2366334, htmlEscapeMember(target)))
	}
	isBotOwner, checkErr := repo.IsBotOwner(ctx, target.TelegramID)
	if checkErr != nil {
		return true, h.replyGroup(c, msgCentralizedFE01E8396D2EF0EC)
	}
	if !isBotOwner {
		return true, h.replyGroup(c, msgCentralizedF8A52E9335F1E1FA)
	}
	if err := repo.RemoveBotOwner(ctx, target.TelegramID); err != nil {
		return true, h.replyGroup(c, msgCentralized255C5CF2647E1E0A)
	}
	return true, h.replyGroup(c, fmt.Sprintf(msgCentralized9A12D37C0DEA5463, htmlEscapeMember(target)))
}

func htmlEscapeMember(member Member) string {
	name := strings.TrimSpace(member.Name)
	if name == "" && member.Username != "" {
		name = "@" + strings.TrimPrefix(member.Username, "@")
	}
	if name == "" {
		name = strconv.FormatInt(member.TelegramID, 10)
	}
	return html.EscapeString(name)
}

// Source: command_access.go
type botCommandCapability string

const (
	botCommandCapabilityModeration         botCommandCapability = "moderation"
	botCommandCapabilityGroupLock          botCommandCapability = "group_lock"
	botCommandCapabilityAdvancedSettings   botCommandCapability = "advanced_settings"
	botCommandCapabilityRoleManagement     botCommandCapability = "role_management"
	botCommandCapabilityBotOwnerManagement botCommandCapability = "bot_owner_management"
)

const (
	botCommandCapabilityBan           botCommandCapability = "ban"
	botCommandCapabilityMute          botCommandCapability = "mute"
	botCommandCapabilityWarn          botCommandCapability = "warn"
	botCommandCapabilitySettings      botCommandCapability = "settings"
	botCommandCapabilityCleanup       botCommandCapability = "cleanup"
	botCommandCapabilityExempt        botCommandCapability = "exempt"
	botCommandCapabilityPin           botCommandCapability = "pin"
	botCommandCapabilityBotLinkChange botCommandCapability = "bot_link_change"
	botCommandCapabilityAddSpecial    botCommandCapability = "add_special"
	botCommandCapabilityBotLink       botCommandCapability = "bot_link"
	botCommandCapabilityEntertainment botCommandCapability = "entertainment"
	botCommandCapabilityEcho          botCommandCapability = "echo"
)

var botAdminCapabilityKeys = []botCommandCapability{
	botCommandCapabilityBan,
	botCommandCapabilityMute,
	botCommandCapabilityWarn,
	botCommandCapabilitySettings,
	botCommandCapabilityCleanup,
	botCommandCapabilityExempt,
	botCommandCapabilityPin,
	botCommandCapabilityBotLinkChange,
	botCommandCapabilityAddSpecial,
	botCommandCapabilityBotLink,
	botCommandCapabilityEntertainment,
	botCommandCapabilityEcho,
}

func ensureBotAdminCapabilityTable(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("group database is unavailable")
	}
	_, err := db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS bot_admin_capabilities ("+
		"telegram_id BIGINT NOT NULL, capability_key VARCHAR(64) NOT NULL, is_enabled TINYINT(1) NOT NULL DEFAULT 1, "+
		"updated_by BIGINT NOT NULL DEFAULT 0, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP, "+
		"PRIMARY KEY (telegram_id, capability_key)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4")
	return err
}

func seedBotAdminCapabilities(ctx context.Context, db *sql.DB, userID int64) error {
	if userID <= 0 {
		return errors.New("invalid bot admin ID")
	}
	if err := ensureBotAdminCapabilityTable(ctx, db); err != nil {
		return err
	}
	for _, key := range botAdminCapabilityKeys {
		if _, err := db.ExecContext(ctx, "INSERT IGNORE INTO bot_admin_capabilities (telegram_id, capability_key, is_enabled) VALUES (?, ?, 1)", userID, string(key)); err != nil {
			return err
		}
	}
	return nil
}

func readBotAdminCapability(ctx context.Context, db *sql.DB, userID int64, key string) (bool, error) {
	if err := ensureBotAdminCapabilityTable(ctx, db); err != nil {
		return false, err
	}
	var enabled bool
	err := db.QueryRowContext(ctx, "SELECT is_enabled FROM bot_admin_capabilities WHERE telegram_id=? AND capability_key=?", userID, key).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return enabled, err
}

func setBotAdminCapability(ctx context.Context, db *sql.DB, userID int64, key string, enabled bool, actorID int64) error {
	if userID <= 0 || strings.TrimSpace(key) == "" {
		return errors.New("invalid bot admin capability")
	}
	if err := ensureBotAdminCapabilityTable(ctx, db); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "INSERT INTO bot_admin_capabilities (telegram_id, capability_key, is_enabled, updated_by) VALUES (?, ?, ?, ?) "+
		"ON DUPLICATE KEY UPDATE is_enabled=VALUES(is_enabled), updated_by=VALUES(updated_by)", userID, key, enabled, actorID)
	return err
}

func (h *Handler) botAdminHasCapability(ctx context.Context, groupID, userID int64, key botCommandCapability) (bool, error) {
	if userID <= 0 || key == "" {
		return false, nil
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return false, err
	}
	return readBotAdminCapability(ctx, db, userID, string(key))
}

func (h *Handler) botAdminHasAnyCapability(ctx context.Context, groupID, userID int64, keys ...botCommandCapability) (bool, error) {
	for _, key := range keys {
		allowed, err := h.botAdminHasCapability(ctx, groupID, userID, key)
		if err != nil {
			return false, err
		}
		if allowed {
			return true, nil
		}
	}
	return false, nil
}

// botAdminCapabilityForText maps each recognized group command to one exact
// permission. Unknown management commands remain blocked for bot admins.
func botAdminCapabilityForText(raw string) botCommandCapability {
	text := strings.TrimSpace(normalizeTelegramDigits(raw))
	if text == "" {
		return ""
	}
	if isEchoCommandText(text) {
		return botCommandCapabilityEcho
	}
	if isWelcomeCommandText(text) {
		return botCommandCapabilitySettings
	}
	if isGroupCleanupTextCommand(text) {
		return botCommandCapabilityCleanup
	}
	if filterCommand := parseFilterChatCommand(text); filterCommand.Matched {
		if filterCommand.Action == "clear" {
			return botCommandCapabilityCleanup
		}
		return botCommandCapabilitySettings
	}
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 {
		return ""
	}
	command := strings.SplitN(fields[0], "@", 2)[0]
	if command == msgCentralized5BFD07218DC432CF || strings.HasPrefix(text, msgCentralized132C9B03E467E915) {
		return ""
	}
	if command == msgCentralizedF0F8CDBE37508663 || command == "/panel" || command == "settings" || command == msgCentralizedF576296FF7DA709D {
		return botCommandCapabilitySettings
	}
	if (command == msgCentralizedD98537905C3E2156 || command == msgHandleCreatorFlow17) && len(fields) >= 2 && fields[1] == msgCentralizedB78EC356043BE262 {
		return botCommandCapabilityAddSpecial
	}
	if command == msgCentralized06D85FFD7A306F16 && len(fields) >= 2 && fields[1] == msgCentralizedB78EC356043BE262 {
		return botCommandCapabilityAddSpecial
	}
	if command == msgCentralizedD214754422BE9F2D && len(fields) >= 3 && fields[1] == msgCentralized06D85FFD7A306F16 && fields[2] == msgCentralizedB78EC356043BE262 {
		return botCommandCapabilityAddSpecial
	}
	switch command {
	case "setvip", "remvip", "settempvip", "viplist":
		return botCommandCapabilityAddSpecial
	case "clean":
		if len(fields) >= 2 && strings.EqualFold(fields[1], "viplist") {
			return botCommandCapabilityAddSpecial
		}
	}
	if (command == msgCentralizedD98537905C3E2156 || command == msgHandleCreatorFlow17) && len(fields) >= 2 && fields[1] == msgCentralizedB8FDC9C9E26322D7 {
		return botCommandCapabilityExempt
	}
	if command == msgCentralized6BD8766548957FE5 || command == "pin" {
		return botCommandCapabilityPin
	}
	if command == msgCentralized350F0DC9905BF79A && len(fields) >= 3 && fields[1] == msgCentralized424324FC76C7837E && fields[2] == msgCentralizedD8D103FF7A7FEEC9 {
		return botCommandCapabilityBotLinkChange
	}
	if command == msgCentralized424324FC76C7837E && len(fields) >= 2 && fields[1] == msgCentralizedD8D103FF7A7FEEC9 {
		return botCommandCapabilityBotLink
	}
	if command == msgCentralized4C610C76EBC20126 || command == "echo" {
		return botCommandCapabilityEcho
	}
	if command == msgCentralizedFC000598A01A609D || command == "warn" || command == "remwarn" || command == "remwarns" ||
		command == "warnlist" || command == "setwarn" || command == "setwarnban" || command == "setwarnmute" ||
		(command == msgCentralized06D85FFD7A306F16 && len(fields) >= 2 && fields[1] == msgCentralizedFC000598A01A609D) ||
		(command == msgHandleCreatorFlow17 && len(fields) >= 2 && (fields[1] == msgCentralizedFC000598A01A609D || fields[1] == msgCentralized3DC8A291F7DBDBFB)) ||
		(command == msgCentralized0E7A81ECF6032C57 && len(fields) >= 2 && fields[1] == msgCentralizedFC000598A01A609D) ||
		(command == msgCentralizedD98537905C3E2156 && len(fields) >= 2 && fields[1] == msgCentralizedFC000598A01A609D) {
		return botCommandCapabilityWarn
	}
	if command == msgCentralizedE34BCD88B0D309D3 || command == "mute" || command == "silent" || command == "unmute" ||
		command == "unsilent" || command == "silentlist" || command == msgCentralized330F27D15AE19E81 ||
		(command == msgCentralized06D85FFD7A306F16 && len(fields) >= 2 && fields[1] == msgCentralizedE34BCD88B0D309D3) ||
		(command == msgHandleCreatorFlow17 && len(fields) >= 2 && (fields[1] == msgCentralizedE34BCD88B0D309D3 || fields[1] == msgCentralized330F27D15AE19E81)) {
		return botCommandCapabilityMute
	}
	if command == msgCentralized70C9BF7B42C0BFF3 || command == "ban" || command == "unban" || command == msgCentralizedF47D7B792AADE5CE ||
		command == "kick" || command == "unkick" || command == "ban+" || command == msgCentralized67A83D726D9A99CE || command == "banlist" ||
		(command == msgCentralized06D85FFD7A306F16 && len(fields) >= 2 && fields[1] == msgCentralized70C9BF7B42C0BFF3) ||
		(command == msgHandleCreatorFlow17 && len(fields) >= 2 && (fields[1] == msgCentralized70C9BF7B42C0BFF3 || fields[1] == msgCentralizedF47D7B792AADE5CE)) {
		return botCommandCapabilityBan
	}
	if command == "clean" || command == msgCentralizedD214754422BE9F2D {
		return botCommandCapabilityCleanup
	}
	if isPublicEntertainmentCommand(text) {
		return botCommandCapabilityEntertainment
	}
	return ""
}

func botAdminCapabilityForCallback(raw string) botCommandCapability {
	data := strings.TrimLeft(raw, "\f")
	if i := strings.IndexAny(data, "|\f"); i >= 0 {
		data = data[:i]
	}
	switch {
	case strings.HasPrefix(data, "ga:cleanup:"):
		return botCommandCapabilityCleanup
	case strings.HasPrefix(data, "gp:locks"), strings.HasPrefix(data, "up:"):
		return ""
	case strings.HasPrefix(data, "gp:"):
		return botCommandCapabilitySettings
	case strings.HasPrefix(data, "gl:") && strings.Contains(data, "exempt"):
		return botCommandCapabilityExempt
	case strings.HasPrefix(data, "gl:"):
		return botCommandCapabilitySettings
	case strings.HasPrefix(data, "ga:"):
		return botCommandCapabilitySettings
	default:
		return ""
	}
}

func botAdminCapabilityAllowsBroadCommand(capability botCommandCapability, grant botCommandCapability) bool {
	switch capability {
	case botCommandCapabilityEcho:
		return grant == botCommandCapabilityEcho
	case botCommandCapabilityModeration:
		return grant == botCommandCapabilityBan || grant == botCommandCapabilityMute || grant == botCommandCapabilityWarn
	case botCommandCapabilityAdvancedSettings:
		switch grant {
		case botCommandCapabilitySettings, botCommandCapabilityCleanup, botCommandCapabilityExempt,
			botCommandCapabilityPin, botCommandCapabilityBotLinkChange, botCommandCapabilityAddSpecial,
			botCommandCapabilityBotLink, botCommandCapabilityEntertainment, botCommandCapabilityEcho:
			return true
		}
	case botCommandCapabilityRoleManagement:
		return grant == botCommandCapabilityAddSpecial
	}
	return false
}

// groupRole is the single source of truth for Wolf Security roles.
// Telegram administrator/creator status is deliberately not a bot role:
// only database-registered roles grant bot privileges.
func (h *Handler) groupRole(ctx context.Context, groupID, userID int64) (string, error) {
	if h == nil || userID <= 0 || groupID == 0 {
		return groupRoleMember, nil
	}
	if isSuperOwnerID(userID, h.cfg.SuperOwnerID) {
		return groupRoleSuperOwner, nil
	}
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err == nil && owner.Active && owner.TelegramID == userID {
		return groupRoleGroupOwner, nil
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return "", err
	}
	repo := NewModerationRepository(db)
	isBotOwner, err := repo.IsBotOwner(ctx, userID)
	if err != nil {
		return "", err
	}
	if isBotOwner {
		return groupRoleBotOwner, nil
	}
	isAdmin, err := repo.IsAdmin(ctx, userID)
	if err != nil {
		return "", err
	}
	if isAdmin {
		return groupRoleAdmin, nil
	}
	var specialCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix > ?)`, userID, time.Now().Unix()).Scan(&specialCount); err != nil {
		return "", err
	}
	if specialCount > 0 {
		return groupRoleSpecial, nil
	}
	return groupRoleMember, nil
}

// Owner roles retain their built-in command capabilities. Bot admins are
// authorized only through the per-group capability grants stored below;
// Telegram-admin and special-member status never grants command privileges.
func botCommandRoleAllowed(role string, capability botCommandCapability) bool {
	if capability == botCommandCapabilityBotOwnerManagement {
		return role == groupRoleSuperOwner || role == groupRoleGroupOwner
	}
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner:
		return true
	default:
		return false
	}
}

// authorizeBotCommand is the central authorization gate for command handlers.
// It never consults Telegram admin status.
func (h *Handler) authorizeBotCommand(ctx context.Context, groupID, userID int64, capability botCommandCapability) error {
	role, err := h.groupRole(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if role == groupRoleAdmin {
		db, openErr := h.groups.Open(ctx, groupID)
		if openErr != nil {
			return openErr
		}
		if err := ensureBotAdminCapabilityTable(ctx, db); err != nil {
			return err
		}
		for _, grant := range botAdminCapabilityKeys {
			allowed, readErr := readBotAdminCapability(ctx, db, userID, string(grant))
			if readErr != nil {
				return readErr
			}
			if allowed && botAdminCapabilityAllowsBroadCommand(capability, grant) {
				return nil
			}
		}
		return errors.New("bot admin capability is not enabled for this command")
	}
	if !botCommandRoleAllowed(role, capability) {
		return errors.New("user is not authorized for this Wolf Security command")
	}
	return nil
}
func isWolfManagementCommandText(raw string) bool {
	text := strings.TrimSpace(raw)
	if text == "" {
		return false
	}
	lower := strings.ToLower(text)
	first := strings.Fields(lower)
	if len(first) > 0 {
		command := strings.SplitN(first[0], "@", 2)[0]
		if command == "/panel" || command == "/wolf_register" || command == msgCentralizedF0F8CDBE37508663 || command == msgCentralized5BFD07218DC432CF || command == msgCentralizedF576296FF7DA709D || command == "settings" {
			return true
		}
	}
	if isGroupAdminListCommand(text) || isGuideModerationCommandText(text) || isExemptCommandText(text) {
		return true
	}
	if isAutoAnswerCommandText(text) {
		return true
	}
	if isWelcomeCommandText(text) {
		return true
	}
	if isGroupMandatoryMembershipCommandText(text) {
		return true
	}
	if statsCommand, matched := parseGroupStatsCommand(text); matched && statsCommand.OwnerOnly {
		return true
	}
	if isFilterChatCommandText(text) {
		return true
	}
	if _, _, _, matched := parseGroupLockCommand(text); matched {
		return true
	}
	if parseGroupWideLockCommand(text).Matched {
		return true
	}
	if _, matched := parseAutoLockChatCommand(text); matched {
		return true
	}
	if _, matched := parseBurstChatCommand(text); matched {
		return true
	}
	if _, matched := parseAntiTabchiCommand(text); matched {
		return true
	}
	if _, matched := parseLimitLockCommand(text); matched {
		return true
	}
	if _, matched := parseTextLengthChatCommand(text); matched {
		return true
	}
	if parseMediaLockCommand(text).matched {
		return true
	}
	if _, matched := parseStrictChatCommand(text); matched {
		return true
	}
	fields := strings.Fields(normalizeTelegramDigits(text))
	return len(fields) >= 2 &&
		(fields[0] == msgCentralizedD98537905C3E2156 || fields[0] == msgHandleCreatorFlow17) &&
		fields[1] == msgCentralized00D54E220675C984
}

// silentlyBlockGroupManagementCommand stops recognized management commands
// before any handler can send an authorization error or perform side effects.
// A pending owner-only input flow is protected by the same gate.
func (h *Handler) silentlyBlockGroupManagementCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	_, hasPendingOwnerFlow := h.ownerActionFor(c.Sender().ID)
	isPendingOwnerFlow := false
	if hasPendingOwnerFlow {
		flow, ok := h.ownerActionFor(c.Sender().ID)
		isPendingOwnerFlow = ok && flow.GroupID == c.Chat().ID
	}
	capabilityCommand := botAdminCapabilityForText(c.Message().Text)
	if !isWolfManagementCommandText(c.Message().Text) && capabilityCommand == "" && !isPendingOwnerFlow {
		return false, nil
	}

	first := strings.Fields(strings.ToLower(strings.TrimSpace(c.Message().Text)))
	if len(first) > 0 && strings.SplitN(first[0], "@", 2)[0] == "/wolf_register" {
		flow, ok := h.creatorFlowFor(h.cfg.SuperOwnerID)
		if !ok || flow.Step != flowOwnerAwaitPrivateGroup {
			return true, nil
		}
		ownerID, parseErr := strconv.ParseInt(normalizeTelegramDigits(flow.Values["telegram_id"]), 10, 64)
		if parseErr != nil || ownerID <= 0 || ownerID != c.Sender().ID {
			return true, nil
		}
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		if h.log != nil {
			h.log.Warn("silently block management command after role lookup failure", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		}
		return true, nil
	}
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner:
		return false, nil
	case groupRoleAdmin:
		// Auto-answer rules are available to registered bot managers (the fourth
		// office role), but never to Telegram admins without a bot role.
		if isAutoAnswerCommandText(c.Message().Text) {
			return false, nil
		}
		// The four office roles can always manage exemption records; this
		// command family is not gated by the optional moderation capabilities.
		if isExemptCommandText(c.Message().Text) {
			return false, nil
		}
		if capabilityCommand == "" {
			return true, nil
		}
		allowed, capabilityErr := h.botAdminHasCapability(ctx, c.Chat().ID, c.Sender().ID, capabilityCommand)
		return !allowed || capabilityErr != nil, nil
	default:
		if isPendingOwnerFlow {
			h.clearOwnerAction(c.Sender().ID)
		}
		// These commands remain public for ordinary users; only registered
		// bot admins require the explicit entertainment capability above.
		if isPublicEntertainmentCommand(c.Message().Text) {
			return false, nil
		}
		return true, nil
	}
}
func (h *Handler) silentlyBlockManagementCallback(c tele.Context) (bool, error) {
	if c == nil || c.Callback() == nil || c.Chat() == nil || c.Sender() == nil {
		return false, nil
	}
	if c.Chat().Type == tele.ChatPrivate {
		data := strings.TrimLeft(c.Callback().Data, string(rune(12)))
		if i := strings.IndexAny(data, "|"+string(rune(12))); i >= 0 {
			data = data[:i]
		}
		if strings.HasPrefix(data, "gfw:pv:") {
			parts := strings.Split(data, ":")
			if len(parts) < 4 {
				return true, c.Respond(&tele.CallbackResponse{})
			}
			groupID, err := strconv.ParseInt(parts[2], 10, 64)
			if err != nil || groupID >= 0 {
				return true, c.Respond(&tele.CallbackResponse{})
			}
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			if err := h.authorizeGroupPanel(ctx, groupID, c.Sender().ID); err != nil {
				return true, c.Respond(&tele.CallbackResponse{})
			}
			return false, nil
		}
		if c.Sender().ID == h.cfg.SuperOwnerID {
			return false, nil
		}
		return true, c.Respond(&tele.CallbackResponse{})
	}
	if !isGroupChat(c.Chat()) {
		return true, c.Respond(&tele.CallbackResponse{})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		if h.log != nil {
			h.log.Warn("silently block management callback after role lookup failure", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		}
		return true, c.Respond(&tele.CallbackResponse{})
	}
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner:
		return false, nil
	case groupRoleAdmin:
		capability := botAdminCapabilityForCallback(c.Callback().Data)
		if capability == "" {
			return true, c.Respond(&tele.CallbackResponse{})
		}
		allowed, capabilityErr := h.botAdminHasCapability(ctx, c.Chat().ID, c.Sender().ID, capability)
		if capabilityErr != nil || !allowed {
			return true, c.Respond(&tele.CallbackResponse{})
		}
		return false, nil
	default:
		return true, c.Respond(&tele.CallbackResponse{})
	}
}
