package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	filterModeDelete   = "delete"
	filterModeWarn     = "warn"
	filterModeBan      = "ban"
	filterModeMute     = "mute"
	filterModeTempMute = "temp_mute"
)

func filterModeDescription(mode string, minutes int64) string {
	switch mode {
	case filterModeDelete:
		return "• پیام کاربر متخلف حذف می‌شود."
	case filterModeWarn:
		return "• پیام کاربر متخلف حذف می‌شود.\n• یک اخطار برای کاربر ثبت می‌شود."
	case filterModeBan:
		return "• پیام کاربر متخلف حذف می‌شود.\n• کاربر از گروه مسدود می‌شود."
	case filterModeMute:
		return "• پیام کاربر متخلف حذف می‌شود.\n• کاربر در گروه سکوت می‌شود."
	case filterModeTempMute:
		if minutes < 1 {
			minutes = 30
		}
		return fmt.Sprintf("• پیام کاربر متخلف حذف می‌شود.\n• کاربر به مدت %d دقیقه سکوت می‌شود.", minutes)
	default:
		return "• پیام کاربر متخلف حذف می‌شود."
	}
}

func filterModeMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	items := []struct{ label, key string }{
		{"حذف پیام کاربر", filterModeDelete},
		{"حذف پیام و اخطار به کاربر", filterModeWarn},
		{"حذف پیام و اخراج کاربر", filterModeBan},
		{"حذف پیام و سکوت کاربر", filterModeMute},
		{"حذف پیام و سکوت موقت کاربر", filterModeTempMute},
	}
	rows := make([]tele.Row, 0, len(items)+1)
	for _, item := range items {
		b := m.Data(item.label, "gfw:mode:"+item.key, "")
		b.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(b))
	}
	back := m.Data("◀ بازگشت", "gfw:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func filterDurationMarkup(minutes int64) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	minus := m.Data("−", "gfw:duration:minus", "")
	minus.Style = tele.ButtonStylePrimary
	value := m.Data(fmt.Sprintf("%d دقیقه", minutes), "gfw:duration:noop", "")
	value.Style = tele.ButtonStylePrimary
	plus := m.Data("+", "gfw:duration:plus", "")
	plus.Style = tele.ButtonStylePrimary
	confirm := m.Data("تأیید و ادامه", "gfw:duration:confirm", "")
	confirm.Style = tele.ButtonStyleSuccess
	back := m.Data("◀ بازگشت", "gfw:choose", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(minus, value, plus), m.Row(confirm), m.Row(back))
	return m
}

func filterWordsManagementMarkup(hasWords ...bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	add := m.Data("➕ افزودن کلمه به لیست فیلتر", "gfw:add", "")
	add.Style = tele.ButtonStyleSuccess
	back := m.Data("◀ بازگشت", "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	rows := make([]tele.Row, 0, 4)
	if len(hasWords) > 0 && hasWords[0] {
		clear := m.Data("🧹 پاکسازی لیست فیلتر", "gfw:clear", "")
		clear.Style = tele.ButtonStyleDanger
		remove := m.Data("✖ حذف کلمه از لیست فیلتر", "gfw:remove", "")
		remove.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(clear), m.Row(remove))
	}
	rows = append(rows, m.Row(add), m.Row(back))
	m.Inline(rows...)
	return m
}

func filterWordsCollectMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	close := m.Data("✖ بستن", "gfw:cancel", "")
	close.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(close))
	return m
}

func filterWordsBackMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	back := m.Data("◀ بازگشت", "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(back))
	return m
}

func filterWordsClearConfirmMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	yes := m.Data("بله، پاکسازی شود", "gfw:clear:confirm", "")
	yes.Style = tele.ButtonStyleDanger
	no := m.Data("انصراف", "gfw:clear:cancel", "")
	no.Style = tele.ButtonStylePrimary
	m.Inline(m.Row(yes, no))
	return m
}

