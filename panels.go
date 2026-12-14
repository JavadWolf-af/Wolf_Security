package main

import (
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	tele "gopkg.in/telebot.v4"
	"html"
	"io"
	"log/slog"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ==================== creator.go ====================
const unregisteredStartMessage = msgGlobal01

type Handler struct {
	cfg            Config
	bot            *tele.Bot
	owners         *OwnerRepository
	groups         *GroupStore
	log            *slog.Logger
	flowMu         sync.Mutex
	flows          map[int64]creatorFlow
	featureMu      sync.Mutex
	featureFlows   map[int64]creatorFeatureFlow
	restorePending map[int64]string
	ownerActionMu  sync.Mutex
	ownerActions   map[int64]ownerActionFlow

	mandatoryRecheckQueue  chan int64
	mandatoryRecheckMu     sync.Mutex
	mandatoryRecheckQueued map[int64]struct{}
	mandatoryLastPrompt    map[int64]time.Time
}

func Register(b *tele.Bot, cfg Config, owners *OwnerRepository, groups *GroupStore, logger *slog.Logger) {
	h := &Handler{
		cfg: cfg, bot: b, owners: owners, groups: groups, log: logger,
		flows: make(map[int64]creatorFlow), featureFlows: make(map[int64]creatorFeatureFlow),
		restorePending: make(map[int64]string), ownerActions: make(map[int64]ownerActionFlow),
		mandatoryRecheckQueue:  make(chan int64, 256),
		mandatoryRecheckQueued: make(map[int64]struct{}),
		mandatoryLastPrompt:    make(map[int64]time.Time),
	}
	b.Handle("/start", h.start)
	b.Handle("/wolf_register", h.registerPrivateGroupFromGroup)
	b.Handle(tele.OnText, h.panelButton)
	b.Handle(tele.OnUserJoined, h.handleGroupMembershipEvent)
	b.Handle(tele.OnUserLeft, h.handleGroupMembershipEvent)
	// chat_member events require the bot to be an administrator in each
	// mandatory destination and "chat_member" in LongPoller.AllowedUpdates.
	b.Handle(tele.OnChatMember, h.handleMandatoryChatMemberUpdate)
	b.Handle(tele.OnMedia, h.handleCreatorBroadcastMedia)
	b.Handle(tele.OnDocument, h.handleCreatorDocument)
	// Cache senders from message types that do not pass through OnText/OnMedia,
	// so usernames can be resolved without a private /start interaction.
	b.Handle(tele.OnContact, h.cacheGroupSender)
	b.Handle(tele.OnLocation, h.cacheGroupSender)
	b.Handle(tele.OnVenue, h.cacheGroupSender)
	b.Handle(tele.OnDice, h.cacheGroupSender)
	b.Handle(tele.OnPoll, h.cacheGroupSender)
	b.Handle(tele.OnGame, h.cacheGroupSender)
	b.Handle(tele.OnInvoice, h.cacheGroupSender)
	b.Handle(tele.OnForward, h.cacheGroupSender)
	b.Handle(tele.OnEdited, h.cacheGroupSender)
	b.Handle(tele.OnUserShared, h.cacheGroupSender)
	go h.runScheduledModeration(context.Background())
	go h.runMandatoryMembershipWorker(context.Background())
}

func (h *Handler) start(c tele.Context) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate {
		return nil
	}
	user := c.Sender()
	if user == nil {
		return nil
	}

	h.clearCreatorFlow(user.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := h.owners.RecordStart(ctx, user.ID, user.Username, user.FirstName, user.LastName); err != nil {
		h.log.Error("record bot user start", "user_id", user.ID, "error", err)
	}

	// The creator bypasses mandatory membership and maintenance mode.
	if user.ID == h.cfg.SuperOwnerID {
		return c.Send(h.creatorDashboard(user), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorPanel()})
	}
	if maintenance, settingErr := h.owners.Setting(ctx, "maintenance_mode"); settingErr == nil && strings.EqualFold(maintenance, "on") {
		return c.Send(msgStart01, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}

	// Mandatory membership is checked before looking up an owner record so
	// ordinary users and not-yet-registered owners see the same join gate.
	unjoined, err := h.verifyMandatoryMembership(user.ID)
	if err != nil {
		h.log.Error("verify mandatory membership", "user_id", user.ID, "error", err)
		return c.Send(msgStart02)
	}
	if len(unjoined) > 0 {
		return h.sendMandatoryJoinPrompt(c, unjoined)
	}
	return h.sendStartDestination(c, user)
}

func (h *Handler) sendStartDestination(c tele.Context, user *tele.User) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	o, err := h.owners.FindByTelegramID(ctx, user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return c.Send(unregisteredStartMessage, &tele.SendOptions{
			ParseMode:   tele.ModeHTML,
			ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true},
		})
	}
	if err != nil {
		h.log.Error("find group owner", "user_id", user.ID, "error", err)
		return c.Send(msgSendStartDestination01)
	}

	if err := h.owners.UpdateOwnerProfile(ctx, user.ID, user.Username, user.FirstName, user.LastName); err != nil {
		h.log.Error("update owner profile", "user_id", user.ID, "error", err)
	}
	o.Username, o.FirstName, o.LastName = user.Username, user.FirstName, user.LastName
	if !o.Active {
		return c.Send(msgSendStartDestination02, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.verifyGroupBotRights(o.GroupChatID); err != nil {
		h.log.Warn("group bot permissions not ready", "group_id", o.GroupChatID, "error", err)
		return c.Send(msgSendStartDestination03,

			&tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.groups.Provision(ctx, o.GroupChatID); err != nil {
		h.log.Error("provision group storage", "group_id", o.GroupChatID, "error", err)
		return c.Send(msgSendStartDestination04)
	}
	return c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerPanel()})
}

func (h *Handler) creatorDashboard(user *tele.User) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	owners, groups, err := h.owners.Counts(ctx)
	if err != nil {
		h.log.Error("read creator dashboard counts", "error", err)
	}
	s := ReadServerInfo()
	creatorName := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if creatorName == "" {
		creatorName = msgCreatorDashboard01
	}
	creatorUsername := msgCreatorDashboard02
	if user.Username != "" {
		creatorUsername = "@" + user.Username
	}
	return fmt.Sprintf(msgCreatorDashboard03,

		html.EscapeString(creatorName), html.EscapeString(creatorUsername), h.cfg.SuperOwnerID, html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), owners, groups)
}

