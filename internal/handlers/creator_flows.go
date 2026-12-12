package handlers

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/keyboards"
	"github.com/JavadWolf-af/Wolf_Security/internal/owner"
	tele "gopkg.in/telebot.v4"
)

type creatorFlowStep string

const (
	flowOwnerAddTelegramID creatorFlowStep = "owner_add_telegram_id"
	flowOwnerAddGroupID    creatorFlowStep = "owner_add_group_id"
	flowOwnerSearch        creatorFlowStep = "owner_search"
	flowOwnerSetActive     creatorFlowStep = "owner_set_active"
	flowOwnerDelete        creatorFlowStep = "owner_delete"
	flowOwnerDeleteConfirm creatorFlowStep = "owner_delete_confirm"

	flowMandatoryChatID creatorFlowStep = "mandatory_chat_id"
	flowMandatoryInvite creatorFlowStep = "mandatory_invite"
	flowMandatoryDelete creatorFlowStep = "mandatory_delete"
	flowMandatoryCheck  creatorFlowStep = "mandatory_check"
	flowMandatoryToggle creatorFlowStep = "mandatory_toggle"
)

type creatorFlow struct {
	Step   creatorFlowStep
	Values map[string]string
}

func (h *Handler) setCreatorFlow(userID int64, step creatorFlowStep, values map[string]string) {
	h.flowMu.Lock()
	defer h.flowMu.Unlock()
	copyValues := make(map[string]string, len(values))
	for key, value := range values {
		copyValues[key] = value
	}
	h.flows[userID] = creatorFlow{Step: step, Values: copyValues}
}

func (h *Handler) creatorFlowFor(userID int64) (creatorFlow, bool) {
	h.flowMu.Lock()
	defer h.flowMu.Unlock()
	flow, ok := h.flows[userID]
	if !ok {
		return creatorFlow{}, false
	}
	copyValues := make(map[string]string, len(flow.Values))
	for key, value := range flow.Values {
		copyValues[key] = value
	}
	flow.Values = copyValues
	return flow, true
}

func (h *Handler) clearCreatorFlow(userID int64) {
	h.flowMu.Lock()
	delete(h.flows, userID)
	h.flowMu.Unlock()
}