func (h *Handler) showFilterWordsManagement(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل متعلق به شما نیست."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دریافت فهرست کلمات ناموفق بود."})
	}
	rows, err := db.QueryContext(ctx, `SELECT word FROM group_filter_words WHERE is_active=1 ORDER BY word LIMIT 100`)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خواندن فهرست کلمات ناموفق بود."})
	}
	var words []string
	for rows.Next() {
		var word string
		if rows.Scan(&word) == nil {
			words = append(words, word)
		}
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خواندن فهرست کلمات ناموفق بود."})
	}
	var mode string
	_ = db.QueryRowContext(ctx, `SELECT action_mode FROM group_filter_config WHERE id=1`).Scan(&mode)
	modeLabels := map[string]string{filterModeDelete: "حذف پیام کاربر", filterModeWarn: "حذف پیام و اخطار", filterModeBan: "حذف پیام و اخراج کاربر", filterModeMute: "حذف پیام و سکوت کاربر", filterModeTempMute: "حذف پیام و سکوت موقت کاربر"}
	modeLabel := modeLabels[mode]
	if modeLabel == "" {
		modeLabel = "تعیین نشده؛ ابتدا حالت برخورد را انتخاب کنید"
	}
	var body strings.Builder
	fmt.Fprintf(&body, "📋 <b>لیست کلمات فیلترشده (%d)</b>\n\n⚙️ <b>حالت برخورد:</b> %s\n\n", len(words), html.EscapeString(modeLabel))
	if len(words) == 0 {
		body.WriteString("• لیست عبارات فیلترشده خالی است.")
	} else {
		body.WriteString("• <b>عبارت‌های ثبت‌شده:</b>\n")
		for i, word := range words {
			fmt.Fprintf(&body, "%d. %s\n", i+1, html.EscapeString(word))
		}
	}
	return c.Edit(body.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterWordsManagementMarkup(len(words) > 0)})
}

