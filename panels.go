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
const unregisteredStartMessage = `<b>🐺 WOLF SECURITY</b>

برای اضافه کردن ربات به گروه خود، لطفاً به سازنده ربات پیام بدهید:
<a href="https://t.me/javadwolf">@javadwolf</a>

<i>سازنده ربات</i>`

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

func (h *Handler) groupDashboard(ctx context.Context, o Owner) string {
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
				return c.Send("عملیات بازیابی لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
		}
		if text == CreatorBackStep {
			if featureFlow, ok := h.featureFlowFor(userID); ok {
				h.clearFeatureFlow(userID)
				if featureFlow.Action == "restore_wait" {
					return c.Send("به منوی پشتیبان‌گیری بازگشتید.", &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
				}
				return c.Send("عملیات پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
			return h.handleCreatorBack(c)
		}
		if text == "/cancel" || text == "لغو" || text == "انصراف" {
			if _, ok := h.featureFlowFor(userID); ok {
				h.clearFeatureFlow(userID)
				return c.Send("عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
			flow, ok := h.creatorFlowFor(userID)
			if !ok {
				return c.Send("عملیات فعالی وجود ندارد.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
			}
			return h.showCreatorMenu(c, flow.Menu)
		}
		if handled, err := h.handleCreatorButton(c, text); handled {
			return err
		}
		if flow, ok := h.featureFlowFor(userID); ok {
			if text == CreatorBackStep {
				h.clearFeatureFlow(userID)
				return c.Send("عملیات پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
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
			return true, c.Send("❌ دریافت آمار سامانه ناموفق بود.", &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		ids, err := h.owners.GroupChatIDs(ctx)
		if err != nil {
			return true, c.Send("❌ دریافت فهرست گروه‌ها برای محاسبه آمار ناموفق بود.", &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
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
		msg := fmt.Sprintf("<b>📊 گزارش و آمار Wolf Security</b>\n\n👑 مالکان فعال: <code>%d</code>\n⛔ مالکان غیرفعال: <code>%d</code>\n🛡 گروه‌های فعال: <code>%d</code>\n👤 کاربران شناخته‌شده: <code>%d</code>\n📢 مقصدهای جوین اجباری فعال: <code>%d</code>\n\n<b>آمار تجمیعی گروه‌ها</b>\n👥 اعضای ثبت‌شده: <code>%d</code>\n🛡 مدیران ربات: <code>%d</code>\n⭐ کاربران ویژه فعال: <code>%d</code>\n⚠️ اخطارهای ثبت‌شده: <code>%d</code>", active, inactive, groups, users, mandatory, members, admins, special, warnings)
		return true, c.Send(msg, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
	case CreatorBroadcast:
		h.setFeatureFlow(userID, creatorFeatureFlow{Action: "broadcast"})
		if err := c.Send(creatorBroadcastHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return true, err
		}
		return true, c.Send("📣 پیام همگانی را ارسال کنید. متن، عکس، ویدئو و فایل پشتیبانی می‌شود. پیام برای مالکان فعال ثبت‌شده ارسال خواهد شد.", &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})
	case CreatorSecurity:
		if err := h.sendCreatorFeatureGuide(c, "security"); err != nil {
			return true, err
		}
		active, inactive, groups, _, _, err := h.owners.Overview(ctx)
		if err != nil {
			return true, c.Send("❌ دریافت وضعیت دسترسی‌ها ناموفق بود.", &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		owners, err := h.owners.ListOwners(ctx, 50)
		if err != nil {
			return true, c.Send("❌ دریافت فهرست مالکان ناموفق بود.", &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
		}
		var b strings.Builder
		fmt.Fprintf(&b, "<b>🛡️ مدیریت امنیت و دسترسی</b>\n\n✅ مالکان فعال: <code>%d</code>\n⛔ مالکان غیرفعال: <code>%d</code>\n🛡 گروه‌های فعال: <code>%d</code>\n\n<b>وضعیت مالکان اخیر</b>", active, inactive, groups)
		for _, o := range owners {
			state := "⛔ غیرفعال"
			if o.Active {
				state = "✅ فعال"
			}
			name := strings.TrimSpace(o.FirstName + " " + o.LastName)
			if name == "" {
				name = "بدون نام"
			}
			fmt.Fprintf(&b, "\n• %s — <code>%d</code> — %s", html.EscapeString(name), o.TelegramID, state)
		}
		b.WriteString("\n\nبرای تغییر وضعیت هر مالک از بخش «مدیریت گروه‌ها» و دکمه‌های فعال‌سازی/غیرفعال‌سازی استفاده کنید.")
		return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
	case CreatorServer:
		if err := h.sendCreatorFeatureGuide(c, "server"); err != nil {
			return true, err
		}
		s := ReadServerInfo()
		if err := h.owners.DBPing(ctx); err != nil {
			return true, c.Send(fmt.Sprintf("<b>🖥️ مدیریت سرور</b>\n\n🏷 میزبان: <code>%s</code>\n⚙️ سیستم: <code>%s</code>\n🧠 CPU: <code>%s</code>\n💾 RAM: <code>%s</code>\n💿 دیسک: <code>%s</code>\n🧵 Goroutine: <code>%d</code>\n🗄 MySQL: ⛔ %s", html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), runtime.NumGoroutine(), html.EscapeString(err.Error())), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
		}
		return true, c.Send(fmt.Sprintf("<b>🖥️ مدیریت سرور</b>\n\n🏷 میزبان: <code>%s</code>\n⚙️ سیستم: <code>%s</code>\n🧠 CPU: <code>%s</code>\n💾 RAM: <code>%s</code>\n💿 دیسک: <code>%s</code>\n🧵 Goroutine: <code>%d</code>\n🗄 MySQL: ✅ متصل", html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), runtime.NumGoroutine()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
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
			return true, c.Send("❌ دریافت گزارش رخدادها ناموفق بود.", &tele.SendOptions{ReplyMarkup: CreatorFeatureBack()})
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
		b.WriteString("<b>📜 آخرین رخدادهای سامانه و گروه‌ها</b>")
		if len(all) == 0 {
			b.WriteString("\n\nهنوز رخدادی ثبت نشده است.")
		}
		for _, e := range all {
			fmt.Fprintf(&b, "\n\n🕒 <code>%s</code>\n👤 <code>%d</code> (%s)\n📌 %s — %s\n📝 %s", e.At.Format("2006-01-02 15:04:05"), e.Actor, html.EscapeString(e.Role), html.EscapeString(e.Scope), html.EscapeString(e.Action), html.EscapeString(shortenText(e.Details, 120)))
		}
		return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFeatureBack()})
	case CreatorBackup:
		if err := c.Send(creatorBackupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return true, err
		}
		return true, c.Send("💾 یکی از عملیات پشتیبان‌گیری یا بازیابی را انتخاب کنید.", &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
	case CreatorBackupNow:
		path, err := h.createFullBackup(ctx)
		if err != nil {
			h.log.Error("create database backup", "error", err)
			return true, c.Send("❌ ساخت پشتیبان ناموفق بود: "+html.EscapeString(err.Error()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorBackupMenu()})
		}
		_ = h.owners.RecordAudit(ctx, userID, "database_backup_created", "system", filepath.Base(path))
		info, _ := os.Stat(path)
		if info != nil && info.Size() > 48*1024*1024 {
			return true, c.Send("⚠️ فایل پشتیبان از محدودیت ارسال تلگرام بزرگ‌تر است؛ فایل روی سرور ذخیره شد.", &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
		}
		_, sendErr := h.bot.Send(c.Sender(), &tele.Document{File: tele.FromDisk(path), FileName: filepath.Base(path), Caption: "🐺 پشتیبان Wolf Security (دیتابیس مرکزی و گروه‌ها)"})
		if sendErr != nil {
			return true, c.Send("❌ ارسال فایل پشتیبان ناموفق بود؛ نسخه روی سرور ساخته شد.", &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
		}
		return true, c.Send("✅ فایل پشتیبان برای شما ارسال شد.", &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
	case CreatorRestoreFile:
		h.clearRestorePending(userID)
		h.setFeatureFlow(userID, creatorFeatureFlow{Action: "restore_wait"})
		return true, c.Send("♻️ فایل پشتیبان .sql یا .sql.gz را به همین گفتگوی خصوصی ارسال کنید. فقط فایل‌های حداکثر ۱۹ مگابایت پذیرفته می‌شوند. پس از دریافت، قبل از اجرای بازیابی تأیید جداگانه گرفته می‌شود.", &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})
	case CreatorSettings:
		maintenance, _ := h.owners.Setting(ctx, "maintenance_mode")
		active := strings.EqualFold(maintenance, "on")
		status := "خاموش"
		if active {
			status = "روشن"
		}
		if err := c.Send(creatorSettingsHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return true, err
		}
		return true, c.Send("<b>⚙️ تنظیمات عمومی ربات</b>\n\n🚧 حالت تعمیرات: <b>"+status+"</b>\n\nدر حالت تعمیرات، کاربران و مالکان گروه امکان استفاده از ربات را ندارند؛ مالک سازنده همچنان دسترسی خواهد داشت.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorSettingsKeyboard(active)})
	case CreatorMaintenanceOn, CreatorMaintenanceOff:
		value := "on"
		label := "فعال شد"
		if text == CreatorMaintenanceOff {
			value, label = "off", "غیرفعال شد"
		}
		if err := h.owners.SetSetting(ctx, "maintenance_mode", value); err != nil {
			return true, c.Send("❌ ذخیره تنظیمات ناموفق بود.")
		}
		_ = h.owners.RecordAudit(ctx, userID, "maintenance_mode", "system", value)
		active := value == "on"
		return true, c.Send("✅ حالت تعمیرات "+label+".", &tele.SendOptions{ReplyMarkup: CreatorSettingsKeyboard(active)})
	}
	return false, nil
}

func (h *Handler) handleCreatorFeatureInput(c tele.Context, flow creatorFeatureFlow, input string) error {
	if input == "/cancel" || input == "لغو" || input == "انصراف" || input == CreatorBackStep {
		h.clearFeatureFlow(c.Sender().ID)
		if flow.Action == "restore_wait" {
			return c.Send("دریافت فایل پشتیبان لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorBackupMenu()})
		}
		return c.Send("عملیات پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
	}
	if flow.Action == "restore_wait" {
		return c.Send("لطفاً فایل پشتیبان با پسوند .sql یا .sql.gz را ارسال کنید؛ برای بازگشت دکمه بازگشت را بزنید.", &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})
	}
	if flow.Action != "broadcast" {
		return nil
	}
	if strings.TrimSpace(input) == "" {
		return c.Send("متن پیام نمی‌تواند خالی باشد.")
	}
	h.setFeatureFlow(c.Sender().ID, creatorFeatureFlow{Action: "broadcast_confirm", Body: input, Message: c.Message()})
	return c.Send("<b>پیش‌نمایش پیام همگانی</b>\n\n"+html.EscapeString(input)+"\n\nبرای ارسال نهایی، دکمه تأیید ارسال را بزنید.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorBroadcastKeyboard()})
}

func (h *Handler) handleCreatorFeatureFlowButton(c tele.Context, text string) (bool, error) {
	flow, ok := h.featureFlowFor(c.Sender().ID)
	if !ok || flow.Action != "broadcast_confirm" {
		return false, nil
	}
	if text == CreatorBroadcastCancel || text == CreatorBackToPanel {
		h.clearFeatureFlow(c.Sender().ID)
		return true, c.Send("ارسال پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
	}
	if text != CreatorBroadcastSend {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	owners, err := h.owners.ListAllOwners(ctx)
	if err != nil {
		return true, c.Send("❌ دریافت فهرست مالکان ناموفق بود.")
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
	return true, c.Send(fmt.Sprintf("✅ ارسال همگانی پایان یافت.\n\n📨 موفق: %d\n⚠️ ناموفق: %d", sent, failed), &tele.SendOptions{ReplyMarkup: CreatorPanel()})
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
	preview := "<b>پیش‌نمایش پیام همگانی</b>\n\nرسانه انتخاب شد. "
	if flow.Body != "" {
		preview += "\n📝 " + html.EscapeString(flow.Body)
	} else {
		preview += "\nکپشن ندارد؛ رسانه بدون تغییر ارسال می‌شود."
	}
	preview += "\n\nبرای ارسال به همه مالکان فعال، دکمه تأیید ارسال را بزنید."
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
		return c.Send("❌ فقط فایل .sql یا .sql.gz پذیرفته می‌شود.")
	}
	if doc.FileSize <= 0 || doc.FileSize > 19*1024*1024 {
		return c.Send("❌ حجم فایل باید کمتر از ۱۹ مگابایت باشد.")
	}
	file, err := h.bot.FileByID(doc.FileID)
	if err != nil {
		return c.Send("❌ دریافت اطلاعات فایل از تلگرام ناموفق بود.")
	}
	suffix := ".sql"
	if strings.HasSuffix(name, ".sql.gz") {
		suffix = ".sql.gz"
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("wolf-restore-%d-%d%s", c.Sender().ID, time.Now().UnixNano(), suffix))
	if err := h.bot.Download(&file, path); err != nil {
		return c.Send("❌ دانلود فایل پشتیبان ناموفق بود.")
	}
	h.setRestorePending(c.Sender().ID, path)
	h.clearFeatureFlow(c.Sender().ID)
	return c.Send("⚠️ فایل دریافت شد. بازیابی ممکن است داده‌های دیتابیس‌های فعلی را جایگزین کند. فقط اگر از منبع فایل مطمئن هستید، «تأیید بازیابی» را ارسال کنید. برای لغو «لغو بازیابی» را بفرستید.", &tele.SendOptions{ReplyMarkup: CreatorRestoreConfirmKeyboard()})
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
		return c.Send("❌ تنظیمات MySQL قابل خواندن نیست.")
	}
	host, port := cfg.Addr, "3306"
	if hpos := strings.LastIndex(cfg.Addr, ":"); hpos >= 0 {
		host, port = cfg.Addr[:hpos], cfg.Addr[hpos+1:]
	}
	cmd := exec.CommandContext(ctx, "mysql", "--host="+host, "--port="+port, "--user="+cfg.User)
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+cfg.Passwd)
	file, err := os.Open(path)
	if err != nil {
		return c.Send("❌ فایل پشتیبان پیدا نشد.")
	}
	defer file.Close()
	var reader io.Reader = file
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, e := gzip.NewReader(file)
		if e != nil {
			return c.Send("❌ فایل فشرده معتبر نیست.")
		}
		defer gz.Close()
		reader = gz
	}
	cmd.Stdin = reader
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return c.Send("❌ بازیابی ناموفق بود: "+html.EscapeString(strings.TrimSpace(stderr.String())), &tele.SendOptions{ParseMode: tele.ModeHTML})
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
	return c.Send("✅ عملیات بازیابی دیتابیس پایان یافت. اتصال‌های دیتابیس گروه‌ها در درخواست بعدی دوباره ساخته می‌شوند.", &tele.SendOptions{ReplyMarkup: CreatorPanel()})
}

func creatorFeatureGuide(feature string) (string, bool) {
	switch feature {
	case "stats":
		return "<b>📊 راهنمای گزارش و آمار</b>\n\nاین بخش تعداد مالکان فعال و غیرفعال، گروه‌های ثبت‌شده، کاربران شناخته‌شده و مقصدهای جوین اجباری را از دیتابیس مرکزی می‌خواند. سپس آمار تجمیعی اعضا، مدیران، کاربران ویژه و اخطارهای گروه‌ها را نمایش می‌دهد. این صفحه فقط گزارش است و اطلاعات گروه‌ها را تغییر نمی‌دهد.", true
	case "security":
		return "<b>🛡️ راهنمای مدیریت امنیت و دسترسی</b>\n\nاین بخش وضعیت فعال یا غیرفعال بودن مالکان و گروه‌های ثبت‌شده را نمایش می‌دهد. برای فعال‌سازی، غیرفعال‌سازی یا حذف یک مالک، به «مدیریت گروه‌ها» بروید. تغییر وضعیت در گزارش رخدادها ثبت می‌شود.", true
	case "server":
		return "<b>🖥️ راهنمای مدیریت سرور</b>\n\nاین بخش نام میزبان، سیستم‌عامل و معماری، مصرف CPU و RAM، فضای دیسک، تعداد Goroutine و وضعیت اتصال MySQL را نمایش می‌دهد. این بخش وضعیت را گزارش می‌کند و دستور خاموش‌کردن یا تغییر سرویس اجرا نمی‌کند.", true
	case "audit":
		return "<b>📜 راهنمای گزارش رخدادها</b>\n\nاین بخش آخرین عملیات ثبت‌شده در سامانه مرکزی و دیتابیس گروه‌ها را نشان می‌دهد؛ از جمله ثبت/حذف مالک، تغییر دسترسی‌ها، پشتیبان‌گیری و اقدامات مدیریتی اعضا. برای بررسی دقیق‌تر، شناسه عامل، زمان، گروه و شرح رخداد را بررسی کنید.", true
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
		return c.Send("<b>👥 مدیریت گروه‌ها</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})
	case creatorMenuMandatory:
		return c.Send("<b>📢 مدیریت کانال و گروه اجباری</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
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
		prompt = "🆔 شناسه عددی مالک جدید یا یوزرنیم او (مانند @username) را ارسال کنید.\n\nبرای ثبت با یوزرنیم، مالک باید قبلاً حداقل یک‌بار ربات را /start کرده باشد تا ربات بتواند شناسه عددی او را از اطلاعات شناخته‌شده بازیابی کند."
	case flowOwnerAddGroupID:
		ownerLabel := flow.Values["telegram_id"]
		if flow.Values["username"] != "" {
			ownerLabel += " (@" + flow.Values["username"] + ")"
		}
		prompt = fmt.Sprintf("🏷 گروه مربوط به مالک <code>%s</code> را معرفی کنید.\n\nمی‌توانید یکی از این موارد را بفرستید:\n• شناسه عددی گروه\n• @username عمومی\n• لینک عمومی مثل https://t.me/groupname\n• لینک پیام خصوصی مثل https://t.me/c/...\n• لینک دعوت خصوصی مثل https://t.me/+...\n\nربات باید در گروه ادمین و دارای مجوز حذف پیام و مسدودسازی اعضا باشد.", html.EscapeString(ownerLabel))
	case flowOwnerAwaitPrivateGroup:
		prompt = "🔒 لینک دعوت خصوصی دریافت شد. تلگرام از طریق Bot API شناسه گروه را مستقیماً از لینک دعوت برنمی‌گرداند.\n\nحالا مالک موردنظر باید ربات را به همان گروه اضافه کند، آن را با دسترسی حذف پیام و مسدودسازی اعضا ادمین کند و سپس دستور /wolf_register را داخل همان گروه ارسال کند.\n\nپس از دریافت دستور از مالک ثبت‌شونده، شناسه گروه شناسایی و ثبت می‌شود."
	case flowOwnerSearch:
		prompt = "🔍 شناسه عددی، نام کاربری یا نام گروه را برای جستجو ارسال کنید."
	case flowOwnerSetActive:
		if flow.Values["active"] == "true" {
			prompt = "🆔 شناسه عددی مالک یا یوزرنیم او (مانند @username) را برای فعال‌سازی ارسال کنید."
		} else {
			prompt = "🆔 شناسه عددی مالک یا یوزرنیم او (مانند @username) را برای غیرفعال‌سازی ارسال کنید."
		}
	case flowOwnerDelete:
		prompt = "🗑 شناسه عددی یا یوزرنیم مالک (مانند @username) را برای حذف ارسال کنید. حذف فقط دسترسی مالک را پاک می‌کند و دیتابیس گروه را نگه می‌دارد."
	case flowOwnerDeleteConfirm:
		prompt = fmt.Sprintf("⚠️ آیا از حذف رکورد مالک <code>%s</code> مطمئن هستید؟\nبرای تأیید فقط کلمه «حذف» را ارسال کنید.", html.EscapeString(flow.Values["telegram_id"]))
	case flowMandatoryChatID:
		switch flow.Values["action"] {
		case "select_old":
			prompt = "🔎 شناسه عددی، @username یا لینک عمومی/پیام مقصد فعلی را ارسال کنید؛ سپس مقصد جدید را معرفی می‌کنید."
		case "update":
			prompt = "🔗 شناسه عددی، @username یا لینک تلگرام مقصد جدید را ارسال کنید. لینک عمومی و لینک پیام خصوصی از نوع t.me/c نیز پشتیبانی می‌شود."
		case "add":
			if flow.Values["kind"] == "channel" {
				prompt = "📣 شناسه عددی، @username یا لینک عمومی/پیام خصوصی کانال را ارسال کنید.\n\nربات باید در کانال ادمین باشد تا عضویت کاربران را بررسی کند. لینک دعوت خصوصی به‌تنهایی شناسه کانال را مشخص نمی‌کند."
			} else {
				prompt = "👥 شناسه عددی، @username یا لینک عمومی/پیام خصوصی گروه را ارسال کنید.\n\nربات باید در گروه ادمین باشد تا عضویت کاربران را بررسی کند. لینک دعوت خصوصی به‌تنهایی شناسه گروه را مشخص نمی‌کند."
			}
		}
	case flowMandatoryInvite:
		prompt = "🔗 لینک دعوت معتبر این مقصد را با قالب https://t.me/ ارسال کنید."
	case flowMandatoryDelete:
		prompt = "🗑 شناسه عددی، @username یا لینک کانال/گروهی را که باید از جوین اجباری حذف شود ارسال کنید."
	case flowMandatoryCheck:
		prompt = "🆔 شناسه عددی یا یوزرنیم کاربری (مانند @username) را که می‌خواهید عضویتش بررسی شود ارسال کنید. کاربر باید قبلاً ربات را /start کرده باشد تا از روی یوزرنیم قابل شناسایی باشد."
	case flowMandatoryToggle:
		prompt = "برای فعال‌کردن جوین اجباری «فعال» و برای غیرفعال‌کردن آن «غیرفعال» را ارسال کنید."
	default:
		return h.showCreatorMenu(c, flow.Menu)
	}
	prompt += "\n\nبرای برگشت به مرحله قبل، دکمه بازگشت را بزنید؛ برای لغو کامل عملیات /cancel را ارسال کنید."
	return c.Send(prompt, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFlowKeyboard()})
}

func (h *Handler) handleCreatorButton(c tele.Context, text string) (bool, error) {
	userID := c.Sender().ID
	switch text {
	case CreatorGroups:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send("<b>👥 مدیریت گروه‌ها</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})
	case CreatorMandatory:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send("<b>📢 مدیریت کانال و گروه اجباری</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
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
		return c.Send("❌ دریافت فهرست مالکان ناموفق بود.", &tele.SendOptions{ReplyMarkup: CreatorGroupsMenu()})
	}
	return c.Send(formatOwners(owners, "📋 <b>فهرست مالکان گروه</b>"), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})
}

func formatOwners(owners []Owner, title string) string {
	var b strings.Builder
	b.WriteString(title)
	if len(owners) == 0 {
		b.WriteString("\n\nموردی ثبت نشده است.")
		return b.String()
	}
	for i, item := range owners {
		name := strings.TrimSpace(item.FirstName + " " + item.LastName)
		if name == "" && item.Username != "" {
			name = "@" + item.Username
		}
		if name == "" {
			name = "نام پس از اولین /start ثبت می‌شود"
		}
		name = shortenText(name, 48)
		state := "⛔ غیرفعال"
		if item.Active {
			state = "✅ فعال"
		}
		username := "ندارد"
		if item.Username != "" {
			username = "@" + item.Username
		}
		fmt.Fprintf(&b, "\n\n\u200F<b>👤 نام مالک: %s</b> — %s\n\u200F🔢 ردیف: <code>%d</code>\n\u200F🆔 شناسه مالک: <code>%d</code>\n\u200F🔗 نام کاربری: <code>%s</code>\n\u200F🏷 نام گروه: <b>%s</b>\n\u200F🆔 شناسه گروه: <code>%d</code>", html.EscapeString(name), state, i+1, item.TelegramID, html.EscapeString(shortenText(username, 40)), html.EscapeString(shortenText(item.GroupTitle, 56)), item.GroupChatID)
	}
	if len(owners) == 10 {
		b.WriteString("\n\n<i>حداکثر ۱۰ مورد اخیر نمایش داده شده است.</i>")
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
		return c.Send("⚠️ این مالک یا گروه قبلاً ثبت شده است. فهرست مالکان را بررسی کنید.")
	}
	if strings.Contains(err.Error(), "administrator") || strings.Contains(err.Error(), "rights") {
		return c.Send("⛔ ثبت گروه انجام نشد. ابتدا ربات را در گروه ادمین کنید و مجوز حذف پیام و مسدودسازی اعضا را بدهید.")
	}
	h.log.Error("register group owner", "group_id", groupID, "error", err)
	return c.Send("❌ ثبت مالک یا ایجاد دیتابیس اختصاصی گروه ناموفق بود. گزارش سرور را بررسی کنید.")
}

func (h *Handler) showMandatoryStatus(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	chats, err := h.owners.AllMandatoryChats(ctx)
	if err != nil {
		h.log.Error("list mandatory chats", "error", err)
		return c.Send("❌ دریافت وضعیت جوین اجباری ناموفق بود.", &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})
	}
	var b strings.Builder
	b.WriteString("<b>🔔 وضعیت جوین اجباری</b>")
	if len(chats) == 0 {
		b.WriteString("\n\nهیچ کانال یا گروهی ثبت نشده است.")
	} else {
		for i, chat := range chats {
			state := "⛔ غیرفعال"
			if chat.Active {
				state = "✅ فعال"
			}
			fmt.Fprintf(&b, "\n\n%d. <b>%s</b>\n🆔 <code>%d</code>\nنوع: %s\nوضعیت: %s", i+1, html.EscapeString(chat.Title), chat.ID, html.EscapeString(chat.Type), state)
		}
	}
	if len(chats) == 0 {
		return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
	}
	b.WriteString("\n\nبرای تغییر وضعیت همه مقصدها، «فعال» یا «غیرفعال» را ارسال کنید. برای برگشت، دکمه بازگشت را بزنید.")
	h.beginCreatorFlow(c.Sender().ID, flowMandatoryToggle, nil, creatorMenuMandatory)
	return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorFlowKeyboard()})
}

func (h *Handler) handleCreatorFlow(c tele.Context, flow creatorFlow, input string) error {
	input = strings.TrimSpace(input)
	if input == "/cancel" || input == "لغو" || input == "انصراف" {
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
				return c.Send("❌ شناسه عددی مالک باید مثبت باشد.")
			}
			telegramID = id
			known, lookupErr := h.owners.FindBotUserByTelegramID(ctx, id)
			if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
				h.log.Error("lookup owner Telegram profile", "telegram_id", id, "error", lookupErr)
				return c.Send("❌ دریافت اطلاعات مالک از دیتابیس ناموفق بود.")
			}
			if lookupErr == nil {
				profile = known
			}
		} else {
			username := strings.TrimPrefix(strings.TrimSpace(input), "@")
			if !validGroupUsername(username) {
				return c.Send("❌ شناسه عددی یا یوزرنیم معتبر مانند @username ارسال کنید.")
			}
			known, lookupErr := h.owners.FindBotUserByUsername(ctx, username)
			if errors.Is(lookupErr, sql.ErrNoRows) {
				return c.Send("❌ این یوزرنیم در کاربران شناخته‌شده ربات پیدا نشد. مالک باید ابتدا ربات را /start کند؛ سپس دوباره یوزرنیم را ارسال کنید. تلگرام اجازه جستجوی عمومی شناسه کاربران فقط با یوزرنیم را به ربات نمی‌دهد.")
			}
			if lookupErr != nil {
				h.log.Error("lookup owner by username", "username", username, "error", lookupErr)
				return c.Send("❌ جستجوی مالک در دیتابیس ناموفق بود.")
			}
			profile = known
			telegramID = known.TelegramID
		}
		if telegramID == h.cfg.SuperOwnerID {
			return c.Send("این شناسه متعلق به مالک سازنده است و نمی‌تواند به‌عنوان مالک گروه ثبت شود.")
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
			return c.Send("❌ ورودی گروه معتبر نیست. شناسه عددی، @username یا لینک معتبر تلگرام ارسال کنید.")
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
			return c.Send("❌ گروه از تلگرام دریافت نشد. شناسه یا لینک را بررسی کنید و مطمئن شوید ربات به گروه دسترسی دارد و از قبل به آن اضافه شده است.")
		}
		if chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
			return c.Send("❌ لینک یا شناسه واردشده متعلق به گروه یا سوپرگروه نیست.")
		}
		if err := h.saveOwnerForChat(ctx, flow.Values, chat); err != nil {
			return h.ownerRegistrationError(c, chat.ID, err)
		}
		h.clearCreatorFlow(c.Sender().ID)
		telegramID, _ := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
		return c.Send(fmt.Sprintf("✅ مالک گروه با موفقیت ثبت شد.\n\n👤 شناسه مالک: <code>%d</code>\n🏷 نام گروه: <b>%s</b>\n🆔 شناسه گروه: <code>%d</code>\n\nدیتابیس و پوشه اختصاصی گروه ساخته شد.", telegramID, html.EscapeString(chat.Title), chat.ID), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowOwnerAwaitPrivateGroup:
		return c.Send("⏳ منتظر هستیم مالک ثبت‌شونده دستور /wolf_register را داخل همان گروه ارسال کند. ابتدا ربات باید در آن گروه ادمین شده باشد.", &tele.SendOptions{ReplyMarkup: CreatorFlowKeyboard()})

	case flowOwnerSearch:
		owners, err := h.owners.SearchOwners(ctx, input, 10)
		if err != nil {
			h.log.Error("search group owners", "query", input, "error", err)
			return c.Send("❌ جستجو با خطا مواجه شد.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(formatOwners(owners, "🔍 <b>نتیجه جستجوی مالکان</b>"), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowOwnerSetActive:
		registeredOwner, err := h.resolveOwnerIdentifier(ctx, input)
		if err != nil {
			return c.Send("❌ مالک با این شناسه یا یوزرنیم پیدا نشد. شناسه عددی یا @username ثبت‌شده را ارسال کنید.")
		}
		id := registeredOwner.TelegramID
		active := flow.Values["active"] == "true"
		if err := h.owners.SetOwnerActive(ctx, id, active); err != nil {
			return c.Send("❌ مالک پیدا نشد یا تغییر وضعیت انجام نشد.")
		}
		stateForLog := "inactive"
		if active {
			stateForLog = "active"
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "owner_status", "owners", fmt.Sprintf("owner=%d status=%s", id, stateForLog))
		h.clearCreatorFlow(c.Sender().ID)
		state := "غیرفعال شد"
		if active {
			state = "فعال شد"
		}
		return c.Send(fmt.Sprintf("✅ دسترسی مالک با شناسه <code>%d</code> %s.", id, state), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowOwnerDelete:
		registeredOwner, err := h.resolveOwnerIdentifier(ctx, input)
		if err != nil {
			return c.Send("❌ مالک با این شناسه یا یوزرنیم پیدا نشد. شناسه عددی یا @username ثبت‌شده را ارسال کنید.")
		}
		id := registeredOwner.TelegramID
		h.setCreatorFlow(c.Sender().ID, flowOwnerDeleteConfirm, map[string]string{"telegram_id": strconv.FormatInt(id, 10)})
		next, _ := h.creatorFlowFor(c.Sender().ID)
		return h.promptCreatorFlow(c, next)

	case flowOwnerDeleteConfirm:
		if input != "حذف" {
			h.clearCreatorFlow(c.Sender().ID)
			return c.Send("حذف لغو شد.", &tele.SendOptions{ReplyMarkup: CreatorGroupsMenu()})
		}
		id, _ := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
		if err := h.owners.DeleteOwner(ctx, id); err != nil {
			return c.Send("❌ مالک پیدا نشد یا حذف انجام نشد.")
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "owner_deleted", "owners", fmt.Sprintf("owner=%d", id))
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(fmt.Sprintf("✅ رکورد مالک <code>%d</code> حذف شد. دیتابیس گروه برای جلوگیری از حذف ناخواسته اطلاعات، باقی می‌ماند.", id), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorGroupsMenu()})

	case flowMandatoryChatID:
		if flow.Values["action"] == "select_old" {
			oldChatFromTelegram, resolveErr := h.resolveChatInput(input)
			if resolveErr != nil {
				return c.Send(chatInputErrorMessage(resolveErr))
			}
			oldChat, err := h.owners.FindMandatoryChat(ctx, oldChatFromTelegram.ID)
			if err != nil {
				return c.Send("❌ این کانال یا گروه در فهرست جوین اجباری پیدا نشد. شناسه، یوزرنیم یا لینک مقصد ثبت‌شده را بررسی کنید.")
			}
			h.setCreatorFlow(c.Sender().ID, flowMandatoryChatID, map[string]string{"action": "update", "old_id": strconv.FormatInt(oldChatFromTelegram.ID, 10), "old_type": oldChat.Type})
			next, _ := h.creatorFlowFor(c.Sender().ID)
			return h.promptCreatorFlow(c, next)
		}
		return h.resolveAndSaveMandatoryChat(c, flow, input)

	case flowMandatoryInvite:
		inviteRef, inviteErr := parseGroupReference(input)
		if inviteErr != nil || !inviteRef.PrivateInvite {
			return c.Send("❌ لینک دعوت خصوصی معتبر مانند https://t.me/+... یا https://t.me/joinchat/... ارسال کنید.")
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
			return c.Send("❌ مقصد پیدا نشد یا حذف آن ناموفق بود.")
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "mandatory_deleted", "mandatory", fmt.Sprintf("chat=%d", id))
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send("✅ مقصد از فهرست جوین اجباری حذف شد.", &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})

	case flowMandatoryCheck:
		userID, err := h.resolveUserIdentifier(ctx, input)
		if err != nil {
			return c.Send("❌ کاربر پیدا نشد. شناسه عددی یا @username کاربری را بفرستید که قبلاً ربات را /start کرده باشد.")
		}
		chats, err := h.owners.MandatoryChats(ctx)
		if err != nil {
			return c.Send("❌ دریافت مقصدهای فعال ناموفق بود.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		if len(chats) == 0 {
			return c.Send("هیچ مقصد فعالی برای جوین اجباری ثبت نشده است.", &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})
		}
		var b strings.Builder
		fmt.Fprintf(&b, "<b>🔎 نتیجه بررسی عضویت کاربر %d</b>", userID)
		for _, chat := range chats {
			member, memberErr := h.bot.ChatMemberOf(&tele.Chat{ID: chat.ID}, &tele.User{ID: userID})
			if memberErr != nil || member == nil {
				fmt.Fprintf(&b, "\n\n%s: ⚠️ بررسی ناموفق", html.EscapeString(chat.Title))
				continue
			}
			joined := member.Role != tele.Left && member.Role != tele.Kicked && (member.Role != tele.Restricted || member.Member)
			status := "⛔ عضو نیست"
			if joined {
				status = "✅ عضو است"
			}
			fmt.Fprintf(&b, "\n\n%s: %s", html.EscapeString(chat.Title), status)
		}
		return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})

	case flowMandatoryToggle:
		var active bool
		switch strings.ToLower(input) {
		case "فعال", "روشن", "on", "enable":
			active = true
		case "غیرفعال", "خاموش", "off", "disable":
			active = false
		default:
			return c.Send("برای فعال‌کردن «فعال» و برای غیرفعال‌کردن «غیرفعال» را ارسال کنید.")
		}
		if err := h.owners.SetMandatoryActive(ctx, active); err != nil {
			return c.Send("❌ تغییر وضعیت جوین اجباری ناموفق بود.")
		}
		statusForLog := "off"
		if active {
			statusForLog = "on"
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "mandatory_status", "mandatory", statusForLog)
		h.clearCreatorFlow(c.Sender().ID)
		state := "غیرفعال شد"
		if active {
			state = "فعال شد"
		}
		return c.Send("✅ جوین اجباری برای تمام مقصدهای ثبت‌شده "+state+".", &tele.SendOptions{ReplyMarkup: CreatorMandatoryMenu()})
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
		return "🔒 لینک دعوت خصوصی به‌تنهایی شناسه مقصد را در اختیار Bot API قرار نمی‌دهد. برای مقصد خصوصی، ربات را ادمین کنید و شناسه عددی یا لینک پیام خصوصی آن به‌شکل https://t.me/c/... را بفرستید."
	}
	return "❌ مقصد از تلگرام شناسایی نشد. شناسه عددی، @username، لینک عمومی یا لینک پیام خصوصی https://t.me/c/... را بررسی کنید و مطمئن شوید ربات به مقصد دسترسی دارد."
}

func (h *Handler) resolveAndSaveMandatoryChat(c tele.Context, flow creatorFlow, input string) error {
	chat, err := h.resolveChatInput(input)
	if err != nil {
		return c.Send(chatInputErrorMessage(err))
	}
	if chat.Type != tele.ChatChannel && chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
		return c.Send("❌ مقصد باید کانال، گروه یا سوپرگروه باشد.")
	}
	kind := flow.Values["kind"]
	if kind == "" {
		kind = flow.Values["old_type"]
	}
	if kind == "channel" || kind == string(tele.ChatChannel) {
		if chat.Type != tele.ChatChannel {
			return c.Send("❌ این مقصد کانال نیست. یک کانال وارد کنید.")
		}
	}
	if kind == "group" || kind == string(tele.ChatGroup) || kind == string(tele.ChatSuperGroup) {
		if chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
			return c.Send("❌ این مقصد گروه یا سوپرگروه نیست. یک گروه وارد کنید.")
		}
	}
	member, memberErr := h.bot.ChatMemberOf(chat, h.bot.Me)
	if memberErr != nil || member == nil || (member.Role != tele.Administrator && member.Role != tele.Creator) {
		return c.Send("⛔ برای بررسی قابل‌اعتماد عضویت، ربات باید در کانال یا گروه ادمین باشد.")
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
		return c.Send("❌ ذخیره مقصد ناموفق بود. ممکن است این مقصد قبلاً ثبت شده باشد یا شناسه قبلی وجود نداشته باشد.")
	}
	_ = h.owners.RecordAudit(ctx, c.Sender().ID, "mandatory_saved", "mandatory", fmt.Sprintf("chat=%d action=%s", chatID, flow.Values["action"]))
	h.clearCreatorFlow(c.Sender().ID)
	actionText := "به فهرست جوین اجباری اضافه شد"
	if flow.Values["action"] == "update" {
		actionText = "با مقصد جدید جایگزین شد"
	}
	return c.Send(fmt.Sprintf("✅ مقصد %s.\n\n🏷 عنوان: <b>%s</b>\n🆔 شناسه: <code>%d</code>\nنوع: %s", actionText, html.EscapeString(chat.Title), chatID, html.EscapeString(chat.Type)), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: CreatorMandatoryMenu()})
}

// registerPrivateGroupFromGroup completes owner registration for private groups.
// The intended owner must send this command from the target group after adding the bot as admin.
func (h *Handler) registerPrivateGroupFromGroup(c tele.Context) error {
	if c.Chat() == nil || (c.Chat().Type != tele.ChatGroup && c.Chat().Type != tele.ChatSuperGroup) || c.Sender() == nil {
		return c.Send("این دستور باید داخل گروه خصوصی موردنظر ارسال شود.")
	}
	flow, ok := h.creatorFlowFor(h.cfg.SuperOwnerID)
	if !ok || flow.Step != flowOwnerAwaitPrivateGroup {
		return c.Send("در حال حاضر ثبت گروه خصوصی در انتظار تکمیل نیست.")
	}
	ownerID, err := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
	if err != nil || ownerID <= 0 {
		return c.Send("❌ اطلاعات مالک در فرایند ثبت معتبر نیست. سازنده باید عملیات ثبت را دوباره آغاز کند.")
	}
	if c.Sender().ID != ownerID {
		return c.Send("⛔ فقط همان مالک گروهی که برای ثبت انتخاب شده است می‌تواند این دستور را اجرا کند.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := h.saveOwnerForChat(ctx, flow.Values, c.Chat()); err != nil {
		return h.ownerRegistrationError(c, c.Chat().ID, err)
	}
	h.clearCreatorFlow(h.cfg.SuperOwnerID)
	return c.Send(fmt.Sprintf("✅ این گروه با موفقیت برای شما در Wolf Security ثبت شد.\n\n🏷 نام گروه: <b>%s</b>\n🆔 شناسه گروه: <code>%d</code>\n👤 شناسه مالک: <code>%d</code>", html.EscapeString(c.Chat().Title), c.Chat().ID, ownerID), &tele.SendOptions{ParseMode: tele.ModeHTML})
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
			return true, c.Send("⛔ این پنل فقط برای مالک فعال گروه است.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
		}
		if err := h.verifyGroupBotRights(o.GroupChatID); err != nil {
			return true, c.Send("⚠️ ربات در گروه ثبت‌شده دسترسی مدیریتی لازم را ندارد.")
		}
		if err := h.groups.Provision(ctx, o.GroupChatID); err != nil {
			return true, c.Send("❌ آماده‌سازی دیتابیس گروه ناموفق بود.")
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
			return true, c.Send("<b>⚙️ مشخصات و مدیریت گروه</b>\n\n"+h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerSectionBack()})
		case OwnerAdmins:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "admins"); err != nil {
				return true, err
			}
			return true, c.Send("از دکمه‌های زیر برای مدیریت مدیران اختصاصی Wolf Security استفاده کنید.", &tele.SendOptions{ReplyMarkup: OwnerAdminsMenu()})
		case OwnerSpecial:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "special"); err != nil {
				return true, err
			}
			return true, c.Send("از دکمه‌های زیر برای مدیریت کاربران ویژه استفاده کنید.", &tele.SendOptions{ReplyMarkup: OwnerSpecialMenu()})
		case OwnerMembers:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "members"); err != nil {
				return true, err
			}
			return true, c.Send("از دکمه‌های زیر برای مدیریت اعضای گروه استفاده کنید.", &tele.SendOptions{ReplyMarkup: OwnerMembersMenu()})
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
				return true, c.Send("مالک گروه پیدا نشد یا دسترسی او غیرفعال است.")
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
			return c.Send("از دکمه‌های زیر برای مدیریت مدیران اختصاصی Wolf Security استفاده کنید.", &tele.SendOptions{ReplyMarkup: OwnerAdminsMenu()})
		case "special":
			return c.Send("از دکمه‌های زیر برای مدیریت کاربران ویژه استفاده کنید.", &tele.SendOptions{ReplyMarkup: OwnerSpecialMenu()})
		default:
			return c.Send("از دکمه‌های زیر برای مدیریت اعضای گروه استفاده کنید.", &tele.SendOptions{ReplyMarkup: OwnerMembersMenu()})
		}
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		o, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
		if err != nil || !o.Active || o.GroupChatID != groupID {
			return c.Send("مالک گروه پیدا نشد یا دسترسی او تغییر کرده است.")
		}
		if err := c.Send(ownerGroupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return err
		}
		return c.Send("<b>⚙️ مشخصات و مدیریت گروه</b>\n\n"+h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerSectionBack()})
	}
}

func ownerActionPrompt(action, step string) string {
	if step == "target" {
		switch action {
		case "add_admin":
			return "🆔 شناسه عددی یا @username عضو گروه را برای افزودن به مدیران ربات ارسال کنید. کاربر باید عضو گروه باشد."
		case "remove_admin":
			return "🆔 شناسه عددی یا @username مدیر ربات را برای حذف ارسال کنید."
		case "add_special":
			return "🆔 شناسه عددی یا @username عضو گروه را برای افزودن به کاربران ویژه ارسال کنید. اعتبار نامحدود خواهد بود."
		case "add_special_timed":
			return "🆔 شناسه عددی یا @username کاربر را برای ویژه زمان‌دار ارسال کنید؛ سپس مدت را بر حسب دقیقه می‌پرسیم."
		case "remove_special":
			return "🆔 شناسه عددی یا @username کاربر ویژه را برای حذف ارسال کنید."
		case "ban":
			return "🆔 شناسه عددی یا @username عضو را برای بن دائمی ارسال کنید."
		case "ban_timed":
			return "🆔 شناسه عددی یا @username عضو را برای بن موقت ارسال کنید؛ سپس مدت را بر حسب دقیقه می‌پرسیم."
		case "mute":
			return "🆔 شناسه عددی یا @username عضو را برای سکوت دائمی ارسال کنید."
		case "mute_timed":
			return "🆔 شناسه عددی یا @username عضو را برای سکوت موقت ارسال کنید؛ سپس مدت را بر حسب دقیقه می‌پرسیم."
		case "warn":
			return "🆔 شناسه عددی یا @username عضو را برای ثبت اخطار ارسال کنید؛ سپس علت اخطار را می‌پرسیم."
		}
	}
	if step == "duration" {
		if action == "add_special_timed" {
			return "⏳ مدت اعتبار ویژه را بر حسب دقیقه ارسال کنید. نمونه: 60 یعنی یک ساعت."
		}
		return "⏳ مدت را بر حسب دقیقه و به‌صورت عدد مثبت ارسال کنید. نمونه: 60 یعنی یک ساعت."
	}
	if step == "reason" {
		return "📝 علت اخطار را ارسال کنید. برای اخطار بدون علت، کلمه «بدون علت» را بفرستید."
	}
	return "ورودی موردنیاز را ارسال کنید."
}

func (h *Handler) handleOwnerActionInput(c tele.Context, flow ownerActionFlow, input string) error {
	userID := c.Sender().ID
	if strings.TrimSpace(input) == "/cancel" || strings.TrimSpace(input) == "لغو" || strings.TrimSpace(input) == "انصراف" {
		h.clearOwnerAction(userID)
		return c.Send("عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	registered, err := h.owners.FindByTelegramID(ctx, userID)
	if err != nil || !registered.Active || registered.GroupChatID != flow.GroupID {
		h.clearOwnerAction(userID)
		return c.Send("⛔ دسترسی مالک گروه تغییر کرده یا غیرفعال شده است. عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.verifyGroupBotRights(flow.GroupID); err != nil {
		h.clearOwnerAction(userID)
		return c.Send("⚠️ ربات دیگر دسترسی مدیریتی لازم را در گروه ندارد. عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}

	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return c.Send("❌ اتصال به دیتابیس گروه ناموفق بود.")
	}
	repo := NewModerationRepository(db)

	if flow.Step == "target" {
		target, err := h.resolveGroupMember(ctx, repo, flow.GroupID, input)
		if err != nil {
			return c.Send("❌ کاربر پیدا نشد. شناسه عددی یا @username معتبر ارسال کنید؛ کاربر باید در گروه شناخته شده باشد.")
		}
		if target.TelegramID == registered.TelegramID || target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && target.TelegramID == h.bot.Me.ID) {
			return c.Send("⛔ این حساب محافظت‌شده است.")
		}
		if target.TelegramID == userID && (flow.Action == "add_admin" || flow.Action == "add_special" || flow.Action == "add_special_timed" || flow.Action == "ban" || flow.Action == "ban_timed" || flow.Action == "mute" || flow.Action == "mute_timed" || flow.Action == "warn") {
			return c.Send("⛔ نمی‌توانید این عملیات را روی حساب خودتان انجام دهید.")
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
			return c.Send("❌ مدت باید عدد صحیح مثبت بر حسب دقیقه باشد.")
		}
		if _, err := minutesFromNow(minutes); err != nil {
			return c.Send("❌ این مدت از محدوده قابل ذخیره خارج است.")
		}
		return h.completeOwnerAction(c, flow, repo, minutes, "")
	}
	if flow.Step == "reason" {
		reason := strings.TrimSpace(input)
		if reason == "" {
			return c.Send("علت اخطار نمی‌تواند خالی باشد.")
		}
		if reason == "بدون علت" {
			reason = "بدون علت مشخص"
		}
		return h.completeOwnerAction(c, flow, repo, 0, reason)
	}
	return c.Send("مرحله عملیات معتبر نیست؛ دوباره از پنل انتخاب کنید.", &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
}

func (h *Handler) completeOwnerAction(c tele.Context, flow ownerActionFlow, repo *ModerationRepository, minutes int64, reason string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	actorID := c.Sender().ID
	registered, err := h.owners.FindByTelegramID(ctx, actorID)
	if err != nil || !registered.Active || registered.GroupChatID != flow.GroupID {
		h.clearOwnerAction(actorID)
		return c.Send("⛔ دسترسی مالک گروه معتبر نیست؛ عملیات انجام نشد.")
	}
	if flow.Target.TelegramID == registered.TelegramID || flow.Target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && flow.Target.TelegramID == h.bot.Me.ID) {
		return c.Send("⛔ این حساب محافظت‌شده است.")
	}

	role := "owner-dm"
	target := flow.Target
	switch flow.Action {
	case "add_admin":
		err := repo.AddAdmin(ctx, target)
		if err != nil {
			return c.Send("❌ ثبت مدیر ناموفق بود: " + err.Error())
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "add_admin", TargetID: target.TelegramID, Username: target.Username, Details: "added via private panel"})
		return h.finishOwnerAction(c, "✅ "+html.EscapeString(memberDisplay(target))+" به مدیران ربات این گروه اضافه شد.")
	case "remove_admin":
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return c.Send("❌ این کاربر مدیر ربات این گروه نیست.")
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_admin", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
		return h.finishOwnerAction(c, "✅ دسترسی مدیر ربات از "+html.EscapeString(memberDisplay(target))+" حذف شد.")
	case "add_special", "add_special_timed":
		var expires *int64
		if minutes > 0 {
			unix, err := minutesFromNow(minutes)
			if err != nil {
				return c.Send("❌ مدت اعتبار خارج از محدوده است.")
			}
			expires = &unix
		}
		if err := repo.AddSpecial(ctx, target, expires); err != nil {
			return c.Send("❌ ثبت کاربر ویژه ناموفق بود.")
		}
		detail := "بدون انقضا"
		if expires != nil {
			detail = formatJalaliDateTime(*expires)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "add_special", TargetID: target.TelegramID, Username: target.Username, Details: detail})
		return h.finishOwnerAction(c, fmt.Sprintf("⭐ %s کاربر ویژه شد.\n⏳ اعتبار: %s", html.EscapeString(memberDisplay(target)), html.EscapeString(detail)))
	case "remove_special":
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return c.Send("❌ این کاربر در فهرست ویژه وجود ندارد.")
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_special", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
		return h.finishOwnerAction(c, "✅ امتیاز ویژه "+html.EscapeString(memberDisplay(target))+" حذف شد.")
	case "ban", "ban_timed":
		notice, actionErr := h.applyBan(ctx, flow.GroupID, repo, actorID, role, target, minutes)
		if actionErr != nil {
			return c.Send("❌ اجرای بن ناموفق بود: " + html.EscapeString(actionErr.Error()))
		}
		if _, sendErr := h.bot.Send(&tele.Chat{ID: flow.GroupID}, notice, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr != nil {
			return h.finishOwnerAction(c, "✅ عملیات بن انجام شد، اما ارسال پیام نتیجه در گروه ناموفق بود.")
		}
		return h.finishOwnerAction(c, "✅ عملیات بن با موفقیت انجام شد.\n\n"+notice)
	case "mute", "mute_timed":
		notice, actionErr := h.applyMute(ctx, flow.GroupID, repo, actorID, role, target, minutes)
		if actionErr != nil {
			return c.Send("❌ اجرای سکوت ناموفق بود: " + html.EscapeString(actionErr.Error()))
		}
		if _, sendErr := h.bot.Send(&tele.Chat{ID: flow.GroupID}, notice, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr != nil {
			return h.finishOwnerAction(c, "✅ عملیات سکوت انجام شد، اما ارسال پیام نتیجه در گروه ناموفق بود.")
		}
		return h.finishOwnerAction(c, "✅ عملیات سکوت با موفقیت انجام شد.\n\n"+notice)
	case "warn":
		if err := h.ensureTargetIsGroupMember(flow.GroupID, target.TelegramID); err != nil {
			return c.Send("⛔ " + err.Error())
		}
		count, err := repo.AddWarning(ctx, target, actorID, reason)
		if err != nil {
			return c.Send("❌ ثبت اخطار ناموفق بود.")
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "warning", TargetID: target.TelegramID, Username: target.Username, Details: reason})
		_, _ = h.bot.Send(&tele.Chat{ID: flow.GroupID}, fmt.Sprintf("⚠️ به %s اخطار داده شد.\n📝 علت: %s\n🔢 تعداد اخطارها: %d", html.EscapeString(memberDisplay(target)), html.EscapeString(reason), count), &tele.SendOptions{ParseMode: tele.ModeHTML})
		return h.finishOwnerAction(c, "✅ اخطار در گروه ثبت شد.")
	}
	return c.Send("عملیات ناشناخته است.")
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
		return Member{}, errors.New("این یوزرنیم برای ربات شناخته‌شده نیست. لازم نیست کاربر /start کند؛ کافی است در گروه پیام بفرستد. در غیر این صورت روی پیام او ریپلای کنید یا شناسه عددی بدهید؛ جستجوی عمومی کاربران با یوزرنیم در Bot API وجود ندارد")
	}
	return member, nil
}

func (h *Handler) sendOwnerModerationList(c tele.Context, groupID int64, kind string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Send("❌ اتصال به دیتابیس گروه ناموفق بود.")
	}
	repo := NewModerationRepository(db)
	if kind == "admins" {
		list, err := repo.ListAdmins(ctx, 50)
		if err != nil {
			return c.Send("❌ دریافت فهرست مدیران ناموفق بود.")
		}
		return c.Send(formatModerationMembers("🛡️ فهرست مدیران ربات", list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: OwnerAdminsMenu()})
	}
	list, err := repo.ListSpecial(ctx, 50)
	if err != nil {
		return c.Send("❌ دریافت فهرست ویژه ناموفق بود.")
	}
	return c.Send(formatModerationMembers("⭐ فهرست کاربران ویژه", list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: OwnerSpecialMenu()})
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
	b.WriteString("\n\n<b>دستورهای قابل استفاده در گروه</b>\n")
	b.WriteString(strings.Join(guideCommandLines(commands), "\n"))
	b.WriteString("\n\n<b>روش انتخاب کاربر</b>\n")
	b.WriteString("• ریپلای روی پیام کاربر و ارسال دستور بدون شناسه.\n")
	b.WriteString("• نوشتن یوزرنیم شناخته‌شده برای ربات بعد از دستور؛ نمونه: <code>بن @username</code>.\n")
	b.WriteString("• نوشتن شناسه عددی بعد از دستور؛ نمونه: <code>بن 123456789</code>.\n")
	b.WriteString("• برای دستور زمان‌دار، عدد مدت بر حسب دقیقه است؛ نمونه: <code>بن 60 @username</code> یا با ریپلای <code>بن 60</code>.\n")
	b.WriteString("\nدستورها را در خود گروه ارسال کنید. برای کپی، متن داخل کادر کد را انتخاب و کپی کنید.")
	return b.String()
}

func ownerActionGuide(action string) (string, string, []copyCommand, bool) {
	adminCommands := []copyCommand{
		{"📋 تنظیم با یوزرنیم", "تنظیم مدیر @username"},
		{"📋 تنظیم با ریپلای", "تنظیم مدیر"},
		{"📋 حذف با یوزرنیم", "حذف مدیر @username"},
		{"📋 حذف با ریپلای", "حذف مدیر"},
		{"📋 فهرست مدیران", "فهرست مدیران"},
	}
	specialCommands := []copyCommand{
		{"📋 ویژه دائمی با یوزرنیم", "تنظیم ویژه @username"},
		{"📋 ویژه دائمی با ریپلای", "تنظیم ویژه"},
		{"📋 ویژه ۶۰ دقیقه با یوزرنیم", "تنظیم ویژه 60 @username"},
		{"📋 ویژه ۶۰ دقیقه با ریپلای", "تنظیم ویژه 60"},
		{"📋 حذف ویژه با یوزرنیم", "حذف ویژه @username"},
		{"📋 حذف ویژه با ریپلای", "حذف ویژه"},
		{"📋 فهرست ویژه", "فهرست ویژه"},
	}
	banCommands := []copyCommand{
		{"📋 بن دائمی", "بن @username"},
		{"📋 بن موقت ۶۰ دقیقه", "بن 60 @username"},
		{"📋 سیک دائمی", "سیک @username"},
		{"📋 سیک موقت ۶۰ دقیقه", "سیک 60 @username"},
		{"📋 اخراج دائمی", "اخراج @username"},
		{"📋 اخراج موقت ۶۰ دقیقه", "اخراج 60 @username"},
		{"📋 رفع بن", "رفع بن @username"},
		{"📋 حذف بن", "حذف بن @username"},
		{"📋 رفع سیک", "رفع سیک @username"},
		{"📋 حذف سیک", "حذف سیک @username"},
		{"📋 رفع کیک", "رفع کیک @username"},
		{"📋 حذف کیک", "حذف کیک @username"},
		{"📋 رفع اخراج", "رفع اخراج @username"},
		{"📋 حذف اخراج", "حذف اخراج @username"},
		{"📋 بن با ریپلای", "بن"},
		{"📋 سیک با ریپلای", "سیک"},
		{"📋 اخراج با ریپلای", "اخراج"},
		{"📋 بن موقت با ریپلای", "بن 60"},
		{"📋 رفع بن با ریپلای", "رفع بن"},
	}
	muteCommands := []copyCommand{
		{"📋 سکوت دائمی", "سکوت @username"},
		{"📋 سکوت موقت ۶۰ دقیقه", "سکوت 60 @username"},
		{"📋 رفع سکوت", "رفع سکوت @username"},
		{"📋 حذف سکوت", "حذف سکوت @username"},
		{"📋 سکوت با ریپلای", "سکوت"},
		{"📋 سکوت موقت با ریپلای", "سکوت 60"},
		{"📋 رفع سکوت با ریپلای", "رفع سکوت"},
	}
	warningCommands := []copyCommand{
		{"📋 اخطار با علت", "اخطار @username تبلیغ"},
		{"📋 اخطار با ریپلای", "اخطار تبلیغ"},
		{"📋 حذف اخطار", "حذف اخطار @username"},
		{"📋 حذف اخطارها", "حذف اخطارها @username"},
		{"📋 حذف اخطار با ریپلای", "حذف اخطار"},
	}

	switch action {
	case "add_admin":
		return "🛡️ <b>راهنمای تنظیم مدیر</b>", "کاربر را به فهرست مدیران اختصاصی Wolf Security در همین گروه اضافه می‌کند؛ این کار او را ادمین تلگرام نمی‌کند. کاربر باید عضو گروه باشد. در همین صفحه دستور حذف و فهرست مدیران هم قرار دارد.", adminCommands, true
	case "remove_admin":
		return "🛡️ <b>راهنمای حذف مدیر</b>", "دسترسی اجرای دستورات مدیریتی Wolf Security از کاربر گرفته می‌شود؛ نقش ادمین تلگرام او تغییر نمی‌کند. دستور افزودن مجدد و مشاهده فهرست نیز در همین صفحه است.", adminCommands, true
	case "list_admin":
		return "📋 <b>راهنمای فهرست مدیران</b>", "فهرست مدیران اختصاصی ربات در همین گروه را همراه شناسه و یوزرنیم نمایش می‌دهد. دستورهای افزودن و حذف نیز در همین صفحه قابل کپی هستند.", adminCommands, true
	case "add_special":
		return "⭐ <b>راهنمای تنظیم ویژه</b>", "کاربر را بدون تاریخ انقضا به فهرست ویژه همین گروه اضافه می‌کند. در همین صفحه نسخه زمان‌دار، حذف و فهرست کاربران ویژه هم آمده است.", specialCommands, true
	case "add_special_timed":
		return "⏳ <b>راهنمای تنظیم ویژه زمان‌دار</b>", "مدت اعتبار بر حسب دقیقه است؛ ۶۰ یعنی یک ساعت و ۱۴۴۰ یعنی یک روز. بعد از انقضا، کاربر دیگر در فهرست ویژه فعال نمایش داده نمی‌شود. دستور حذف و تمدید نیز در همین صفحه است.", specialCommands, true
	case "remove_special":
		return "🗑 <b>راهنمای حذف ویژه</b>", "امتیاز ویژه کاربر را از فهرست همین گروه حذف می‌کند. برای افزودن دائمی یا زمان‌دار، از دستورهای همین صفحه استفاده کنید.", specialCommands, true
	case "list_special":
		return "📋 <b>راهنمای فهرست ویژه</b>", "کاربران ویژه فعال، شناسه‌ها و زمان انقضای آن‌ها را نمایش می‌دهد. دستورهای افزودن، تمدید و حذف نیز در همین صفحه قابل کپی هستند.", specialCommands, true
	case "ban":
		return "🚫 <b>راهنمای بن دائمی</b>", "کاربر را از گروه اخراج و دسترسی ورود مجدد او را مسدود می‌کند. برای برگشت دادن کاربر، یکی از دستورهای رفع بن را اجرا کنید. همه نام‌های معادل و نسخه زمان‌دار در همین صفحه هستند.", banCommands, true
	case "ban_timed":
		return "⏱ <b>راهنمای بن موقت</b>", "عدد بعد از دستور، مدت بن بر حسب دقیقه است. مثلاً ۶۰ یعنی یک ساعت. پس از پایان زمان، رفع بن خودکار انجام می‌شود. تمام دستورهای جایگزین و رفع بن در همین صفحه آمده‌اند.", banCommands, true
	case "unban":
		return "✅ <b>راهنمای رفع بن</b>", "مسدودیت ورود کاربر را برمی‌دارد و زمان‌بندی رفع بن قبلی او را لغو می‌کند. کاربر می‌تواند در حال حاضر بیرون گروه باشد. دستورهای بن دائمی و موقت نیز در همین صفحه هستند.", banCommands, true
	case "mute":
		return "🔇 <b>راهنمای سکوت دائمی</b>", "ارسال پیام و رسانه را برای عضو گروه محدود می‌کند. برای برداشتن محدودیت از «رفع سکوت» یا «حذف سکوت» استفاده کنید. نسخه موقت نیز در همین صفحه است.", muteCommands, true
	case "mute_timed":
		return "⏱ <b>راهنمای سکوت موقت</b>", "عدد مدت بر حسب دقیقه است؛ ۶۰ یعنی یک ساعت. پس از پایان زمان، محدودیت به‌صورت خودکار برداشته می‌شود. دستورهای سکوت دائمی و رفع سکوت هم در همین صفحه هستند.", muteCommands, true
	case "unmute":
		return "🔊 <b>راهنمای رفع سکوت</b>", "محدودیت ارسال پیام کاربر را برمی‌دارد و زمان‌بندی رفع سکوت قبلی او را لغو می‌کند. کاربر باید عضو گروه باشد؛ اگر بن است، ابتدا رفع بن را اجرا کنید.", muteCommands, true
	case "warn":
		return "⚠️ <b>راهنمای ثبت اخطار</b>", "برای کاربر اخطار با علت ثبت می‌کند. با ریپلای، علت را بعد از دستور بنویسید؛ بدون ریپلای شناسه یا یوزرنیم را همراه علت ارسال کنید. حذف تمام اخطارها نیز در همین صفحه است.", warningCommands, true
	case "clear_warnings":
		return "🧹 <b>راهنمای حذف اخطارها</b>", "تمام اخطارهای ثبت‌شده برای کاربر را از سوابق اخطار همین گروه پاک می‌کند؛ گزارش انجام عملیات در رخدادهای مدیریتی باقی می‌ماند. دستور ثبت اخطار هم در همین صفحه است.", warningCommands, true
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
		{"📋 تنظیم مدیر با یوزرنیم", "تنظیم مدیر @username"},
		{"📋 تنظیم مدیر با ریپلای", "تنظیم مدیر"},
		{"📋 فهرست مدیران", "فهرست مدیران"},
		{"📋 حذف مدیر با یوزرنیم", "حذف مدیر @username"},
		{"📋 حذف مدیر با ریپلای", "حذف مدیر"},
		{"📋 تنظیم ویژه دائمی", "تنظیم ویژه @username"},
		{"📋 تنظیم ویژه دائمی با ریپلای", "تنظیم ویژه"},
		{"📋 تنظیم ویژه ۶۰ دقیقه", "تنظیم ویژه 60 @username"},
		{"📋 تنظیم ویژه ۶۰ دقیقه با ریپلای", "تنظیم ویژه 60"},
		{"📋 فهرست ویژه", "فهرست ویژه"},
		{"📋 حذف ویژه با یوزرنیم", "حذف ویژه @username"},
		{"📋 حذف ویژه با ریپلای", "حذف ویژه"},
		{"📋 بن دائمی", "بن @username"},
		{"📋 بن دائمی با ریپلای", "بن"},
		{"📋 بن موقت ۶۰ دقیقه", "بن 60 @username"},
		{"📋 بن موقت ۶۰ دقیقه با ریپلای", "بن 60"},
		{"📋 سیک دائمی", "سیک @username"},
		{"📋 سیک موقت ۶۰ دقیقه", "سیک 60 @username"},
		{"📋 اخراج دائمی", "اخراج @username"},
		{"📋 اخراج موقت ۶۰ دقیقه", "اخراج 60 @username"},
		{"📋 رفع بن", "رفع بن @username"},
		{"📋 حذف بن", "حذف بن @username"},
		{"📋 رفع سیک", "رفع سیک @username"},
		{"📋 حذف سیک", "حذف سیک @username"},
		{"📋 رفع کیک", "رفع کیک @username"},
		{"📋 حذف کیک", "حذف کیک @username"},
		{"📋 رفع اخراج", "رفع اخراج @username"},
		{"📋 حذف اخراج", "حذف اخراج @username"},
		{"📋 رفع بن با ریپلای", "رفع بن"},
		{"📋 سکوت دائمی", "سکوت @username"},
		{"📋 سکوت دائمی با ریپلای", "سکوت"},
		{"📋 سکوت موقت ۶۰ دقیقه", "سکوت 60 @username"},
		{"📋 سکوت موقت ۶۰ دقیقه با ریپلای", "سکوت 60"},
		{"📋 رفع سکوت", "رفع سکوت @username"},
		{"📋 حذف سکوت", "حذف سکوت @username"},
		{"📋 رفع سکوت با ریپلای", "رفع سکوت"},
		{"📋 اخطار با علت", "اخطار @username علت"},
		{"📋 اخطار با ریپلای", "اخطار علت"},
		{"📋 حذف اخطار", "حذف اخطار @username"},
		{"📋 حذف اخطارها", "حذف اخطارها @username"},
		{"📋 حذف اخطار با ریپلای", "حذف اخطار"},
	}
}

func (h *Handler) sendGroupCommandGuide(c tele.Context) error {
	commands := groupCommandGuide()
	description := "این دستورها برای مدیریت اعضا، مدیران اختصاصی، کاربران ویژه و سوابق اخطار همین گروه هستند. دستورهای رفع بن و رفع سکوت، محدودیت و زمان‌بندی مربوط را لغو می‌کنند. مدت‌های زمان‌دار بر حسب دقیقه هستند؛ ۶۰ یعنی یک ساعت."
	body := buildCommandGuideMessage("<b>🐺 دستورات مدیریتی Wolf Security</b>", description, commands)
	return h.replyGroup(c, body)
}

// ownerSectionGuideData returns the help content and copyable commands for a
// section. It is intentionally separate from the sending function for testing.
func ownerSectionGuideData(section string) (string, string, []copyCommand, bool) {
	switch section {
	case "admins":
		return "🛡️ <b>راهنمای مدیریت مدیران اختصاصی</b>", "مدیر اختصاصی می‌تواند دستورهای مدیریتی Wolf Security را در همین گروه اجرا کند. این نقش، ادمین تلگرام ایجاد نمی‌کند و فقط در همین گروه اعتبار دارد.", []copyCommand{
			{"📋 افزودن مدیر با یوزرنیم", "تنظیم مدیر @username"},
			{"📋 افزودن مدیر با ریپلای", "تنظیم مدیر"},
			{"📋 فهرست مدیران", "فهرست مدیران"},
			{"📋 حذف مدیر با یوزرنیم", "حذف مدیر @username"},
			{"📋 حذف مدیر با ریپلای", "حذف مدیر"},
		}, true
	case "special":
		return "⭐ <b>راهنمای مدیریت کاربران ویژه</b>", "کاربر ویژه در فهرست اختصاصی همین گروه ثبت می‌شود. اعتبار می‌تواند نامحدود یا زمان‌دار باشد؛ مدت زمان بر حسب دقیقه است.", []copyCommand{
			{"📋 ویژه دائمی", "تنظیم ویژه @username"},
			{"📋 ویژه دائمی با ریپلای", "تنظیم ویژه"},
			{"📋 ویژه ۶۰ دقیقه‌ای", "تنظیم ویژه 60 @username"},
			{"📋 ویژه ۶۰ دقیقه‌ای با ریپلای", "تنظیم ویژه 60"},
			{"📋 فهرست کاربران ویژه", "فهرست ویژه"},
			{"📋 حذف ویژه", "حذف ویژه @username"},
			{"📋 حذف ویژه با ریپلای", "حذف ویژه"},
		}, true
	case "members":
		return "👥 <b>راهنمای مدیریت اعضای گروه</b>", "برای هدف‌گیری عضو می‌توانید روی پیام او ریپلای کنید یا شناسه عددی/یوزرنیم شناخته‌شده را بعد از دستور بنویسید. اعداد زمان‌دار بر حسب دقیقه هستند.", groupCommandGuide(), true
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

const creatorPanelHelpText = `<b>📖 راهنمای پنل سازنده Wolf Security</b>

👥 <b>مدیریت گروه‌ها:</b> ثبت مالک، فهرست، جستجو، فعال‌سازی، غیرفعال‌سازی و حذف مالک.
📢 <b>جوین اجباری:</b> افزودن/ویرایش/حذف کانال یا گروه و بررسی عضویت.
📊 <b>گزارش و آمار:</b> آمار مالکان، گروه‌ها و اطلاعات تجمیعی گروه‌ها.
📣 <b>پیام همگانی:</b> ارسال متن یا رسانه برای مالکان فعال؛ قبل از ارسال پیش‌نمایش و تأیید نمایش داده می‌شود.
🛡️ <b>امنیت و دسترسی:</b> مشاهده وضعیت مالکان و وضعیت دسترسی آن‌ها.
🖥️ <b>مدیریت سرور:</b> مشاهده CPU، RAM، دیسک، Goroutine و اتصال MySQL.
📜 <b>گزارش رخدادها:</b> مشاهده آخرین تغییرات و عملیات ثبت‌شده.
💾 <b>پشتیبان‌گیری:</b> ساخت نسخه پشتیبان و بازیابی پس از تأیید.
⚙️ <b>تنظیمات عمومی:</b> فعال یا غیرفعال کردن حالت تعمیرات.

در تمام فرم‌ها از دکمه «بازگشت به مرحله قبل» استفاده کنید. برای لغو کامل فرم می‌توانید /cancel بفرستید.`

const creatorGroupsHelpText = `<b>📖 راهنمای مدیریت گروه‌ها</b>

➕ <b>ثبت مالک جدید:</b> شناسه عددی یا @username مالک را وارد کنید؛ سپس گروه را با شناسه، یوزرنیم عمومی یا لینک عمومی معرفی کنید. برای لینک دعوت خصوصی، مالک باید ربات را به گروه اضافه کند، ادمین کند و /wolf_register را در همان گروه بفرستد.
📋 <b>فهرست مالکان:</b> نمایش اطلاعات مالک، گروه و وضعیت فعال‌بودن.
🔍 <b>جستجوی مالک:</b> جستجو با شناسه، یوزرنیم، نام یا عنوان گروه.
✅ <b>فعال‌سازی / غیرفعال‌سازی:</b> تغییر دسترسی مالک به پنل.
🗑 <b>حذف مالک:</b> حذف رکورد مالک؛ دیتابیس گروه برای نگهداری اطلاعات باقی می‌ماند.

ربات باید در گروه مالک، ادمین و دارای مجوزهای لازم باشد.`

const creatorMandatoryHelpText = `<b>📖 راهنمای جوین اجباری</b>

📣 افزودن کانال یا 👥 افزودن گروه: شناسه عددی، @username عمومی یا لینک عمومی/پیام را وارد کنید. سپس در صورت درخواست، لینک دعوت مقصد را ثبت کنید.
✏️ تغییر مقصد: ابتدا مقصد فعلی و سپس مقصد جدید را معرفی کنید.
🗑 حذف مقصد: شناسه، یوزرنیم یا لینک مقصد را ارسال کنید.
🔎 بررسی عضویت: شناسه عددی یا یوزرنیم کاربری که قبلاً با ربات تعامل داشته است.
🔔 وضعیت جوین اجباری: مشاهده وضعیت فعال/غیرفعال.

برای بررسی عضویت، ربات باید در کانال یا گروه مقصد دسترسی ادمین داشته باشد. لینک دعوت خصوصی به‌تنهایی شناسه مقصد را مشخص نمی‌کند.`

const creatorFeaturesHelpText = `<b>📖 راهنمای ابزارهای سازنده</b>

📊 گزارش و آمار: اعداد از دیتابیس مرکزی و دیتابیس گروه‌های ثبت‌شده محاسبه می‌شوند.
🛡️ امنیت و دسترسی: فهرست مالکان فعال و غیرفعال را نشان می‌دهد؛ تغییر وضعیت از مدیریت گروه‌ها انجام می‌شود.
🖥️ مدیریت سرور: اطلاعات منابع سرور و وضعیت اتصال MySQL را نمایش می‌دهد.
📜 گزارش رخدادها: رویدادهای مرکزی و آخرین عملیات ثبت‌شده در گروه‌ها را نشان می‌دهد.

این بخش‌ها فقط اطلاعات را نمایش می‌دهند و دکمه بازگشت شما را به پنل سازنده برمی‌گرداند.`

const creatorBroadcastHelpText = `<b>📖 راهنمای پیام همگانی</b>

۱. متن، عکس، ویدئو یا فایل را ارسال کنید.
۲. ربات پیش‌نمایش می‌سازد.
۳. با «ارسال همگانی» پیام برای مالکان فعال ارسال می‌شود.
۴. با «لغو ارسال» عملیات لغو می‌شود.

ارسال با محدودیت سرعت انجام می‌شود. کاربرانی که ربات را مسدود کرده‌اند یا امکان دریافت پیام ندارند در شمار ناموفق‌ها قرار می‌گیرند.`

const creatorBackupHelpText = `<b>📖 راهنمای پشتیبان‌گیری و بازیابی</b>

📦 ساخت و ارسال پشتیبان: از دیتابیس مرکزی و دیتابیس گروه‌های ثبت‌شده خروجی فشرده می‌گیرد.
♻️ دریافت فایل بازیابی: فایل .sql یا .sql.gz را ارسال کنید. قبل از جایگزینی داده‌های فعلی، تأیید جداگانه گرفته می‌شود.

فایل پشتیبان را محرمانه نگه دارید؛ ممکن است شامل شناسه‌ها و اطلاعات مدیریتی گروه‌ها باشد.`

const creatorSettingsHelpText = `<b>📖 راهنمای تنظیمات عمومی</b>

🚧 فعال‌سازی تعمیرات: استفاده مالکان و کاربران از پنل را موقتاً متوقف می‌کند؛ سازنده همچنان دسترسی دارد.
🟢 غیرفعال‌سازی تعمیرات: دسترسی عادی را دوباره فعال می‌کند.

پیش از فعال‌سازی تعمیرات مطمئن شوید عملیات مدیریتی ضروری در حال اجرا نیست.`

const creatorFlowHelpText = `<b>📖 راهنمای ورود اطلاعات</b>

• شناسه عددی را بدون فاصله وارد کنید.
• برای کاربر یا مالک از @username استفاده کنید، اگر قبلاً برای ربات شناخته شده باشد.
• برای گروه/کانال، شناسه عددی، @username عمومی یا لینک عمومی تلگرام پذیرفته می‌شود.
• لینک دعوت خصوصی به‌تنهایی برای استخراج شناسه کافی نیست.
• برای لغو فرم /cancel و برای برگشت یک مرحله دکمه بازگشت را بزنید.`

const ownerPanelHelpText = `<b>📖 راهنمای پنل مالک گروه</b>

⚙️ مدیریت گروه: نمایش مشخصات و آمار گروه.
🛡️ مدیریت مدیران: افزودن، حذف و مشاهده مدیران اختصاصی Wolf Security.
⭐ مدیریت ویژه: افزودن/حذف کاربر ویژه و تعیین مدت اعتبار.
👥 مدیریت اعضا: بن، سکوت و اخطار دائمی یا زمان‌دار.

تمام اطلاعات در دیتابیس اختصاصی همین گروه نگهداری می‌شود. مدیر ربات الزاماً مدیر تلگرامی گروه نیست.`

const ownerGroupHelpText = `<b>📖 راهنمای مدیریت گروه</b>

این صفحه مشخصات مالک و گروه ثبت‌شده، تعداد مدیران ربات، کاربران ویژه و اعضای شناخته‌شده را نمایش می‌دهد.

برای اجرای عملیات روی اعضا از بخش «مدیریت اعضا» استفاده کنید. برای برگشت به پنل مالک، دکمه بازگشت را بزنید.`

const ownerAdminsHelpText = `<b>📖 راهنمای مدیریت مدیران</b>

➕ تنظیم مدیر: شناسه عددی یا @username عضو گروه را وارد کنید.
📋 فهرست مدیران: مدیران اختصاصی Wolf Security در همین گروه را نشان می‌دهد.
🗑 حذف مدیر: دسترسی مدیریتی ربات را از کاربر می‌گیرد.

دستورات داخل گروه:
<code>تنظیم مدیر</code> — با ریپلای یا شناسه/@username
<code>فهرست مدیران</code>
<code>حذف مدیر</code> — با ریپلای یا شناسه/@username

این دسترسی با ادمین تلگرامی متفاوت است.`

const ownerSpecialHelpText = `<b>📖 راهنمای کاربران ویژه</b>

➕ تنظیم ویژه: ویژه نامحدود.
⏳ تنظیم ویژه زمان‌دار: پس از تعیین کاربر، مدت بر حسب دقیقه پرسیده می‌شود.
📋 فهرست ویژه: کاربران ویژه فعال و زمان انقضا.
🗑 حذف ویژه: حذف امتیاز ویژه.

دستورات گروه:
<code>تنظیم ویژه</code> — نامحدود؛ با ریپلای یا هدف بعد از دستور
<code>تنظیم ویژه 60</code> — ۶۰ دقیقه؛ با ریپلای، یا <code>تنظیم ویژه 60 @username</code>
<code>فهرست ویژه</code>
<code>حذف ویژه</code> — با ریپلای یا شناسه/@username`

const ownerMembersHelpText = `<b>📖 راهنمای دستورات مدیریت اعضا</b>

🚫 <code>بن</code> / <code>سیک</code> / <code>اخراج</code> — اخراج دائمی
⏱ <code>بن 60</code> / <code>سیک 60</code> / <code>اخراج 60</code> — اخراج ۶۰ دقیقه‌ای
🔇 <code>سکوت</code> — سکوت دائمی
⏱ <code>سکوت 60</code> — سکوت ۶۰ دقیقه‌ای
⚠️ <code>اخطار</code> — اخطار بدون علت؛ <code>اخطار تبلیغ</code> با ریپلای علت‌دار است.

برای هدف‌گیری، روی پیام کاربر ریپلای کنید یا شناسه عددی/@username شناخته‌شده را بعد از دستور بنویسید. نمونه: <code>بن @username 30</code>، <code>بن 123456789 30</code>، <code>سکوت @username</code>، <code>اخطار @username تبلیغ</code>.

ربات یوزرنیم‌هایی را می‌شناسد که از پیام‌های متنی/رسانه‌ای گروه، رویداد ورود اعضا، فهرست مدیران تلگرامی یا تعامل قبلی ذخیره شده‌اند. نیازی به /start نیست. برای یوزرنیم کاملاً ناشناخته، Bot API جستجوی عمومی ندارد؛ در این حالت ریپلای یا شناسه عددی لازم است.

<code>راهنما</code> یا <code>دستورات</code> — نمایش راهنما در گروه.
<code>شناسه من</code> — نمایش شناسه عددی و اعلام می‌کند آیا این حساب به‌عنوان مالک سازنده از .env شناسایی شده است.

زمان‌های موقت پس از ری‌استارت نیز از دیتابیس خوانده و در موعد مقرر رفع می‌شوند.`

const ownerFlowHelpText = `<b>📖 راهنمای ورودی عملیات</b>

• شناسه عددی تلگرام یا @username کاربر را وارد کنید.
• کاربر باید عضو همان گروه باشد.
• برای یوزرنیم، ربات باید شناسه کاربر را قبلاً از گروه/رویداد ورود/تعامل با ربات شناخته باشد.
• مدت زمان را فقط به دقیقه و با عدد مثبت وارد کنید؛ مثال: 60 یعنی یک ساعت.
• برای لغو، /cancel را بفرستید؛ برای برگشت یک مرحله دکمه بازگشت را بزنید.`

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
	if command == "راهنما" || command == "دستورات" {
		return h.sendGroupCommandGuide(c)
	}
	role, allowed, err := h.groupActorRole(ctx, repo, registered, sender.ID)
	if err != nil {
		return h.replyGroup(c, msgPermissionCheckFailed)
	}
	if !allowed {
		return h.replyGroup(c, msgNoModerationPermission)
	}
	if command == "فهرست مدیران" {
		members, listErr := repo.ListAdmins(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, msgAdminsListFailed)
		}
		return h.replyGroup(c, formatModerationMembers("🛡️ فهرست مدیران ربات در این گروه", members))
	}
	if command == "فهرست ویژه" {
		members, listErr := repo.ListSpecial(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, msgSpecialListFailed)
		}
		return h.replyGroup(c, formatModerationMembers("⭐ فهرست کاربران ویژه", members))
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
		if isTargetAdmin && (command == "بن" || command == "سیک" || command == "کیک" || command == "اخراج" || command == "رفع بن" || command == "سکوت" || command == "رفع سکوت" || command == "اخطار" || command == "حذف اخطار") {
			return h.replyGroup(c, msgPeerAdminActionDenied)
		}
	}

	switch command {
	case "تنظیم مدیر":
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if err := repo.AddAdmin(ctx, target); err != nil {
			return h.replyGroup(c, msgAddAdminFailed+html.EscapeString(err.Error()))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_admin", target, "مدیر ربات ثبت شد")
		return h.replyGroup(c, messageAdminAdded(memberDisplay(target), target.TelegramID))
	case "حذف مدیر":
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, msgAdminNotFound)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_admin", target, "مدیر ربات حذف شد")
		return h.replyGroup(c, messageAdminRemoved(memberDisplay(target)))
	case "تنظیم ویژه":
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
		detail := "بدون انقضا"
		if expires != nil {
			detail = fmt.Sprintf("تا %s", formatJalaliDateTime(*expires))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_special", target, detail)
		return h.replyGroup(c, messageSpecialAdded(memberDisplay(target), detail))
	case "حذف ویژه":
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, msgSpecialNotFound)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_special", target, "کاربر ویژه حذف شد")
		return h.replyGroup(c, messageSpecialRemoved(memberDisplay(target)))
	case "بن", "سیک", "کیک", "اخراج":
		notice, actionErr := h.applyBan(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, msgBanFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "رفع بن":
		notice, actionErr := h.applyUnban(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, msgUnbanFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "رفع سکوت":
		notice, actionErr := h.applyUnmute(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, msgUnmuteFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "حذف اخطار":
		removed, clearErr := repo.ClearWarnings(ctx, target.TelegramID)
		if clearErr != nil {
			return h.replyGroup(c, msgWarningsClearFailed+html.EscapeString(clearErr.Error()))
		}
		if removed == 0 {
			return h.replyGroup(c, msgNoWarnings)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "clear_warnings", target, fmt.Sprintf("%d warnings removed", removed))
		return h.replyGroup(c, messageWarningsCleared(int64(removed), memberDisplay(target)))
	case "سکوت":
		notice, actionErr := h.applyMute(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, msgMuteFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "اخطار":
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if reason == "" {
			reason = "بدون علت مشخص"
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
		{"فهرست مدیران", "فهرست مدیران"},
		{"فهرست ویژه", "فهرست ویژه"},
		{"رفع اخراج", "رفع بن"},
		{"حذف اخراج", "رفع بن"},
		{"رفع سیک", "رفع بن"},
		{"حذف سیک", "رفع بن"},
		{"رفع کیک", "رفع بن"},
		{"حذف کیک", "رفع بن"},
		{"رفع بن", "رفع بن"},
		{"حذف بن", "رفع بن"},
		{"رفع سکوت", "رفع سکوت"},
		{"حذف سکوت", "رفع سکوت"},
		{"حذف اخطارها", "حذف اخطار"},
		{"حذف اخطار", "حذف اخطار"},
		{"تنظیم مدیر", "تنظیم مدیر"},
		{"حذف مدیر", "حذف مدیر"},
		{"تنظیم ویژه", "تنظیم ویژه"},
		{"حذف ویژه", "حذف ویژه"},
		{"اخطار", "اخطار"},
		{"دستورات", "دستورات"},
		{"راهنما", "راهنما"},
		{"بن", "بن"},
		{"سیک", "سیک"},
		{"کیک", "کیک"},
		{"اخراج", "اخراج"},
		{"سکوت", "سکوت"},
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
	isDurationCommand := command == "تنظیم ویژه" || command == "بن" || command == "سیک" || command == "کیک" || command == "اخراج" || command == "سکوت"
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
		if command == "اخطار" {
			reason = strings.TrimSpace(strings.Join(args, " "))
		}
		return target, minutes, reason, nil
	}

	work := append([]string(nil), args...)
	if len(work) == 0 {
		return target, 0, "", errors.New("برای اجرای دستور، روی پیام کاربر ریپلای کنید یا شناسه عددی/@username را بعد از دستور بنویسید")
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
	if command == "اخطار" {
		// With a reply, every argument is the reason. Without a reply, accept
		// `اخطار <reason> @username` and `اخطار <numeric-id> <reason>`.
		if len(work) == 0 {
			return target, 0, "", errors.New("برای اخطار، روی پیام کاربر ریپلای کنید یا شناسه/@username را همراه علت بنویسید")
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
			return target, 0, "", errors.New("هدف اخطار مشخص نیست؛ از ریپلای یا شناسه عددی/@username استفاده کنید")
		}
		targetToken = work[targetIndex]
		reasonParts := append([]string(nil), work[:targetIndex]...)
		reasonParts = append(reasonParts, work[targetIndex+1:]...)
		reason = strings.TrimSpace(strings.Join(reasonParts, " "))
	} else {
		if len(work) == 0 {
			return target, minutes, "", errors.New("کاربر هدف مشخص نشده است؛ روی پیام او ریپلای کنید یا @username/شناسه عددی را اضافه کنید")
		}
		targetToken = strings.TrimSpace(work[len(work)-1])
	}

	if strings.HasPrefix(targetToken, "@") || validGroupUsername(targetToken) && !isNumericToken(targetToken) {
		username := strings.TrimPrefix(targetToken, "@")
		m, err := repo.FindMemberByUsername(ctx, username)
		if err != nil {
			known, lookupErr := h.owners.FindBotUserByUsername(ctx, username)
			if lookupErr != nil {
				return target, 0, "", errors.New("این یوزرنیم هنوز برای ربات شناخته‌شده نیست؛ کاربر باید یک‌بار ربات را /start کند یا شناسه عددی بدهید")
			}
			m = Member{TelegramID: known.TelegramID, Username: known.Username, Name: strings.TrimSpace(known.FirstName + " " + known.LastName)}
			_ = repo.UpsertMember(ctx, m)
		}
		target = m
	} else {
		id, ok := parsePositiveMinutes(targetToken)
		if !ok {
			return target, 0, "", errors.New("شناسه کاربر معتبر نیست؛ از شناسه عددی یا @username استفاده کنید")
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
			return "", fmt.Errorf("مدت بن خارج از محدوده قابل ذخیره است")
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
			return "", fmt.Errorf("خواندن زمان‌بندی قبلی بن ناموفق بود: %w", err)
		}
		if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
			return "", fmt.Errorf("حذف زمان‌بندی قبلی بن ناموفق بود: %w", err)
		}
	}

	if err := h.bot.Ban(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever()}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf("تلگرام درخواست بن را نپذیرفت: %w", err)
	}

	if minutes > 0 {
		if err := repo.Schedule(ctx, "unban", target.TelegramID, actorID, until); err != nil {
			_ = h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true)
			return "", fmt.Errorf("ذخیره زمان رفع بن ناموفق بود؛ برای جلوگیری از بن دائمی ناخواسته، کاربر از بن خارج شد: %w", err)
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
			return "", fmt.Errorf("مدت سکوت خارج از محدوده قابل ذخیره است")
		}
	}
	if err := h.ensureTargetCanBeModerated(groupID, target.TelegramID); err != nil {
		return "", err
	}

	// Keep the first pre-mute permissions. Repeated mute commands must never
	// replace the original snapshot with the already-restricted permissions.
	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf("خواندن دسترسی‌های قبلی کاربر ناموفق بود: %w", err)
	}
	createdSnapshot := false
	if snapshot == nil {
		member, memberErr := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID})
		if memberErr != nil {
			return "", fmt.Errorf("دریافت دسترسی‌های فعلی کاربر ناموفق بود: %w", memberErr)
		}
		original, captureErr := h.captureOriginalMemberRights(groupID, member)
		if captureErr != nil {
			return "", captureErr
		}
		if err := repo.SaveMutePermissionSnapshot(ctx, target.TelegramID, original); err != nil {
			return "", fmt.Errorf("ذخیره دسترسی‌های قبل از سکوت ناموفق بود: %w", err)
		}
		createdSnapshot = true
		// Re-read the canonical row in case two moderation commands raced.
		snapshot, err = repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
		if err != nil || snapshot == nil {
			if err == nil {
				err = fmt.Errorf("snapshot was not available after saving")
			}
			return "", fmt.Errorf("تأیید ذخیره دسترسی‌های قبلی ناموفق بود: %w", err)
		}
	}

	var previous *ScheduledAction
	if minutes == 0 {
		previous, err = repo.FindSchedule(ctx, "unmute", target.TelegramID)
		if err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf("خواندن زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
		}
		if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf("حذف زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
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
		return "", fmt.Errorf("تلگرام درخواست سکوت را نپذیرفت: %w", err)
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
				return "", fmt.Errorf("ذخیره زمان رفع سکوت ناموفق بود؛ دسترسی‌های قبلی کاربر بازیابی شدند: %w", err)
			}
			return "", fmt.Errorf("ذخیره زمان رفع سکوت ناموفق بود و بازیابی دسترسی‌ها نیز شکست خورد؛ snapshot برای بازیابی نگه داشته شد: save=%v; restore=%w", err, restoreErr)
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
		return "", fmt.Errorf("خواندن زمان‌بندی رفع بن ناموفق بود: %w", err)
	}
	if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
		return "", fmt.Errorf("لغو زمان‌بندی قبلی بن ناموفق بود: %w", err)
	}
	if err := h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf("تلگرام درخواست رفع بن را نپذیرفت: %w", err)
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
		return "", errors.New("برای رفع محدودیت مدیر تلگرامی، باید دسترسی مدیریتی او از طریق تلگرام تغییر کند")
	}

	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf("خواندن دسترسی‌های ذخیره‌شده برای رفع سکوت ناموفق بود: %w", err)
	}
	var restoreRights tele.Rights
	if snapshot != nil {
		restoreRights = rightsFromMuteSnapshot(*snapshot)
	} else {
		// Compatibility path for users muted by older Wolf Security releases:
		// no original snapshot exists, so restore the current group defaults.
		restoreRights, err = h.defaultMemberRights(groupID)
		if err != nil {
			return "", fmt.Errorf("دسترسی‌های پیش‌فرض گروه برای بازیابی قابل دریافت نیست: %w", err)
		}
	}

	previous, err := repo.FindSchedule(ctx, "unmute", target.TelegramID)
	if err != nil {
		return "", fmt.Errorf("خواندن زمان‌بندی قبلی رفع سکوت ناموفق بود: %w", err)
	}
	if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
		return "", fmt.Errorf("لغو زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
	}
	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, Rights: restoreRights}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf("تلگرام درخواست بازیابی کامل دسترسی‌های قبلی را نپذیرفت: %w", err)
	}
	if err := repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID); err != nil {
		return "", fmt.Errorf("دسترسی‌ها بازیابی شدند، اما پاک‌کردن snapshot ناموفق بود: %w", err)
	}
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "unmute", TargetID: target.TelegramID, Username: target.Username, Details: "restored saved pre-mute permissions"})
	return messageUserUnmuted(memberDisplay(target)), nil
}

