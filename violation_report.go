package main

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	violationReportEnabledKey  = "violation_report_enabled"
	violationReportSelectedKey = "violation_report_selected_ids"
	violationReportMaxTargets  = 6
)

type violationReportRecipient struct {
	ID   int64
	Name string
}

func (h *Handler) violationReportRepository(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("اطلاعات گروه یا کاربر در دسترس نیست.")
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("دسترسی ندارید.")
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			cancel()
			return nil, nil, nil, fmt.Errorf("آماده‌سازی تنظیمات گروه ناموفق بود.")
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("خطا در دریافت تنظیمات گروه.")
	}
	return ctx, cancel, NewModerationRepository(db), nil
}

func violationReportEnabled(ctx context.Context, repo *ModerationRepository) bool {
	return advancedSettingOn(ctx, repo, violationReportEnabledKey)
}

func (h *Handler) violationReportRecipients(ctx context.Context, repo *ModerationRepository, groupID int64) ([]violationReportRecipient, error) {
	byID := make(map[int64]violationReportRecipient)
	order := make([]int64, 0, 16)
	add := func(id int64, name string) {
		if id <= 0 || (h.cfg.SuperOwnerID > 0 && id == h.cfg.SuperOwnerID) {
			return
		}
		name = strings.TrimSpace(name)
		if name == "" {
			name = fmt.Sprintf("کاربر %d", id)
		}
		if _, ok := byID[id]; !ok {
			order = append(order, id)
		}
		byID[id] = violationReportRecipient{ID: id, Name: name}
	}

	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active {
		name := strings.TrimSpace(owner.FirstName + " " + owner.LastName)
		if name == "" && owner.Username != "" {
			name = "@" + strings.TrimPrefix(owner.Username, "@")
		}
		if name == "" {
			name = "مالک گروه"
		}
		add(owner.TelegramID, name)
	}

	admins, err := repo.ListAdmins(ctx, 100)
	if err != nil {
		return nil, err
	}
	for _, admin := range admins {
		name := adminDisplayName(admin)
		add(admin.TelegramID, name)
	}

	// Include Telegram group administrators as well as Wolf Security's
	// registered administrators so every current group admin can be selected.
	if telegramAdmins, adminErr := h.bot.AdminsOf(&tele.Chat{ID: groupID}); adminErr == nil {
		for _, admin := range telegramAdmins {
			if admin.User == nil || admin.User.IsBot {
				continue
			}
			name := strings.TrimSpace(admin.User.FirstName + " " + admin.User.LastName)
			if name == "" && admin.User.Username != "" {
				name = "@" + strings.TrimPrefix(admin.User.Username, "@")
			}
			add(admin.User.ID, name)
		}
	}

	result := make([]violationReportRecipient, 0, len(order))
	for _, id := range order {
		result = append(result, byID[id])
	}
	return result, nil
}

func adminDisplayName(member Member) string {
	if name := strings.TrimSpace(member.Name); name != "" {
		return name
	}
	if username := strings.TrimSpace(member.Username); username != "" {
		return "@" + strings.TrimPrefix(username, "@")
	}
	return fmt.Sprintf("کاربر %d", member.TelegramID)
}