func (h *Handler) sendFilterWordsManagement(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Send("⚠️ اجازه مدیریت این فهرست را ندارید.")
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Send("❌ دریافت فهرست کلمات ناموفق بود.")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_filter_words WHERE is_active=1`).Scan(&count); err != nil {
		return c.Send("❌ خواندن تعداد کلمات فیلتر ناموفق بود.")
	}
	menuText := fmt.Sprintf("📋 مدیریت کلمات فیلتر\n\n✅ تعداد عبارت‌های ثبت‌شده: %d", count)
	return c.Send(menuText, &tele.SendOptions{ReplyMarkup: filterWordsManagementMarkup(count > 0)})
}

func (h *Handler) handleFilterWordRemoveInput(c tele.Context, flow ownerActionFlow, input string) error {
	if c.Chat() == nil || c.Sender() == nil || c.Chat().ID != flow.GroupID {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return h.replyGroup(c, "⚠️ اجازه مدیریت این فهرست را ندارید.")
	}
	value := strings.TrimSpace(input)
	command := strings.ToLower(value)
	if at := strings.IndexByte(command, '@'); at >= 0 {
		command = command[:at]
	}
	if command == "/cancel" || command == "/done" || strings.EqualFold(value, "بازگشت") {
		h.clearOwnerAction(c.Sender().ID)
		_ = c.Delete()
		return h.sendFilterWordsManagement(c)
	}
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return h.replyGroup(c, "لطفاً دقیقاً یک کلمه یا عبارت را در یک پیام ارسال کنید.")
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return h.replyGroup(c, "❌ دسترسی به پایگاه داده گروه ممکن نشد.")
	}
	result, err := db.ExecContext(ctx, `DELETE FROM group_filter_words WHERE word=?`, normalizeFilterText(value))
	if err != nil {
		return h.replyGroup(c, "❌ حذف عبارت ناموفق بود.")
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return h.replyGroup(c, "این عبارت در فهرست فیلتر پیدا نشد.")
	}
	h.clearOwnerAction(c.Sender().ID)
	_ = c.Delete()
	return h.sendFilterWordsManagement(c)
}

func (h *Handler) handleFilterDurationCallback(c tele.Context, action string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در پایگاه داده."})
	}
	var minutes int64 = 30
	_ = db.QueryRowContext(ctx, `SELECT mute_minutes FROM group_filter_config WHERE id=1`).Scan(&minutes)
	switch action {
	case "plus":
		if minutes < 1440 {
			minutes += 5
		}
	case "minus":
		if minutes > 5 {
			minutes -= 5
		}
	case "noop":
		return c.Respond(&tele.CallbackResponse{})
	case "confirm":
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: "filter_words", Step: "collect", Section: filterModeTempMute})
		return c.Edit(fmt.Sprintf("⏱ سکوت موقت به مدت %d دقیقه انتخاب شد.\n\nلطفاً کلمات یا عبارت‌های ممنوع را یکی‌یکی ارسال کنید.\nبرای پایان این مرحله، دکمه «بستن» را بزنید.\n\n%s", minutes, filterModeDescription(filterModeTempMute, minutes)), &tele.SendOptions{ReplyMarkup: filterWordsCollectMarkup()})
	default:
		return c.Respond(&tele.CallbackResponse{Text: "درخواست نامعتبر است."})
	}
	if _, err := db.ExecContext(ctx, `UPDATE group_filter_config SET mute_minutes=? WHERE id=1`, minutes); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره مدت سکوت ناموفق بود."})
	}
	markup := filterDurationMarkup(minutes)
	return c.Edit(fmt.Sprintf("⏱ مدت سکوت موقت را انتخاب کنید:\n\nمدت انتخاب‌شده: <b>%d دقیقه</b>", minutes), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup})
}

func (h *Handler) showFilterModePage(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل متعلق به شما نیست."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی به اطلاعات گروه ممکن نشد."})
	}
	var mode string
	_ = db.QueryRowContext(ctx, `SELECT action_mode FROM group_filter_config WHERE id=1`).Scan(&mode)
	labels := map[string]string{filterModeDelete: "حذف پیام کاربر", filterModeWarn: "حذف پیام و اخطار", filterModeBan: "حذف پیام و اخراج", filterModeMute: "حذف پیام و سکوت", filterModeTempMute: "حذف پیام و سکوت موقت"}
	current := "هنوز انتخاب نشده است"
	if labels[mode] != "" {
		current = labels[mode]
	}
	return c.Edit("➕ <b>افزودن کلمه به لیست فیلتر</b>\n\nابتدا نوع برخورد ربات با کاربری را که از کلمات فیلترشده استفاده می‌کند انتخاب کنید. بعد از انتخاب، می‌توانید کلمات یا عبارت‌ها را یکی‌یکی ثبت کنید.\n\n⚙️ حالت فعلی گروه: "+html.EscapeString(current), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterModeMarkup()})
}

func (h *Handler) setFilterMode(c tele.Context, mode string) error {
	valid := map[string]bool{filterModeDelete: true, filterModeWarn: true, filterModeBan: true, filterModeMute: true, filterModeTempMute: true}
	if !valid[mode] {
		return c.Respond(&tele.CallbackResponse{Text: "حالت نامعتبر است."})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در پایگاه داده گروه."})
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO group_filter_config (id, action_mode, mute_minutes) VALUES (1, ?, 30) ON DUPLICATE KEY UPDATE action_mode=VALUES(action_mode)`, mode); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیم فیلتر ناموفق بود."})
	}
	if mode == filterModeTempMute {
		if _, err := db.ExecContext(ctx, `UPDATE group_filter_config SET mute_minutes=30 WHERE id=1`); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره مدت پیش‌فرض ناموفق بود."})
		}
		return c.Edit("⏱ مدت سکوت موقت را انتخاب کنید:", &tele.SendOptions{ReplyMarkup: filterDurationMarkup(30)})
	}
	h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: "filter_words", Step: "collect", Section: mode})
	return c.Edit("✅ حالت برخورد ذخیره شد.\n\nلطفاً کلمات یا عبارت‌های ممنوع را یکی‌یکی ارسال کنید.\nبرای پایان این مرحله، دکمه «بستن» را بزنید.\n\n"+filterModeDescription(mode, 30)+"\n\nهر عبارت در یک پیام جداگانه ثبت می‌شود.", &tele.SendOptions{ReplyMarkup: filterWordsCollectMarkup()})
}

