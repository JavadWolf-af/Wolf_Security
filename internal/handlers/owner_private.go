package handlers

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/keyboards"
	"github.com/JavadWolf-af/Wolf_Security/internal/moderation"
	tele "gopkg.in/telebot.v4"
)

type ownerActionFlow struct {
	GroupID      int64
	Action       string
	Step         string
	PreviousStep string
	Section      string
	Target       moderation.Member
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
	case keyboards.OwnerGroup, keyboards.OwnerAdmins, keyboards.OwnerSpecial, keyboards.OwnerMembers, keyboards.OwnerBackToPanel,
		keyboards.OwnerAdminAdd, keyboards.OwnerAdminList, keyboards.OwnerAdminRemove,
		keyboards.OwnerSpecialAdd, keyboards.OwnerSpecialTimed, keyboards.OwnerSpecialList, keyboards.OwnerSpecialRemove,
		keyboards.OwnerBan, keyboards.OwnerBanTimed, keyboards.OwnerMute, keyboards.OwnerMuteTimed, keyboards.OwnerWarn:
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
		case keyboards.OwnerBackToPanel:
			h.clearOwnerAction(userID)
			return true, c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerPanel()})
		case keyboards.OwnerGroup:
			h.clearOwnerAction(userID)
			if _, err := c.Send(ownerGroupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
				return true, err
			}
			return true, c.Send("<b>⚙️ مشخصات و مدیریت گروه</b>\n\n"+h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerSectionBack()})
		case keyboards.OwnerAdmins:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "admins"); err != nil {
				return true, err
			}
			return true, c.Send("از دکمه‌های زیر برای مدیریت مدیران اختصاصی Wolf Security استفاده کنید.", &tele.SendOptions{ReplyMarkup: keyboards.OwnerAdminsMenu()})
		case keyboards.OwnerSpecial:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "special"); err != nil {
				return true, err
			}
			return true, c.Send("از دکمه‌های زیر برای مدیریت کاربران ویژه استفاده کنید.", &tele.SendOptions{ReplyMarkup: keyboards.OwnerSpecialMenu()})
		case keyboards.OwnerMembers:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "members"); err != nil {
				return true, err
			}
			return true, c.Send("از دکمه‌های زیر برای مدیریت اعضای گروه استفاده کنید.", &tele.SendOptions{ReplyMarkup: keyboards.OwnerMembersMenu()})
		case keyboards.OwnerAdminList:
			if err := h.sendOwnerActionGuide(c, "list_admin"); err != nil {
				return true, err
			}
			return true, h.sendOwnerModerationList(c, o.GroupChatID, "admins")
		case keyboards.OwnerSpecialList:
			if err := h.sendOwnerActionGuide(c, "list_special"); err != nil {
				return true, err
			}
			return true, h.sendOwnerModerationList(c, o.GroupChatID, "special")
		case keyboards.OwnerAdminAdd:
			if err := h.sendOwnerActionGuide(c, "add_admin"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_admin", Step: "target", Section: "admins"})
			return true, c.Send(ownerActionPrompt("add_admin", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerAdminRemove:
			if err := h.sendOwnerActionGuide(c, "remove_admin"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "remove_admin", Step: "target", Section: "admins"})
			return true, c.Send(ownerActionPrompt("remove_admin", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerSpecialAdd:
			if err := h.sendOwnerActionGuide(c, "add_special"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_special", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("add_special", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerSpecialTimed:
			if err := h.sendOwnerActionGuide(c, "add_special_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_special_timed", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("add_special_timed", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerSpecialRemove:
			if err := h.sendOwnerActionGuide(c, "remove_special"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "remove_special", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("remove_special", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerBan:
			if err := h.sendOwnerActionGuide(c, "ban"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "ban", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("ban", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerBanTimed:
			if err := h.sendOwnerActionGuide(c, "ban_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "ban_timed", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("ban_timed", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerMute:
			if err := h.sendOwnerActionGuide(c, "mute"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "mute", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("mute", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerMuteTimed:
			if err := h.sendOwnerActionGuide(c, "mute_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "mute_timed", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("mute_timed", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case keyboards.OwnerWarn:
			if err := h.sendOwnerActionGuide(c, "warn"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "warn", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("warn", "target"), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		}
	}

	if text == keyboards.OwnerBackStep {
		flow, ok := h.ownerActionFor(userID)
		if !ok {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			o, err := h.owners.FindByTelegramID(ctx, userID)
			if err != nil || !o.Active {
				return true, c.Send("مالک گروه پیدا نشد یا دسترسی او غیرفعال است.")
			}
			return true, c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerPanel()})
		}
		if flow.PreviousStep != "" {
			flow.Step = flow.PreviousStep
			flow.PreviousStep = ""
			h.setOwnerAction(userID, flow)
			return true, c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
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
			return c.Send("از دکمه‌های زیر برای مدیریت مدیران اختصاصی Wolf Security استفاده کنید.", &tele.SendOptions{ReplyMarkup: keyboards.OwnerAdminsMenu()})
		case "special":
			return c.Send("از دکمه‌های زیر برای مدیریت کاربران ویژه استفاده کنید.", &tele.SendOptions{ReplyMarkup: keyboards.OwnerSpecialMenu()})
		default:
			return c.Send("از دکمه‌های زیر برای مدیریت اعضای گروه استفاده کنید.", &tele.SendOptions{ReplyMarkup: keyboards.OwnerMembersMenu()})
		}
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		o, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
		if err != nil || !o.Active || o.GroupChatID != groupID {
			return c.Send("مالک گروه پیدا نشد یا دسترسی او تغییر کرده است.")
		}
		if _, err := c.Send(ownerGroupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML}); err != nil {
			return err
		}
		return c.Send("<b>⚙️ مشخصات و مدیریت گروه</b>\n\n"+h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerSectionBack()})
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
		return c.Send("عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.GroupOwnerPanel()})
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
		return c.Send("⚠️ ربات دیگر دسترسی مدیریتی لازم را در گروه ندارد. عملیات لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.GroupOwnerPanel()})
	}

	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return c.Send("❌ اتصال به دیتابیس گروه ناموفق بود.")
	}
	repo := moderation.NewRepository(db)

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
			return c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
		case "warn":
			flow.PreviousStep = "target"
			flow.Step = "reason"
			h.setOwnerAction(userID, flow)
			return c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: keyboards.OwnerFlowKeyboard()})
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
	return c.Send("مرحله عملیات معتبر نیست؛ دوباره از پنل انتخاب کنید.", &tele.SendOptions{ReplyMarkup: keyboards.GroupOwnerPanel()})
}

func (h *Handler) completeOwnerAction(c tele.Context, flow ownerActionFlow, repo *moderation.Repository, minutes int64, reason string) error {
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
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "add_admin", TargetID: target.TelegramID, Username: target.Username, Details: "added via private panel"})
		return h.finishOwnerAction(c, "✅ "+html.EscapeString(memberDisplay(target))+" به مدیران ربات این گروه اضافه شد.")
	case "remove_admin":
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return c.Send("❌ این کاربر مدیر ربات این گروه نیست.")
		}
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_admin", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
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
			detail = time.Unix(*expires, 0).Format("2006-01-02 15:04:05")
		}
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "add_special", TargetID: target.TelegramID, Username: target.Username, Details: detail})
		return h.finishOwnerAction(c, fmt.Sprintf("⭐ %s کاربر ویژه شد.\n⏳ اعتبار: %s", html.EscapeString(memberDisplay(target)), html.EscapeString(detail)))
	case "remove_special":
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return c.Send("❌ این کاربر در فهرست ویژه وجود ندارد.")
		}
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_special", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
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
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "warning", TargetID: target.TelegramID, Username: target.Username, Details: reason})
		_, _ = h.bot.Send(&tele.Chat{ID: flow.GroupID}, fmt.Sprintf("⚠️ به %s اخطار داده شد.\n📝 علت: %s\n🔢 تعداد اخطارها: %d", html.EscapeString(memberDisplay(target)), html.EscapeString(reason), count), &tele.SendOptions{ParseMode: tele.ModeHTML})
		return h.finishOwnerAction(c, "✅ اخطار در گروه ثبت شد.")
	}
	return c.Send("عملیات ناشناخته است.")
}

