package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/config"
	"github.com/JavadWolf-af/Wolf_Security/internal/groupstore"
	"github.com/JavadWolf-af/Wolf_Security/internal/keyboards"
	"github.com/JavadWolf-af/Wolf_Security/internal/owner"
	"github.com/JavadWolf-af/Wolf_Security/internal/serverinfo"
	tele "gopkg.in/telebot.v4"
)

const unregisteredStartMessage = `<b>🐺 WOLF SECURITY</b>

برای اضافه کردن ربات به گروه خود، لطفاً به سازنده ربات پیام بدهید:
<a href="https://t.me/javadwolf">@javadwolf</a>

<i>سازنده ربات</i>`

type Handler struct {
	cfg            config.Config
	bot            *tele.Bot
	owners         *owner.Repository
	groups         *groupstore.Store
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

func Register(b *tele.Bot, cfg config.Config, owners *owner.Repository, groups *groupstore.Store, logger *slog.Logger) {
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
		return c.Send(h.creatorDashboard(user), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorPanel()})
	}
	if maintenance, settingErr := h.owners.Setting(ctx, "maintenance_mode"); settingErr == nil && strings.EqualFold(maintenance, "on") {
		return c.Send("🚧 ربات موقتاً در حالت تعمیرات است. لطفاً بعداً دوباره تلاش کنید.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}

	// Mandatory membership is checked before looking up an owner record so
	// ordinary users and not-yet-registered owners see the same join gate.
	unjoined, err := h.verifyMandatoryMembership(user.ID)
	if err != nil {
		h.log.Error("verify mandatory membership", "user_id", user.ID, "error", err)
		return c.Send("⚠️ در حال حاضر بررسی عضویت در مقصد پشتیبانی امکان‌پذیر نیست. چند لحظه بعد دوباره /start را بزنید.")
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
		return c.Send("⚠️ دریافت اطلاعات حساب شما با خطا مواجه شد. لطفاً چند لحظه بعد دوباره /start را ارسال کنید.")
	}

	if err := h.owners.UpdateOwnerProfile(ctx, user.ID, user.Username, user.FirstName, user.LastName); err != nil {
		h.log.Error("update owner profile", "user_id", user.ID, "error", err)
	}
	o.Username, o.FirstName, o.LastName = user.Username, user.FirstName, user.LastName
	if !o.Active {
		return c.Send("⛔️ دسترسی مالک گروه شما در حال حاضر غیرفعال است.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.verifyGroupBotRights(o.GroupChatID); err != nil {
		h.log.Warn("group bot permissions not ready", "group_id", o.GroupChatID, "error", err)
		return c.Send(`⚠️ ربات در گروه ثبت‌شده ادمین نیست یا مجوزهای لازم را ندارد.

مالک گروه باید ربات را با دسترسی حذف پیام و مسدودسازی اعضا ادمین کند. سپس دوباره /start را ارسال کنید.`, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.groups.Provision(ctx, o.GroupChatID); err != nil {
		h.log.Error("provision group storage", "group_id", o.GroupChatID, "error", err)
		return c.Send("❌ آماده‌سازی پایگاه داده اختصاصی گروه ناموفق بود. لطفاً با سازنده ربات تماس بگیرید.")
	}
	return c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerPanel()})
}

func (h *Handler) creatorDashboard(user *tele.User) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	owners, groups, err := h.owners.Counts(ctx)
	if err != nil {
		h.log.Error("read creator dashboard counts", "error", err)
	}
	s := serverinfo.Read()
	creatorName := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if creatorName == "" {
		creatorName = "ثبت نشده"
	}
	creatorUsername := "ندارد"
	if user.Username != "" {
		creatorUsername = "@" + user.Username
	}
	return fmt.Sprintf(`<b>🐺 WOLF SECURITY | پنل سازنده</b>

<b>👑 اطلاعات سازنده</b>
👤 نام: <b>%s</b>
🔗 نام کاربری: <code>%s</code>
🆔 شناسه: <code>%d</code>

<b>🖥️ مشخصات سرور</b>
🏷️ نام میزبان: <code>%s</code>
⚙️ سیستم: <code>%s</code>
🧠 پردازنده: <code>%s</code>
💾 حافظه مصرفی / کل: <code>%s</code>
💿 فضای آزاد / کل: <code>%s</code>

<b>📊 آمار سامانه</b>
👑 مالکان فعال: <code>%d</code>
🛡️ گروه‌های فعال: <code>%d</code>

<i>سامانه مدیریت و امنیت گروه‌های تلگرام</i>`, html.EscapeString(creatorName), html.EscapeString(creatorUsername), h.cfg.SuperOwnerID, html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), owners, groups)
}