func (h *Handler) handleFilterWordInput(c tele.Context, flow ownerActionFlow, input string) error {
	if c.Chat() == nil || c.Sender() == nil || c.Chat().ID != flow.GroupID {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return h.replyGroup(c, "⚠️ اجازه مدیریت این فهرست را ندارید.")
	}
	value := strings.TrimSpace(input)
	command := strings.ToLower(strings.TrimSpace(value))
	if fields := strings.Fields(command); len(fields) > 0 {
		command = fields[0]
	}
	if at := strings.IndexByte(command, '@'); at >= 0 {
		command = command[:at]
	}
	doneCommand := command == "/done"
	cancelCommand := command == "/cancel" || strings.EqualFold(value, "بازگشت")
	if cancelCommand {
		h.clearOwnerAction(c.Sender().ID)
		_ = c.Delete()
		return h.sendFilterWordsManagement(c)
	}
	if doneCommand {
		h.clearOwnerAction(c.Sender().ID)
		_ = c.Delete()
		return h.sendFilterWordsManagement(c)
	}
	if strings.HasPrefix(value, "/") {
		return h.replyGroup(c, "برای پایان ثبت از /done استفاده کنید؛ سایر ورودی‌ها باید کلمه یا عبارت فیلتر باشند.")
	}
	if value == "" || len([]rune(value)) > 120 || strings.ContainsAny(value, "\r\n") {
		return h.replyGroup(c, "⚠️ هر بار فقط یک کلمه یا عبارت کوتاه را در یک پیام ارسال کنید.")
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return h.replyGroup(c, "❌ دسترسی به پایگاه داده گروه ممکن نشد.")
	}
	_, err = db.ExecContext(ctx, `INSERT INTO group_filter_words (word, created_by) VALUES (?, ?) ON DUPLICATE KEY UPDATE is_active=1`, normalizeFilterText(value), c.Sender().ID)
	if err != nil {
		return h.replyGroup(c, "❌ ذخیره عبارت ناموفق بود.")
	}
	return h.replyGroup(c, "✅ عبارت «"+value+"» به فهرست فیلتر اضافه شد.\nبرای افزودن مورد بعدی ارسال کنید یا /done را بفرستید.")
}

func normalizeFilterText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer("ي", "ی", "ك", "ک", "ۀ", "ه", "ة", "ه", "‌", " ", "‏", "", "‎", "").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