func parseViolationReportRecipientIDs(raw string) []int64 {
	seen := make(map[int64]struct{})
	result := make([]int64, 0, violationReportMaxTargets)
	for _, token := range strings.Split(raw, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(token), 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func serializeViolationReportRecipientIDs(ids []int64) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return strings.Join(parts, ",")
}

func violationReportMarkup(enabled bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	label := "گزارش تخلف : ✘"
	if enabled {
		label = "گزارش تخلف : ✅"
	}
	toggle := m.Data(label, "ga:violation-report:toggle", "")
	toggle.Style = tele.ButtonStylePrimary
	back := m.Data("🔙 بازگشت", "ga:violation-report:back", "")
	back.Style = tele.ButtonStyleDanger
	if enabled {
		recipients := m.Data("تگ کردن ادمین‌ها در گروه", "ga:violation-report:recipients", "")
		recipients.Style = tele.ButtonStylePrimary
		m.Inline(m.Row(toggle), m.Row(recipients), m.Row(back))
		return m
	}
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func violationReportSelectionMarkup(recipients []violationReportRecipient, selected []int64) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	selectedSet := make(map[int64]struct{}, len(selected))
	for _, id := range selected {
		selectedSet[id] = struct{}{}
	}
	rows := make([]tele.Row, 0, len(recipients)+1)
	for _, recipient := range recipients {
		mark := " ✘"
		if _, ok := selectedSet[recipient.ID]; ok {
			mark = " ✅"
		}
		button := m.Data(recipient.Name+mark, fmt.Sprintf("ga:violation-report:recipient:%d", recipient.ID), "")
		button.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(button))
	}
	back := m.Data("🔙 بازگشت", "ga:violation-report:recipients:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

const violationReportPageText = "📣 <b>تنظیمات سیستم گزارش‌دهی</b>\n\nکاربران بدون مقام می‌توانند در صورت مشاهده تخلف، با ریپلای و نوشتن گزارش، مدیران گروه را سریعاً آگاه کنند.\n\nدر این بخش می‌توانید تعیین کنید گزارش‌ها چگونه به اطلاع مدیران برسند:\n\n<b>تگ در گروه:</b> مدیران انتخاب‌شده در گروه منشن می‌شوند."

const violationReportRecipientsText = "📣 <b>تنظیم دریافت‌کنندگان گزارش</b>\n\nدر این بخش مشخص می‌کنید که وقتی کاربری دستور گزارش ارسال می‌کند، کدام مدیران تگ (منشن) شوند.\n\nشما می‌توانید حداکثر ۶ نفر را برای دریافت گزارش انتخاب کنید.\nاگر هیچ‌کس را انتخاب نکنید، ربات به‌صورت خودکار ۶ مدیر را تگ می‌کند."

func (h *Handler) showViolationReport(c tele.Context) error {
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	return c.Edit(violationReportPageText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: violationReportMarkup(violationReportEnabled(ctx, repo))})
}

func (h *Handler) toggleViolationReport(c tele.Context) error {
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	enabled := !violationReportEnabled(ctx, repo)
	value := "off"
	alert := ""
	if enabled {
		value = "on"
		alert = "قابلیت گزارش تخلف فعال شد. هم‌اکنون کاربران می‌توانند پیام‌ها را گزارش دهند!"
	}
	if err := repo.setGroupSetting(ctx, violationReportEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود.", ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: enabled}); err != nil {
		return err
	}
	return h.showViolationReport(c)
}

func (h *Handler) showViolationReportRecipients(c tele.Context) error {
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	if !violationReportEnabled(ctx, repo) {
		return c.Respond(&tele.CallbackResponse{Text: "ابتدا سیستم گزارش تخلف را فعال کنید.", ShowAlert: true})
	}
	recipients, err := h.violationReportRecipients(ctx, repo, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دریافت فهرست مدیران ناموفق بود.", ShowAlert: true})
	}
	selected := parseViolationReportRecipientIDs(advancedSetting(ctx, repo, violationReportSelectedKey, ""))
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(violationReportRecipientsText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: violationReportSelectionMarkup(recipients, selected)})
}

func (h *Handler) toggleViolationReportRecipient(c tele.Context, rawID string) error {
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return c.Respond(&tele.CallbackResponse{Text: "مدیر انتخاب‌شده معتبر نیست.", ShowAlert: true})
	}
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	if !violationReportEnabled(ctx, repo) {
		return c.Respond(&tele.CallbackResponse{Text: "ابتدا سیستم گزارش تخلف را فعال کنید.", ShowAlert: true})
	}
	recipients, err := h.violationReportRecipients(ctx, repo, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دریافت فهرست مدیران ناموفق بود.", ShowAlert: true})
	}
	valid := false
	for _, recipient := range recipients {
		if recipient.ID == id {
			valid = true
			break
		}
	}
	if !valid {
		return c.Respond(&tele.CallbackResponse{Text: "این کاربر در فهرست دریافت‌کنندگان نیست.", ShowAlert: true})
	}
	selected := parseViolationReportRecipientIDs(advancedSetting(ctx, repo, violationReportSelectedKey, ""))
	found := -1
	for i, selectedID := range selected {
		if selectedID == id {
			found = i
			break
		}
	}
	if found >= 0 {
		selected = append(selected[:found], selected[found+1:]...)
	} else {
		if len(selected) >= violationReportMaxTargets {
			return c.Respond(&tele.CallbackResponse{Text: "حداکثر می‌توانید ۶ مدیر را انتخاب کنید.", ShowAlert: true})
		}
		selected = append(selected, id)
	}
	if err := repo.setGroupSetting(ctx, violationReportSelectedKey, serializeViolationReportRecipientIDs(selected)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره انتخاب مدیران ناموفق بود.", ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(violationReportRecipientsText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: violationReportSelectionMarkup(recipients, selected)})
}