func (h *Handler) groupDashboard(ctx context.Context, o owner.Owner) string {
	username := "ندارد"
	if o.Username != "" {
		username = "@" + o.Username
	}
	name := strings.TrimSpace(o.FirstName + " " + o.LastName)
	if name == "" {
		name = "ثبت نشده"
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
	return fmt.Sprintf(`<b>🐺 WOLF SECURITY | پنل مالک گروه</b>

<b>👑 اطلاعات مالک</b>
🆔 شناسه عددی: <code>%d</code>
👤 نام: <b>%s</b>
🔗 نام کاربری: <code>%s</code>

<b>🏷️ اطلاعات گروه</b>
📌 نام گروه: <b>%s</b>
🆔 شناسه گروه: <code>%d</code>

<b>📊 آمار گروه</b>
🛡️ مدیران تعریف‌شده: <code>%d</code>
⭐ کاربران ویژه: <code>%d</code>
👥 اعضای ثبت‌شده: <code>%d</code>`, o.TelegramID, html.EscapeString(name), html.EscapeString(username), html.EscapeString(o.GroupTitle), o.GroupChatID, admins, special, members)
}

func (h *Handler) verifyMandatoryMembership(userID int64) ([]owner.MandatoryChat, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	chats, err := h.owners.MandatoryChats(ctx)
	if err != nil {
		return nil, err
	}
	var unjoined []owner.MandatoryChat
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
	if text == keyboards.MandatoryJoinConfirm {
		return h.handleMandatoryJoinConfirm(c)
	}
	if userID != h.cfg.SuperOwnerID {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		maintenance, err := h.owners.Setting(ctx, "maintenance_mode")
		cancel()
		if err == nil && strings.EqualFold(maintenance, "on") {
			return c.Send("🚧 ربات موقتاً در حالت تعمیرات است. لطفاً بعداً تلاش کنید.")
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
			case "تأیید بازیابی":
				return h.restoreBackup(c, path)
			case "لغو بازیابی", "/cancel":
				h.clearRestorePending(userID)
				_ = os.Remove(path)
				return c.Send("عملیات بازیابی لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
			}
		}
		if text == keyboards.CreatorBackStep {
			if featureFlow, ok := h.featureFlowFor(userID); ok {
				h.clearFeatureFlow(userID)
				if featureFlow.Action == "restore_wait" {
					return c.Send("به منوی پشتیبان‌گیری بازگشتید.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorBackupMenu()})
				}
				return c.Send("عملیات پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
			}
			return h.handleCreatorBack(c)
		}
		if text == "/cancel" || text == "لغو" || text == "انصراف" {
			if _, ok := h.featureFlowFor(userID); ok {
				h.clearFeatureFlow(userID)
				return c.Send("عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
			}
			flow, ok := h.creatorFlowFor(userID)
			if !ok {
				return c.Send("عملیات فعالی وجود ندارد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
			}
			return h.showCreatorMenu(c, flow.Menu)
		}
		if handled, err := h.handleCreatorButton(c, text); handled {
			return err
		}
		if flow, ok := h.featureFlowFor(userID); ok {
			if text == keyboards.CreatorBackStep {
				h.clearFeatureFlow(userID)
				return c.Send("عملیات پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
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
