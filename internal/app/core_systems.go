package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/peers"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
	tele "gopkg.in/telebot.v4"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Source: core_systems.go
// CoreSystems is the public entry point for the seven reusable Wolf Security
// subsystems. It deliberately contains no Telegram command registration:
// command handlers and other features can call these services directly.
type CoreSystems struct {
	Ban            *BanSystem
	Mute           *MuteSystem
	TemporaryMute  *TemporaryMuteSystem
	TemporaryBan   *TemporaryBanSystem
	SpecialMembers *SpecialMemberSystem
	Warnings       *WarningSystem
	Entertainment  *EntertainmentSystem
}

func NewCoreSystems(handler *Handler) *CoreSystems {
	return &CoreSystems{
		Ban:            &BanSystem{handler: handler},
		Mute:           &MuteSystem{handler: handler},
		TemporaryMute:  &TemporaryMuteSystem{handler: handler},
		TemporaryBan:   &TemporaryBanSystem{handler: handler},
		SpecialMembers: &SpecialMemberSystem{handler: handler},
		Warnings:       &WarningSystem{handler: handler},
		Entertainment:  NewEntertainmentSystem(),
	}
}

// CoreSystems returns the initialized central engine attached to this bot.
// The method also supports tests or integrations that construct a Handler
// directly instead of using Register.
func (h *Handler) CoreSystems() *CoreSystems {
	if h == nil {
		return nil
	}
	if h.core == nil {
		h.core = NewCoreSystems(h)
	}
	return h.core
}

// CoreRequest is shared by moderation operations. Duration <= 0 means
// permanent for ban/mute operations; target must already be resolved to a
// Telegram user ID by the calling feature.
type CoreRequest struct {
	GroupID   int64
	ActorID   int64
	ActorRole string
	Target    Member
	Reason    string
	Duration  time.Duration
}

type coreService struct{ handler *Handler }

func (s coreService) repository(ctx context.Context, groupID int64) (*ModerationRepository, error) {
	if s.handler == nil || s.handler.bot == nil || s.handler.groups == nil {
		return nil, errors.New("core systems are not initialized")
	}
	if groupID == 0 {
		return nil, errors.New("group ID must not be zero")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	db, err := s.handler.groups.Open(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("open group moderation storage: %w", err)
	}
	return NewModerationRepository(db), nil
}

func validateCoreRequest(req CoreRequest) error {
	if req.GroupID == 0 {
		return errors.New("group ID must not be zero")
	}
	if req.ActorID <= 0 {
		return errors.New("actor Telegram ID must be positive")
	}
	if req.Target.TelegramID <= 0 {
		return errors.New("target Telegram ID must be positive")
	}
	return nil
}

func coreActorRole(role string) string {
	if strings.TrimSpace(role) == "" {
		return "system"
	}
	return strings.TrimSpace(role)
}

func durationInMinutes(duration time.Duration) (int64, error) {
	if duration <= 0 {
		return 0, errors.New("duration must be positive")
	}
	minutes := int64(duration / time.Minute)
	if duration%time.Minute != 0 {
		minutes++
	}
	if minutes <= 0 {
		return 0, errors.New("duration is too small")
	}
	return minutes, nil
}

// BanSystem applies a permanent ban and uses the existing moderation engine,
// scheduler cancellation, audit logging, and localized response formatting.
type BanSystem struct{ handler *Handler }

func (s *BanSystem) Ban(ctx context.Context, req CoreRequest) (string, error) {
	if err := validateCoreRequest(req); err != nil {
		return "", err
	}
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return "", err
	}
	return s.handler.applyBan(ctx, req.GroupID, repo, req.ActorID, coreActorRole(req.ActorRole), req.Target, 0)
}