func (h *Handler) enforceFilteredWords(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) || c.Sender().IsBot {
		return false, nil
	}
	msg := c.Message()
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		text = strings.TrimSpace(msg.Caption)
	}
	if text == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		return false, nil
	}
	registered, err := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if err == nil && registered.Active && registered.TelegramID == c.Sender().ID {
		return false, nil
	}
	if err != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		return false, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	if admin, e := repo.IsAdmin(ctx, c.Sender().ID); e == nil && admin {
		return false, nil
	}
	if member, e := h.bot.ChatMemberOf(c.Chat(), c.Sender()); e == nil && (member.Role == tele.Administrator || member.Role == tele.Creator) {
		return false, nil
	}
	var special int
	if db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members WHERE telegram_id=? AND (expires_at_unix IS NULL OR expires_at_unix>UNIX_TIMESTAMP())`, c.Sender().ID).Scan(&special) == nil && special > 0 {
		return false, nil
	}
	var exempt int
	if db.QueryRowContext(ctx, `SELECT COUNT(*) FROM exempt_members WHERE telegram_id=?`, c.Sender().ID).Scan(&exempt) == nil && exempt > 0 {
		return false, nil
	}
	var mode string
	_ = db.QueryRowContext(ctx, `SELECT action_mode FROM group_filter_config WHERE id=1`).Scan(&mode)
	if mode == "" {
		return false, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT word FROM group_filter_words WHERE is_active=1 ORDER BY CHAR_LENGTH(word) DESC LIMIT 500`)
	if err != nil {
		return false, nil
	}
	matched := ""
	lower := normalizeFilterText(text)
	for rows.Next() {
		var word string
		if rows.Scan(&word) == nil && word != "" && strings.Contains(lower, normalizeFilterText(word)) {
			matched = word
			break
		}
	}
	rows.Close()
	if matched == "" {
		return false, nil
	}
	member := Member{TelegramID: c.Sender().ID, Username: c.Sender().Username, Name: strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName)}
	_ = repo.UpsertMember(ctx, member)
	deleteErr := c.Delete()
	if deleteErr != nil && h.log != nil {
		h.log.Warn("delete filtered message", "group_id", c.Chat().ID, "error", deleteErr)
	}
	actorID := int64(0)
	if h.bot.Me != nil {
		actorID = h.bot.Me.ID
	}
	var response string
	switch mode {
	case filterModeWarn:
		count, e := repo.AddWarning(ctx, member, actorID, "عبارت فیلترشده: "+matched)
		if e != nil {
			return true, e
		}
		warningLimit, limitErr := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
		if limitErr != nil || warningLimit < 1 {
			warningLimit = defaultWarningCount
		}
		if count < warningLimit {
			response = fmt.Sprintf("⚠️ پیام %s به دلیل استفاده از عبارت فیلترشده حذف شد.\nتعداد اخطارها: %s از %s", memberDisplay(member), persianDigits(fmt.Sprintf("%d", count)), persianDigits(fmt.Sprintf("%d", warningLimit)))
			if advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey) {
				muteMinutes, parseErr := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
				if parseErr != nil || muteMinutes < 1 || muteMinutes > maxWarningMuteAfterEachMinutes {
					muteMinutes = defaultWarningMuteAfterEachMinutes
				}
				muteMessage, muteErr := h.applyMute(ctx, c.Chat().ID, repo, actorID, "warning_each", member, int64(muteMinutes))
				if muteErr != nil {
					response += "\\n⚠️ سکوت موقت پس از اخطار اجرا نشد: " + muteErr.Error()
				} else {
					response += "\\n🔇 کاربر پس از این اخطار به مدت " + formatWarningMuteDuration(muteMinutes) + " سکوت شد."
				}
			}
			break
		}

		warningMode := advancedSetting(ctx, repo, warningModeSettingKey, "")
		var punishment string
		var punishmentErr error
		switch warningMode {
		case "kick":
			punishment, punishmentErr = h.applyBan(ctx, c.Chat().ID, repo, actorID, "warning", member, 0)
		case "permanent_mute":
			punishment, punishmentErr = h.applyMute(ctx, c.Chat().ID, repo, actorID, "warning", member, 0)
		case "temporary_mute":
			muteMinutes, parseErr := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
			if parseErr != nil || muteMinutes < 1 || muteMinutes > maxWarningTemporaryMuteMinutes {
				muteMinutes = defaultWarningTemporaryMuteMinutes
			}
			punishment, punishmentErr = h.applyMute(ctx, c.Chat().ID, repo, actorID, "warning", member, int64(muteMinutes))
		default:
			response = fmt.Sprintf("⚠️ پیام %s حذف شد و سقف %s اخطار تکمیل شد؛ برای اجرای مجازات، یکی از حالت‌های اخراج یا سکوت را در تنظیم اخطار انتخاب کنید.", memberDisplay(member), persianDigits(fmt.Sprintf("%d", warningLimit)))
			if advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey) {
				muteMinutes, parseErr := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
				if parseErr != nil || muteMinutes < 1 || muteMinutes > maxWarningMuteAfterEachMinutes {
					muteMinutes = defaultWarningMuteAfterEachMinutes
				}
				muteMessage, muteErr := h.applyMute(ctx, c.Chat().ID, repo, actorID, "warning_each", member, int64(muteMinutes))
				if muteErr != nil {
					response += "\\n⚠️ سکوت موقت پس از اخطار اجرا نشد: " + muteErr.Error()
				} else {
					response += "\\n🔇 کاربر پس از این اخطار به مدت " + formatWarningMuteDuration(muteMinutes) + " سکوت شد."
				}
			}
			break
		}
		if warningMode == "kick" || warningMode == "permanent_mute" || warningMode == "temporary_mute" {
			if punishmentErr != nil {
				response = fmt.Sprintf("⚠️ سقف %s اخطار برای %s تکمیل شد، اما اجرای مجازات ناموفق بود: %s", persianDigits(fmt.Sprintf("%d", warningLimit)), memberDisplay(member), punishmentErr.Error())
				break
			}
			if _, clearErr := repo.ClearWarnings(ctx, member.TelegramID); clearErr != nil && h.log != nil {
				h.log.Error("clear warnings after threshold punishment", "group_id", c.Chat().ID, "user_id", member.TelegramID, "error", clearErr)
			}
			response = fmt.Sprintf("🚨 سقف %s اخطار برای %s تکمیل شد.\n%s", persianDigits(fmt.Sprintf("%d", warningLimit)), memberDisplay(member), punishment)
		}
	case filterModeBan:
		response, err = h.applyBan(ctx, c.Chat().ID, repo, actorID, "filter", member, 0)
	case filterModeMute:
		response, err = h.applyMute(ctx, c.Chat().ID, repo, actorID, "filter", member, 0)
	case filterModeTempMute:
		var minutes int64 = 30
		_ = db.QueryRowContext(ctx, `SELECT mute_minutes FROM group_filter_config WHERE id=1`).Scan(&minutes)
		if minutes < 1 {
			minutes = 30
		}
		response, err = h.applyMute(ctx, c.Chat().ID, repo, actorID, "filter", member, minutes)
	case filterModeDelete:
		// حذف پیام در حالت فیلترِ صرفاً حذف باید بی‌صدا باشد؛
		// هیچ اعلان عمومی دربارهٔ عبارت فیلترشده ارسال نمی‌کنیم.
		response = ""
	default:
		return true, nil
	}
	if err != nil {
		response = "❌ اجرای مجازات ناموفق بود: " + err.Error()
	}
	if deleteErr != nil && response != "" {
		response += "\n⚠️ ربات نتوانست پیام را حذف کند؛ مجوز حذف پیام‌ها را بررسی کنید."
	}
	if response != "" {
		sent, e := h.bot.Send(c.Chat(), response)
		if e == nil {
			h.scheduleGroupMessageDeletion(sent, 30*time.Second)
		}
	}
	return true, nil
}

