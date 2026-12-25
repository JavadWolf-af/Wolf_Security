package app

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

// Source: panels.go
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
	forceAddPromptMu       sync.Mutex
	forceAddPromptAt       map[string]time.Time
	forceAddRoleCache      map[string]forceAddRoleCacheEntry
	burstMu                sync.Mutex
	burstWindows           map[string]burstWindow
	autoAnswerMu           sync.Mutex
	autoAnswerLast         map[string]time.Time
	autoAnswerReady        map[int64]bool
	core                   *CoreSystems
	mtproto                *MTProtoService
}

func Register(b *tele.Bot, cfg Config, owners *OwnerRepository, groups *GroupStore, logger *slog.Logger) *Handler {
	h := &Handler{
		cfg: cfg, bot: b, owners: owners, groups: groups, log: logger,
		flows: make(map[int64]creatorFlow), featureFlows: make(map[int64]creatorFeatureFlow),
		restorePending: make(map[int64]string), ownerActions: make(map[int64]ownerActionFlow),
		mandatoryRecheckQueue:  make(chan int64, 256),
		mandatoryRecheckQueued: make(map[int64]struct{}),
		mandatoryLastPrompt:    make(map[int64]time.Time),
		forceAddPromptAt:       make(map[string]time.Time),
		forceAddRoleCache:      make(map[string]forceAddRoleCacheEntry),
		burstWindows:           make(map[string]burstWindow),
		autoAnswerLast:         make(map[string]time.Time),
		autoAnswerReady:        make(map[int64]bool),
		core:                   nil,
	}
	h.core = NewCoreSystems(h)
	b.Handle("/start", h.start)
	b.Handle("/wolf_register", h.registerPrivateGroupFromGroup)
	b.Handle(tele.OnText, func(c tele.Context) error {
		h.trackGroupActivityMessage(c)
		return h.panelButton(c)
	})
	b.Handle(tele.OnCallback, h.handleLockCallback)
	b.Handle(tele.OnUserJoined, h.handleGroupMembershipEvent)
	b.Handle(tele.OnUserLeft, h.handleGroupMembershipEvent)
	// chat_member events require the bot to be an administrator in each
	// mandatory destination and "chat_member" in LongPoller.AllowedUpdates.
	b.Handle(tele.OnChatMember, func(c tele.Context) error {
		if err := h.handleMandatoryChatMemberUpdate(c); err != nil {
			return err
		}
		return h.handleGroupMandatoryMembershipUpdate(c)
	})
	b.Handle(tele.OnChatJoinRequest, h.handleIdentityGateJoinRequest)
	b.Handle(tele.OnMedia, func(c tele.Context) error {
		h.trackGroupActivityMessage(c)
		return h.handleCreatorBroadcastMedia(c)
	})
	b.Handle(tele.OnSticker, func(c tele.Context) error {
		h.trackGroupActivityMessage(c)
		return h.handleCreatorBroadcastMedia(c)
	})
	b.Handle(tele.OnVideoNote, func(c tele.Context) error {
		h.trackGroupActivityMessage(c)
		return h.handleCreatorBroadcastMedia(c)
	})
	b.Handle(tele.OnDocument, func(c tele.Context) error {
		h.trackGroupActivityMessage(c)
		return h.handleCreatorDocument(c)
	})
	// Cache senders from message types that do not pass through OnText/OnMedia,
	// so usernames can be resolved without a private /start interaction.
	b.Handle(tele.OnContact, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnLocation, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnVenue, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnDice, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnPoll, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnGame, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnInvoice, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnForward, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	b.Handle(tele.OnEdited, h.handleEditedGroupMessage)
	b.Handle(tele.OnUserShared, func(c tele.Context) error { h.trackGroupActivityMessage(c); return h.cacheGroupSender(c) })
	go h.runScheduledModeration(context.Background())
	go h.runAutoLockScheduler(context.Background())
	go h.runGroupCleanupScheduler(context.Background())
	go h.runGroupStatsScheduler(context.Background())
	go h.runMandatoryMembershipWorker(context.Background())
	go h.runLimitLockReporter(context.Background())
	go h.runEntertainmentPinScheduler(context.Background())
	return h
}

func (h *Handler) start(c tele.Context) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate {
		return nil
	}
	user := c.Sender()
	if user == nil {
		return nil
	}
	if args := c.Args(); len(args) > 0 && strings.HasPrefix(args[0], "gate_") {
		return h.beginIdentityGate(c, args[0])
	}

	h.clearCreatorFlow(user.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := h.owners.RecordStart(ctx, user.ID, user.Username, user.FirstName, user.LastName); err != nil {
		h.log.Error("record bot user start", "user_id", user.ID, "error", err)
	}
	if args := c.Args(); len(args) > 0 && strings.HasPrefix(args[0], "filterpv_") {
		groupID, parseErr := strconv.ParseInt(strings.TrimPrefix(args[0], "filterpv_"), 10, 64)
		if parseErr != nil || groupID >= 0 {
			return c.Send(msgCentralized4080D4C5C44069E2)
		}
		return h.openFilterPVFromStart(c, groupID)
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
	return c.Send(msgCentralized5A30A9DC0A30442A, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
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
	return panelWidthText(fmt.Sprintf(msgCreatorDashboard03,

		html.EscapeString(creatorName), html.EscapeString(creatorUsername), h.cfg.SuperOwnerID, html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), owners, groups))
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

func (h *Handler) panelButton(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup {
		h.trackGroupCleanupMessage(c)
		blocked, err := h.handleGroupIdentityVerification(c)
		if blocked || err != nil {
			return err
		}
		if handled, err := h.handleForceAddCommand(c); handled {
			return err
		}
		return h.handleGroupText(c)
	}
	if c.Chat().Type != tele.ChatPrivate {
		return nil
	}
	userID := c.Sender().ID
	text := strings.TrimSpace(c.Text())
	if handled, err := h.handleIdentityGateAnswer(c); handled {
		return err
	}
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

	if flow, ok := h.ownerActionFor(userID); ok && (flow.Action == "filter_pv_add" || flow.Action == "filter_pv_remove") {
		return h.handleFilterPVInput(c, flow, text)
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
	if text == CreatorBackToPanel {
		// Return to the previous broadcast-input step instead of jumping
		// directly to the creator dashboard.
		h.setFeatureFlow(c.Sender().ID, creatorFeatureFlow{Action: "broadcast"})
		return true, c.Send(msgHandleCreatorFeatureButton04, &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})
	}
	if text == CreatorBroadcastCancel {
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
	if isGroupChat(c.Chat()) {
		if blocked, err := h.enforceGroupOwnerSilence(c); blocked || err != nil {
			return err
		}
		h.trackGroupCleanupMessage(c)
		blocked, err := h.handleGroupIdentityVerification(c)
		if blocked || err != nil {
			return err
		}
		if c.Sender() != nil {
			if handled, err := h.handleWelcomeMediaInput(c); handled {
				return err
			}
			if handled, err := h.handleGoodbyeMediaInput(c); handled {
				return err
			}
		}
	}
	if blocked, err := h.enforceGroupContentLock(c); blocked || err != nil {
		return err
	}
	if c.Chat() != nil && (c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup) {
		if blocked, err := h.enforceFilteredWords(c); blocked || err != nil {
			return err
		}
		if err := h.handleTemporaryMedia(c); err != nil {
			return err
		}
		if blocked, err := h.enforceBurstProtection(c); blocked || err != nil {
			return err
		}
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
	if isGroupChat(c.Chat()) {
		if blocked, err := h.enforceGroupOwnerSilence(c); blocked || err != nil {
			return err
		}
		h.trackGroupCleanupMessage(c)
		blocked, err := h.handleGroupIdentityVerification(c)
		if blocked || err != nil {
			return err
		}
		if blocked, err := h.enforceGroupContentLock(c); blocked || err != nil {
			return err
		}
	}
	if c.Chat() != nil && (c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup) {
		if c.Sender() != nil {
			if handled, err := h.handleWelcomeMediaInput(c); handled {
				return err
			}
			if handled, err := h.handleGoodbyeMediaInput(c); handled {
				return err
			}
		}
		if blocked, err := h.enforceFilteredWords(c); blocked || err != nil {
			return err
		}
		if err := h.handleTemporaryMedia(c); err != nil {
			return err
		}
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

// ==================== group_owner.go ====================

// guideCommandLines renders commands as plain, monospace text. Help messages
// intentionally have no inline keyboard: users copy a command from the message
// and send it in the target group chat.

// ownerSectionGuideData returns the help content and copyable commands for a
// section. It is intentionally separate from the sending function for testing.

// sendOwnerSectionGuide sends a text-only guide. It does not attach an inline
// keyboard or a separate Help button; commands are displayed as code text.

const creatorPanelHelpText = msgGlobal02

const creatorGroupsHelpText = msgGlobal03

const creatorMandatoryHelpText = msgGlobal04

const creatorFeaturesHelpText = msgGlobal05

const creatorBroadcastHelpText = msgGlobal06

const creatorBackupHelpText = msgGlobal07

const creatorSettingsHelpText = msgGlobal08

const creatorFlowHelpText = msgGlobal09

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
)

// panelWidthText keeps short panel messages visually aligned with the temporary-media
// reference page. Telegram controls bubble width from message text, not keyboard size.
func panelWidthText(body string) string {
	return panelWidthTextWithWidth(body, 40)
}

// panelWidthTextWithWidth pads the final visible line to the requested width.
// It lets individual panels grow without changing unrelated panel layouts.
func panelWidthTextWithWidth(body string, referenceRunes int) string {
	if body == "" || referenceRunes <= 0 {
		return body
	}
	lines := strings.Split(body, "\n")
	last := len(lines) - 1
	visible := strings.Builder{}
	inTag := false
	for _, r := range lines[last] {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' && inTag {
			inTag = false
			continue
		}
		if !inTag {
			visible.WriteRune(r)
		}
	}
	count := len([]rune(visible.String()))
	if count < referenceRunes {
		lines[last] += strings.Repeat("\u2800", referenceRunes-count)
	}
	return strings.Join(lines, "\n")
}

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
		m.Row(styled(m, CreatorDisableOwner, tele.ButtonStylePrimary), styled(m, CreatorDeleteOwner, tele.ButtonStyleDanger)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStyleDanger)),
	)
	return m
}

func CreatorMandatoryMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, MandatoryAddChannel, tele.ButtonStyleSuccess), styled(m, MandatoryAddGroup, tele.ButtonStylePrimary)),
		m.Row(styled(m, MandatoryEdit, tele.ButtonStylePrimary), styled(m, MandatoryDelete, tele.ButtonStyleDanger)),
		m.Row(styled(m, MandatoryCheck, tele.ButtonStyleSuccess), styled(m, MandatoryStatus, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStyleDanger)),
	)
	return m
}

func CreatorFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, CreatorBackStep, tele.ButtonStyleDanger)))
	return m
}

func CreatorBroadcastKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorBroadcastSend, tele.ButtonStyleSuccess), styled(m, CreatorBroadcastCancel, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStyleDanger)),
	)
	return m
}

func CreatorSettingsKeyboard(maintenance bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	if maintenance {
		m.Reply(m.Row(styled(m, CreatorMaintenanceOff, tele.ButtonStyleSuccess)), m.Row(styled(m, CreatorBackToPanel, tele.ButtonStyleDanger)))
	} else {
		m.Reply(m.Row(styled(m, CreatorMaintenanceOn, tele.ButtonStylePrimary)), m.Row(styled(m, CreatorBackToPanel, tele.ButtonStyleDanger)))
	}
	return m
}

func CreatorFeatureBack() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, CreatorBackToPanel, tele.ButtonStyleDanger)))
	return m
}

func CreatorBackupMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorBackupNow, tele.ButtonStyleSuccess), styled(m, CreatorRestoreFile, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStyleDanger)),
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
)