// Unban removes a group-local block and cancels any pending automatic unban.
func (s *BanSystem) Unban(ctx context.Context, req CoreRequest) error {
	if err := validateCoreRequest(req); err != nil {
		return err
	}
	if s.handler == nil || s.handler.bot == nil {
		return errors.New("core systems are not initialized")
	}
	if err := s.handler.authorizeBanTarget(ctx, req.GroupID, req.ActorID, req.Target.TelegramID); err != nil {
		return err
	}
	if err := s.handler.bot.Unban(&tele.Chat{ID: req.GroupID}, &tele.User{ID: req.Target.TelegramID}, true); err != nil {
		return fmt.Errorf("unban member: %w", err)
	}
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return err
	}
	if err := repo.CancelSchedule(ctx, "unban", req.Target.TelegramID); err != nil {
		return err
	}
	action := "unban"
	if strings.EqualFold(strings.TrimSpace(req.Reason), "unkick") {
		action = "unkick"
	}
	return repo.Log(ctx, LogEntry{ActorID: req.ActorID, ActorRole: coreActorRole(req.ActorRole), Action: action, TargetID: req.Target.TelegramID, Username: req.Target.Username, Details: strings.TrimSpace(req.Reason)})
}

// Kick removes a member and retains the group-local block until UnKick.
func (s *BanSystem) Kick(ctx context.Context, req CoreRequest) error {
	if err := validateCoreRequest(req); err != nil {
		return err
	}
	if s.handler == nil || s.handler.bot == nil {
		return errors.New("core systems are not initialized")
	}
	if err := s.handler.authorizeModerationTarget(ctx, req.GroupID, req.ActorID, req.Target.TelegramID); err != nil {
		return err
	}
	if err := s.handler.ensureTargetCanBeModerated(req.GroupID, req.Target.TelegramID); err != nil {
		return err
	}
	chat := &tele.Chat{ID: req.GroupID}
	user := &tele.User{ID: req.Target.TelegramID}
	if err := s.handler.bot.Ban(chat, &tele.ChatMember{User: user, RestrictedUntil: tele.Forever()}); err != nil {
		return fmt.Errorf("kick member: ban request failed: %w", err)
	}
	// The guide defines Kick as a group block-list operation: the user is
	// removed and cannot rejoin until UnKick. Do not immediately unban here.
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return err
	}
	return repo.Log(ctx, LogEntry{
		ActorID: req.ActorID, ActorRole: coreActorRole(req.ActorRole),
		Action: "kick", TargetID: req.Target.TelegramID, Username: req.Target.Username,
		Details: strings.TrimSpace(req.Reason),
	})
}

// MuteSystem applies a permanent mute while preserving the member's exact
// pre-mute permissions for a later unmute.
type MuteSystem struct{ handler *Handler }

func (s *MuteSystem) Mute(ctx context.Context, req CoreRequest) (string, error) {
	if err := validateCoreRequest(req); err != nil {
		return "", err
	}
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return "", err
	}
	return s.handler.applyMute(ctx, req.GroupID, repo, req.ActorID, coreActorRole(req.ActorRole), req.Target, 0)
}