func (h *Handler) handleExemptMemberInput(c tele.Context, flow ownerActionFlow, input string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return h.replyGroup(c, "⚠️ اجازه مدیریت فهرست معاف را ندارید.")
	}
	if strings.EqualFold(strings.TrimSpace(input), "/done") {
		h.clearOwnerAction(c.Sender().ID)
		return h.replyGroup(c, "✅ مدیریت فهرست معاف پایان یافت.")
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return h.replyGroup(c, "❌ خطا در پایگاه داده گروه.")
	}
	value := strings.TrimSpace(input)
	if strings.HasPrefix(value, "/remove ") {
		id, e := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(value, "/remove ")), 10, 64)
		if e != nil {
			return h.replyGroup(c, "شناسه عددی معتبر ارسال کنید.")
		}
		_, e = db.ExecContext(ctx, `DELETE FROM exempt_members WHERE telegram_id=?`, id)
		if e != nil {
			return h.replyGroup(c, "حذف عضو از فهرست معاف ناموفق بود.")
		}
		return h.replyGroup(c, "✅ کاربر از فهرست معاف حذف شد.")
	}
	var member Member
	if reply := c.Message().ReplyTo; reply != nil && reply.Sender != nil {
		u := reply.Sender
		member = Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
	} else if id, e := strconv.ParseInt(strings.TrimPrefix(value, "@"), 10, 64); e == nil && id > 0 {
		if found, e := NewModerationRepository(db).FindMemberByID(ctx, id); e == nil {
			member = found
		} else {
			member = Member{TelegramID: id, Name: fmt.Sprintf("کاربر %d", id)}
		}
	} else if strings.HasPrefix(value, "@") {
		member, err = h.resolveKnownGroupUsername(ctx, NewModerationRepository(db), flow.GroupID, value)
		if err != nil {
			return h.replyGroup(c, "این یوزرنیم در اعضای شناخته‌شده گروه پیدا نشد؛ کاربر را ریپلای کنید یا شناسه عددی بفرستید.")
		}
	} else {
		return h.replyGroup(c, "برای افزودن، روی پیام کاربر ریپلای کنید یا شناسه عددی/@username بفرستید. برای حذف: /remove شناسه و برای پایان: /done")
	}
	if err := addExemptMember(ctx, db, member, c.Sender().ID); err != nil {
		return h.replyGroup(c, "❌ ثبت کاربر معاف ناموفق بود.")
	}
	return h.replyGroup(c, "✅ "+memberDisplay(member)+" به فهرست معاف اضافه شد.")
}

func listExemptMembers(ctx context.Context, db *sql.DB, limit int) ([]Member, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, `SELECT telegram_id, username, display_name FROM exempt_members ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.TelegramID, &m.Username, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func addExemptMember(ctx context.Context, db *sql.DB, member Member, actorID int64) error {
	if member.TelegramID <= 0 {
		return errors.New("invalid exempt member")
	}
	if err := NewModerationRepository(db).UpsertMember(ctx, member); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `INSERT INTO exempt_members (telegram_id,username,display_name,added_by) VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE username=VALUES(username),display_name=VALUES(display_name)`, member.TelegramID, normalizeUsername(member.Username), member.Name, actorID)
	return err
}