// handleViolationReportCommand processes the reply-based «گزارش» command.
// Only Telegram group admins, the registered group owner, and the bot creator
// are excluded. Both ordinary and special members may submit reports.
func (h *Handler) handleViolationReportCommand(c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	if strings.TrimSpace(msg.Text) != "گزارش" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, violationReportEnabledKey) {
		return false, nil
	}
	if msg.ReplyTo == nil {
		return true, h.replyGroup(c, "برای ثبت گزارش، پیام متخلف را ریپلای کنید و کلمه «گزارش» را بفرستید.")
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		return true, nil
	}
	if member, memberErr := h.bot.ChatMemberOf(c.Chat(), c.Sender()); memberErr == nil && (member.Role == tele.Creator || member.Role == tele.Administrator) {
		return true, nil
	}
	if owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID); ownerErr == nil && owner.TelegramID == c.Sender().ID {
		return true, nil
	}
	var registeredAdmin int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE telegram_id=?`, c.Sender().ID).Scan(&registeredAdmin); err == nil && registeredAdmin > 0 {
		return true, nil
	}
	chosen, err := h.selectedViolationReportRecipients(ctx, repo, c.Chat().ID)
	if err != nil {
		return true, err
	}
	if len(chosen) == 0 {
		return true, h.replyGroup(c, "⚠️ هنوز هیچ دریافت‌کننده‌ای برای گزارش تخلف ثبت نشده است.")
	}
	mentions := make([]string, 0, len(chosen))
	for _, recipient := range chosen {
		mentions = append(mentions, fmt.Sprintf(`<a href="tg://user?id=%d">%s</a>`, recipient.ID, html.EscapeString(recipient.Name)))
	}
	body := "• گزارش شما برای مدیران گروه ارسال شد!\n" + strings.Join(mentions, " ")
	_, err = h.bot.Send(c.Chat(), body, &tele.SendOptions{ReplyTo: msg.ReplyTo, ParseMode: tele.ModeHTML, ReplyMarkup: violationReportActionMarkup()})
	if err != nil {
		return true, err
	}
	return true, nil
}


// selectedViolationReportRecipients returns the explicitly selected recipients,
// or the first six available recipients when the selection is empty.
func (h *Handler) selectedViolationReportRecipients(ctx context.Context, repo *ModerationRepository, groupID int64) ([]violationReportRecipient, error) {
	recipients, err := h.violationReportRecipients(ctx, repo, groupID)
	if err != nil {
		return nil, err
	}
	selected := parseViolationReportRecipientIDs(advancedSetting(ctx, repo, violationReportSelectedKey, ""))
	chosen := make([]violationReportRecipient, 0, violationReportMaxTargets)
	if len(selected) == 0 {
		for _, recipient := range recipients {
			if len(chosen) == violationReportMaxTargets {
				break
			}
			chosen = append(chosen, recipient)
		}
		return chosen, nil
	}
	selectedSet := make(map[int64]struct{}, len(selected))
	for _, id := range selected {
		selectedSet[id] = struct{}{}
	}
	for _, recipient := range recipients {
		if _, ok := selectedSet[recipient.ID]; ok {
			chosen = append(chosen, recipient)
		}
	}
	return chosen, nil
}

func violationReportActionMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	review := m.Data("✓ بررسی شد", "vr:review", "")
	review.Style = tele.ButtonStyleSuccess
	remove := m.Data("✕ حذف", "vr:delete", "")
	remove.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(remove, review))
	return m
}

// handleViolationReportAction lets only the configured report recipients
// acknowledge a report or delete the message it refers to.
func (h *Handler) handleViolationReportAction(c tele.Context, action string) error {
	if c.Message() == nil || c.Message().ReplyTo == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return c.Respond(&tele.CallbackResponse{Text: "گزارش معتبر نیست.", ShowAlert: true})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی به تنظیمات گروه ممکن نیست.", ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	// Report action permissions are intentionally broader than notification
	// recipients: every group admin and the registered group owner may act.
	authorized := isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID)
	if !authorized {
		if member, memberErr := h.bot.ChatMemberOf(c.Chat(), c.Sender()); memberErr == nil &&
			(member.Role == tele.Creator || member.Role == tele.Administrator) {
			authorized = true
		}
	}
	if !authorized {
		if owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID); ownerErr == nil &&
			owner.TelegramID == c.Sender().ID {
			authorized = true
		}
	}
	if !authorized {
		var registeredAdmin int
		if adminErr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE telegram_id=?`, c.Sender().ID).Scan(&registeredAdmin); adminErr == nil && registeredAdmin > 0 {
			authorized = true
		}
	}
	if !authorized {
		return c.Respond(&tele.CallbackResponse{Text: "فقط مدیران و مالکان گروه اجازه بررسی این گزارش را دارند.", ShowAlert: true})
	}
	switch action {
	case "review":
		if err := c.Edit("✓ این گزارش بررسی شد.", &tele.SendOptions{ReplyMarkup: nil}); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ثبت وضعیت گزارش ناموفق بود.", ShowAlert: true})
		}
		return c.Respond()
	case "delete":
		if err := h.bot.Delete(c.Message().ReplyTo); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "حذف پیام گزارش‌شده ناموفق بود. دسترسی حذف پیام را بررسی کنید.", ShowAlert: true})
		}
		if err := c.Edit("🗑 پیام گزارش‌شده حذف شد.", &tele.SendOptions{ReplyMarkup: nil}); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "پیام حذف شد، اما به‌روزرسانی گزارش ناموفق بود.", ShowAlert: true})
		}
		return c.Respond()
	default:
		return c.Respond(&tele.CallbackResponse{Text: "عملیات نامعتبر است.", ShowAlert: true})
	}
}