func (h *Handler) finishOwnerAction(c tele.Context, message string) error {
	h.clearOwnerAction(c.Sender().ID)
	return c.Send(message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.GroupOwnerPanel()})
}

func (h *Handler) resolveGroupMember(ctx context.Context, repo *moderation.Repository, groupID int64, input string) (moderation.Member, error) {
	input = strings.TrimSpace(input)
	if id, ok := parsePositiveMinutes(input); ok {
		member := moderation.Member{TelegramID: id}
		if known, e := repo.FindMemberByID(ctx, id); e == nil {
			member = known
		}
		return member, nil
	}
	username := strings.TrimPrefix(input, "@")
	if !validGroupUsername(username) {
		return moderation.Member{}, errors.New("invalid username")
	}
	member, err := h.resolveKnownGroupUsername(ctx, repo, groupID, username)
	if err != nil {
		return moderation.Member{}, errors.New("این یوزرنیم برای ربات شناخته‌شده نیست. لازم نیست کاربر /start کند؛ کافی است در گروه پیام بفرستد. در غیر این صورت روی پیام او ریپلای کنید یا شناسه عددی بدهید؛ جستجوی عمومی کاربران با یوزرنیم در Bot API وجود ندارد")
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
	repo := moderation.NewRepository(db)
	if kind == "admins" {
		list, err := repo.ListAdmins(ctx, 50)
		if err != nil {
			return c.Send("❌ دریافت فهرست مدیران ناموفق بود.")
		}
		return c.Send(formatModerationMembers("🛡️ فهرست مدیران ربات", list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.OwnerAdminsMenu()})
	}
	list, err := repo.ListSpecial(ctx, 50)
	if err != nil {
		return c.Send("❌ دریافت فهرست ویژه ناموفق بود.")
	}
	return c.Send(formatModerationMembers("⭐ فهرست کاربران ویژه", list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.OwnerSpecialMenu()})
}