// Unmute restores the saved permissions for ordinary members. The group
// owner is handled through the durable delete-on-message silence because
// Telegram does not allow bots to restrict the creator of a group.
func (s *MuteSystem) Unmute(ctx context.Context, req CoreRequest) (string, error) {
	if err := validateCoreRequest(req); err != nil {
		return "", err
	}
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return "", err
	}
	owner, ownerErr := s.handler.owners.FindByGroupChatID(ctx, req.GroupID)
	if ownerErr == nil && owner.Active && owner.TelegramID == req.Target.TelegramID && isSuperOwnerID(req.ActorID, s.handler.cfg.SuperOwnerID) {
		if err := repo.ClearGroupOwnerSilence(ctx, req.Target.TelegramID); err != nil {
			return "", err
		}
		_ = repo.Log(ctx, LogEntry{ActorID: req.ActorID, ActorRole: coreActorRole(req.ActorRole), Action: "owner_message_unsilence", TargetID: req.Target.TelegramID, Username: req.Target.Username})
		return msgCentralizedC325F7FA7491945A, nil
	}
	if err := s.handler.authorizeMuteTarget(ctx, req.GroupID, req.ActorID, req.Target.TelegramID); err != nil {
		return "", err
	}
	if err := s.handler.ensureTargetCanBeModerated(req.GroupID, req.Target.TelegramID); err != nil {
		return "", err
	}
	if cleared, clearErr := clearGroupMessageSilence(ctx, repo.db, req.Target.TelegramID); clearErr != nil {
		return "", clearErr
	} else if cleared {
		if err := repo.CancelSchedule(ctx, "unmute", req.Target.TelegramID); err != nil {
			return "", err
		}
		if snapshot, snapshotErr := repo.FindMutePermissionSnapshot(ctx, req.Target.TelegramID); snapshotErr != nil {
			return "", snapshotErr
		} else if snapshot != nil {
			if err := repo.DeleteMutePermissionSnapshot(ctx, req.Target.TelegramID); err != nil {
				return "", err
			}
		}
		_ = repo.Log(ctx, LogEntry{ActorID: req.ActorID, ActorRole: coreActorRole(req.ActorRole), Action: "unmute", TargetID: req.Target.TelegramID, Username: req.Target.Username, Details: "Telegram-admin message silence removed"})
		return fmt.Sprintf(msgCentralized1C9E0508F062EF64, memberDisplay(req.Target)), nil
	}
	snapshot, err := repo.FindMutePermissionSnapshot(ctx, req.Target.TelegramID)
	if err != nil {
		return "", err
	}
	var rights tele.Rights
	if snapshot != nil {
		rights = rightsFromMuteSnapshot(*snapshot)
	} else {
		rights, err = s.handler.defaultMemberRights(req.GroupID)
		if err != nil {
			return "", err
		}
	}
	if err := s.handler.bot.Restrict(&tele.Chat{ID: req.GroupID}, &tele.ChatMember{User: &tele.User{ID: req.Target.TelegramID}, Rights: rights}); err != nil {
		return "", err
	}
	if err := repo.CancelSchedule(ctx, "unmute", req.Target.TelegramID); err != nil {
		return "", err
	}
	if snapshot != nil {
		if err := repo.DeleteMutePermissionSnapshot(ctx, req.Target.TelegramID); err != nil {
			return "", err
		}
	}
	_ = repo.Log(ctx, LogEntry{ActorID: req.ActorID, ActorRole: coreActorRole(req.ActorRole), Action: "unmute", TargetID: req.Target.TelegramID, Username: req.Target.Username})
	return fmt.Sprintf(msgCentralized1C9E0508F062EF64, memberDisplay(req.Target)), nil
}

// TemporaryMuteSystem delegates to the existing permission-snapshot and
// scheduled-unmute implementation. Non-whole-minute durations round upward.
type TemporaryMuteSystem struct{ handler *Handler }

func (s *TemporaryMuteSystem) MuteFor(ctx context.Context, req CoreRequest) (string, error) {
	if err := validateCoreRequest(req); err != nil {
		return "", err
	}
	minutes, err := durationInMinutes(req.Duration)
	if err != nil {
		return "", err
	}
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return "", err
	}
	return s.handler.applyMute(ctx, req.GroupID, repo, req.ActorID, coreActorRole(req.ActorRole), req.Target, minutes)
}

// TemporaryBanSystem uses the existing durable auto-unban scheduler.
type TemporaryBanSystem struct{ handler *Handler }

func (s *TemporaryBanSystem) BanFor(ctx context.Context, req CoreRequest) (string, error) {
	if err := validateCoreRequest(req); err != nil {
		return "", err
	}
	minutes, err := durationInMinutes(req.Duration)
	if err != nil {
		return "", err
	}
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return "", err
	}
	return s.handler.applyBan(ctx, req.GroupID, repo, req.ActorID, coreActorRole(req.ActorRole), req.Target, minutes)
}

// SpecialMemberSystem is the reusable API for group-scoped special members.
type SpecialMemberSystem struct{ handler *Handler }

func (s *SpecialMemberSystem) Add(ctx context.Context, groupID int64, member Member, expiresAt *time.Time) error {
	if member.TelegramID <= 0 {
		return errors.New("special member Telegram ID must be positive")
	}
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return err
	}
	var expiry *int64
	if expiresAt != nil {
		value := expiresAt.Unix()
		if value <= time.Now().Unix() {
			return errors.New("special member expiry must be in the future")
		}
		expiry = &value
	}
	return repo.AddSpecial(ctx, member, expiry)
}

func (s *SpecialMemberSystem) Remove(ctx context.Context, groupID, userID int64) error {
	if userID <= 0 {
		return errors.New("special member Telegram ID must be positive")
	}
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return err
	}
	return repo.RemoveSpecial(ctx, userID)
}

