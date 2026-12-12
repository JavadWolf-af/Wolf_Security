package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"log/slog"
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
	cfg    config.Config
	bot    *tele.Bot
	owners *owner.Repository
	groups *groupstore.Store
	log    *slog.Logger
	flowMu sync.Mutex
	flows  map[int64]creatorFlow
}

func Register(b *tele.Bot, cfg config.Config, owners *owner.Repository, groups *groupstore.Store, logger *slog.Logger) {
	h := &Handler{cfg: cfg, bot: b, owners: owners, groups: groups, log: logger, flows: make(map[int64]creatorFlow)}
	b.Handle("/start", h.start)
	b.Handle("/wolf_register", h.registerPrivateGroupFromGroup)
	b.Handle(tele.OnText, h.panelButton)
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

	// The creator is identified only by the numeric ID stored in .env.
	if user.ID == h.cfg.SuperOwnerID {
		return c.Send(h.creatorDashboard(user), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorPanel()})
	}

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
	unjoined, err := h.verifyMandatoryMembership(user.ID)
	if err != nil {
		h.log.Error("verify mandatory membership", "user_id", user.ID, "error", err)
		return c.Send("⚠️ در حال حاضر بررسی عضویت در مقصد پشتیبانی امکان‌پذیر نیست. چند لحظه بعد دوباره /start را بزنید.")
	}
	if len(unjoined) > 0 {
		var message strings.Builder
		message.WriteString("🔒 برای استفاده از پنل Wolf Security ابتدا در مقصدهای زیر عضو شوید:\n\n")
		for _, chat := range unjoined {
			title := chat.Title
			if title == "" {
				title = "کانال یا گروه پشتیبانی"
			}
			link := chat.InviteURL
			if link == "" && chat.Username != "" {
				link = "https://t.me/" + strings.TrimPrefix(chat.Username, "@")
			}
			if link != "" {
				message.WriteString("• <a href=\"" + html.EscapeString(link) + "\">" + html.EscapeString(title) + "</a>\n")
			} else {
				message.WriteString("• " + html.EscapeString(title) + "\n")
			}
		}
		message.WriteString("\nپس از عضویت، دوباره /start را ارسال کنید.")
		return c.Send(message.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.verifyGroupBotRights(o.GroupChatID); err != nil {
		h.log.Warn("group bot permissions not ready", "group_id", o.GroupChatID, "error", err)
		return c.Send("⚠️ ربات در گروه ثبت‌شده ادمین نیست یا مجوزهای لازم را ندارد.\n\nمالک گروه باید ربات را با دسترسی حذف پیام و مسدودسازی اعضا ادمین کند. سپس دوباره /start را ارسال کنید.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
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
		defer db.Close()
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
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil {
		return nil
	}
	userID := c.Sender().ID
	text := strings.TrimSpace(c.Text())

	// Creator operations are available only to the numeric super-owner ID.
	if userID == h.cfg.SuperOwnerID {
		if text == keyboards.CreatorBackStep {
			return h.handleCreatorBack(c)
		}
		if text == "/cancel" || text == "لغو" || text == "انصراف" {
			flow, ok := h.creatorFlowFor(userID)
			if !ok {
				return c.Send("عملیات فعالی وجود ندارد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
			}
			return h.showCreatorMenu(c, flow.Menu)
		}
		if handled, err := h.handleCreatorButton(c, text); handled {
			return err
		}
		if flow, ok := h.creatorFlowFor(userID); ok {
			return h.handleCreatorFlow(c, flow, text)
		}
	}

	if handled, err := h.handleGroupOwnerButton(c, text); handled {
		return err
	}
	return nil
}

func (h *Handler) handleGroupOwnerButton(c tele.Context, text string) (bool, error) {
	switch text {
	case keyboards.OwnerGroup, keyboards.OwnerAdmins, keyboards.OwnerSpecial, keyboards.OwnerMembers, keyboards.OwnerBackToPanel:
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		o, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
		if err != nil || !o.Active {
			return true, c.Send("⛔ این پنل فقط برای مالک گروه فعال است.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
		}

		switch text {
		case keyboards.OwnerBackToPanel:
			return true, c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerPanel()})
		case keyboards.OwnerGroup:
			message := "<b>⚙️ مدیریت گروه</b>\n\n" + h.groupDashboard(ctx, o)
			return true, c.Send(message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerSectionBack()})
		case keyboards.OwnerAdmins:
			return true, c.Send("<b>🛡️ مدیریت مدیران</b>\n\nاین بخش برای مدیریت فهرست مدیران اختصاصی گروه در نظر گرفته شده است. عملیات افزودن، مشاهده و حذف مدیران در مرحله بعد طبق جزئیات مورد تأیید شما پیاده‌سازی می‌شود.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerSectionBack()})
		case keyboards.OwnerSpecial:
			return true, c.Send("<b>⭐ مدیریت کاربران ویژه</b>\n\nاین بخش برای مدیریت فهرست کاربران ویژه گروه در نظر گرفته شده است. عملیات افزودن، مشاهده و حذف کاربران ویژه در مرحله بعد طبق جزئیات مورد تأیید شما پیاده‌سازی می‌شود.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerSectionBack()})
		case keyboards.OwnerMembers:
			return true, c.Send("<b>👥 مدیریت اعضا</b>\n\nاین بخش برای مدیریت اعضای گروه در نظر گرفته شده است. ابزارهای مدیریتی اعضا در مرحله بعد طبق جزئیات مورد تأیید شما پیاده‌سازی می‌شود.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerSectionBack()})
		}
	}
	return false, nil
}