func (h *Handler) groupDashboard(ctx context.Context, o Owner) string {
	username := msgCreatorDashboard02
	if o.Username != "" {
		username = "@" + o.Username
	}
	name := strings.TrimSpace(o.FirstName + " " + o.LastName)
	if name == "" {
		name = msgCreatorDashboard01
	}
	var admins, special, members int64
	db, err := h.groups.Open(ctx, o.GroupChatID)
	if err == nil {
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins`).Scan(&admins)
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members`).Scan(&special)
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM members`).Scan(&members)
	} else {
		h.log.Error("open group database for dashboard", "group_id", o.GroupChatID, "error", err)
	}
	if n, err := h.bot.Len(&tele.Chat{ID: o.GroupChatID}); err == nil {
		members = int64(n)
	}
	return fmt.Sprintf(msgGroupDashboard01,

		o.TelegramID, html.EscapeString(name), html.EscapeString(username), html.EscapeString(o.GroupTitle), o.GroupChatID, admins, special, members)
}

func (h *Handler) verifyMandatoryMembership(userID int64) ([]MandatoryChat, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	chats, err := h.owners.MandatoryChats(ctx)
	if err != nil {
		return nil, err
	}
	var unjoined []MandatoryChat
	for _, chat := range chats {
		member, err := h.bot.ChatMemberOf(&tele.Chat{ID: chat.ID}, &tele.User{ID: userID})
		if err != nil {
			return nil, err
		}
		if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
			unjoined = append(unjoined, chat)
		}
	}
	return unjoined, nil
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

func (h *Handler) panelButton(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup {
		return h.handleGroupText(c)
	}
	if c.Chat().Type != tele.ChatPrivate {
		return nil
	}
	userID := c.Sender().ID
	text := strings.TrimSpace(c.Text())
	if text == MandatoryJoinConfirm {
		return h.handleMandatoryJoinConfirm(c)
	}
	if userID != h.cfg.SuperOwnerID {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		maintenance, err := h.owners.Setting(ctx, "maintenance_mode")
		cancel()
		if err == nil && strings.EqualFold(maintenance, "on") {
			return c.Send(msgPanelButton01)
		}
	}

	if userID == h.cfg.SuperOwnerID {
		if handled, err := h.handleCreatorFeatureButton(c, text); handled {
			return err
		}
		if handled, err := h.handleCreatorFeatureFlowButton(c, text); handled {
			return err
		}
		if path, ok := h.restorePendingPath(userID); ok {
			switch text {
			case msgPanelButton02:
				return h.restoreBackup(c, path)
			case msgPanelButton03, "/cancel":
				h.clearRestorePending(userID)
				_ = os.Remove(path)
				return c.Send(msgPanelButton04, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
		}
		if text == CreatorBackStep {
			if featureFlow, ok := h.featureFlowFor(userID); ok {
				h.clearFeatureFlow(userID)
				if featureFlow.Action == "restore_wait" {
					return c.Send(msgPanelButton05, &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
				}
				return c.Send(msgPanelButton06, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
			return h.handleCreatorBack(c)
		}
		if text == "/cancel" || text == msgPanelButton07 || text == msgPanelButton08 {
			if _, ok := h.featureFlowFor(userID); ok {
				h.clearFeatureFlow(userID)
				return c.Send(msgPanelButton09, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
			flow, ok := h.creatorFlowFor(userID)
			if !ok {
				return c.Send(msgPanelButton10, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
			return h.showCreatorMenu(c, flow.Menu)
		}
		if handled, err := h.handleCreatorButton(c, text); handled {
			return err
		}
		if flow, ok := h.featureFlowFor(userID); ok {
			if text == CreatorBackStep {
				h.clearFeatureFlow(userID)
				return c.Send(msgPanelButton06, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
			return h.handleCreatorFeatureInput(c, flow, text)
		}
		if flow, ok := h.creatorFlowFor(userID); ok {
			return h.handleCreatorFlow(c, flow, text)
		}
	}

	if handled, err := h.handleGroupOwnerButton(c, text); handled {
		return err
	}
	if flow, ok := h.ownerActionFor(userID); ok {
		return h.handleOwnerActionInput(c, flow, text)
	}
	return nil
}

type creatorFeatureFlow struct {
	Action  string
	Body    string
	Message *tele.Message
}

func (h *Handler) setFeatureFlow(userID int64, flow creatorFeatureFlow) {
	h.featureMu.Lock()
	defer h.featureMu.Unlock()
	h.featureFlows[userID] = flow
}

func (h *Handler) featureFlowFor(userID int64) (creatorFeatureFlow, bool) {
	h.featureMu.Lock()
	defer h.featureMu.Unlock()
	flow, ok := h.featureFlows[userID]
	return flow, ok
}

func (h *Handler) clearFeatureFlow(userID int64) {
	h.featureMu.Lock()
	delete(h.featureFlows, userID)
	h.featureMu.Unlock()
}

func (h *Handler) setRestorePending(userID int64, path string) {
	h.featureMu.Lock()
	h.restorePending[userID] = path
	h.featureMu.Unlock()
}

func (h *Handler) restorePendingPath(userID int64) (string, bool) {
	h.featureMu.Lock()
	defer h.featureMu.Unlock()
	path, ok := h.restorePending[userID]
	return path, ok
}

func (h *Handler) clearRestorePending(userID int64) {
	h.featureMu.Lock()
	delete(h.restorePending, userID)
	h.featureMu.Unlock()
}

func (h *Handler) handleCreatorFeatureButton(c tele.Context, text string) (bool, error) {
	userID := c.Sender().ID
	switch text {
	case CreatorStats, CreatorBroadcast, CreatorSecurity, CreatorServer, CreatorAudit, CreatorBackup, CreatorSettings:
		h.clearFeatureFlow(userID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch text {
	case CreatorStats:
		if err := h.sendCreatorFeatureGuide(c, "stats"); err != nil {
			return true, err
		}
		active, inactive, groups, users, mandatory, err := h.owners.Overview(ctx)
		if err != nil {
			return true, c.Send(msgHandleCreatorFeatureButton01, &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		ids, err := h.owners.GroupChatIDs(ctx)
		if err != nil {
			return true, c.Send(msgHandleCreatorFeatureButton02, &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		var members, admins, special, warnings int64
		for _, groupID := range ids {
			db, openErr := h.groups.Open(ctx, groupID)
			if openErr != nil {
				h.log.Warn("open group database for creator statistics", "group_id", groupID, "error", openErr)
				continue
			}
			counts, countErr := NewModerationRepository(db).Counts(ctx)
			if countErr != nil {
				h.log.Warn("count group records for creator statistics", "group_id", groupID, "error", countErr)
				continue
			}
			members += counts.Members
			admins += counts.Admins
			special += counts.Special
			warnings += counts.Warnings
		}
		msg := fmt.Sprintf(msgHandleCreatorFeatureButton03, active, inactive, groups, users, mandatory, members, admins, special, warnings)
		return true, c.Send(msg, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
	case CreatorBroadcast:
		h.setFeatureFlow(userID, creatorFeatureFlow{Action: "broadcast"})
		if err := c.Send(creatorBroadcastHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return true, err
		}
		return true, c.Send(msgHandleCreatorFeatureButton04, &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})
	case CreatorSecurity:
		if err := h.sendCreatorFeatureGuide(c, "security"); err != nil {
			return true, err
		}
		active, inactive, groups, _, _, err := h.owners.Overview(ctx)
		if err != nil {
			return true, c.Send(msgHandleCreatorFeatureButton05, &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		owners, err := h.owners.ListOwners(ctx, 50)
		if err != nil {
			return true, c.Send(msgHandleCreatorFeatureButton06, &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		var b strings.Builder
		fmt.Fprintf(&b, msgHandleCreatorFeatureButton07, active, inactive, groups)
		for _, o := range owners {
			state := msgHandleCreatorFeatureButton08
			if o.Active {
				state = msgHandleCreatorFeatureButton09
			}
			name := strings.TrimSpace(o.FirstName + " " + o.LastName)
			if name == "" {
				name = msgHandleCreatorFeatureButton10
			}
			fmt.Fprintf(&b, "\n• %s — <code>%d</code> — %s", html.EscapeString(name), o.TelegramID, state)
		}
		b.WriteString(msgHandleCreatorFeatureButton11)
		return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
	case CreatorServer:
		if err := h.sendCreatorFeatureGuide(c, "server"); err != nil {
			return true, err
		}
		s := ReadServerInfo()
		if err := h.owners.DBPing(ctx); err != nil {
			return true, c.Send(fmt.Sprintf(msgHandleCreatorFeatureButton12, html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), runtime.NumGoroutine(), html.EscapeString(err.Error())), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
		}
		return true, c.Send(fmt.Sprintf(msgHandleCreatorFeatureButton13, html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), runtime.NumGoroutine()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
	case CreatorAudit:
		if err := h.sendCreatorFeatureGuide(c, "audit"); err != nil {
			return true, err
		}
		type auditView struct {
			At      time.Time
			Actor   int64
			Role    string
			Scope   string
			Action  string
			Details string
		}
		var all []auditView
		entries, err := h.owners.RecentAudit(ctx, 30)
		if err != nil {
			return true, c.Send(msgHandleCreatorFeatureButton14, &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		for _, e := range entries {
			all = append(all, auditView{At: e.CreatedAt, Actor: e.ActorID, Scope: e.Scope, Action: e.Action, Details: e.Details})
		}
		groupIDs, groupErr := h.owners.GroupChatIDs(ctx)
		if groupErr == nil {
			for _, groupID := range groupIDs {
				db, openErr := h.groups.Open(ctx, groupID)
				if openErr != nil {
					h.log.Warn("open group database for audit", "group_id", groupID, "error", openErr)
					continue
				}
				logs, logErr := NewModerationRepository(db).RecentLogs(ctx, 12)
				if logErr != nil {
					h.log.Warn("read group audit log", "group_id", groupID, "error", logErr)
					continue
				}
				for _, e := range logs {
					detail := e.Details
					if e.TargetID > 0 {
						detail = fmt.Sprintf("target=%d @%s | %s", e.TargetID, e.Username, detail)
					}
					all = append(all, auditView{At: e.CreatedAt, Actor: e.ActorID, Role: e.ActorRole, Scope: fmt.Sprintf("group %d", groupID), Action: e.Action, Details: detail})
				}
			}
		}
		sort.Slice(all, func(i, j int) bool { return all[i].At.After(all[j].At) })
		if len(all) > 15 {
			all = all[:15]
		}
		var b strings.Builder
		b.WriteString(msgHandleCreatorFeatureButton15)
		if len(all) == 0 {
			b.WriteString(msgHandleCreatorFeatureButton16)
		}
		for _, e := range all {
			fmt.Fprintf(&b, "\n\n🕒 <code>%s</code>\n👤 <code>%d</code> (%s)\n📌 %s — %s\n📝 %s", e.At.Format("2006-01-02 15:04:05"), e.Actor, html.EscapeString(e.Role), html.EscapeString(e.Scope), html.EscapeString(e.Action), html.EscapeString(shortenText(e.Details, 120)))
		}
		return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
	case CreatorBackup:
		if err := c.Send(creatorBackupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return true, err
		}
		return true, c.Send(msgHandleCreatorFeatureButton17, &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
	case CreatorBackupNow:
		path, err := h.createFullBackup(ctx)
		if err != nil {
			h.log.Error("create database backup", "error", err)
			return true, c.Send(msgHandleCreatorFeatureButton18+html.EscapeString(err.Error()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorBackupMenu()})
		}
		_ = h.owners.RecordAudit(ctx, userID, "database_backup_created", "system", filepath.Base(path))
		info, _ := os.Stat(path)
		if info != nil && info.Size() > 48*1024*1024 {
			return true, c.Send(msgHandleCreatorFeatureButton19, &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
		}
		_, sendErr := h.bot.Send(c.Sender(), &tele.Document{File: tele.FromDisk(path), FileName: filepath.Base(path), Caption: msgHandleCreatorFeatureButton20})
		if sendErr != nil {
			return true, c.Send(msgHandleCreatorFeatureButton21, &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
		}
		return true, c.Send(msgHandleCreatorFeatureButton22, &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
	case CreatorRestoreFile:
		h.clearRestorePending(userID)
		h.setFeatureFlow(userID, creatorFeatureFlow{Action: "restore_wait"})
		return true, c.Send(msgHandleCreatorFeatureButton23, &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})
	case CreatorSettings:
		maintenance, _ := h.owners.Setting(ctx, "maintenance_mode")
		active := strings.EqualFold(maintenance, "on")
		status := msgHandleCreatorFeatureButton24
		if active {
			status = msgHandleCreatorFeatureButton25
		}
		if err := c.Send(creatorSettingsHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return true, err
		}
		return true, c.Send(msgHandleCreatorFeatureButton26+status+msgHandleCreatorFeatureButton27, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorSettingsKeyboard(active)})
	case CreatorMaintenanceOn, CreatorMaintenanceOff:
		value := "on"
		label := msgHandleCreatorFeatureButton28
		if text == CreatorMaintenanceOff {
			value, label = "off", msgHandleCreatorFeatureButton29
		}
		if err := h.owners.SetSetting(ctx, "maintenance_mode", value); err != nil {
			return true, c.Send(msgHandleCreatorFeatureButton30)
		}
		_ = h.owners.RecordAudit(ctx, userID, "maintenance_mode", "system", value)
		active := value == "on"
		return true, c.Send(msgHandleCreatorFeatureButton31+label+".", &tele.SendOptions{ReplyMarkup: CreatorSettingsKeyboard(active)})
	}
	return false, nil
}

func (h *Handler) handleCreatorFeatureInput(c tele.Context, flow creatorFeatureFlow, input string) error {
	if input == "/cancel" || input == msgPanelButton07 || input == msgPanelButton08 || input == CreatorBackStep {
		h.clearFeatureFlow(c.Sender().ID)
		if flow.Action == "restore_wait" {
			return c.Send(msgHandleCreatorFeatureInput01, &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
		}
		return c.Send(msgPanelButton06, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
	}
	if flow.Action == "restore_wait" {
		return c.Send(msgHandleCreatorFeatureInput02, &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})
	}
	if flow.Action != "broadcast" {
		return nil
	}
	if strings.TrimSpace(input) == "" {
		return c.Send(msgHandleCreatorFeatureInput03)
	}
	h.setFeatureFlow(c.Sender().ID, creatorFeatureFlow{Action: "broadcast_confirm", Body: input, Message: c.Message()})
	return c.Send(msgHandleCreatorFeatureInput04+html.EscapeString(input)+msgHandleCreatorFeatureInput05, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorBroadcastKeyboard()})
}

func (h *Handler) handleCreatorFeatureFlowButton(c tele.Context, text string) (bool, error) {
	flow, ok := h.featureFlowFor(c.Sender().ID)
	if !ok || flow.Action != "broadcast_confirm" {
		return false, nil
	}
	if text == CreatorBroadcastCancel || text == CreatorBackToPanel {
		h.clearFeatureFlow(c.Sender().ID)
		return true, c.Send(msgHandleCreatorFeatureFlowButton01, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
	}
	if text != CreatorBroadcastSend {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	owners, err := h.owners.ListAllOwners(ctx)
	if err != nil {
		return true, c.Send(msgHandleCreatorFeatureButton06)
	}
	var sent, failed int
	for _, o := range owners {
		if !o.Active {
			continue
		}
		var sendErr error
		if flow.Message != nil {
			_, sendErr = h.bot.Copy(&tele.User{ID: o.TelegramID}, flow.Message)
		} else {
			_, sendErr = h.bot.Send(&tele.User{ID: o.TelegramID}, flow.Body)
		}
		if sendErr != nil {
			failed++
		} else {
			sent++
		}
		time.Sleep(45 * time.Millisecond)
	}
	h.clearFeatureFlow(c.Sender().ID)
	_ = h.owners.RecordAudit(ctx, c.Sender().ID, "broadcast", "owners", fmt.Sprintf("sent=%d failed=%d", sent, failed))
	return true, c.Send(fmt.Sprintf(msgHandleCreatorFeatureFlowButton02, sent, failed), &tele.SendOptions{ReplyMarkup: CreatorPanel()})
}

// handleCreatorBroadcastMedia captures Telegram media messages during a broadcast flow.
// The original message is copied so captions, entities and media stay intact.
func (h *Handler) handleCreatorBroadcastMedia(c tele.Context) error {
	if c.Chat() != nil && (c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup) {
		return h.cacheGroupSender(c)
	}
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil || c.Sender().ID != h.cfg.SuperOwnerID {
		return nil
	}
	flow, ok := h.featureFlowFor(c.Sender().ID)
	if !ok || flow.Action != "broadcast" {
		return nil
	}
	msg := c.Message()
	if msg == nil {
		return nil
	}
	flow.Action = "broadcast_confirm"
	flow.Message = msg
	flow.Body = strings.TrimSpace(msg.Caption)
	h.setFeatureFlow(c.Sender().ID, flow)
	preview := msgHandleCreatorBroadcastMedia01
	if flow.Body != "" {
		preview += "\n📝 " + html.EscapeString(flow.Body)
	} else {
		preview += msgHandleCreatorBroadcastMedia02
	}
	preview += msgHandleCreatorBroadcastMedia03
	return c.Send(preview, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorBroadcastKeyboard()})
}

func (h *Handler) handleCreatorDocument(c tele.Context) error {
	if c.Chat() != nil && (c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup) {
		return h.cacheGroupSender(c)
	}
	if c.Chat() != nil && c.Chat().Type == tele.ChatPrivate && c.Sender() != nil && c.Sender().ID == h.cfg.SuperOwnerID {
		if flow, ok := h.featureFlowFor(c.Sender().ID); ok && flow.Action == "broadcast" {
			return h.handleCreatorBroadcastMedia(c)
		}
	}
	return h.receiveRestoreDocument(c)
}

func (h *Handler) receiveRestoreDocument(c tele.Context) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil || c.Sender().ID != h.cfg.SuperOwnerID {
		return nil
	}
	flow, ok := h.featureFlowFor(c.Sender().ID)
	if !ok || flow.Action != "restore_wait" {
		return nil
	}
	msg := c.Message()
	if msg == nil || msg.Document == nil {
		return nil
	}
	doc := msg.Document
	name := strings.ToLower(doc.FileName)
	if !strings.HasSuffix(name, ".sql") && !strings.HasSuffix(name, ".sql.gz") {
		return c.Send(msgReceiveRestoreDocument01)
	}
	if doc.FileSize <= 0 || doc.FileSize > 19*1024*1024 {
		return c.Send(msgReceiveRestoreDocument02)
	}
	file, err := h.bot.FileByID(doc.FileID)
	if err != nil {
		return c.Send(msgReceiveRestoreDocument03)
	}
	suffix := ".sql"
	if strings.HasSuffix(name, ".sql.gz") {
		suffix = ".sql.gz"
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("wolf-restore-%d-%d%s", c.Sender().ID, time.Now().UnixNano(), suffix))
	if err := h.bot.Download(&file, path); err != nil {
		return c.Send(msgReceiveRestoreDocument04)
	}
	h.setRestorePending(c.Sender().ID, path)
	h.clearFeatureFlow(c.Sender().ID)
	return c.Send(msgReceiveRestoreDocument05, &tele.SendOptions{ReplyMarkup: CreatorRestoreConfirmKeyboard()})
}

func (h *Handler) createFullBackup(ctx context.Context) (string, error) {
	cfg, err := mysql.ParseDSN(h.cfg.MySQLDSN)
	if err != nil {
		return "", err
	}
	if cfg.Net != "tcp" {
		return "", fmt.Errorf("only TCP MySQL DSN is supported for CLI backup")
	}
	host, port := cfg.Addr, "3306"
	if hpos := strings.LastIndex(cfg.Addr, ":"); hpos >= 0 {
		host, port = cfg.Addr[:hpos], cfg.Addr[hpos+1:]
	}
	if cfg.DBName == "" {
		return "", fmt.Errorf("central MySQL database name is empty")
	}
	ids, err := h.owners.GroupChatIDs(ctx)
	if err != nil {
		return "", err
	}
	databases := []string{cfg.DBName}
	for _, id := range ids {
		databases = append(databases, GroupDatabaseName(id))
	}
	backupDir := filepath.Join(filepath.Dir(h.cfg.GroupStorage), "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(backupDir, "wolf-security-"+time.Now().Format("20060102-150405")+".sql.gz")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	gz := gzip.NewWriter(out)
	for _, databaseName := range databases {
		args := []string{"--host=" + host, "--port=" + port, "--user=" + cfg.User, "--single-transaction", "--quick", "--routines", "--triggers", "--no-tablespaces", "--databases", databaseName}
		cmd := exec.CommandContext(ctx, "mysqldump", args...)
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+cfg.Passwd)
		cmd.Stdout = gz
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			_ = gz.Close()
			_ = out.Close()
			_ = os.Remove(path)
			return "", fmt.Errorf("mysqldump %s: %s: %w", databaseName, strings.TrimSpace(stderr.String()), err)
		}
	}
	if err := gz.Close(); err != nil {
		_ = out.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func (h *Handler) restoreBackup(c tele.Context, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cfg, err := mysql.ParseDSN(h.cfg.MySQLDSN)
	if err != nil {
		return c.Send(msgRestoreBackup01)
	}
	host, port := cfg.Addr, "3306"
	if hpos := strings.LastIndex(cfg.Addr, ":"); hpos >= 0 {
		host, port = cfg.Addr[:hpos], cfg.Addr[hpos+1:]
	}
	cmd := exec.CommandContext(ctx, "mysql", "--host="+host, "--port="+port, "--user="+cfg.User)
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+cfg.Passwd)
	file, err := os.Open(path)
	if err != nil {
		return c.Send(msgRestoreBackup02)
	}
	defer file.Close()
	var reader io.Reader = file
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, e := gzip.NewReader(file)
		if e != nil {
			return c.Send(msgRestoreBackup03)
		}
		defer gz.Close()
		reader = gz
	}
	cmd.Stdin = reader
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return c.Send(msgRestoreBackup04+html.EscapeString(strings.TrimSpace(stderr.String())), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	h.clearRestorePending(c.Sender().ID)
	h.clearFeatureFlow(c.Sender().ID)
	_ = os.Remove(path)
	// Restored databases replace schemas under existing connections. Close cached
	// per-group pools so subsequent requests reconnect against restored tables.
	if closeErr := h.groups.Close(); closeErr != nil {
		h.log.Warn("close group database pools after restore", "error", closeErr)
	}
	_ = h.owners.RecordAudit(ctx, c.Sender().ID, "database_restore", "system", filepath.Base(path))
	return c.Send(msgRestoreBackup05, &tele.SendOptions{ReplyMarkup: CreatorPanel()})
}

func creatorFeatureGuide(feature string) (string, bool) {
	switch feature {
	case "stats":
		return msgCreatorFeatureGuide01, true
	case "security":
		return msgCreatorFeatureGuide02, true
	case "server":
		return msgCreatorFeatureGuide03, true
	case "audit":
		return msgCreatorFeatureGuide04, true
	default:
		return "", false
	}
}

func (h *Handler) sendCreatorFeatureGuide(c tele.Context, feature string) error {
	message, ok := creatorFeatureGuide(feature)
	if !ok {
		return fmt.Errorf("unknown creator feature guide %q", feature)
	}
	return c.Send(message, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

// ---- Creator panel flow handling ----

type creatorFlowStep string

type creatorMenu string

const (
	creatorMenuGroups    creatorMenu = "groups"
	creatorMenuMandatory creatorMenu = "mandatory"
)

const (
	flowOwnerAddTelegramID     creatorFlowStep = "owner_add_telegram_id"
	flowOwnerAddGroupID        creatorFlowStep = "owner_add_group_id"
	flowOwnerAwaitPrivateGroup creatorFlowStep = "owner_await_private_group"
	flowOwnerSearch            creatorFlowStep = "owner_search"
	flowOwnerSetActive         creatorFlowStep = "owner_set_active"
	flowOwnerDelete            creatorFlowStep = "owner_delete"
	flowOwnerDeleteConfirm     creatorFlowStep = "owner_delete_confirm"

	flowMandatoryChatID creatorFlowStep = "mandatory_chat_id"
	flowMandatoryInvite creatorFlowStep = "mandatory_invite"
	flowMandatoryDelete creatorFlowStep = "mandatory_delete"
	flowMandatoryCheck  creatorFlowStep = "mandatory_check"
	flowMandatoryToggle creatorFlowStep = "mandatory_toggle"
)

type creatorFlowSnapshot struct {
	Step     creatorFlowStep
	Values   map[string]string
	Menu     creatorMenu
	Previous *creatorFlowSnapshot
}

type creatorFlow struct {
	Step     creatorFlowStep
	Values   map[string]string
	Menu     creatorMenu
	Previous *creatorFlowSnapshot
}

func cloneFlowValues(values map[string]string) map[string]string {
	copyValues := make(map[string]string, len(values))
	for key, value := range values {
		copyValues[key] = value
	}
	return copyValues
}

func cloneFlowSnapshot(snapshot *creatorFlowSnapshot) *creatorFlowSnapshot {
	if snapshot == nil {
		return nil
	}
	return &creatorFlowSnapshot{
		Step:     snapshot.Step,
		Values:   cloneFlowValues(snapshot.Values),
		Menu:     snapshot.Menu,
		Previous: cloneFlowSnapshot(snapshot.Previous),
	}
}

func snapshotCreatorFlow(flow creatorFlow) *creatorFlowSnapshot {
	return &creatorFlowSnapshot{
		Step:     flow.Step,
		Values:   cloneFlowValues(flow.Values),
		Menu:     flow.Menu,
		Previous: cloneFlowSnapshot(flow.Previous),
	}
}

// beginCreatorFlow starts a new operation from one of the creator's submenu pages.
func (h *Handler) beginCreatorFlow(userID int64, step creatorFlowStep, values map[string]string, menu creatorMenu) {
	h.flowMu.Lock()
	h.flows[userID] = creatorFlow{Step: step, Values: cloneFlowValues(values), Menu: menu}
	h.flowMu.Unlock()
}

// setCreatorFlow advances a multi-step operation and keeps the previous stage for Back navigation.
func (h *Handler) setCreatorFlow(userID int64, step creatorFlowStep, values map[string]string) {
	h.flowMu.Lock()
	defer h.flowMu.Unlock()

	next := creatorFlow{Step: step, Values: cloneFlowValues(values)}
	if current, ok := h.flows[userID]; ok {
		next.Menu = current.Menu
		next.Previous = snapshotCreatorFlow(current)
	}
	h.flows[userID] = next
}

func (h *Handler) restoreCreatorFlow(userID int64, snapshot *creatorFlowSnapshot) {
	h.flowMu.Lock()
	defer h.flowMu.Unlock()
	if snapshot == nil {
		delete(h.flows, userID)
		return
	}
	h.flows[userID] = creatorFlow{
		Step:     snapshot.Step,
		Values:   cloneFlowValues(snapshot.Values),
		Menu:     snapshot.Menu,
		Previous: cloneFlowSnapshot(snapshot.Previous),
	}
}

func (h *Handler) creatorFlowFor(userID int64) (creatorFlow, bool) {
	h.flowMu.Lock()
	defer h.flowMu.Unlock()
	flow, ok := h.flows[userID]
	if !ok {
		return creatorFlow{}, false
	}
	flow.Values = cloneFlowValues(flow.Values)
	flow.Previous = cloneFlowSnapshot(flow.Previous)
	return flow, true
}

func (h *Handler) clearCreatorFlow(userID int64) {
	h.flowMu.Lock()
	delete(h.flows, userID)
	h.flowMu.Unlock()
}

func (h *Handler) showCreatorMenu(c tele.Context, menu creatorMenu) error {
	h.clearCreatorFlow(c.Sender().ID)
	switch menu {
	case creatorMenuGroups:
		return c.Send(msgShowCreatorMenu01, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})
	case creatorMenuMandatory:
		return c.Send(msgShowCreatorMenu02, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
	default:
		return c.Send(h.creatorDashboard(c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorPanel()})
	}
}

func (h *Handler) handleCreatorBack(c tele.Context) error {
	flow, ok := h.creatorFlowFor(c.Sender().ID)
	if !ok {
		return nil
	}
	if flow.Previous != nil {
		h.restoreCreatorFlow(c.Sender().ID, flow.Previous)
		previous, _ := h.creatorFlowFor(c.Sender().ID)
		return h.promptCreatorFlow(c, previous)
	}
	return h.showCreatorMenu(c, flow.Menu)
}

func (h *Handler) promptCreatorFlow(c tele.Context, flow creatorFlow) error {
	var prompt string
	switch flow.Step {
	case flowOwnerAddTelegramID:
		prompt = msgPromptCreatorFlow01
	case flowOwnerAddGroupID:
		ownerLabel := flow.Values["telegram_id"]
		if flow.Values["username"] != "" {
			ownerLabel += " (@" + flow.Values["username"] + ")"
		}
		prompt = fmt.Sprintf(msgPromptCreatorFlow02, html.EscapeString(ownerLabel))
	case flowOwnerAwaitPrivateGroup:
		prompt = msgPromptCreatorFlow03
	case flowOwnerSearch:
		prompt = msgPromptCreatorFlow04
	case flowOwnerSetActive:
		if flow.Values["active"] == "true" {
			prompt = msgPromptCreatorFlow05
		} else {
			prompt = msgPromptCreatorFlow06
		}
	case flowOwnerDelete:
		prompt = msgPromptCreatorFlow07
	case flowOwnerDeleteConfirm:
		prompt = fmt.Sprintf(msgPromptCreatorFlow08, html.EscapeString(flow.Values["telegram_id"]))
	case flowMandatoryChatID:
		switch flow.Values["action"] {
		case "select_old":
			prompt = msgPromptCreatorFlow09
		case "update":
			prompt = msgPromptCreatorFlow10
		case "add":
			if flow.Values["kind"] == "channel" {
				prompt = msgPromptCreatorFlow11
			} else {
				prompt = msgPromptCreatorFlow12
			}
		}
	case flowMandatoryInvite:
		prompt = msgPromptCreatorFlow13
	case flowMandatoryDelete:
		prompt = msgPromptCreatorFlow14
	case flowMandatoryCheck:
		prompt = msgPromptCreatorFlow15
	case flowMandatoryToggle:
		prompt = msgPromptCreatorFlow16
	default:
		return h.showCreatorMenu(c, flow.Menu)
	}
	prompt += msgPromptCreatorFlow17
	return c.Send(prompt, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFlowKeyboard()})
}

func (h *Handler) handleCreatorButton(c tele.Context, text string) (bool, error) {
	userID := c.Sender().ID
	switch text {
	case CreatorGroups:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send(msgShowCreatorMenu01, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})
	case CreatorMandatory:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send(msgShowCreatorMenu02, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
	case CreatorHelp:
		return true, c.Send(creatorPanelHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorPanel()})
	case CreatorGroupsHelp:
		return true, c.Send(creatorGroupsHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})
	case CreatorMandatoryHelp:
		return true, c.Send(creatorMandatoryHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
	case CreatorFlowHelp:
		return true, c.Send(creatorFlowHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFlowKeyboard()})
	case CreatorBackToPanel:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send(h.creatorDashboard(c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorPanel()})
	case CreatorAddOwner:
		h.beginCreatorFlow(userID, flowOwnerAddTelegramID, nil, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case CreatorListOwners:
		h.clearCreatorFlow(userID)
		return true, h.sendOwnerList(c)
	case CreatorSearchOwner:
		h.beginCreatorFlow(userID, flowOwnerSearch, nil, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case CreatorEnableOwner:
		h.beginCreatorFlow(userID, flowOwnerSetActive, map[string]string{"active": "true"}, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case CreatorDisableOwner:
		h.beginCreatorFlow(userID, flowOwnerSetActive, map[string]string{"active": "false"}, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case CreatorDeleteOwner:
		h.beginCreatorFlow(userID, flowOwnerDelete, nil, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case MandatoryAddChannel:
		h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "add", "kind": "channel"}, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case MandatoryAddGroup:
		h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "add", "kind": "group"}, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case MandatoryEdit:
		h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "select_old"}, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case MandatoryDelete:
		h.beginCreatorFlow(userID, flowMandatoryDelete, nil, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case MandatoryCheck:
		h.beginCreatorFlow(userID, flowMandatoryCheck, nil, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case MandatoryStatus:
		h.clearCreatorFlow(userID)
		return true, h.showMandatoryStatus(c)
	default:
		return false, nil
	}
}

func (h *Handler) sendOwnerList(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	owners, err := h.owners.ListOwners(ctx, 10)
	if err != nil {
		h.log.Error("list group owners", "error", err)
		return c.Send(msgHandleCreatorFeatureButton06, &tele.SendOptions{ReplyMarkup: CreatorGroupsMenu()})
	}
	return c.Send(formatOwners(owners, msgSendOwnerList01), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})
}

func formatOwners(owners []Owner, title string) string {
	var b strings.Builder
	b.WriteString(title)
	if len(owners) == 0 {
		b.WriteString(msgFormatOwners01)
		return b.String()
	}
	for i, item := range owners {
		name := strings.TrimSpace(item.FirstName + " " + item.LastName)
		if name == "" && item.Username != "" {
			name = "@" + item.Username
		}
		if name == "" {
			name = msgFormatOwners02
		}
		name = shortenText(name, 48)
		state := msgHandleCreatorFeatureButton08
		if item.Active {
			state = msgHandleCreatorFeatureButton09
		}
		username := msgCreatorDashboard02
		if item.Username != "" {
			username = "@" + item.Username
		}
		fmt.Fprintf(&b, msgFormatOwners03, html.EscapeString(name), state, i+1, item.TelegramID, html.EscapeString(shortenText(username, 40)), html.EscapeString(shortenText(item.GroupTitle, 56)), item.GroupChatID)
	}
	if len(owners) == 10 {
		b.WriteString(msgFormatOwners04)
	}
	return b.String()
}

func shortenText(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes-1]) + "…"
}

func (h *Handler) saveOwnerForChat(ctx context.Context, values map[string]string, chat *tele.Chat) error {
	if chat == nil || (chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup) {
		return fmt.Errorf("target is not a group or supergroup")
	}
	if err := h.verifyGroupBotRights(chat.ID); err != nil {
		return fmt.Errorf("bot must be an administrator with delete-message and restrict-member rights: %w", err)
	}
	if err := h.groups.Provision(ctx, chat.ID); err != nil {
		return fmt.Errorf("provision group database and storage: %w", err)
	}
	telegramID, err := strconv.ParseInt(values["telegram_id"], 10, 64)
	if err != nil || telegramID <= 0 {
		return fmt.Errorf("invalid pending owner Telegram ID")
	}
	err = h.owners.AddOwner(ctx, Owner{
		TelegramID:  telegramID,
		Username:    values["username"],
		FirstName:   values["first_name"],
		LastName:    values["last_name"],
		GroupChatID: chat.ID,
		GroupTitle:  chat.Title,
	})
	if err == nil {
		_ = h.owners.RecordAudit(ctx, h.cfg.SuperOwnerID, "owner_registered", "owners", fmt.Sprintf("owner=%d group=%d", telegramID, chat.ID))
	}
	return err
}

func (h *Handler) ownerRegistrationError(c tele.Context, groupID int64, err error) error {
	if errors.Is(err, ErrOwnerAlreadyExists) {
		return c.Send(msgOwnerRegistrationError01)
	}
	if strings.Contains(err.Error(), "administrator") || strings.Contains(err.Error(), "rights") {
		return c.Send(msgOwnerRegistrationError02)
	}
	h.log.Error("register group owner", "group_id", groupID, "error", err)
	return c.Send(msgOwnerRegistrationError03)
}

func (h *Handler) showMandatoryStatus(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	chats, err := h.owners.AllMandatoryChats(ctx)
	if err != nil {
		h.log.Error("list mandatory chats", "error", err)
		return c.Send(msgShowMandatoryStatus01, &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})
	}
	var b strings.Builder
	b.WriteString(msgShowMandatoryStatus02)
	if len(chats) == 0 {
		b.WriteString(msgShowMandatoryStatus03)
	} else {
		for i, chat := range chats {
			state := msgHandleCreatorFeatureButton08
			if chat.Active {
				state = msgHandleCreatorFeatureButton09
			}
			fmt.Fprintf(&b, msgShowMandatoryStatus04, i+1, html.EscapeString(chat.Title), chat.ID, html.EscapeString(chat.Type), state)
		}
	}
	if len(chats) == 0 {
		return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
	}
	b.WriteString(msgShowMandatoryStatus05)
	h.beginCreatorFlow(c.Sender().ID, flowMandatoryToggle, nil, creatorMenuMandatory)
	return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFlowKeyboard()})
}

func (h *Handler) handleCreatorFlow(c tele.Context, flow creatorFlow, input string) error {
	input = strings.TrimSpace(input)
	if input == "/cancel" || input == msgPanelButton07 || input == msgPanelButton08 {
		return h.showCreatorMenu(c, flow.Menu)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	switch flow.Step {
	case flowOwnerAddTelegramID:
		var profile Owner
		var telegramID int64
		if id, parseErr := strconv.ParseInt(input, 10, 64); parseErr == nil {
			if id <= 0 {
				return c.Send(msgHandleCreatorFlow01)
			}
			telegramID = id
			known, lookupErr := h.owners.FindBotUserByTelegramID(ctx, id)
			if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
				h.log.Error("lookup owner Telegram profile", "telegram_id", id, "error", lookupErr)
				return c.Send(msgHandleCreatorFlow02)
			}
			if lookupErr == nil {
				profile = known
			}
		} else {
			username := strings.TrimPrefix(strings.TrimSpace(input), "@")
			if !validGroupUsername(username) {
				return c.Send(msgHandleCreatorFlow03)
			}
			known, lookupErr := h.owners.FindBotUserByUsername(ctx, username)
			if errors.Is(lookupErr, sql.ErrNoRows) {
				return c.Send(msgHandleCreatorFlow04)
			}
			if lookupErr != nil {
				h.log.Error("lookup owner by username", "username", username, "error", lookupErr)
				return c.Send(msgHandleCreatorFlow05)
			}
			profile = known
			telegramID = known.TelegramID
		}
		if telegramID == h.cfg.SuperOwnerID {
			return c.Send(msgHandleCreatorFlow06)
		}
		values := map[string]string{
			"telegram_id": strconv.FormatInt(telegramID, 10),
			"username":    profile.Username,
			"first_name":  profile.FirstName,
			"last_name":   profile.LastName,
		}
		h.setCreatorFlow(c.Sender().ID, flowOwnerAddGroupID, values)
		next, _ := h.creatorFlowFor(c.Sender().ID)
		return h.promptCreatorFlow(c, next)

	case flowOwnerAddGroupID:
		ref, parseErr := parseGroupReference(input)
		if parseErr != nil {
			return c.Send(msgHandleCreatorFlow07)
		}
		if ref.PrivateInvite {
			values := cloneFlowValues(flow.Values)
			values["invite_url"] = ref.InviteURL
			h.setCreatorFlow(c.Sender().ID, flowOwnerAwaitPrivateGroup, values)
			next, _ := h.creatorFlowFor(c.Sender().ID)
			return h.promptCreatorFlow(c, next)
		}
		var chat *tele.Chat
		var lookupErr error
		if ref.Username != "" {
			chat, lookupErr = h.bot.ChatByUsername(ref.Username)
		} else {
			chat, lookupErr = h.bot.ChatByID(ref.ChatID)
		}
		if lookupErr != nil || chat == nil {
			return c.Send(msgHandleCreatorFlow08)
		}
		if chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
			return c.Send(msgHandleCreatorFlow09)
		}
		if err := h.saveOwnerForChat(ctx, flow.Values, chat); err != nil {
			return h.ownerRegistrationError(c, chat.ID, err)
		}
		h.clearCreatorFlow(c.Sender().ID)
		telegramID, _ := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
		return c.Send(fmt.Sprintf(msgHandleCreatorFlow10, telegramID, html.EscapeString(chat.Title), chat.ID), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowOwnerAwaitPrivateGroup:
		return c.Send(msgHandleCreatorFlow11, &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})

	case flowOwnerSearch:
		owners, err := h.owners.SearchOwners(ctx, input, 10)
		if err != nil {
			h.log.Error("search group owners", "query", input, "error", err)
			return c.Send(msgHandleCreatorFlow12)
		}
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(formatOwners(owners, msgHandleCreatorFlow13), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowOwnerSetActive:
		registeredOwner, err := h.resolveOwnerIdentifier(ctx, input)
		if err != nil {
			return c.Send(msgHandleCreatorFlow14)
		}
		id := registeredOwner.TelegramID
		active := flow.Values["active"] == "true"
		if err := h.owners.SetOwnerActive(ctx, id, active); err != nil {
			return c.Send(msgHandleCreatorFlow15)
		}
		stateForLog := "inactive"
		if active {
			stateForLog = "active"
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "owner_status", "owners", fmt.Sprintf("owner=%d status=%s", id, stateForLog))
		h.clearCreatorFlow(c.Sender().ID)
		state := msgHandleCreatorFeatureButton29
		if active {
			state = msgHandleCreatorFeatureButton28
		}
		return c.Send(fmt.Sprintf(msgHandleCreatorFlow16, id, state), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowOwnerDelete:
		registeredOwner, err := h.resolveOwnerIdentifier(ctx, input)
		if err != nil {
			return c.Send(msgHandleCreatorFlow14)
		}
		id := registeredOwner.TelegramID
		h.setCreatorFlow(c.Sender().ID, flowOwnerDeleteConfirm, map[string]string{"telegram_id": strconv.FormatInt(id, 10)})
		next, _ := h.creatorFlowFor(c.Sender().ID)
		return h.promptCreatorFlow(c, next)

	case flowOwnerDeleteConfirm:
		if input != msgHandleCreatorFlow17 {
			h.clearCreatorFlow(c.Sender().ID)
			return c.Send(msgHandleCreatorFlow18, &tele.SendOptions{ReplyMarkup: CreatorGroupsMenu()})
		}
		id, _ := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
		if err := h.owners.DeleteOwner(ctx, id); err != nil {
			return c.Send(msgHandleCreatorFlow19)
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "owner_deleted", "owners", fmt.Sprintf("owner=%d", id))
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(fmt.Sprintf(msgHandleCreatorFlow20, id), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowMandatoryChatID:
		if flow.Values["action"] == "select_old" {
			oldChatFromTelegram, resolveErr := h.resolveChatInput(input)
			if resolveErr != nil {
				return c.Send(chatInputErrorMessage(resolveErr))
			}
			oldChat, err := h.owners.FindMandatoryChat(ctx, oldChatFromTelegram.ID)
			if err != nil {
				return c.Send(msgHandleCreatorFlow21)
			}
			h.setCreatorFlow(c.Sender().ID, flowMandatoryChatID, map[string]string{"action": "update", "old_id": strconv.FormatInt(oldChatFromTelegram.ID, 10), "old_type": oldChat.Type})
			next, _ := h.creatorFlowFor(c.Sender().ID)
			return h.promptCreatorFlow(c, next)
		}
		return h.resolveAndSaveMandatoryChat(c, flow, input)

	case flowMandatoryInvite:
		inviteRef, inviteErr := parseGroupReference(input)
		if inviteErr != nil || !inviteRef.PrivateInvite {
			return c.Send(msgHandleCreatorFlow22)
		}
		flow.Values["invite_url"] = inviteRef.InviteURL
		return h.persistMandatoryChat(c, flow)

	case flowMandatoryDelete:
		chat, resolveErr := h.resolveChatInput(input)
		if resolveErr != nil {
			return c.Send(chatInputErrorMessage(resolveErr))
		}
		id := chat.ID
		if err := h.owners.DeleteMandatoryChat(ctx, id); err != nil {
			return c.Send(msgHandleCreatorFlow23)
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "mandatory_deleted", "mandatory", fmt.Sprintf("chat=%d", id))
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(msgHandleCreatorFlow24, &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})

	case flowMandatoryCheck:
		userID, err := h.resolveUserIdentifier(ctx, input)
		if err != nil {
			return c.Send(msgHandleCreatorFlow25)
		}
		chats, err := h.owners.MandatoryChats(ctx)
		if err != nil {
			return c.Send(msgHandleCreatorFlow26)
		}
		h.clearCreatorFlow(c.Sender().ID)
		if len(chats) == 0 {
			return c.Send(msgHandleCreatorFlow27, &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})
		}
		var b strings.Builder
		fmt.Fprintf(&b, msgHandleCreatorFlow28, userID)
		for _, chat := range chats {
			member, memberErr := h.bot.ChatMemberOf(&tele.Chat{ID: chat.ID}, &tele.User{ID: userID})
			if memberErr != nil || member == nil {
				fmt.Fprintf(&b, msgHandleCreatorFlow29, html.EscapeString(chat.Title))
				continue
			}
			joined := member.Role != tele.Left && member.Role != tele.Kicked && (member.Role != tele.Restricted || member.Member)
			status := msgHandleCreatorFlow30
			if joined {
				status = msgHandleCreatorFlow31
			}
			fmt.Fprintf(&b, "\n\n%s: %s", html.EscapeString(chat.Title), status)
		}
		return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})

	case flowMandatoryToggle:
		var active bool
		switch strings.ToLower(input) {
		case msgHandleCreatorFlow32, msgHandleCreatorFeatureButton25, "on", "enable":
			active = true
		case msgHandleCreatorFlow33, msgHandleCreatorFeatureButton24, "off", "disable":
			active = false
		default:
			return c.Send(msgHandleCreatorFlow34)
		}
		if err := h.owners.SetMandatoryActive(ctx, active); err != nil {
			return c.Send(msgHandleCreatorFlow35)
		}
		statusForLog := "off"
		if active {
			statusForLog = "on"
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "mandatory_status", "mandatory", statusForLog)
		h.clearCreatorFlow(c.Sender().ID)
		state := msgHandleCreatorFeatureButton29
		if active {
			state = msgHandleCreatorFeatureButton28
		}
		return c.Send(msgHandleCreatorFlow36+state+".", &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})
	}
	return nil
}

// resolveOwnerIdentifier accepts either a numeric Telegram ID or a registered owner's username.
func (h *Handler) resolveOwnerIdentifier(ctx context.Context, input string) (Owner, error) {
	input = strings.TrimSpace(input)
	if id, err := strconv.ParseInt(input, 10, 64); err == nil {
		if id <= 0 {
			return Owner{}, fmt.Errorf("owner Telegram ID must be positive")
		}
		return h.owners.FindByTelegramID(ctx, id)
	}
	username := strings.TrimPrefix(input, "@")
	if !validGroupUsername(username) {
		return Owner{}, fmt.Errorf("invalid owner username")
	}
	return h.owners.FindOwnerByUsername(ctx, username)
}

// resolveUserIdentifier accepts a numeric ID or a username already known to this bot.
func (h *Handler) resolveUserIdentifier(ctx context.Context, input string) (int64, error) {
	input = strings.TrimSpace(input)
	if id, err := strconv.ParseInt(input, 10, 64); err == nil {
		if id <= 0 {
			return 0, fmt.Errorf("user ID must be positive")
		}
		return id, nil
	}
	username := strings.TrimPrefix(input, "@")
	if !validGroupUsername(username) {
		return 0, fmt.Errorf("invalid Telegram username")
	}
	known, err := h.owners.FindBotUserByUsername(ctx, username)
	if err != nil {
		return 0, err
	}
	return known.TelegramID, nil
}

// resolveChatInput converts a numeric chat ID, public username, public URL,
// or t.me/c private message URL into a Telegram Chat using the Bot API.
func (h *Handler) resolveChatInput(input string) (*tele.Chat, error) {
	ref, err := parseGroupReference(input)
	if err != nil {
		return nil, err
	}
	if ref.PrivateInvite {
		return nil, errPrivateInviteNeedsChatID
	}
	var chat *tele.Chat
	if ref.Username != "" {
		chat, err = h.bot.ChatByUsername(ref.Username)
	} else {
		chat, err = h.bot.ChatByID(ref.ChatID)
	}
	if err != nil {
		return nil, err
	}
	if chat == nil {
		return nil, fmt.Errorf("Telegram returned an empty chat")
	}
	return chat, nil
}

func chatInputErrorMessage(err error) string {
	if errors.Is(err, errPrivateInviteNeedsChatID) {
		return msgChatInputErrorMessage01
	}
	return msgChatInputErrorMessage02
}

func (h *Handler) resolveAndSaveMandatoryChat(c tele.Context, flow creatorFlow, input string) error {
	chat, err := h.resolveChatInput(input)
	if err != nil {
		return c.Send(chatInputErrorMessage(err))
	}
	if chat.Type != tele.ChatChannel && chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
		return c.Send(msgResolveAndSaveMandatoryChat01)
	}
	kind := flow.Values["kind"]
	if kind == "" {
		kind = flow.Values["old_type"]
	}
	if kind == "channel" || kind == string(tele.ChatChannel) {
		if chat.Type != tele.ChatChannel {
			return c.Send(msgResolveAndSaveMandatoryChat02)
		}
	}
	if kind == "group" || kind == string(tele.ChatGroup) || kind == string(tele.ChatSuperGroup) {
		if chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
			return c.Send(msgResolveAndSaveMandatoryChat03)
		}
	}
	member, memberErr := h.bot.ChatMemberOf(chat, h.bot.Me)
	if memberErr != nil || member == nil || (member.Role != tele.Administrator && member.Role != tele.Creator) {
		return c.Send(msgResolveAndSaveMandatoryChat04)
	}

	inviteURL := strings.TrimSpace(chat.InviteLink)
	username := chat.Username
	if inviteURL == "" && username != "" {
		inviteURL = "https://t.me/" + strings.TrimPrefix(username, "@")
	}
	values := map[string]string{
		"action":     flow.Values["action"],
		"old_id":     flow.Values["old_id"],
		"chat_id":    strconv.FormatInt(chat.ID, 10),
		"title":      chat.Title,
		"username":   username,
		"chat_type":  string(chat.Type),
		"invite_url": inviteURL,
	}
	if inviteURL == "" {
		h.setCreatorFlow(c.Sender().ID, flowMandatoryInvite, values)
		next, _ := h.creatorFlowFor(c.Sender().ID)
		return h.promptCreatorFlow(c, next)
	}
	return h.persistMandatoryChat(c, creatorFlow{Step: flowMandatoryInvite, Values: values})
}

func (h *Handler) persistMandatoryChat(c tele.Context, flow creatorFlow) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	chatID, _ := strconv.ParseInt(flow.Values["chat_id"], 10, 64)
	chat := MandatoryChat{
		ID:        chatID,
		Title:     flow.Values["title"],
		Username:  flow.Values["username"],
		Type:      flow.Values["chat_type"],
		InviteURL: flow.Values["invite_url"],
		Active:    true,
	}
	var err error
	if flow.Values["action"] == "update" {
		oldID, _ := strconv.ParseInt(flow.Values["old_id"], 10, 64)
		err = h.owners.UpdateMandatoryChat(ctx, oldID, chat)
	} else {
		err = h.owners.AddMandatoryChat(ctx, chat)
	}
	if err != nil {
		h.log.Error("save mandatory chat", "chat_id", chatID, "error", err)
		return c.Send(msgPersistMandatoryChat01)
	}
	_ = h.owners.RecordAudit(ctx, c.Sender().ID, "mandatory_saved", "mandatory", fmt.Sprintf("chat=%d action=%s", chatID, flow.Values["action"]))
	h.clearCreatorFlow(c.Sender().ID)
	actionText := msgPersistMandatoryChat02
	if flow.Values["action"] == "update" {
		actionText = msgPersistMandatoryChat03
	}
	return c.Send(fmt.Sprintf(msgPersistMandatoryChat04, actionText, html.EscapeString(chat.Title), chatID, html.EscapeString(chat.Type)), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
}

// registerPrivateGroupFromGroup completes owner registration for private groups.
// The intended owner must send this command from the target group after adding the bot as admin.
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

// ==================== group_owner.go ====================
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

func (h *Handler) handleGroupOwnerButton(c tele.Context, text string) (bool, error) {
	userID := c.Sender().ID
	switch text {
	case OwnerGroup, OwnerAdmins, OwnerSpecial, OwnerMembers, OwnerBackToPanel,
		OwnerAdminAdd, OwnerAdminList, OwnerAdminRemove,
		OwnerSpecialAdd, OwnerSpecialTimed, OwnerSpecialList, OwnerSpecialRemove,
		OwnerBan, OwnerBanTimed, OwnerMute, OwnerMuteTimed, OwnerWarn:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		o, err := h.owners.FindByTelegramID(ctx, userID)
		if err != nil || !o.Active {
			h.clearOwnerAction(userID)
			return true, c.Send(msgHandleGroupOwnerButton01, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
		}
		if err := h.verifyGroupBotRights(o.GroupChatID); err != nil {
			return true, c.Send(msgHandleGroupOwnerButton02)
		}
		if err := h.groups.Provision(ctx, o.GroupChatID); err != nil {
			return true, c.Send(msgHandleGroupOwnerButton03)
		}
		switch text {
		case OwnerBackToPanel:
			h.clearOwnerAction(userID)
			return true, c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerPanel()})
		case OwnerGroup:
			h.clearOwnerAction(userID)
			if err := c.Send(ownerGroupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
				return true, err
			}
			return true, c.Send(msgHandleGroupOwnerButton04+h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerSectionBack()})
		case OwnerAdmins:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "admins"); err != nil {
				return true, err
			}
			return true, c.Send(msgHandleGroupOwnerButton05, &tele.SendOptions{ReplyMarkup: OwnerAdminsMenu()})
		case OwnerSpecial:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "special"); err != nil {
				return true, err
			}
			return true, c.Send(msgHandleGroupOwnerButton06, &tele.SendOptions{ReplyMarkup: OwnerSpecialMenu()})
		case OwnerMembers:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "members"); err != nil {
				return true, err
			}
			return true, c.Send(msgHandleGroupOwnerButton07, &tele.SendOptions{ReplyMarkup: OwnerMembersMenu()})
		case OwnerAdminList:
			if err := h.sendOwnerActionGuide(c, "list_admin"); err != nil {
				return true, err
			}
			return true, h.sendOwnerModerationList(c, o.GroupChatID, "admins")
		case OwnerSpecialList:
			if err := h.sendOwnerActionGuide(c, "list_special"); err != nil {
				return true, err
			}
			return true, h.sendOwnerModerationList(c, o.GroupChatID, "special")
		case OwnerAdminAdd:
			if err := h.sendOwnerActionGuide(c, "add_admin"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_admin", Step: "target", Section: "admins"})
			return true, c.Send(ownerActionPrompt("add_admin", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerAdminRemove:
			if err := h.sendOwnerActionGuide(c, "remove_admin"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "remove_admin", Step: "target", Section: "admins"})
			return true, c.Send(ownerActionPrompt("remove_admin", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerSpecialAdd:
			if err := h.sendOwnerActionGuide(c, "add_special"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_special", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("add_special", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerSpecialTimed:
			if err := h.sendOwnerActionGuide(c, "add_special_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_special_timed", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("add_special_timed", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerSpecialRemove:
			if err := h.sendOwnerActionGuide(c, "remove_special"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "remove_special", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("remove_special", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerBan:
			if err := h.sendOwnerActionGuide(c, "ban"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "ban", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("ban", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerBanTimed:
			if err := h.sendOwnerActionGuide(c, "ban_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "ban_timed", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("ban_timed", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerMute:
			if err := h.sendOwnerActionGuide(c, "mute"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "mute", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("mute", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerMuteTimed:
			if err := h.sendOwnerActionGuide(c, "mute_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "mute_timed", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("mute_timed", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerWarn:
			if err := h.sendOwnerActionGuide(c, "warn"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "warn", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("warn", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		}
	}

	if text == OwnerBackStep {
		flow, ok := h.ownerActionFor(userID)
		if !ok {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			o, err := h.owners.FindByTelegramID(ctx, userID)
			if err != nil || !o.Active {
				return true, c.Send(msgHandleGroupOwnerButton08)
			}
			return true, c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerPanel()})
		}
		if flow.PreviousStep != "" {
			flow.Step = flow.PreviousStep
			flow.PreviousStep = ""
			h.setOwnerAction(userID, flow)
			return true, c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		}
		h.clearOwnerAction(userID)
		return true, h.sendOwnerSection(c, flow.GroupID, flow.Section)
	}
	return false, nil
}

func (h *Handler) sendOwnerSection(c tele.Context, groupID int64, section string) error {
	switch section {
	case "admins", "special", "members":
		if err := h.sendOwnerSectionGuide(c, section); err != nil {
			return err
		}
		switch section {
		case "admins":
			return c.Send(msgHandleGroupOwnerButton05, &tele.SendOptions{ReplyMarkup: OwnerAdminsMenu()})
		case "special":
			return c.Send(msgHandleGroupOwnerButton06, &tele.SendOptions{ReplyMarkup: OwnerSpecialMenu()})
		default:
			return c.Send(msgHandleGroupOwnerButton07, &tele.SendOptions{ReplyMarkup: OwnerMembersMenu()})
		}
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		o, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
		if err != nil || !o.Active || o.GroupChatID != groupID {
			return c.Send(msgSendOwnerSection01)
		}
		if err := c.Send(ownerGroupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return err
		}
		return c.Send(msgHandleGroupOwnerButton04+h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerSectionBack()})
	}
}

func ownerActionPrompt(action, step string) string {
	if step == "target" {
		switch action {
		case "add_admin":
			return msgOwnerActionPrompt01
		case "remove_admin":
			return msgOwnerActionPrompt02
		case "add_special":
			return msgOwnerActionPrompt03
		case "add_special_timed":
			return msgOwnerActionPrompt04
		case "remove_special":
			return msgOwnerActionPrompt05
		case "ban":
			return msgOwnerActionPrompt06
		case "ban_timed":
			return msgOwnerActionPrompt07
		case "mute":
			return msgOwnerActionPrompt08
		case "mute_timed":
			return msgOwnerActionPrompt09
		case "warn":
			return msgOwnerActionPrompt10
		}
	}
	if step == "duration" {
		if action == "add_special_timed" {
			return msgOwnerActionPrompt11
		}
		return msgOwnerActionPrompt12
	}
	if step == "reason" {
		return msgOwnerActionPrompt13
	}
	return msgOwnerActionPrompt14
}

func (h *Handler) handleOwnerActionInput(c tele.Context, flow ownerActionFlow, input string) error {
	userID := c.Sender().ID
	if strings.TrimSpace(input) == "/cancel" || strings.TrimSpace(input) == msgPanelButton07 || strings.TrimSpace(input) == msgPanelButton08 {
		h.clearOwnerAction(userID)
		return c.Send(msgPanelButton09, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	registered, err := h.owners.FindByTelegramID(ctx, userID)
	if err != nil || !registered.Active || registered.GroupChatID != flow.GroupID {
		h.clearOwnerAction(userID)
		return c.Send(msgHandleOwnerActionInput01, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.verifyGroupBotRights(flow.GroupID); err != nil {
		h.clearOwnerAction(userID)
		return c.Send(msgHandleOwnerActionInput02, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}

	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return c.Send(msgHandleOwnerActionInput03)
	}
	repo := NewModerationRepository(db)

	if flow.Step == "target" {
		target, err := h.resolveGroupMember(ctx, repo, flow.GroupID, input)
		if err != nil {
			return c.Send(msgHandleOwnerActionInput04)
		}
		if target.TelegramID == registered.TelegramID || target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && target.TelegramID == h.bot.Me.ID) {
			return c.Send(msgHandleOwnerActionInput05)
		}
		if target.TelegramID == userID && (flow.Action == "add_admin" || flow.Action == "add_special" || flow.Action == "add_special_timed" || flow.Action == "ban" || flow.Action == "ban_timed" || flow.Action == "mute" || flow.Action == "mute_timed" || flow.Action == "warn") {
			return c.Send(msgHandleOwnerActionInput06)
		}
		flow.Target = target

		switch flow.Action {
		case "add_admin", "add_special", "add_special_timed", "ban", "ban_timed", "mute", "mute_timed", "warn":
			if err := h.ensureTargetIsGroupMember(flow.GroupID, target.TelegramID); err != nil {
				return c.Send("⛔ " + err.Error())
			}
		}

		switch flow.Action {
		case "add_admin", "add_special", "remove_admin", "remove_special", "ban", "mute":
			return h.completeOwnerAction(c, flow, repo, 0, "")
		case "add_special_timed", "ban_timed", "mute_timed":
			flow.PreviousStep = "target"
			flow.Step = "duration"
			h.setOwnerAction(userID, flow)
			return c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case "warn":
			flow.PreviousStep = "target"
			flow.Step = "reason"
			h.setOwnerAction(userID, flow)
			return c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		}
	}

	if flow.Step == "duration" {
		minutes, ok := parsePositiveMinutes(input)
		if !ok {
			return c.Send(msgHandleOwnerActionInput07)
		}
		if _, err := minutesFromNow(minutes); err != nil {
			return c.Send(msgHandleOwnerActionInput08)
		}
		return h.completeOwnerAction(c, flow, repo, minutes, "")
	}
	if flow.Step == "reason" {
		reason := strings.TrimSpace(input)
		if reason == "" {
			return c.Send(msgHandleOwnerActionInput09)
		}
		if reason == msgHandleOwnerActionInput10 {
			reason = msgHandleOwnerActionInput11
		}
		return h.completeOwnerAction(c, flow, repo, 0, reason)
	}
	return c.Send(msgHandleOwnerActionInput12, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
}

func (h *Handler) completeOwnerAction(c tele.Context, flow ownerActionFlow, repo *ModerationRepository, minutes int64, reason string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	actorID := c.Sender().ID
	registered, err := h.owners.FindByTelegramID(ctx, actorID)
	if err != nil || !registered.Active || registered.GroupChatID != flow.GroupID {
		h.clearOwnerAction(actorID)
		return c.Send(msgCompleteOwnerAction01)
	}
	if flow.Target.TelegramID == registered.TelegramID || flow.Target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && flow.Target.TelegramID == h.bot.Me.ID) {
		return c.Send(msgHandleOwnerActionInput05)
	}

	role := "owner-dm"
	target := flow.Target
	switch flow.Action {
	case "add_admin":
		err := repo.AddAdmin(ctx, target)
		if err != nil {
			return c.Send(msgCompleteOwnerAction02 + err.Error())
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "add_admin", TargetID: target.TelegramID, Username: target.Username, Details: "added via private panel"})
		return h.finishOwnerAction(c, "✅ "+html.EscapeString(memberDisplay(target))+msgCompleteOwnerAction03)
	case "remove_admin":
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return c.Send(msgCompleteOwnerAction04)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_admin", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
		return h.finishOwnerAction(c, msgCompleteOwnerAction05+html.EscapeString(memberDisplay(target))+msgCompleteOwnerAction06)
	case "add_special", "add_special_timed":
		var expires *int64
		if minutes > 0 {
			unix, err := minutesFromNow(minutes)
			if err != nil {
				return c.Send(msgCompleteOwnerAction07)
			}
			expires = &unix
		}
		if err := repo.AddSpecial(ctx, target, expires); err != nil {
			return c.Send(msgCompleteOwnerAction08)
		}
		detail := msgCompleteOwnerAction09
		if expires != nil {
			detail = formatJalaliDateTime(*expires)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "add_special", TargetID: target.TelegramID, Username: target.Username, Details: detail})
		return h.finishOwnerAction(c, fmt.Sprintf(msgCompleteOwnerAction10, html.EscapeString(memberDisplay(target)), html.EscapeString(detail)))
	case "remove_special":
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return c.Send(msgCompleteOwnerAction11)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_special", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
		return h.finishOwnerAction(c, msgCompleteOwnerAction12+html.EscapeString(memberDisplay(target))+msgCompleteOwnerAction06)
	case "ban", "ban_timed":
		notice, actionErr := h.applyBan(ctx, flow.GroupID, repo, actorID, role, target, minutes)
		if actionErr != nil {
			return c.Send(msgCompleteOwnerAction13 + html.EscapeString(actionErr.Error()))
		}
		if _, sendErr := h.bot.Send(&tele.Chat{ID: flow.GroupID}, notice, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr != nil {
			return h.finishOwnerAction(c, msgCompleteOwnerAction14)
		}
		return h.finishOwnerAction(c, msgCompleteOwnerAction15+notice)
	case "mute", "mute_timed":
		notice, actionErr := h.applyMute(ctx, flow.GroupID, repo, actorID, role, target, minutes)
		if actionErr != nil {
			return c.Send(msgCompleteOwnerAction16 + html.EscapeString(actionErr.Error()))
		}
		if _, sendErr := h.bot.Send(&tele.Chat{ID: flow.GroupID}, notice, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr != nil {
			return h.finishOwnerAction(c, msgCompleteOwnerAction17)
		}
		return h.finishOwnerAction(c, msgCompleteOwnerAction18+notice)
	case "warn":
		if err := h.ensureTargetIsGroupMember(flow.GroupID, target.TelegramID); err != nil {
			return c.Send("⛔ " + err.Error())
		}
		count, err := repo.AddWarning(ctx, target, actorID, reason)
		if err != nil {
			return c.Send(msgCompleteOwnerAction19)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "warning", TargetID: target.TelegramID, Username: target.Username, Details: reason})
		_, _ = h.bot.Send(&tele.Chat{ID: flow.GroupID}, fmt.Sprintf(msgCompleteOwnerAction20, html.EscapeString(memberDisplay(target)), html.EscapeString(reason), count), &tele.SendOptions{ParseMode: tele.ModeHTML})
		return h.finishOwnerAction(c, msgCompleteOwnerAction21)
	}
	return c.Send(msgCompleteOwnerAction22)
}

func (h *Handler) finishOwnerAction(c tele.Context, message string) error {
	h.clearOwnerAction(c.Sender().ID)
	return c.Send(message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerPanel()})
}

func (h *Handler) resolveGroupMember(ctx context.Context, repo *ModerationRepository, groupID int64, input string) (Member, error) {
	input = strings.TrimSpace(input)
	if id, ok := parsePositiveMinutes(input); ok {
		member := Member{TelegramID: id}
		if known, e := repo.FindMemberByID(ctx, id); e == nil {
			member = known
		}
		return member, nil
	}
	username := strings.TrimPrefix(input, "@")
	if !validGroupUsername(username) {
		return Member{}, errors.New("invalid username")
	}
	member, err := h.resolveKnownGroupUsername(ctx, repo, groupID, username)
	if err != nil {
		return Member{}, errors.New(msgResolveGroupMember01)
	}
	return member, nil
}

func (h *Handler) sendOwnerModerationList(c tele.Context, groupID int64, kind string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Send(msgHandleOwnerActionInput03)
	}
	repo := NewModerationRepository(db)
	if kind == "admins" {
		list, err := repo.ListAdmins(ctx, 50)
		if err != nil {
			return c.Send(msgSendOwnerModerationList01)
		}
		return c.Send(formatModerationMembers(msgSendOwnerModerationList02, list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: OwnerAdminsMenu()})
	}
	list, err := repo.ListSpecial(ctx, 50)
	if err != nil {
		return c.Send(msgSendOwnerModerationList03)
	}
	return c.Send(formatModerationMembers(msgSendOwnerModerationList04, list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: OwnerSpecialMenu()})
}

type copyCommand struct {
	label string
	value string
}

// guideCommandLines renders commands as plain, monospace text. Help messages
// intentionally have no inline keyboard: users copy a command from the message
// and send it in the target group chat.
func guideCommandLines(commands []copyCommand) []string {
	lines := make([]string, 0, len(commands))
	for _, command := range commands {
		label := strings.TrimSpace(strings.TrimPrefix(command.label, "📋"))
		lines = append(lines, "• <b>"+htmlEscape(label)+"</b>\n<code>"+htmlEscape(command.value)+"</code>")
	}
	return lines
}

func buildCommandGuideMessage(title, description string, commands []copyCommand) string {
	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString(description)
	b.WriteString(msgBuildCommandGuideMessage01)
	b.WriteString(strings.Join(guideCommandLines(commands), "\n"))
	b.WriteString(msgBuildCommandGuideMessage02)
	b.WriteString(msgBuildCommandGuideMessage03)
	b.WriteString(msgBuildCommandGuideMessage04)
	b.WriteString(msgBuildCommandGuideMessage05)
	b.WriteString(msgBuildCommandGuideMessage06)
	b.WriteString(msgBuildCommandGuideMessage07)
	return b.String()
}

func ownerActionGuide(action string) (string, string, []copyCommand, bool) {
	adminCommands := []copyCommand{
		{msgOwnerActionGuide01, msgOwnerActionGuide02},
		{msgOwnerActionGuide03, msgOwnerActionGuide04},
		{msgOwnerActionGuide05, msgOwnerActionGuide06},
		{msgOwnerActionGuide07, msgOwnerActionGuide08},
		{msgOwnerActionGuide09, msgOwnerActionGuide10},
	}
	specialCommands := []copyCommand{
		{msgOwnerActionGuide11, msgOwnerActionGuide12},
		{msgOwnerActionGuide13, msgOwnerActionGuide14},
		{msgOwnerActionGuide15, msgOwnerActionGuide16},
		{msgOwnerActionGuide17, msgOwnerActionGuide18},
		{msgOwnerActionGuide19, msgOwnerActionGuide20},
		{msgOwnerActionGuide21, msgOwnerActionGuide22},
		{msgOwnerActionGuide23, msgOwnerActionGuide24},
	}
	banCommands := []copyCommand{
		{msgOwnerActionGuide25, msgOwnerActionGuide26},
		{msgOwnerActionGuide27, msgOwnerActionGuide28},
		{msgOwnerActionGuide29, msgOwnerActionGuide30},
		{msgOwnerActionGuide31, msgOwnerActionGuide32},
		{msgOwnerActionGuide33, msgOwnerActionGuide34},
		{msgOwnerActionGuide35, msgOwnerActionGuide36},
		{msgOwnerActionGuide37, msgOwnerActionGuide38},
		{msgOwnerActionGuide39, msgOwnerActionGuide40},
		{msgOwnerActionGuide41, msgOwnerActionGuide42},
		{msgOwnerActionGuide43, msgOwnerActionGuide44},
		{msgOwnerActionGuide45, msgOwnerActionGuide46},
		{msgOwnerActionGuide47, msgOwnerActionGuide48},
		{msgOwnerActionGuide49, msgOwnerActionGuide50},
		{msgOwnerActionGuide51, msgOwnerActionGuide52},
		{msgOwnerActionGuide53, msgOwnerActionGuide54},
		{msgOwnerActionGuide55, msgOwnerActionGuide56},
		{msgOwnerActionGuide57, msgOwnerActionGuide58},
		{msgOwnerActionGuide59, msgOwnerActionGuide60},
		{msgOwnerActionGuide61, msgOwnerActionGuide62},
	}
	muteCommands := []copyCommand{
		{msgOwnerActionGuide63, msgOwnerActionGuide64},
		{msgOwnerActionGuide65, msgOwnerActionGuide66},
		{msgOwnerActionGuide67, msgOwnerActionGuide68},
		{msgOwnerActionGuide69, msgOwnerActionGuide70},
		{msgOwnerActionGuide71, msgOwnerActionGuide72},
		{msgOwnerActionGuide73, msgOwnerActionGuide74},
		{msgOwnerActionGuide75, msgOwnerActionGuide76},
	}
	warningCommands := []copyCommand{
		{msgOwnerActionGuide77, msgOwnerActionGuide78},
		{msgOwnerActionGuide79, msgOwnerActionGuide80},
		{msgOwnerActionGuide81, msgOwnerActionGuide82},
		{msgOwnerActionGuide83, msgOwnerActionGuide84},
		{msgOwnerActionGuide85, msgOwnerActionGuide86},
	}

	switch action {
	case "add_admin":
		return msgOwnerActionGuide87, msgOwnerActionGuide88, adminCommands, true
	case "remove_admin":
		return msgOwnerActionGuide89, msgOwnerActionGuide90, adminCommands, true
	case "list_admin":
		return msgOwnerActionGuide91, msgOwnerActionGuide92, adminCommands, true
	case "add_special":
		return msgOwnerActionGuide93, msgOwnerActionGuide94, specialCommands, true
	case "add_special_timed":
		return msgOwnerActionGuide95, msgOwnerActionGuide96, specialCommands, true
	case "remove_special":
		return msgOwnerActionGuide97, msgOwnerActionGuide98, specialCommands, true
	case "list_special":
		return msgOwnerActionGuide99, msgOwnerActionGuide100, specialCommands, true
	case "ban":
		return msgOwnerActionGuide101, msgOwnerActionGuide102, banCommands, true
	case "ban_timed":
		return msgOwnerActionGuide103, msgOwnerActionGuide104, banCommands, true
	case "unban":
		return msgOwnerActionGuide105, msgOwnerActionGuide106, banCommands, true
	case "mute":
		return msgOwnerActionGuide107, msgOwnerActionGuide108, muteCommands, true
	case "mute_timed":
		return msgOwnerActionGuide109, msgOwnerActionGuide110, muteCommands, true
	case "unmute":
		return msgOwnerActionGuide111, msgOwnerActionGuide112, muteCommands, true
	case "warn":
		return msgOwnerActionGuide113, msgOwnerActionGuide114, warningCommands, true
	case "clear_warnings":
		return msgOwnerActionGuide115, msgOwnerActionGuide116, warningCommands, true
	default:
		return "", "", nil, false
	}
}

func (h *Handler) sendOwnerActionGuide(c tele.Context, action string) error {
	title, description, commands, ok := ownerActionGuide(action)
	if !ok {
		return fmt.Errorf("unknown owner action guide %q", action)
	}
	body := buildCommandGuideMessage(title, description, commands)
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func htmlEscape(value string) string {
	value = strings.ReplaceAll(value, "&", "&amp;")
	value = strings.ReplaceAll(value, "<", "&lt;")
	value = strings.ReplaceAll(value, ">", "&gt;")
	return value
}

func groupCommandGuide() []copyCommand {
	return []copyCommand{
		{msgGroupCommandGuide01, msgOwnerActionGuide02},
		{msgGroupCommandGuide02, msgOwnerActionGuide04},
		{msgOwnerActionGuide09, msgOwnerActionGuide10},
		{msgGroupCommandGuide03, msgOwnerActionGuide06},
		{msgGroupCommandGuide04, msgOwnerActionGuide08},
		{msgGroupCommandGuide05, msgOwnerActionGuide12},
		{msgGroupCommandGuide06, msgOwnerActionGuide14},
		{msgGroupCommandGuide07, msgOwnerActionGuide16},
		{msgGroupCommandGuide08, msgOwnerActionGuide18},
		{msgOwnerActionGuide23, msgOwnerActionGuide24},
		{msgOwnerActionGuide19, msgOwnerActionGuide20},
		{msgOwnerActionGuide21, msgOwnerActionGuide22},
		{msgOwnerActionGuide25, msgOwnerActionGuide26},
		{msgGroupCommandGuide09, msgOwnerActionGuide54},
		{msgOwnerActionGuide27, msgOwnerActionGuide28},
		{msgGroupCommandGuide10, msgOwnerActionGuide60},
		{msgOwnerActionGuide29, msgOwnerActionGuide30},
		{msgOwnerActionGuide31, msgOwnerActionGuide32},
		{msgOwnerActionGuide33, msgOwnerActionGuide34},
		{msgOwnerActionGuide35, msgOwnerActionGuide36},
		{msgOwnerActionGuide37, msgOwnerActionGuide38},
		{msgOwnerActionGuide39, msgOwnerActionGuide40},
		{msgOwnerActionGuide41, msgOwnerActionGuide42},
		{msgOwnerActionGuide43, msgOwnerActionGuide44},
		{msgOwnerActionGuide45, msgOwnerActionGuide46},
		{msgOwnerActionGuide47, msgOwnerActionGuide48},
		{msgOwnerActionGuide49, msgOwnerActionGuide50},
		{msgOwnerActionGuide51, msgOwnerActionGuide52},
		{msgOwnerActionGuide61, msgOwnerActionGuide62},
		{msgOwnerActionGuide63, msgOwnerActionGuide64},
		{msgGroupCommandGuide11, msgOwnerActionGuide72},
		{msgOwnerActionGuide65, msgOwnerActionGuide66},
		{msgGroupCommandGuide12, msgOwnerActionGuide74},
		{msgOwnerActionGuide67, msgOwnerActionGuide68},
		{msgOwnerActionGuide69, msgOwnerActionGuide70},
		{msgOwnerActionGuide75, msgOwnerActionGuide76},
		{msgOwnerActionGuide77, msgGroupCommandGuide13},
		{msgOwnerActionGuide79, msgGroupCommandGuide14},
		{msgOwnerActionGuide81, msgOwnerActionGuide82},
		{msgOwnerActionGuide83, msgOwnerActionGuide84},
		{msgOwnerActionGuide85, msgOwnerActionGuide86},
	}
}

func (h *Handler) sendGroupCommandGuide(c tele.Context) error {
	commands := groupCommandGuide()
	description := msgSendGroupCommandGuide01
	body := buildCommandGuideMessage(msgSendGroupCommandGuide02, description, commands)
	return h.replyGroup(c, body)
}

// ownerSectionGuideData returns the help content and copyable commands for a
// section. It is intentionally separate from the sending function for testing.
func ownerSectionGuideData(section string) (string, string, []copyCommand, bool) {
	switch section {
	case "admins":
		return msgOwnerSectionGuideData01, msgOwnerSectionGuideData02, []copyCommand{
			{msgOwnerSectionGuideData03, msgOwnerActionGuide02},
			{msgOwnerSectionGuideData04, msgOwnerActionGuide04},
			{msgOwnerActionGuide09, msgOwnerActionGuide10},
			{msgGroupCommandGuide03, msgOwnerActionGuide06},
			{msgGroupCommandGuide04, msgOwnerActionGuide08},
		}, true
	case "special":
		return msgOwnerSectionGuideData05, msgOwnerSectionGuideData06, []copyCommand{
			{msgOwnerSectionGuideData07, msgOwnerActionGuide12},
			{msgOwnerActionGuide13, msgOwnerActionGuide14},
			{msgOwnerSectionGuideData08, msgOwnerActionGuide16},
			{msgOwnerSectionGuideData09, msgOwnerActionGuide18},
			{msgOwnerSectionGuideData10, msgOwnerActionGuide24},
			{msgOwnerSectionGuideData11, msgOwnerActionGuide20},
			{msgOwnerActionGuide21, msgOwnerActionGuide22},
		}, true
	case "members":
		return msgOwnerSectionGuideData12, msgOwnerSectionGuideData13, groupCommandGuide(), true
	default:
		return "", "", nil, false
	}
}

// sendOwnerSectionGuide sends a text-only guide. It does not attach an inline
// keyboard or a separate Help button; commands are displayed as code text.
func (h *Handler) sendOwnerSectionGuide(c tele.Context, section string) error {
	title, description, commands, ok := ownerSectionGuideData(section)
	if !ok {
		return fmt.Errorf("unknown owner section guide %q", section)
	}
	body := buildCommandGuideMessage(title, description, commands)
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

const creatorPanelHelpText = msgGlobal02

const creatorGroupsHelpText = msgGlobal03

const creatorMandatoryHelpText = msgGlobal04

const creatorFeaturesHelpText = msgGlobal05

const creatorBroadcastHelpText = msgGlobal06

const creatorBackupHelpText = msgGlobal07

const creatorSettingsHelpText = msgGlobal08

const creatorFlowHelpText = msgGlobal09

const ownerPanelHelpText = msgGlobal10

const ownerGroupHelpText = msgGlobal11

const ownerAdminsHelpText = msgGlobal12

const ownerSpecialHelpText = msgGlobal13

const ownerMembersHelpText = msgGlobal14

const ownerFlowHelpText = msgGlobal15

// ==================== group.go ====================
func isGroupChat(chat *tele.Chat) bool {
	return chat != nil && (chat.Type == tele.ChatGroup || chat.Type == tele.ChatSuperGroup)
}

// cacheGroupSender remembers users from supported group message events in
// registered or creator-provisioned groups. It allows later @username
// moderation without requiring a private /start interaction.
func (h *Handler) cacheGroupSender(c tele.Context) error {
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

// handleGroupMembershipEvent stores IDs and usernames as soon as users join,
// even before they send their first ordinary message.
func (h *Handler) handleGroupMembershipEvent(c tele.Context) error {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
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
	cache := func(u *tele.User) {
		if u == nil || u.IsBot {
			return
		}
		if err := repo.UpsertMember(ctx, Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}); err != nil {
			h.log.Warn("cache joined group member", "group_id", c.Chat().ID, "user_id", u.ID, "error", err)
		}
	}
	cache(msg.Sender)
	cache(msg.UserJoined)
	cache(msg.UserLeft)
	for i := range msg.UsersJoined {
		cache(&msg.UsersJoined[i])
	}
	return nil
}

// handleBotGroupAdminUpdate provisions the group's isolated database immediately
// when Telegram reports that this bot has become an administrator. The creator
// can then issue moderation commands in that group without registering a group
// owner first.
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

// groupReference represents a group identifier the creator can provide.
// Private invite links need a second confirmation from inside the group because
// Telegram's Bot API getChat accepts a chat ID or public username, not invite URLs.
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

// resolveKnownGroupUsername resolves a username from data Telegram has
// already exposed to this bot: users cached in this group's database,
// current Telegram group administrators, or users known to the bot's
// central private-chat registry. Bot API does not provide a global lookup
// for arbitrary usernames, so an unknown non-admin cannot be resolved here.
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

	// Parse first so ordinary chat messages never create group databases.
	command, args, isCommand := parseGroupModerationCommand(msg.Text)
	if !isCommand {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	sender := c.Sender()
	isCreator := isSuperOwnerID(sender.ID, h.cfg.SuperOwnerID)

	registered, lookupErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	groupNeedsProvision := false
	if errors.Is(lookupErr, sql.ErrNoRows) {
		// The super owner is intentionally allowed to operate in ANY group
		// where the bot is present, even when that group has no registered
		if !isCreator {
			return nil
		}
		groupNeedsProvision = true
		registered = Owner{GroupChatID: c.Chat().ID, Active: true}
	} else if lookupErr != nil {
		h.log.Error("lookup group owner before moderation command", "group_id", c.Chat().ID, "error", lookupErr)
		if isCreator {
			return h.replyGroup(c, msgGroupLookupFailed+html.EscapeString(lookupErr.Error()))
		}
		return nil
	}

	// The super owner can use the bot in every group, registered or not.
	// Provision is idempotent and also repairs a missing database behind an
	// old storage directory. For other users, initialize only missing storage.
	if isCreator || groupNeedsProvision || !h.groups.IsProvisioned(c.Chat().ID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			h.log.Error("ensure group moderation storage", "group_id", c.Chat().ID, "error", err)
			if isCreator {
				return h.replyGroup(c, msgGroupProvisionFailed+html.EscapeString(err.Error()))
			}
			return nil
		}
	}

	if !isCreator {
		if maintenance, e := h.owners.Setting(ctx, "maintenance_mode"); e == nil && strings.EqualFold(maintenance, "on") {
			return nil
		}
	}

	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Error("open group moderation database", "group_id", c.Chat().ID, "error", err)
		if isCreator {
			return h.replyGroup(c, msgGroupDatabaseFailed+html.EscapeString(err.Error()))
		}
		return nil
	}
	repo := NewModerationRepository(db)
	_ = repo.UpsertMember(ctx, Member{
		TelegramID: sender.ID,
		Username:   sender.Username,
		Name:       strings.TrimSpace(sender.FirstName + " " + sender.LastName),
	})
	if command == msgHandleGroupText01 || command == msgHandleGroupText02 {
		return h.sendGroupCommandGuide(c)
	}
	role, allowed, err := h.groupActorRole(ctx, repo, registered, sender.ID)
	if err != nil {
		return h.replyGroup(c, msgPermissionCheckFailed)
	}
	if !allowed {
		return h.replyGroup(c, msgNoModerationPermission)
	}
	if command == msgOwnerActionGuide10 {
		members, listErr := repo.ListAdmins(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, msgAdminsListFailed)
		}
		return h.replyGroup(c, formatModerationMembers(msgHandleGroupText03, members))
	}
	if command == msgOwnerActionGuide24 {
		members, listErr := repo.ListSpecial(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, msgSpecialListFailed)
		}
		return h.replyGroup(c, formatModerationMembers(msgSendOwnerModerationList04, members))
	}

	target, durationMinutes, reason, err := h.parseCommandTarget(ctx, repo, msg, command, args)
	if err != nil {
		return h.replyGroup(c, "⚠️ "+err.Error())
	}
	if target.TelegramID == registered.TelegramID || target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && target.TelegramID == h.bot.Me.ID) {
		return h.replyGroup(c, msgProtectedAccount)
	}
	if role == "admin" {
		isTargetAdmin, adminErr := repo.IsAdmin(ctx, target.TelegramID)
		if adminErr != nil {
			return h.replyGroup(c, msgTargetRoleCheckFailed)
		}
		if isTargetAdmin && (command == msgOwnerActionGuide54 || command == msgOwnerActionGuide56 || command == msgHandleGroupText04 || command == msgOwnerActionGuide58 || command == msgOwnerActionGuide62 || command == msgOwnerActionGuide72 || command == msgOwnerActionGuide76 || command == msgHandleGroupText05 || command == msgOwnerActionGuide86) {
			return h.replyGroup(c, msgPeerAdminActionDenied)
		}
	}

	switch command {
	case msgOwnerActionGuide04:
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if err := repo.AddAdmin(ctx, target); err != nil {
			return h.replyGroup(c, msgAddAdminFailed+html.EscapeString(err.Error()))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_admin", target, msgHandleGroupText06)
		return h.replyGroup(c, messageAdminAdded(memberDisplay(target), target.TelegramID))
	case msgOwnerActionGuide08:
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, msgAdminNotFound)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_admin", target, msgHandleGroupText07)
		return h.replyGroup(c, messageAdminRemoved(memberDisplay(target)))
	case msgOwnerActionGuide14:
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		var expires *int64
		if durationMinutes > 0 {
			unix, e := minutesFromNow(durationMinutes)
			if e != nil {
				return h.replyGroup(c, msgSpecialDurationInvalid)
			}
			expires = &unix
		}
		if err := repo.AddSpecial(ctx, target, expires); err != nil {
			return h.replyGroup(c, msgSpecialAddFailed)
		}
		detail := msgCompleteOwnerAction09
		if expires != nil {
			detail = fmt.Sprintf(msgHandleGroupText08, formatJalaliDateTime(*expires))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_special", target, detail)
		return h.replyGroup(c, messageSpecialAdded(memberDisplay(target), detail))
	case msgOwnerActionGuide22:
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, msgSpecialNotFound)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_special", target, msgHandleGroupText09)
		return h.replyGroup(c, messageSpecialRemoved(memberDisplay(target)))
	case msgOwnerActionGuide54, msgOwnerActionGuide56, msgHandleGroupText04, msgOwnerActionGuide58:
		notice, actionErr := h.applyBan(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, msgBanFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgOwnerActionGuide62:
		notice, actionErr := h.applyUnban(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, msgUnbanFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgOwnerActionGuide76:
		notice, actionErr := h.applyUnmute(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, msgUnmuteFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgOwnerActionGuide86:
		removed, clearErr := repo.ClearWarnings(ctx, target.TelegramID)
		if clearErr != nil {
			return h.replyGroup(c, msgWarningsClearFailed+html.EscapeString(clearErr.Error()))
		}
		if removed == 0 {
			return h.replyGroup(c, msgNoWarnings)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "clear_warnings", target, fmt.Sprintf("%d warnings removed", removed))
		return h.replyGroup(c, messageWarningsCleared(int64(removed), memberDisplay(target)))
	case msgOwnerActionGuide72:
		notice, actionErr := h.applyMute(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, msgMuteFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgHandleGroupText05:
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if reason == "" {
			reason = msgHandleOwnerActionInput11
		}
		count, e := repo.AddWarning(ctx, target, sender.ID, reason)
		if e != nil {
			return h.replyGroup(c, msgWarningAddFailed)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "warning", target, reason)
		return h.replyGroup(c, messageWarningAdded(memberDisplay(target), reason, int64(count)))
	}
	return nil
}

// isSuperOwnerID intentionally depends only on the configured numeric ID.
// Telegram administrator status and group-owner registration never gate the creator.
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

	if msg.ReplyTo != nil && msg.ReplyTo.Sender != nil {
		u := msg.ReplyTo.Sender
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
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_ban", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return messageTemporaryBan(memberDisplay(target), minutes, formatJalaliDateTime(until)), nil
	}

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
		original, captureErr := h.captureOriginalMemberRights(groupID, member)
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
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_mute", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return messageTemporaryMute(memberDisplay(target), minutes, formatJalaliDateTime(until)), nil
	}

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
	var restoreRights tele.Rights
	if snapshot != nil {
		restoreRights = rightsFromMuteSnapshot(*snapshot)
	} else {
		// Compatibility path for users muted by older Wolf Security releases:
		// no original snapshot exists, so restore the current group defaults.
		restoreRights, err = h.defaultMemberRights(groupID)
		if err != nil {
			return "", fmt.Errorf(msgApplyUnmute03, err)
		}
	}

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
	sent, err := h.bot.Send(c.Chat(), message, &tele.SendOptions{ReplyTo: c.Message(), ParseMode: tele.ModeHTML})
	if err != nil {
		return err
	}
	// Keep group chats tidy: delete only the bot's response after 30 seconds.
	time.AfterFunc(30*time.Second, func() {
		if deleteErr := h.bot.Delete(sent); deleteErr != nil && h.log != nil {
			h.log.Warn("auto-delete group moderation response failed",
				"group_id", sent.Chat.ID, "message_id", sent.ID, "error", deleteErr)
		}
	})
	return nil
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

// ==================== messages.go ====================
const (
	msgTargetNotInGroup        = msgGlobal16
	msgTargetMembershipUnknown = msgGlobal17
	msgBanFailed               = msgGlobal18
	msgUnbanFailed             = msgGlobal19
	msgMuteFailed              = msgGlobal20
	msgUnmuteFailed            = msgGlobal21

	msgGroupLookupFailed      = msgGlobal22
	msgGroupProvisionFailed   = msgGlobal23
	msgGroupDatabaseFailed    = msgGlobal24
	msgPermissionCheckFailed  = msgGlobal25
	msgNoModerationPermission = msgGlobal26
	msgAdminsListFailed       = msgSendOwnerModerationList01
	msgSpecialListFailed      = msgGlobal27
	msgProtectedAccount       = msgGlobal28
	msgTargetRoleCheckFailed  = msgGlobal29
	msgPeerAdminActionDenied  = msgGlobal30
	msgAddAdminFailed         = msgCompleteOwnerAction02
	msgAdminNotFound          = msgGlobal31
	msgSpecialAddFailed       = msgCompleteOwnerAction08
	msgSpecialDurationInvalid = msgGlobal32
	msgSpecialNotFound        = msgCompleteOwnerAction11
	msgWarningsClearFailed    = msgGlobal33
	msgNoWarnings             = msgGlobal34
	msgWarningAddFailed       = msgCompleteOwnerAction19
)

func messageUserBanned(target string) string {
	return fmt.Sprintf(msgMessageUserBanned01, html.EscapeString(target))
}

func messageUserUnbanned(target string) string {
	return fmt.Sprintf(msgMessageUserUnbanned01, html.EscapeString(target))
}

func messageUserMuted(target string) string {
	return fmt.Sprintf(msgMessageUserMuted01, html.EscapeString(target))
}

func messageUserUnmuted(target string) string {
	return fmt.Sprintf(msgMessageUserUnmuted01, html.EscapeString(target))
}

func messageTemporaryBan(target string, minutes int64, until string) string {
	return fmt.Sprintf(msgMessageTemporaryBan01, html.EscapeString(target), persianDigits(fmt.Sprintf("%d", minutes)), until)
}

func messageTemporaryMute(target string, minutes int64, until string) string {
	return fmt.Sprintf(msgMessageTemporaryMute01, html.EscapeString(target), persianDigits(fmt.Sprintf("%d", minutes)), until)
}

func messageAdminAdded(target string, userID int64) string {
	return fmt.Sprintf(msgMessageAdminAdded01, html.EscapeString(target), persianDigits(fmt.Sprintf("%d", userID)))
}

func messageAdminRemoved(target string) string {
	return fmt.Sprintf(msgMessageAdminRemoved01, html.EscapeString(target))
}

func messageSpecialAdded(target, detail string) string {
	return fmt.Sprintf(msgMessageSpecialAdded01, html.EscapeString(target), html.EscapeString(detail))
}

func messageSpecialRemoved(target string) string {
	return fmt.Sprintf(msgMessageSpecialRemoved01, html.EscapeString(target))
}

func messageWarningsCleared(count int64, target string) string {
	return fmt.Sprintf(msgMessageWarningsCleared01, persianDigits(fmt.Sprintf("%d", count)), html.EscapeString(target))
}

func messageWarningAdded(target, reason string, count int64) string {
	return fmt.Sprintf(msgMessageWarningAdded01, html.EscapeString(target), html.EscapeString(reason), persianDigits(fmt.Sprintf("%d", count)))
}

// ==================== keyboards.go ====================
const (
	CreatorGroups    = msgGlobal35
	CreatorMandatory = msgGlobal36
	CreatorStats     = msgGlobal37
	CreatorBroadcast = msgGlobal38
	CreatorSecurity  = msgGlobal39
	CreatorServer    = msgGlobal40
	CreatorAudit     = msgGlobal41
	CreatorBackup    = msgGlobal42
	CreatorSettings  = msgGlobal43

	CreatorBackToPanel     = msgGlobal44
	CreatorBackStep        = msgGlobal45
	CreatorBroadcastSend   = msgGlobal46
	CreatorBroadcastCancel = msgGlobal47
	CreatorMaintenanceOn   = msgGlobal48
	CreatorMaintenanceOff  = msgGlobal49
	CreatorBackupNow       = msgGlobal50
	CreatorRestoreFile     = msgGlobal51

	CreatorAddOwner     = msgGlobal52
	CreatorListOwners   = msgGlobal53
	CreatorSearchOwner  = msgGlobal54
	CreatorEnableOwner  = msgGlobal55
	CreatorDisableOwner = msgGlobal56
	CreatorDeleteOwner  = msgGlobal57

	MandatoryAddChannel = msgGlobal58
	MandatoryAddGroup   = msgGlobal59
	MandatoryEdit       = msgGlobal60
	MandatoryDelete     = msgGlobal61
	MandatoryCheck      = msgGlobal62
	MandatoryStatus     = msgGlobal63

	MandatoryJoinConfirm = msgGlobal64

	OwnerGroup   = msgGlobal65
	OwnerAdmins  = msgGlobal66
	OwnerSpecial = msgGlobal67
	OwnerMembers = msgGlobal68

	OwnerBackToPanel = msgGlobal69
	OwnerBackStep    = msgGlobal45

	OwnerAdminAdd      = msgGlobal70
	OwnerAdminList     = msgOwnerActionGuide09
	OwnerAdminRemove   = msgGlobal71
	OwnerSpecialAdd    = msgGlobal72
	OwnerSpecialTimed  = msgGlobal73
	OwnerSpecialList   = msgOwnerActionGuide23
	OwnerSpecialRemove = msgGlobal74
	OwnerBan           = msgGlobal75
	OwnerBanTimed      = msgGlobal76
	OwnerMute          = msgGlobal77
	OwnerMuteTimed     = msgGlobal78
	OwnerWarn          = msgGlobal79
)

func styled(m *tele.ReplyMarkup, text string, style tele.ButtonStyle) tele.Btn {
	button := m.Text(text)
	button.Style = style
	return button
}

func CreatorPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorGroups, tele.ButtonStylePrimary), styled(m, CreatorMandatory, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorStats, tele.ButtonStylePrimary), styled(m, CreatorBroadcast, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorSecurity, tele.ButtonStylePrimary), styled(m, CreatorServer, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorAudit, tele.ButtonStylePrimary), styled(m, CreatorBackup, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorSettings, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorGroupsMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorAddOwner, tele.ButtonStyleSuccess), styled(m, CreatorListOwners, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorSearchOwner, tele.ButtonStylePrimary), styled(m, CreatorEnableOwner, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorDisableOwner, tele.ButtonStyleDanger), styled(m, CreatorDeleteOwner, tele.ButtonStyleDanger)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorMandatoryMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, MandatoryAddChannel, tele.ButtonStyleSuccess), styled(m, MandatoryAddGroup, tele.ButtonStylePrimary)),
		m.Row(styled(m, MandatoryEdit, tele.ButtonStylePrimary), styled(m, MandatoryDelete, tele.ButtonStyleDanger)),
		m.Row(styled(m, MandatoryCheck, tele.ButtonStyleSuccess), styled(m, MandatoryStatus, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, CreatorBackStep, tele.ButtonStylePrimary)))
	return m
}

func CreatorBroadcastKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorBroadcastSend, tele.ButtonStyleSuccess), styled(m, CreatorBroadcastCancel, tele.ButtonStyleDanger)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorSettingsKeyboard(maintenance bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	if maintenance {
		m.Reply(m.Row(styled(m, CreatorMaintenanceOff, tele.ButtonStyleSuccess)), m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)))
	} else {
		m.Reply(m.Row(styled(m, CreatorMaintenanceOn, tele.ButtonStyleDanger)), m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)))
	}
	return m
}

func CreatorFeatureBack() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)))
	return m
}

func GroupOwnerPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerGroup, tele.ButtonStylePrimary), styled(m, OwnerAdmins, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerSpecial, tele.ButtonStyleSuccess), styled(m, OwnerMembers, tele.ButtonStylePrimary)),
	)
	return m
}

func GroupOwnerSectionBack() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)))
	return m
}

func OwnerAdminsMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerAdminAdd, tele.ButtonStyleSuccess), styled(m, OwnerAdminList, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerAdminRemove, tele.ButtonStyleDanger)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerSpecialMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerSpecialAdd, tele.ButtonStyleSuccess), styled(m, OwnerSpecialTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerSpecialList, tele.ButtonStylePrimary), styled(m, OwnerSpecialRemove, tele.ButtonStyleDanger)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerMembersMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerBan, tele.ButtonStyleDanger), styled(m, OwnerBanTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerMute, tele.ButtonStyleDanger), styled(m, OwnerMuteTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerWarn, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerBackStep, tele.ButtonStylePrimary)))
	return m
}

func CreatorBackupMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorBackupNow, tele.ButtonStyleSuccess), styled(m, CreatorRestoreFile, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorRestoreConfirmKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, msgPanelButton02, tele.ButtonStyleDanger), styled(m, msgPanelButton03, tele.ButtonStylePrimary)))
	return m
}

func MandatoryJoinConfirmKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, MandatoryJoinConfirm, tele.ButtonStyleSuccess)))
	return m
}

// These labels are kept for handler routing and test assertions only.
// They are intentionally NOT added to any Reply Keyboard or Inline Keyboard.
// Help content is sent as a chat message when the user opens a feature section.
const (
	CreatorHelp          = msgGlobal80
	CreatorGroupsHelp    = msgGlobal81
	CreatorMandatoryHelp = msgGlobal82
	CreatorFlowHelp      = msgGlobal83

	OwnerHelp        = msgGlobal84
	OwnerGroupHelp   = msgGlobal85
	OwnerAdminHelp   = msgGlobal86
	OwnerSpecialHelp = msgGlobal87
	OwnerMembersHelp = msgGlobal88
	OwnerFlowHelp    = msgGlobal89
)