func (s *SpecialMemberSystem) List(ctx context.Context, groupID int64, limit int) ([]Member, error) {
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return nil, err
	}
	return repo.ListSpecial(ctx, limit)
}

// Clear removes all active and expired special-member registrations for a group.
func (s *SpecialMemberSystem) Clear(ctx context.Context, groupID int64) (int64, error) {
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return 0, err
	}
	result, err := repo.db.ExecContext(ctx, "DELETE FROM special_members")
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *SpecialMemberSystem) IsSpecial(ctx context.Context, groupID, userID int64) (bool, error) {
	if userID <= 0 {
		return false, errors.New("special member Telegram ID must be positive")
	}
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return false, err
	}
	var count int
	err = repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members
		WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix>UNIX_TIMESTAMP())`, userID).Scan(&count)
	return count > 0, err
}

// WarningSystem provides group-scoped warning operations independent of any
// command or panel. Existing warning storage remains the source of truth.
type WarningSystem struct{ handler *Handler }

type WarningSummary struct {
	UserID      int64
	Username    string
	DisplayName string
	Count       int
}

func (s *WarningSystem) List(ctx context.Context, groupID int64) ([]WarningSummary, error) {
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return nil, err
	}
	rows, err := repo.db.QueryContext(ctx, "SELECT user_id, username, display_name, COUNT(*) FROM warnings GROUP BY user_id, username, display_name ORDER BY COUNT(*) DESC, user_id ASC LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]WarningSummary, 0)
	for rows.Next() {
		var item WarningSummary
		if err := rows.Scan(&item.UserID, &item.Username, &item.DisplayName, &item.Count); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *WarningSystem) ClearAll(ctx context.Context, groupID int64) (int64, error) {
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return 0, err
	}
	result, err := repo.db.ExecContext(ctx, "DELETE FROM warnings")
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *WarningSystem) Add(ctx context.Context, req CoreRequest) (int, error) {
	if err := validateCoreRequest(req); err != nil {
		return 0, err
	}
	if s.handler == nil {
		return 0, errors.New("core systems are not initialized")
	}
	if err := s.handler.authorizeWarningTarget(ctx, req.GroupID, req.ActorID, req.Target.TelegramID); err != nil {
		return 0, err
	}
	repo, err := (coreService{s.handler}).repository(ctx, req.GroupID)
	if err != nil {
		return 0, err
	}
	count, err := repo.AddWarning(ctx, req.Target, req.ActorID, req.Reason)
	if err != nil {
		return 0, err
	}
	if err := repo.Log(ctx, LogEntry{
		ActorID: req.ActorID, ActorRole: coreActorRole(req.ActorRole),
		Action: "warning", TargetID: req.Target.TelegramID, Username: req.Target.Username,
		Details: strings.TrimSpace(req.Reason),
	}); err != nil {
		return count, err
	}
	return count, nil
}

func (s *WarningSystem) Clear(ctx context.Context, groupID, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, errors.New("warning target Telegram ID must be positive")
	}
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return 0, err
	}
	return repo.ClearWarnings(ctx, userID)
}

// RemoveOne deletes the newest warning for a group member, matching the
// documented single-warning removal command.
func (s *WarningSystem) RemoveOne(ctx context.Context, groupID, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, errors.New("warning target Telegram ID must be positive")
	}
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return 0, err
	}
	result, err := repo.db.ExecContext(ctx, "DELETE FROM warnings WHERE id=(SELECT id FROM (SELECT id FROM warnings WHERE user_id=? ORDER BY id DESC LIMIT 1) AS latest_warning)", userID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *WarningSystem) Count(ctx context.Context, groupID, userID int64) (int, error) {
	if userID <= 0 {
		return 0, errors.New("warning target Telegram ID must be positive")
	}
	repo, err := (coreService{s.handler}).repository(ctx, groupID)
	if err != nil {
		return 0, err
	}
	var count int
	err = repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM warnings WHERE user_id=?`, userID).Scan(&count)
	return count, err
}

// EntertainmentRequest is intentionally command-agnostic. Individual games
// and fun features can be attached later without changing the central engine.
type EntertainmentRequest struct {
	GroupID int64
	ActorID int64
	Target  *Member
	Payload any
}

type EntertainmentHandler func(context.Context, EntertainmentRequest) (any, error)

