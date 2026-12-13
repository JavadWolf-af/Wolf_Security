package handlers

import (
	"context"
	"database/sql"
	"errors"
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
		return c.Send("<b>👥 مدیریت گروه‌ها</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})
	case creatorMenuMandatory:
		return c.Send("<b>📢 مدیریت کانال و گروه اجباری</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})
	default:
		return c.Send(h.creatorDashboard(c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorPanel()})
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
	return c.Send(prompt, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFlowKeyboard()})
}

func (h *Handler) handleCreatorButton(c tele.Context, text string) (bool, error) {
	userID := c.Sender().ID
	switch text {
	case keyboards.CreatorGroups:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send("<b>👥 مدیریت گروه‌ها</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})
	case keyboards.CreatorMandatory:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send("<b>📢 مدیریت کانال و گروه اجباری</b>\n\nعملیات موردنظر را انتخاب کنید:", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})
	case keyboards.CreatorHelp:
		return true, c.Send(creatorPanelHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorPanel()})
	case keyboards.CreatorGroupsHelp:
		return true, c.Send(creatorGroupsHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})
	case keyboards.CreatorMandatoryHelp:
		return true, c.Send(creatorMandatoryHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})
	case keyboards.CreatorFlowHelp:
		return true, c.Send(creatorFlowHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFlowKeyboard()})
	case keyboards.CreatorBackToPanel:
		h.clearCreatorFlow(userID)
		h.clearFeatureFlow(userID)
		return true, c.Send(h.creatorDashboard(c.Sender()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorPanel()})
	case keyboards.CreatorAddOwner:
		h.beginCreatorFlow(userID, flowOwnerAddTelegramID, nil, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.CreatorListOwners:
		h.clearCreatorFlow(userID)
		return true, h.sendOwnerList(c)
	case keyboards.CreatorSearchOwner:
		h.beginCreatorFlow(userID, flowOwnerSearch, nil, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.CreatorEnableOwner:
		h.beginCreatorFlow(userID, flowOwnerSetActive, map[string]string{"active": "true"}, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.CreatorDisableOwner:
		h.beginCreatorFlow(userID, flowOwnerSetActive, map[string]string{"active": "false"}, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.CreatorDeleteOwner:
		h.beginCreatorFlow(userID, flowOwnerDelete, nil, creatorMenuGroups)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.MandatoryAddChannel:
		h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "add", "kind": "channel"}, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.MandatoryAddGroup:
		h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "add", "kind": "group"}, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.MandatoryEdit:
		h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "select_old"}, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.MandatoryDelete:
		h.beginCreatorFlow(userID, flowMandatoryDelete, nil, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.MandatoryCheck:
		h.beginCreatorFlow(userID, flowMandatoryCheck, nil, creatorMenuMandatory)
		flow, _ := h.creatorFlowFor(userID)
		return true, h.promptCreatorFlow(c, flow)
	case keyboards.MandatoryStatus:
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
		return c.Send("❌ دریافت فهرست مالکان ناموفق بود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorGroupsMenu()})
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
	err = h.owners.AddOwner(ctx, owner.Owner{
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
	if errors.Is(err, owner.ErrOwnerAlreadyExists) {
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
		return c.Send("❌ دریافت وضعیت جوین اجباری ناموفق بود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorMandatoryMenu()})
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
	b.WriteString("\n\nبرای تغییر وضعیت همه مقصدها، «فعال» یا «غیرفعال» را ارسال کنید. برای برگشت، دکمه بازگشت را بزنید.")
	h.beginCreatorFlow(c.Sender().ID, flowMandatoryToggle, nil, creatorMenuMandatory)
	return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFlowKeyboard()})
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
		var profile owner.Owner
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
		return c.Send(fmt.Sprintf("✅ مالک گروه با موفقیت ثبت شد.\n\n👤 شناسه مالک: <code>%d</code>\n🏷 نام گروه: <b>%s</b>\n🆔 شناسه گروه: <code>%d</code>\n\nدیتابیس و پوشه اختصاصی گروه ساخته شد.", telegramID, html.EscapeString(chat.Title), chat.ID), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

	case flowOwnerAwaitPrivateGroup:
		return c.Send("⏳ منتظر هستیم مالک ثبت‌شونده دستور /wolf_register را داخل همان گروه ارسال کند. ابتدا ربات باید در آن گروه ادمین شده باشد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFlowKeyboard()})

	case flowOwnerSearch:
		owners, err := h.owners.SearchOwners(ctx, input, 10)
		if err != nil {
			h.log.Error("search group owners", "query", input, "error", err)
			return c.Send("❌ جستجو با خطا مواجه شد.")
		}
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(formatOwners(owners, "🔍 <b>نتیجه جستجوی مالکان</b>"), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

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
		return c.Send(fmt.Sprintf("✅ دسترسی مالک با شناسه <code>%d</code> %s.", id, state), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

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
			return c.Send("حذف لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorGroupsMenu()})
		}
		id, _ := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
		if err := h.owners.DeleteOwner(ctx, id); err != nil {
			return c.Send("❌ مالک پیدا نشد یا حذف انجام نشد.")
		}
		_ = h.owners.RecordAudit(ctx, c.Sender().ID, "owner_deleted", "owners", fmt.Sprintf("owner=%d", id))
		h.clearCreatorFlow(c.Sender().ID)
		return c.Send(fmt.Sprintf("✅ رکورد مالک <code>%d</code> حذف شد. دیتابیس گروه برای جلوگیری از حذف ناخواسته اطلاعات، باقی می‌ماند.", id), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorGroupsMenu()})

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
		return c.Send("✅ مقصد از فهرست جوین اجباری حذف شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorMandatoryMenu()})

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
		return c.Send("✅ جوین اجباری برای تمام مقصدهای ثبت‌شده "+state+".", &tele.SendOptions{ReplyMarkup: keyboards.CreatorMandatoryMenu()})
	}
	return nil
}

// resolveOwnerIdentifier accepts either a numeric Telegram ID or a registered owner's username.
func (h *Handler) resolveOwnerIdentifier(ctx context.Context, input string) (owner.Owner, error) {
	input = strings.TrimSpace(input)
	if id, err := strconv.ParseInt(input, 10, 64); err == nil {
		if id <= 0 {
			return owner.Owner{}, fmt.Errorf("owner Telegram ID must be positive")
		}
		return h.owners.FindByTelegramID(ctx, id)
	}
	username := strings.TrimPrefix(input, "@")
	if !validGroupUsername(username) {
		return owner.Owner{}, fmt.Errorf("invalid owner username")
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
	_ = h.owners.RecordAudit(ctx, c.Sender().ID, "mandatory_saved", "mandatory", fmt.Sprintf("chat=%d action=%s", chatID, flow.Values["action"]))
	h.clearCreatorFlow(c.Sender().ID)
	actionText := "به فهرست جوین اجباری اضافه شد"
	if flow.Values["action"] == "update" {
		actionText = "با مقصد جدید جایگزین شد"
	}
	return c.Send(fmt.Sprintf("✅ مقصد %s.\n\n🏷 عنوان: <b>%s</b>\n🆔 شناسه: <code>%d</code>\nنوع: %s", actionText, html.EscapeString(chat.Title), chatID, html.EscapeString(chat.Type)), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorMandatoryMenu()})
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