func (h *Handler) ensureTargetCanBeModerated(groupID, targetID int64) error {
	if targetID <= 0 {
		return errors.New("شناسه کاربر معتبر نیست")
	}
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: targetID})
	if err != nil {
		return errors.New(msgTargetMembershipUnknown)
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return errors.New(msgTargetNotInGroup)
	}
	if member.Role == tele.Creator || member.Role == tele.Administrator {
		return errors.New("امکان بن یا سکوت مالک و مدیر تلگرامی گروه وجود ندارد؛ ابتدا سطح مدیر تلگرامی را تغییر دهید")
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
		b.WriteString("\n\nفهرست خالی است.")
		return b.String()
	}
	for i, m := range members {
		fmt.Fprintf(&b, "\n\n%d. %s\n🆔 <code>%d</code>", i+1, html.EscapeString(memberDisplay(m)), m.TelegramID)
		if m.Username != "" {
			fmt.Fprintf(&b, "\n🔗 @%s", html.EscapeString(m.Username))
		}
		if m.ExpiresAtUnix != nil {
			fmt.Fprintf(&b, "\n⏳ انقضا: <code>%s</code>", formatJalaliDateTime(*m.ExpiresAtUnix))
		} else if strings.Contains(title, "ویژه") {
			b.WriteString("\n♾ اعتبار: نامحدود")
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
	return fmt.Sprintf("کاربر %d", m.TelegramID)
}

// ==================== messages.go ====================
const (
	msgTargetNotInGroup        = "⛔ کاربر در گروه حضور ندارد؛ ابتدا باید عضو گروه شود تا امکان اجرای این دستور فراهم شود."
	msgTargetMembershipUnknown = "⚠️ وضعیت عضویت کاربر در گروه قابل بررسی نیست. لطفاً دسترسی‌های ربات را بررسی کنید."
	msgBanFailed               = "❌ اجرای مسدودسازی ناموفق بود: "
	msgUnbanFailed             = "❌ رفع مسدودسازی ناموفق بود: "
	msgMuteFailed              = "❌ اعمال محدودیت سکوت ناموفق بود: "
	msgUnmuteFailed            = "❌ رفع محدودیت سکوت ناموفق بود: "

	msgGroupLookupFailed      = "❌ بررسی اطلاعات گروه ناموفق بود: "
	msgGroupProvisionFailed   = "❌ آماده‌سازی پایگاه داده گروه ناموفق بود: "
	msgGroupDatabaseFailed    = "❌ اتصال به پایگاه داده اختصاصی گروه ناموفق بود: "
	msgPermissionCheckFailed  = "⚠️ بررسی مجوز اجرای دستور ناموفق بود."
	msgNoModerationPermission = "⛔ شما مجوز اجرای دستورات مدیریتی Wolf Security را ندارید."
	msgAdminsListFailed       = "❌ دریافت فهرست مدیران ناموفق بود."
	msgSpecialListFailed      = "❌ دریافت فهرست کاربران ویژه ناموفق بود."
	msgProtectedAccount       = "⛔ این حساب محافظت‌شده است و این عملیات روی آن اجرا نمی‌شود."
	msgTargetRoleCheckFailed  = "⚠️ بررسی سطح دسترسی کاربر هدف ناموفق بود."
	msgPeerAdminActionDenied  = "⛔ مدیران هم‌سطح نمی‌توانند یکدیگر را بن، سکوت یا اخطار کنند."
	msgAddAdminFailed         = "❌ ثبت مدیر ناموفق بود: "
	msgAdminNotFound          = "❌ این کاربر در فهرست مدیران ربات وجود ندارد."
	msgSpecialAddFailed       = "❌ ثبت کاربر ویژه ناموفق بود."
	msgSpecialDurationInvalid = "❌ مدت اعتبار واردشده بیش از محدوده قابل ذخیره است."
	msgSpecialNotFound        = "❌ این کاربر در فهرست ویژه وجود ندارد."
	msgWarningsClearFailed    = "❌ حذف اخطارها ناموفق بود: "
	msgNoWarnings             = "ℹ️ برای این کاربر اخطاری ثبت نشده است."
	msgWarningAddFailed       = "❌ ثبت اخطار ناموفق بود."
)

func messageUserBanned(target string) string {
	return fmt.Sprintf("🚫 کاربر «%s» با موفقیت از گروه مسدود شد.", html.EscapeString(target))
}

func messageUserUnbanned(target string) string {
	return fmt.Sprintf("✅ کاربر «%s» با موفقیت رفع مسدودی شد.", html.EscapeString(target))
}

func messageUserMuted(target string) string {
	return fmt.Sprintf("🔇 محدودیت ارسال پیام برای کاربر «%s» با موفقیت اعمال شد.", html.EscapeString(target))
}

func messageUserUnmuted(target string) string {
	return fmt.Sprintf("✅ محدودیت سکوت کاربر «%s» با موفقیت لغو شد و دسترسی‌های پیشین او بازیابی شدند.", html.EscapeString(target))
}

func messageTemporaryBan(target string, minutes int64, until string) string {
	return fmt.Sprintf("🚫 کاربر «%s» به مدت %s دقیقه از گروه مسدود شد.\n⏰ زمان رفع خودکار مسدودی: <code>%s</code>", html.EscapeString(target), persianDigits(fmt.Sprintf("%d", minutes)), until)
}

func messageTemporaryMute(target string, minutes int64, until string) string {
	return fmt.Sprintf("🔇 محدودیت ارسال پیام برای کاربر «%s» به مدت %s دقیقه اعمال شد.\n⏰ زمان رفع خودکار سکوت: <code>%s</code>", html.EscapeString(target), persianDigits(fmt.Sprintf("%d", minutes)), until)
}

func messageAdminAdded(target string, userID int64) string {
	return fmt.Sprintf("✅ کاربر «%s» با شناسه <code>%s</code> به مدیران ربات این گروه افزوده شد.", html.EscapeString(target), persianDigits(fmt.Sprintf("%d", userID)))
}

func messageAdminRemoved(target string) string {
	return fmt.Sprintf("✅ دسترسی مدیریتی ربات برای کاربر «%s» با موفقیت لغو شد.", html.EscapeString(target))
}

func messageSpecialAdded(target, detail string) string {
	return fmt.Sprintf("⭐ کاربر «%s» به فهرست کاربران ویژه افزوده شد.\n⏳ اعتبار: %s", html.EscapeString(target), html.EscapeString(detail))
}

func messageSpecialRemoved(target string) string {
	return fmt.Sprintf("✅ وضعیت ویژه کاربر «%s» با موفقیت لغو شد.", html.EscapeString(target))
}

func messageWarningsCleared(count int64, target string) string {
	return fmt.Sprintf("✅ تعداد %s اخطار از سوابق کاربر «%s» حذف شد.", persianDigits(fmt.Sprintf("%d", count)), html.EscapeString(target))
}

func messageWarningAdded(target, reason string, count int64) string {
	return fmt.Sprintf("⚠️ برای کاربر «%s» یک اخطار ثبت شد.\n📝 علت: %s\n🔢 تعداد اخطارهای ثبت‌شده: %s", html.EscapeString(target), html.EscapeString(reason), persianDigits(fmt.Sprintf("%d", count)))
}

// ==================== keyboards.go ====================
const (
	CreatorGroups    = "👥 مدیریت گروه‌ها"
	CreatorMandatory = "📢 مدیریت کانال و گروه اجباری"
	CreatorStats     = "📊 گزارش و آمار"
	CreatorBroadcast = "📣 پیام همگانی"
	CreatorSecurity  = "🛡️ مدیریت امنیت و دسترسی"
	CreatorServer    = "🖥️ مدیریت سرور"
	CreatorAudit     = "📜 گزارش رخدادها"
	CreatorBackup    = "💾 پشتیبان‌گیری و بازیابی"
	CreatorSettings  = "⚙️ تنظیمات عمومی ربات"

	CreatorBackToPanel     = "🔙 بازگشت به پنل سازنده"
	CreatorBackStep        = "🔙 بازگشت به مرحله قبل"
	CreatorBroadcastSend   = "✅ ارسال همگانی"
	CreatorBroadcastCancel = "❌ لغو ارسال"
	CreatorMaintenanceOn   = "🟢 فعال‌سازی تعمیرات"
	CreatorMaintenanceOff  = "🔴 غیرفعال‌سازی تعمیرات"
	CreatorBackupNow       = "📦 ساخت و ارسال پشتیبان"
	CreatorRestoreFile     = "♻️ دریافت فایل بازیابی"

	CreatorAddOwner     = "➕ ثبت مالک جدید"
	CreatorListOwners   = "📋 فهرست مالکان"
	CreatorSearchOwner  = "🔍 جستجوی مالک"
	CreatorEnableOwner  = "✅ فعال‌سازی مالک"
	CreatorDisableOwner = "⛔ غیرفعال‌سازی مالک"
	CreatorDeleteOwner  = "🗑 حذف مالک"

	MandatoryAddChannel = "📣 افزودن کانال"
	MandatoryAddGroup   = "👥 افزودن گروه"
	MandatoryEdit       = "✏️ تغییر مقصد عضویت"
	MandatoryDelete     = "🗑 حذف مقصد"
	MandatoryCheck      = "🔎 بررسی عضویت"
	MandatoryStatus     = "🔔 وضعیت جوین اجباری"

	MandatoryJoinConfirm = "✅ تایید عضویت"

	OwnerGroup   = "⚙️ مدیریت گروه"
	OwnerAdmins  = "🛡️ مدیریت مدیران"
	OwnerSpecial = "⭐ مدیریت ویژه"
	OwnerMembers = "👥 مدیریت اعضا"

	OwnerBackToPanel = "🔙 بازگشت به پنل مالک گروه"
	OwnerBackStep    = "🔙 بازگشت به مرحله قبل"

	OwnerAdminAdd      = "➕ تنظیم مدیر"
	OwnerAdminList     = "📋 فهرست مدیران"
	OwnerAdminRemove   = "🗑 حذف مدیر"
	OwnerSpecialAdd    = "➕ تنظیم ویژه"
	OwnerSpecialTimed  = "⏳ تنظیم ویژه زمان‌دار"
	OwnerSpecialList   = "📋 فهرست ویژه"
	OwnerSpecialRemove = "🗑 حذف ویژه"
	OwnerBan           = "🚫 بن دائمی"
	OwnerBanTimed      = "⏱ بن موقت"
	OwnerMute          = "🔇 سکوت دائمی"
	OwnerMuteTimed     = "⏱ سکوت موقت"
	OwnerWarn          = "⚠️ اخطار"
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
	m.Reply(m.Row(styled(m, "تأیید بازیابی", tele.ButtonStyleDanger), styled(m, "لغو بازیابی", tele.ButtonStylePrimary)))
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
	CreatorHelp          = "📖 راهنمای پنل سازنده"
	CreatorGroupsHelp    = "📖 راهنمای مدیریت گروه‌ها"
	CreatorMandatoryHelp = "📖 راهنمای عضویت اجباری"
	CreatorFlowHelp      = "📖 راهنمای مراحل سازنده"

	OwnerHelp        = "📖 راهنمای پنل مالک گروه"
	OwnerGroupHelp   = "📖 راهنمای مدیریت گروه"
	OwnerAdminHelp   = "📖 راهنمای مدیریت مدیران"
	OwnerSpecialHelp = "📖 راهنمای مدیریت کاربران ویژه"
	OwnerMembersHelp = "📖 راهنمای مدیریت اعضا"
	OwnerFlowHelp    = "📖 راهنمای مراحل مالک گروه"
)