// EntertainmentSystem is an extensible registry for future entertainment
// features. No game names or commands are assumed at this stage.
type EntertainmentSystem struct {
	mu       sync.RWMutex
	handlers map[string]EntertainmentHandler
}

func NewEntertainmentSystem() *EntertainmentSystem {
	return &EntertainmentSystem{handlers: make(map[string]EntertainmentHandler)}
}

func (s *EntertainmentSystem) Register(name string, handler EntertainmentHandler) error {
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" || handler == nil {
		return errors.New("entertainment name and handler are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.handlers[name]; exists {
		return fmt.Errorf("entertainment handler %q is already registered", name)
	}
	s.handlers[name] = handler
	return nil
}

func (s *EntertainmentSystem) Run(ctx context.Context, name string, req EntertainmentRequest) (any, error) {
	if s == nil {
		return nil, errors.New("entertainment system is not initialized")
	}
	name = strings.TrimSpace(strings.ToLower(name))
	s.mu.RLock()
	handler := s.handlers[name]
	s.mu.RUnlock()
	if handler == nil {
		return nil, fmt.Errorf("entertainment handler %q is not registered", name)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

// Source: mtproto.go
// MTProtoService maintains a second connection authenticated as the same bot
// account used by Telebot. It consumes MTProto updates only to learn channel
// access hashes; Telebot remains the sole command/update handler.
type MTProtoService struct {
	client        *telegram.Client
	botToken      string
	expectedBotID int64
	logger        *slog.Logger
	peerManager   *peers.Manager
	updates       *updates.Manager

	apiMu sync.RWMutex
	api   *tg.Client
}

// NewMTProtoService prepares the persistent bot session. The session file is
// an authentication secret and is therefore stored in a private directory.
func NewMTProtoService(cfg Config, expectedBotID int64, logger *slog.Logger) (*MTProtoService, error) {
	if cfg.TelegramAPIID <= 0 || cfg.TelegramAPIHash == "" {
		return nil, errors.New("Telegram MTProto credentials are not configured")
	}
	if strings.TrimSpace(cfg.BotToken) == "" {
		return nil, errors.New("BOT_TOKEN is required for MTProto bot authorization")
	}
	if expectedBotID <= 0 {
		return nil, errors.New("expected Telegram bot ID must be positive")
	}
	if logger == nil {
		logger = slog.Default()
	}

	sessionFile := strings.TrimSpace(cfg.MTProtoSessionFile)
	if sessionFile == "" {
		groupStorage := strings.TrimSpace(cfg.GroupStorage)
		if groupStorage == "" {
			groupStorage = "./storage/groups"
		}
		sessionFile = filepath.Join(filepath.Dir(groupStorage), "mtproto", "bot-session.json")
	}
	sessionDir := filepath.Dir(sessionFile)
	if err := os.MkdirAll(sessionDir, 0700); err != nil {
		return nil, fmt.Errorf("create MTProto session directory: %w", err)
	}
	if err := os.Chmod(sessionDir, 0700); err != nil {
		return nil, fmt.Errorf("secure MTProto session directory: %w", err)
	}
	if _, statErr := os.Stat(sessionFile); statErr == nil {
		if chmodErr := os.Chmod(sessionFile, 0600); chmodErr != nil {
			return nil, fmt.Errorf("secure existing MTProto session file: %w", chmodErr)
		}
	} else if !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("inspect MTProto session file: %w", statErr)
	}

	// The bot needs a real InputChannel access hash for channels.getParticipants.
	// Keep MTProto updates enabled and let gotd's peer manager learn channel
	// entities from the bot's own group updates. Telebot remains responsible for
	// command handling; this handler only collects peer metadata.
	var peerUpdateHandler telegram.UpdateHandler
	updateHandler := telegram.UpdateHandlerFunc(func(ctx context.Context, update tg.UpdatesClass) error {
		if peerUpdateHandler == nil {
			return nil
		}
		return peerUpdateHandler.Handle(ctx, update)
	})
	client := telegram.NewClient(cfg.TelegramAPIID, cfg.TelegramAPIHash, telegram.Options{
		UpdateHandler:  updateHandler,
		SessionStorage: &session.FileStorage{Path: sessionFile},
	})
	peerManager := peers.Options{}.Build(client.API())
	updateManager := updates.New(updates.Config{
		Handler:      tg.NewUpdateDispatcher(),
		AccessHasher: peerManager,
	})
	peerUpdateHandler = peerManager.UpdateHook(updateManager)

	return &MTProtoService{
		client:        client,
		botToken:      cfg.BotToken,
		expectedBotID: expectedBotID,
		logger:        logger,
		peerManager:   peerManager,
		updates:       updateManager,
	}, nil
}

// Run connects with the existing bot token, restores the local session when
// available, and exposes the MTProto API only after the bot identity is
// verified. gotd handles reconnections while ctx remains active.
func (s *MTProtoService) Run(ctx context.Context) error {
	if s == nil || s.client == nil {
		return errors.New("MTProto service is not initialized")
	}
	return s.client.Run(ctx, func(runCtx context.Context) error {
		status, err := s.client.Auth().Status(runCtx)
		if err != nil {
			return fmt.Errorf("check MTProto bot authorization: %w", err)
		}
		if !status.Authorized {
			if _, err := s.client.Auth().Bot(runCtx, s.botToken); err != nil {
				return fmt.Errorf("authorize MTProto connection with bot token: %w", err)
			}
		}

		if err := s.peerManager.Init(runCtx); err != nil {
			return fmt.Errorf("initialize MTProto peer manager: %w", err)
		}
		self, err := s.client.Self(runCtx)
		if err != nil {
			return fmt.Errorf("verify MTProto bot identity: %w", err)
		}
		if self == nil || self.ID != s.expectedBotID {
			return errors.New("MTProto session belongs to a different bot; remove the session file and restart")
		}

		s.setAPI(s.client.API())
		defer s.setAPI(nil)
		s.logger.Info("MTProto connection authenticated as Wolf Security bot", "bot_id", self.ID)
		// Run the updates gap manager: without it, the raw client handler alone
		// does not initialize Telegram's update state or recover channel updates.
		// The peer hook then receives group/channel entities and stores their
		// session-specific access hashes for channels.getParticipants.
		return s.updates.Run(runCtx, s.client.API(), self.ID, updates.AuthOptions{
			IsBot:  true,
			Forget: true,
		})
	})
}

// API returns the authenticated MTProto API client when the connection is
// ready. Callers must still handle Telegram permission and API errors.
func (s *MTProtoService) API() (*tg.Client, error) {
	if s == nil {
		return nil, errors.New("MTProto service is disabled")
	}
	s.apiMu.RLock()
	defer s.apiMu.RUnlock()
	if s.api == nil {
		return nil, errors.New("MTProto connection is not ready")
	}
	return s.api, nil
}

func (s *MTProtoService) setAPI(api *tg.Client) {
	s.apiMu.Lock()
	s.api = api
	s.apiMu.Unlock()
}

// InputChannel waits briefly for the access hash learned from an MTProto
// update, then returns a valid InputChannel for participant-list requests.
func (s *MTProtoService) InputChannel(ctx context.Context, channelID int64) (*tg.InputChannel, error) {
	if s == nil || s.peerManager == nil {
		return nil, errors.New("MTProto peer cache is not initialized")
	}
	waitCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		accessHash, found, err := s.peerManager.GetChannelAccessHash(waitCtx, s.expectedBotID, channelID)
		if err != nil {
			return nil, fmt.Errorf("read MTProto channel access hash: %w", err)
		}
		if found {
			return buildMTProtoInputChannel(channelID, accessHash)
		}
		select {
		case <-waitCtx.Done():
			return nil, fmt.Errorf("access hash for this group has not been received from Telegram updates yet; send a new message in the group and retry: %w", waitCtx.Err())
		case <-ticker.C:
		}
	}
}

// buildMTProtoInputChannel rejects missing hashes instead of sending a
// syntactically incomplete InputChannel that Telegram reports as CHANNEL_INVALID.
func buildMTProtoInputChannel(channelID, accessHash int64) (*tg.InputChannel, error) {
	if channelID <= 0 {
		return nil, errors.New("invalid MTProto channel ID")
	}
	if accessHash == 0 {
		return nil, errors.New("MTProto channel access hash is unavailable")
	}
	return &tg.InputChannel{ChannelID: channelID, AccessHash: accessHash}, nil
}