func (h *Handler) handleCreatorButton(c tele.Context, text string) (bool, error) {
	switch text {
	case keyboards.CreatorGroups:
		h.clearCreatorFlow(c.Sender().ID)
		return true, c.Send("<b>👥 مدیریت گروه‌ها</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})
	case keyboards.CreatorMandatory:
		h.clearCreatorFlow(c.Sender().ID)
		return true, c.Send("<b>📢 مدیریت کانال و گروه اجباری</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})
	case keyboards.CreatorAddOwner:
		h.setCreatorFlow(c.Sender().ID, flowOwnerAddTelegramID, nil)
		return true, c.Send("🆔 شناسه عددی تلگرام مالک جدید را ارسال کنید.\n\nبرای لغو، /cancel را بفرستید.")
	case keyboards.CreatorListOwners:
		h.clearCreatorFlow(c.Sender().ID)
		return true, h.sendOwnerList(c)
	case keyboards.CreatorSearchOwner:
		h.setCreatorFlow(c.Sender().ID, flowOwnerSearch, nil)
		return true, c.Send("🔍 شناسه عددی، نام کاربری یا نام گروه را برای جستجو ارسال کنید.\n\nبرای لغو، /cancel را بفرستید.")
	case keyboards.CreatorEnableOwner:
		h.setCreatorFlow(c.Sender().ID, flowOwnerSetActive, map[string]string{"active": "true"})
		return true, c.Send("🆔 شناسه عددی مالک موردنظر برای فعال‌سازی را ارسال کنید.")
	case keyboards.CreatorDisableOwner:
		h.setCreatorFlow(c.Sender().ID, flowOwnerSetActive, map[string]string{"active": "false"})
		return true, c.Send("🆔 شناسه عددی مالک موردنظر برای غیرفعال‌سازی را ارسال کنید.")
	case keyboards.CreatorDeleteOwner:
		h.setCreatorFlow(c.Sender().ID, flowOwnerDelete, nil)
		return true, c.Send("🗑 شناسه عددی مالک موردنظر برای حذف را ارسال کنید.\n\nحذف مالک قابل بازگشت نیست و فقط رکورد دسترسی او را حذف می‌کند.")
	case keyboards.MandatoryAddChannel:
		h.setCreatorFlow(c.Sender().ID, flowMandatoryChatID, map[string]string{"action": "add", "kind": "channel"})
		return true, c.Send("📣 شناسه عددی یا @username کانال را ارسال کنید.\n\nربات باید در کانال ادمین باشد تا عضویت کاربران را بررسی کند.")
	case keyboards.MandatoryAddGroup:
		h.setCreatorFlow(c.Sender().ID, flowMandatoryChatID, map[string]string{"action": "add", "kind": "group"})
		return true, c.Send("👥 شناسه عددی یا @username گروه را ارسال کنید.\n\nربات باید در گروه ادمین باشد تا عضویت کاربران را بررسی کند.")
	case keyboards.MandatoryEdit:
		h.setCreatorFlow(c.Sender().ID, flowMandatoryChatID, map[string]string{"action": "select_old"})
		return true, c.Send("🆔 شناسه عددی مقصد فعلی را ارسال کنید؛ سپس مقصد جدید را معرفی می‌کنید.")
	case keyboards.MandatoryDelete:
		h.setCreatorFlow(c.Sender().ID, flowMandatoryDelete, nil)
		return true, c.Send("🗑 شناسه عددی کانال یا گروهی را که باید از جوین اجباری حذف شود ارسال کنید.")
	case keyboards.MandatoryCheck:
		h.setCreatorFlow(c.Sender().ID, flowMandatoryCheck, nil)
		return true, c.Send("🆔 شناسه عددی کاربری را که می‌خواهید عضویتش بررسی شود ارسال کنید.")
	case keyboards.MandatoryStatus:
		h.clearCreatorFlow(c.Sender().ID)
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
		return c.Send("❌ دریافت فهرست مالکان ناموفق بود.")
	}
	return c.Send(formatOwners(owners, "📋 <b>فهرست مالکان گروه</b>"), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})
}

func formatOwners(owners []owner.Owner, title string) string {
	var b strings.Builder
	b.WriteString(title)
	if len(owners) == 0 {
		b.WriteString("\n\nموردی ثبت نشده است.")
		return b.String()
	}
	for i, item := range owners {
		name := strings.TrimSpace(item.FirstName + " " + item.LastName)
		if name == "" {
			name = "بدون نام"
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
		fmt.Fprintf(&b, "\n\n<b>%d. %s</b> — %s\n🆔 مالک: <code>%d</code>\n🔗 کاربری: <code>%s</code>\n🏷 گروه: <b>%s</b>\n🆔 گروه: <code>%d</code>", i+1, html.EscapeString(name), state, item.TelegramID, html.EscapeString(shortenText(username, 40)), html.EscapeString(shortenText(item.GroupTitle, 56)), item.GroupChatID)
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

func (h *Handler) showMandatoryStatus(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	chats, err := h.owners.AllMandatoryChats(ctx)
	if err != nil {
		h.log.Error("list mandatory chats", "error", err)
		return c.Send("❌ دریافت وضعیت جوین اجباری ناموفق بود.")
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
		return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})
	}
	b.WriteString("\n\nبرای تغییر وضعیت همه مقصدها، «فعال» یا «غیرفعال» را ارسال کنید. برای لغو /cancel را بفرستید.")
	h.setCreatorFlow(c.Sender().ID, flowMandatoryToggle, nil)
	return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleCreatorFlow(c tele.Context, flow creatorFlow, input string) error {
	input = strings.TrimSpace(input)
	if input == "/cancel" || input == "لغو" || input == "انصراف" {
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send("عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	switch flow.Step {
	case flowOwnerAddTelegramID:
		id, err := strconv.ParseInt(input, 10, 64)
		if err != nil || id <= 0 {
			return c.Send("❌ شناسه باید یک عدد صحیح و مثبت باشد. دوباره ارسال کنید.")
		}
		if id == h.cfg.SuperOwnerID {
			return c.Send("این شناسه متعلق به مالک سازنده است و نمی‌تواند به‌عنوان مالک گروه ثبت شود.")
		}
		h.setCreatorFlow(c.Sender().ID, flowOwnerAddGroupID, map[string]string{"telegram_id": strconv.FormatInt(id, 10)})
		return c.Send("🆔 حالا شناسه عددی گروه یا سوپرگروه را ارسال کنید.\n\nربات باید از قبل در آن گروه ادمین و دارای مجوز حذف پیام و مسدودسازی اعضا باشد.")

	case flowOwnerAddGroupID:
		groupID, err := strconv.ParseInt(input, 10, 64)
		if err != nil || groupID >= 0 {
			return c.Send("❌ شناسه گروه باید عددی و معمولاً با ‎-100‎ شروع شود. دوباره ارسال کنید.")
		}
		chat, err := h.bot.ChatByID(groupID)
		if err != nil || chat == nil {
			return c.Send("❌ گروه از تلگرام دریافت نشد. شناسه را بررسی کنید و مطمئن شوید ربات به گروه دسترسی دارد.")
		}
		if chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
			return c.Send("❌ شناسه واردشده متعلق به گروه یا سوپرگروه نیست.")
		}
		if err := h.verifyGroupBotRights(groupID); err != nil {
			return c.Send("⛔ ثبت گروه انجام نشد. ابتدا ربات را با مجوز حذف پیام و مسدودسازی اعضا ادمین کنید و دوباره تلاش کنید.")
		}
		if err := h.groups.Provision(ctx, groupID); err != nil {
			h.log.Error("provision group while registering owner", "group_id", groupID, "error", err)
			return c.Send("❌ ایجاد دیتابیس اختصاصی گروه ناموفق بود. اتصال و مجوزهای MySQL را بررسی کنید.")
		}
		telegramID, _ := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
		if err := h.owners.AddOwner(ctx, owner.Owner{TelegramID: telegramID, GroupChatID: groupID, GroupTitle: chat.Title}); err != nil {
			if err == owner.ErrOwnerAlreadyExists {
				return c.Send("⚠️ این مالک یا گروه قبلاً ثبت شده است. شناسه دیگری وارد کنید یا ابتدا رکورد قبلی را بررسی کنید.")
			}
			h.log.Error("register group owner", "telegram_id", telegramID, "group_id", groupID, "error", err)
			return c.Send("❌ ثبت مالک در دیتابیس ناموفق بود.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(fmt.Sprintf("✅ مالک گروه با موفقیت ثبت شد.\n\n👤 شناسه مالک: <code>%d</code>\n🏷 نام گروه: <b>%s</b>\n🆔 شناسه گروه: <code>%d</code>\n\nدیتابیس و پوشه اختصاصی گروه ساخته شد.", telegramID, html.EscapeString(chat.Title), groupID), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

	case flowOwnerSearch:
		owners, err := h.owners.SearchOwners(ctx, input, 10)
		if err != nil {
			h.log.Error("search group owners", "query", input, "error", err)
			return c.Send("❌ جستجو با خطا مواجه شد.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(formatOwners(owners, "🔍 <b>نتیجه جستجوی مالکان</b>"), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

	case flowOwnerSetActive:
		id, err := strconv.ParseInt(input, 10, 64)
		if err != nil || id <= 0 {
			return c.Send("❌ شناسه مالک باید عددی و مثبت باشد. دوباره ارسال کنید.")
		}
		active := flow.Values["active"] == "true"
		if err := h.owners.SetOwnerActive(ctx, id, active); err != nil {
			return c.Send("❌ مالک پیدا نشد یا تغییر وضعیت انجام نشد.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		state := "غیرفعال شد"
		if active {
			state = "فعال شد"
		}
		return c.Send(fmt.Sprintf("✅ دسترسی مالک با شناسه <code>%d</code> %s.", id, state), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

	case flowOwnerDelete:
		id, err := strconv.ParseInt(input, 10, 64)
		if err != nil || id <= 0 {
			return c.Send("❌ شناسه مالک باید عددی و مثبت باشد. دوباره ارسال کنید.")
		}
		h.setCreatorFlow(c.Sender().ID, flowOwnerDeleteConfirm, map[string]string{"telegram_id": strconv.FormatInt(id, 10)})
		return c.Send(fmt.Sprintf("⚠️ آیا از حذف رکورد مالک <code>%d</code> مطمئن هستید؟\nبرای تأیید فقط کلمه «حذف» را ارسال کنید. برای لغو /cancel را بفرستید.", id), &tele.SendOptions{ParseMode: tele.ModeHTML})

	case flowOwnerDeleteConfirm:
		if input != "حذف" {
			h.clearCreatorFlow(c.Sender().ID)
			return c.Send("حذف لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorGroupsMenu()})
		}
		id, _ := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
		if err := h.owners.DeleteOwner(ctx, id); err != nil {
			return c.Send("❌ مالک پیدا نشد یا حذف انجام نشد.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(fmt.Sprintf("✅ رکورد مالک <code>%d</code> حذف شد. دیتابیس گروه برای جلوگیری از حذف ناخواسته اطلاعات، باقی می‌ماند.", id), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

	case flowMandatoryChatID:
		if flow.Values["action"] == "select_old" {
			oldID, err := strconv.ParseInt(input, 10, 64)
			if err != nil {
				return c.Send("❌ شناسه مقصد باید عددی باشد. دوباره ارسال کنید.")
			}
			oldChat, err := h.owners.FindMandatoryChat(ctx, oldID)
			if err != nil {
				return c.Send("❌ مقصد فعلی در فهرست جوین اجباری پیدا نشد.")
			}
			h.setCreatorFlow(c.Sender().ID, flowMandatoryChatID, map[string]string{"action": "update", "old_id": strconv.FormatInt(oldID, 10), "old_type": oldChat.Type})
			return c.Send("🔗 شناسه عددی یا @username مقصد جدید را ارسال کنید.")
		}
		return h.resolveAndSaveMandatoryChat(c, flow, input)

	case flowMandatoryInvite:
		invite := input
		if !strings.HasPrefix(invite, "https://t.me/") {
			return c.Send("❌ لینک دعوت معتبر با قالب https://t.me/ ارسال کنید.")
		}
		flow.Values["invite_url"] = invite
		return h.persistMandatoryChat(c, flow)

	case flowMandatoryDelete:
		id, err := strconv.ParseInt(input, 10, 64)
		if err != nil {
			return c.Send("❌ شناسه مقصد باید عددی باشد.")
		}
		if err := h.owners.DeleteMandatoryChat(ctx, id); err != nil {
			return c.Send("❌ مقصد پیدا نشد یا حذف آن ناموفق بود.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send("✅ مقصد از فهرست جوین اجباری حذف شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorMandatoryMenu()})

	case flowMandatoryCheck:
		userID, err := strconv.ParseInt(input, 10, 64)
		if err != nil || userID <= 0 {
			return c.Send("❌ شناسه کاربر باید عددی و مثبت باشد.")
		}
		chats, err := h.owners.MandatoryChats(ctx)
		if err != nil {
			return c.Send("❌ دریافت مقصدهای فعال ناموفق بود.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		if len(chats) == 0 {
			return c.Send("هیچ مقصد فعالی برای جوین اجباری ثبت نشده است.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorMandatoryMenu()})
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
		return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})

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
		h.clearCreatorFlow(c.Sender().ID)
		state := "غیرفعال شد"
		if active {
			state = "فعال شد"
		}
		return c.Send("✅ جوین اجباری برای تمام مقصدهای ثبت‌شده "+state+".", &tele.SendOptions{ReplyMarkup: keyboards.CreatorMandatoryMenu()})
	}
	return nil
}

func (h *Handler) resolveAndSaveMandatoryChat(c tele.Context, flow creatorFlow, input string) error {
	var chat *tele.Chat
	var err error
	if strings.HasPrefix(input, "@") {
		chat, err = h.bot.ChatByUsername(input)
	} else {
		id, parseErr := strconv.ParseInt(input, 10, 64)
		if parseErr != nil {
			return c.Send("❌ شناسه عددی یا @username معتبر ارسال کنید.")
		}
		chat, err = h.bot.ChatByID(id)
	}
	if err != nil || chat == nil {
		return c.Send("❌ کانال یا گروه از تلگرام دریافت نشد. شناسه یا نام کاربری را بررسی کنید و مطمئن شوید ربات به آن دسترسی دارد.")
	}
	if chat.Type != tele.ChatChannel && chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
		return c.Send("❌ مقصد باید کانال، گروه یا سوپرگروه باشد.")
	}
	kind := flow.Values["kind"]
	if kind == "channel" && chat.Type != tele.ChatChannel {
		return c.Send("❌ این شناسه متعلق به کانال نیست. یک کانال وارد کنید.")
	}
	if kind == "group" && chat.Type != tele.ChatGroup && chat.Type != tele.ChatSuperGroup {
		return c.Send("❌ این شناسه متعلق به گروه یا سوپرگروه نیست. یک گروه وارد کنید.")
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
		return c.Send("🔗 لینک دعوت این مقصد خصوصی است یا از تلگرام دریافت نشد. لینک دعوت معتبر را ارسال کنید.")
	}
	return h.persistMandatoryChat(c, creatorFlow{Step: flowMandatoryInvite, Values: values})
}

func (h *Handler) persistMandatoryChat(c tele.Context, flow creatorFlow) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	chatID, _ := strconv.ParseInt(flow.Values["chat_id"], 10, 64)
	chat := owner.MandatoryChat{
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
	h.clearCreatorFlow(c.Sender().ID)
	actionText := "به فهرست جوین اجباری اضافه شد"
	if flow.Values["action"] == "update" {
		actionText = "با مقصد جدید جایگزین شد"
	}
	return c.Send(fmt.Sprintf("✅ مقصد %s.\n\n🏷 عنوان: <b>%s</b>\n🆔 شناسه: <code>%d</code>\nنوع: %s", actionText, html.EscapeString(chat.Title), chatID, html.EscapeString(chat.Type)), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})
}
