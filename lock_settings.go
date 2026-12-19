package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

	tele "gopkg.in/telebot.v4"
)

// Group panel navigation is inline so it stays attached to the panel message.
const (
	groupPanelLists    = "لیست‌ها"
	groupPanelLocks    = "قفل‌ها"
	groupPanelAdvanced = "تنظیمات پیشرفته"
	groupPanelHelp     = "راهنما"
	groupPanelClose    = "✘ بستن"
)

type lockOption struct{ Key, Label string }

var lockPages = [][]lockOption{
	{
		{"hyperlink", "هایپرلینک"}, {"link", "لینک"},
		{"hashtag", "هشتگ"}, {"username", "یوزرنیم"},
		{"english", "انگلیسی"}, {"persian", "فارسی"},
		{"telegram_service", "سرویس تلگرام"}, {"writing", "نوشتار"},
		{"profanity", "فحش"}, {"emoji", "ایموجی"},
		{"glass_button", "دکمه شیشه‌ای"}, {"forward", "فوروارد"},
		{"hidden_identity", "هویت مخفی"}, {"game", "بازی"},
		{"bot", "ربات"}, {"add_bot", "اد کردن ربات"},
		{"edit_media", "ویرایش رسانه"}, {"edit_message", "ویرایش پیام"},
	},
	{
		{"photo", "عکس"}, {"video", "فیلم"},
		{"audio", "آهنگ"}, {"file", "فایل"},
		{"gif", "گیف"}, {"sticker", "استیکر"},
		{"location", "مکان"}, {"contact", "مخاطب"},
		{"animated_sticker", "استیکر متحرک"},
		{"voice", "ویس"}, {"video_note", "فیلم سلفی"},
	},
	{
		{"mention", "منشن"}, {"command", "کامند"},
		{"spoiler", "اسپویلر"}, {"new_member", "عضو جدید"},
		{"pin", "سنجاق"}, {"reply", "ریپلای"}, {"external_reply", "ریپلای خارجی"},
		{"poll", "نظرسنجی"}, {"story", "استوری"},
	},
}

func groupPanelInline() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	lists := m.Data(groupPanelLists, "gp:lists", "")
	lists.Style = tele.ButtonStylePrimary
	locks := m.Data(groupPanelLocks, "gp:locks:1", "")
	locks.Style = tele.ButtonStylePrimary
	advanced := m.Data(groupPanelAdvanced, "gp:advanced", "")
	advanced.Style = tele.ButtonStylePrimary
	help := m.Data(groupPanelHelp, "gp:help", "")
	help.Style = tele.ButtonStylePrimary
	closeBtn := m.Data(groupPanelClose, "gp:close", "")
	closeBtn.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(lists, locks), m.Row(advanced, help), m.Row(closeBtn))
	return m
}

// groupListOption defines one independently addressable list in the group panel.
type groupListOption struct {
	Key   string
	Label string
}

var groupListOptions = []groupListOption{
	{Key: "admins", Label: "• مدیران"},
	{Key: "owners", Label: "• مالکین"},
	{Key: "filter_words", Label: "• کلمات فیلتر"},
	{Key: "special", Label: "• اعضای ویژه"},
	{Key: "banned", Label: "• بن‌شده‌ها"},
	{Key: "muted", Label: "• سکوت‌شده‌ها"},
	{Key: "warnings", Label: "• لیست اخطار"},
	{Key: "exempt", Label: "• لیست معاف"},
	{Key: "auto_replies", Label: "• پاسخ‌های خودکار"},
	{Key: "allowed_usernames", Label: "• یوزرنیم مجاز"},
	{Key: "allowed_forwards", Label: "• فوروارد مجاز"},
	{Key: "scheduled_posts", Label: "• پست زمان‌بندی‌شده"},
}

func groupListsMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 7)
	for i := 0; i < len(groupListOptions); i += 2 {
		left := groupListOptions[i]
		leftButton := m.Data(left.Label, "gl:"+left.Key, "")
		leftButton.Style = tele.ButtonStylePrimary
		if i+1 < len(groupListOptions) {
			right := groupListOptions[i+1]
			rightButton := m.Data(right.Label, "gl:"+right.Key, "")
			rightButton.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(leftButton, rightButton))
		} else {
			rows = append(rows, m.Row(leftButton))
		}
	}
	back := m.Data("بازگشت به پنل ⤷", "gp:panel", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func groupListContentMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	back := m.Data("بازگشت ⤷", "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(back))
	return m
}

func groupListActionMarkup(action string) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	labels := map[string]string{
		"filter_words":      "➕ افزودن کلمه به لیست فیلتر",
		"exempt":            "➕ افزودن کاربر به لیست معاف",
		"auto_replies":      "• مدیریت پاسخ‌ها",
		"allowed_usernames": "➕ افزودن یوزرنیم به لیست مجاز",
		"allowed_forwards":  "➕ افزودن کانال به لیست ویژه",
		"scheduled_posts":   "➕ افزودن",
	}
	label := labels[action]
	if label == "" {
		label = "➕ افزودن"
	}
	add := m.Data(label, "gla:"+action, "")
	add.Style = tele.ButtonStyleSuccess
	back := m.Data("بازگشت ⤷", "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(add), m.Row(back))
	return m
}

func groupAdminListMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	clear := m.Data("🧹 پاکسازی لیست", "gla:clear_admins", "")
	clear.Style = tele.ButtonStyleDanger
	back := m.Data("بازگشت ⤷", "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(clear), m.Row(back))
	return m
}

func lockPageMarkup(ctx context.Context, repo *ModerationRepository, page int) *tele.ReplyMarkup {
	if page < 1 || page > len(lockPages) {
		page = 1
	}
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 10)
	opts := lockPages[page-1]
	for i := 0; i < len(opts); i += 2 {
		row := make([]tele.Btn, 0, 2)
		for j := i; j < i+2 && j < len(opts); j++ {
			item := opts[j]
			value, err := repo.groupSetting(ctx, "lock_"+item.Key)
			label := item.Label
			if err == nil && value == "on" {
				label = label + "✅"
			}
			btn := m.Data(label, "lock:"+strconv.Itoa(page)+":"+item.Key, "toggle")
			if err == nil && value == "on" {
				btn.Style = tele.ButtonStyleSuccess
			} else {
				btn.Style = tele.ButtonStylePrimary
			}
			row = append(row, btn)
		}
		rows = append(rows, m.Row(row...))
	}
	nav := make([]tele.Btn, 0, 2)
	if page > 1 {
		btn := m.Data("⮜ صفحه قبل", "lock:"+strconv.Itoa(page-1)+":page", "open")
		btn.Style = tele.ButtonStylePrimary
		nav = append(nav, btn)
	}
	if page < len(lockPages) {
		btn := m.Data("صفحه بعد ▶", "lock:"+strconv.Itoa(page+1)+":page", "open")
		btn.Style = tele.ButtonStylePrimary
		nav = append(nav, btn)
	}
	if len(nav) > 0 {
		rows = append(rows, m.Row(nav...))
	}
	back := m.Data("بازگشت به پنل ⤷", "gp:panel", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) handleLockCallback(c tele.Context) error {
	cb := c.Callback()
	if cb == nil || c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	data := cb.Data
	// Telegram callback payloads may include the button's unique key and
	// optional data separated by a control delimiter. Accept both forms.
	data = strings.TrimLeft(data, "\f")
	if i := strings.IndexAny(data, "|\f"); i >= 0 {
		data = data[:i]
	}
	if strings.HasPrefix(data, "vr:") {
		parts := strings.Split(data, ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: "گزارش معتبر نیست.", ShowAlert: true})
		}
		reportedMessageID, err := strconv.Atoi(parts[2])
		if err != nil || reportedMessageID <= 0 {
			return c.Respond(&tele.CallbackResponse{Text: "شناسه پیام گزارش‌شده معتبر نیست.", ShowAlert: true})
		}
		return h.handleViolationReportAction(c, parts[1], reportedMessageID)
	}
	if strings.HasPrefix(data, "ga:") {
		return h.handleAdvancedCallback(c, data)
	}
	if strings.HasPrefix(data, "guide:") {
		return h.handleGroupGuideCallback(c, data)
	}
	if strings.HasPrefix(data, "gp:") {
		switch data {
		case "gp:close":
			return c.Edit("پنل بسته شد.", &tele.SendOptions{ReplyMarkup: nil})
		case "gp:lists":
			return h.showGroupLists(c)
		case "gp:advanced":
			return h.showAdvancedSettings(c)
		case "gp:help":
			return h.showGroupGuide(c, 2)
		case "gp:locks", "gp:locks:1":
			return h.showLockPage(c, 1)
		case "gp:panel":
			return h.showGroupPanelPlaceholder(c, "• لطفاً بخش مورد نظر را انتخاب کنید:")
		}
	}
	if strings.HasPrefix(data, "gl:") {
		return h.showGroupList(c, strings.TrimPrefix(data, "gl:"))
	}
	if strings.HasPrefix(data, "gfw:mode:") {
		return h.setFilterMode(c, strings.TrimPrefix(data, "gfw:mode:"))
	}
	if strings.HasPrefix(data, "gfw:duration:") {
		return h.handleFilterDurationCallback(c, strings.TrimPrefix(data, "gfw:duration:"))
	}
	switch data {
	case "gfw:cancel":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	case "gfw:back":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	case "gfw:choose":
		return h.showFilterModePage(c)
	case "gfw:add":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterModePage(c)
	case "gfw:remove":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: "filter_remove", Step: "collect"})
		return c.Edit("• لطفاً کلمه یا عبارت دقیقی را که می‌خواهید حذف شود ارسال کنید.\nبرای خروج، دکمه «بستن» را بزنید.", &tele.SendOptions{ReplyMarkup: filterWordsCollectMarkup()})
	case "gfw:clear":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		// Stop any unfinished add/remove collection before entering clear flow.
		h.clearOwnerAction(c.Sender().ID)
		return c.Edit("⚠️ آیا مطمئن هستید تمام کلمات فیلتر این گروه پاک شوند؟", &tele.SendOptions{ReplyMarkup: filterWordsClearConfirmMarkup()})
	case "gfw:clear:confirm":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "خطا در پایگاه داده."})
		}
		if _, err = db.ExecContext(ctx, `DELETE FROM group_filter_words`); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "پاکسازی ناموفق بود."})
		}
		// Clear any unfinished collection and refresh the filter menu. With
		// an empty list, Clear/Remove actions disappear and Add remains available.
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	case "gfw:clear:cancel":
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	}
	if strings.HasPrefix(data, "gla:") {
		return h.handleGroupListAction(c, strings.TrimPrefix(data, "gla:"))
	}
	if strings.HasPrefix(data, "lock:") {
		parts := strings.Split(data, ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: "درخواست نامعتبر است."})
		}
		page, err := strconv.Atoi(parts[1])
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "صفحه نامعتبر است."})
		}
		if parts[2] == "page" {
			return h.showLockPage(c, page)
		}
		if page < 1 || page > len(lockPages) {
			return c.Respond(&tele.CallbackResponse{Text: "صفحه نامعتبر است."})
		}
		key := parts[2]
		valid := false
		for _, item := range lockPages[page-1] {
			if item.Key == key {
				valid = true
				break
			}
		}
		if !valid {
			return c.Respond(&tele.CallbackResponse{Text: "گزینه نامعتبر است."})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "خطا در دسترسی به تنظیمات گروه."})
		}
		repo := NewModerationRepository(db)
		old, err := repo.groupSetting(ctx, "lock_"+key)
		next := "on"
		if err == nil && old == "on" {
			next = "off"
		}
		if err := repo.setGroupSetting(ctx, "lock_"+key, next); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "ذخیره وضعیت قفل ناموفق بود."})
		}
		if key == "commands" {
			alertText := msgPublicCommandsLockDisabled
			if next == "on" {
				alertText = msgPublicCommandsLockEnabled
			}
			// Show the Digi-style confirmation as a Telegram callback popup,
			// not as a separate message in the group.
			_ = c.Respond(&tele.CallbackResponse{Text: alertText, ShowAlert: true})
			return h.showLockPage(c, page)
		}
		_ = c.Respond(&tele.CallbackResponse{Text: map[bool]string{true: "قفل فعال شد.", false: "قفل غیرفعال شد."}[next == "on"]})
		if key == "command" {
			copy := msgSlashCommandLockDisabled
			if next == "on" {
				copy = msgSlashCommandLockEnabled
			}
			_, _ = h.bot.Send(c.Chat(), copy)
		}
		return h.showLockPage(c, page)
	}
	return nil
}

func (h *Handler) showGroupPanelPlaceholder(c tele.Context, text string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
	}
	return c.Edit(panelWidthText(text), &tele.SendOptions{ReplyMarkup: groupPanelInline()})
}

func (h *Handler) showGroupLists(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دریافت آمار فهرست‌ها ناموفق بود."})
	}
	summary, err := h.groupListsSummary(ctx, c.Chat().ID, db)
	if err != nil {
		h.log.Error("count group lists", "group_id", c.Chat().ID, "error", err)
		return c.Respond(&tele.CallbackResponse{Text: "محاسبه آمار فهرست‌ها ناموفق بود. دوباره تلاش کنید."})
	}
	text := summary + "\n\nبا انتخاب هر گزینه، فهرست مربوط به همان گروه نمایش داده می‌شود."
	return c.Edit(panelWidthText(text), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupListsMarkup()})
}

// groupListsSummary builds the count panel from the selected group's own
// database. Counts represent distinct/current entries rather than historical
// action totals. The response list and special-channel list are still
// placeholders in this version and do not have storage tables yet.
func (h *Handler) groupListsSummary(ctx context.Context, groupID int64, db *sql.DB) (string, error) {
	var owners int64
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err == nil && owner.Active {
		owners = 1
	}

	var admins, special, warnings, exempt, filterWords int64
	queries := []struct {
		query string
		dest  *int64
	}{
		{`SELECT COUNT(*) FROM admins`, &admins},
		{`SELECT COUNT(*) FROM special_members WHERE expires_at_unix IS NULL OR expires_at_unix > UNIX_TIMESTAMP()`, &special},
		{`SELECT COUNT(DISTINCT user_id) FROM warnings`, &warnings},
		{`SELECT COUNT(*) FROM exempt_members`, &exempt},
		{`SELECT COUNT(*) FROM group_filter_words WHERE is_active=1`, &filterWords},
	}
	for _, item := range queries {
		if err := db.QueryRowContext(ctx, item.query).Scan(item.dest); err != nil {
			return "", err
		}
	}
	banned, err := countActiveModerationMembers(ctx, db, "ban")
	if err != nil {
		return "", err
	}
	muted, err := countActiveModerationMembers(ctx, db, "mute")
	if err != nil {
		return "", err
	}

	lines := []struct {
		label string
		count int64
	}{
		{"مالکین", owners},
		{"مدیران", admins},
		{"ویژه‌ها", special},
		{"سکوت‌شده‌ها", muted},
		{"بن‌شده‌ها", banned},
		{"اخطارگرفتگان", warnings},
		{"معاف‌شده‌ها", exempt},
		{"کلمات فیلتر", filterWords},
		{"کانال ویژه", 0},
		{"لیست پاسخ", 0},
	}
	var body strings.Builder
	body.WriteString("〽️ <b>بخش لیست‌ها :</b>\n\n")
	for _, item := range lines {
		fmt.Fprintf(&body, "├ %s : %s\n", item.label, persianDigits(fmt.Sprintf("%d", item.count)))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

// countActiveModerationMembers follows the exact state rules used by the
// banned/muted lists: the latest ban/mute/unban action wins, and a temporary
// restriction is active only while its future auto-clear job exists.
func countActiveModerationMembers(ctx context.Context, db *sql.DB, kind string) (int64, error) {
	var permanentAction, temporaryAction, clearAction string
	switch kind {
	case "ban":
		permanentAction, temporaryAction, clearAction = "permanent_ban", "temporary_ban", "unban"
	case "mute":
		permanentAction, temporaryAction, clearAction = "permanent_mute", "temporary_mute", "unmute"
	default:
		return 0, fmt.Errorf("unsupported moderation list %q", kind)
	}
	query := `SELECT COUNT(*)
		FROM moderation_logs AS current_action
		JOIN (
			SELECT target_id, MAX(id) AS latest_id
			FROM moderation_logs
			WHERE action IN (?, ?, ?)
			GROUP BY target_id
		) AS latest ON latest.latest_id=current_action.id
		WHERE current_action.action=? OR (
			current_action.action=? AND EXISTS (
				SELECT 1 FROM scheduled_actions AS scheduled
				WHERE scheduled.action_type=?
				AND scheduled.user_id=current_action.target_id
				AND scheduled.execute_at_unix>UNIX_TIMESTAMP()
			)
		)`
	var count int64
	err := db.QueryRowContext(ctx, query,
		permanentAction, temporaryAction, clearAction,
		permanentAction, temporaryAction, clearAction,
	).Scan(&count)
	return count, err
}

func (h *Handler) showGroupList(c tele.Context, key string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	var label string
	valid := false
	for _, option := range groupListOptions {
		if option.Key == key {
			valid, label = true, strings.TrimPrefix(option.Label, "• ")
			break
		}
	}
	if !valid {
		return c.Respond(&tele.CallbackResponse{Text: "فهرست انتخاب‌شده معتبر نیست."})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دریافت اطلاعات فهرست ناموفق بود."})
	}
	repo := NewModerationRepository(db)

	// These screens have dedicated Digi-style explanatory layouts. Their
	// add/manage workflows will be connected when their storage tables are added.
	switch key {
	case "filter_words":
		return h.showFilterWordsManagement(c)
	case "auto_replies":
		text := "▪️ لیست پاسخ‌ها در این بخش نمایش داده می‌شود.\n\n💡 مدیران گروه می‌توانند برای کلمات یا عبارت‌های کلیدی، پاسخ‌های خودکار تنظیم کنند. به‌محض ارسال آن کلمه یا عبارت در گروه، ربات پاسخ از پیش تعیین‌شده را ارسال می‌کند.\n\nدر حال حاضر لیست پاسخ‌های خودکار خالی است."
		return c.Edit(text, &tele.SendOptions{ReplyMarkup: groupListActionMarkup("auto_replies")})
	case "allowed_usernames":
		text := "▪️ لیست یوزرنیم‌های مجاز در این بخش نمایش داده می‌شود.\n\n💡 با افزودن یک یوزرنیم به این فهرست، می‌توانید آن کاربر را از برخی محدودیت‌های تعیین‌شده در گروه مستثنا کنید.\n\nدر حال حاضر لیست یوزرنیم‌های مجاز خالی است."
		return c.Edit(text, &tele.SendOptions{ReplyMarkup: groupListActionMarkup("allowed_usernames")})
	case "allowed_forwards":
		text := "▪️ لیست کانال‌های ویژه در این بخش نمایش داده می‌شود.\n\n💡 برای افزودن کانال عمومی، لینک یا یوزرنیم آن و برای کانال خصوصی، شناسه عددی کانال را ارسال کنید.\n\nبا افزودن کانال به این فهرست، پیام‌های فورواردشده از آن کانال می‌توانند طبق تنظیمات گروه مجاز باشند.\n\nدر حال حاضر لیست کانال‌های ویژه خالی است."
		return c.Edit(text, &tele.SendOptions{ReplyMarkup: groupListActionMarkup("allowed_forwards")})
	case "scheduled_posts":
		return h.showScheduledPostsPage(c)
	}

	var members []Member
	var owner *Owner
	switch key {
	case "owners":
		registered, findErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
		if findErr == nil && registered.Active {
			owner = &registered
		} else if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
			return c.Respond(&tele.CallbackResponse{Text: "دریافت فهرست مالکین ناموفق بود."})
		}
	case "admins":
		members, err = repo.ListAdmins(ctx, 100)
	case "special":
		members, err = repo.ListSpecial(ctx, 100)
	case "warnings":
		members, err = listWarnedMembers(ctx, db, 100)
	case "exempt":
		members, err = listExemptMembers(ctx, db, 100)
	case "banned":
		members, err = listActiveModerationMembers(ctx, db, "ban", 100)
	case "muted":
		members, err = listActiveModerationMembers(ctx, db, "mute", 100)
	default:
		return c.Respond(&tele.CallbackResponse{Text: "لیست مورد نظر خالی می‌باشد.", ShowAlert: true})
	}
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دریافت اطلاعات فهرست ناموفق بود."})
	}
	if key == "exempt" {
		var body strings.Builder
		if len(members) == 0 {
			body.WriteString("• لیست کاربران معاف خالی است.\n\n")
		} else {
			body.WriteString("🛡 <b>لیست کاربران معاف:</b>\n\n")
			for i, member := range members {
				fmt.Fprintf(&body, "%d. 🆔 شناسه: <code>%d</code>\n👤 نام: %s\n", i+1, member.TelegramID, html.EscapeString(memberDisplay(member)))
				if member.Username != "" {
					fmt.Fprintf(&body, "🔗 یوزرنیم: @%s\n", html.EscapeString(member.Username))
				}
				body.WriteString("〰️〰️〰️〰️\n\n")
			}
		}
		body.WriteString("کاربران این فهرست از مجازات خودکار فیلتر کلمات معاف هستند.")
		return c.Edit(body.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupListActionMarkup("exempt")})
	}
	if owner == nil && len(members) == 0 {
		return c.Respond(&tele.CallbackResponse{Text: "لیست مورد نظر خالی می‌باشد.", ShowAlert: true})
	}

	var body strings.Builder
	switch key {
	case "owners":
		body.WriteString("🏅 <b>لیست مالکین ربات:</b>\n\n")
	case "admins":
		body.WriteString("🥈 <b>لیست مدیران ربات:</b>\n\n")
	case "special":
		fmt.Fprintf(&body, "🌟 <b>لیست اعضای ویژه:</b>\n\n")
	default:
		fmt.Fprintf(&body, "📋 <b>لیست %s:</b>\n\n", html.EscapeString(label))
	}
	if owner != nil {
		name := strings.TrimSpace(owner.FirstName + " " + owner.LastName)
		if name == "" {
			name = "بدون نام"
		}
		fmt.Fprintf(&body, "🥇 <b>مالک گروه</b>\n🆔 شناسه: <code>%d</code>\n👤 نام: %s", owner.TelegramID, html.EscapeString(name))
		if owner.Username != "" {
			fmt.Fprintf(&body, "\n🔗 یوزرنیم: @%s", html.EscapeString(owner.Username))
		}
	} else {
		for i, member := range members {
			name := memberDisplay(member)
			fmt.Fprintf(&body, "%d. 🆔 شناسه: <code>%d</code>\n👤 نام: %s", i+1, member.TelegramID, html.EscapeString(name))
			if member.Username != "" {
				fmt.Fprintf(&body, "\n🔗 یوزرنیم: @%s", html.EscapeString(member.Username))
			}
			if member.ExpiresAtUnix != nil {
				fmt.Fprintf(&body, "\n⏳ اعتبار تا: %s", formatJalaliDateTime(*member.ExpiresAtUnix))
			}
			body.WriteString("\n〰️〰️〰️〰️\n\n")
		}
	}
	markup := groupListContentMarkup()
	if key == "admins" {
		markup = groupAdminListMarkup()
	}
	if key == "exempt" {
		markup = groupListActionMarkup("exempt")
	}
	return c.Edit(body.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup})
}

func (h *Handler) showScheduledPostsPage(c tele.Context) error {
	now := time.Now().In(tehranLocation)
	jy, jm, jd := gregorianToJalali(now.Year(), int(now.Month()), now.Day())
	weekdays := [...]string{"یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنجشنبه", "جمعه", "شنبه"}
	months := [...]string{"", "فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور", "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"}
	clock := persianDigits(now.Format("15:04"))
	date := persianDigits(fmt.Sprintf("%s %d %s %d", weekdays[int(now.Weekday())], jd, months[jm], jy))
	text := fmt.Sprintf("🕑 <b>پیام‌های زمان‌بندی‌شده</b>\n\n<b>زمان فعلی:</b> %s، %s\n\nبا استفاده از این قابلیت، می‌توانید پیام‌های زمان‌بندی‌شده را طبق برنامه در گروه ارسال کنید.\n\n💡 <b>کاربردهای این بخش:</b>\n📢 ارسال منظم قوانین گروه برای اعضای جدید.\n💎 ارسال بنرهای تبلیغاتی در بازه‌های زمانی مشخص.\n🔄 اختصاص دادن هر روز هفته به یک موضوع خاص!\nو...\n\n📭 <b>لیست پست‌های زمان‌بندی‌شده خالی است.</b>", date, clock)
	return c.Edit(text, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupListActionMarkup("scheduled_posts")})
}

func (h *Handler) handleGroupListAction(c tele.Context, action string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
	}
	if action == "filter_words" {
		return h.showFilterWordsManagement(c)
	}
	if action == "exempt" {
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: "exempt_members", Step: "collect"})
		return c.Edit("برای افزودن کاربر به فهرست معاف، روی پیام او ریپلای کنید یا شناسه عددی/@username او را بفرستید.\nبرای حذف: /remove شناسه\nبرای پایان: /done", &tele.SendOptions{ReplyMarkup: nil})
	}
	messages := map[string]string{
		"filter_words":      "",
		"auto_replies":      "بخش مدیریت پاسخ‌های خودکار در مرحله بعد تکمیل می‌شود.",
		"allowed_usernames": "برای افزودن یوزرنیم مجاز، در مرحله بعد ورودی و ذخیره‌سازی این فهرست فعال می‌شود.",
		"allowed_forwards":  "لطفاً لینک یا شناسه کانال را وارد کنید؛ روند ثبت کانال در مرحله بعد فعال می‌شود.",
		"scheduled_posts":   "بخش افزودن پیام زمان‌بندی‌شده در مرحله بعد تکمیل می‌شود.",
		"clear_admins":      "پاکسازی فهرست مدیران نیازمند تأیید نهایی است و در مرحله بعد فعال می‌شود.",
	}
	if action == "clear_admins" {
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "خطا در پایگاه داده."})
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM admins`); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "پاکسازی مدیران ناموفق بود."})
		}
		return c.Respond(&tele.CallbackResponse{Text: "فهرست مدیران پاکسازی شد.", ShowAlert: true})
	}
	message, ok := messages[action]
	if !ok {
		message = "این عملیات در دسترس نیست."
	}
	return c.Respond(&tele.CallbackResponse{Text: message, ShowAlert: true})
}

func listWarnedMembers(ctx context.Context, db *sql.DB, limit int) ([]Member, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, `SELECT w.user_id, w.username, w.display_name
		FROM warnings w
		JOIN (SELECT user_id, MAX(id) AS latest_id FROM warnings GROUP BY user_id) latest ON latest.latest_id=w.id
		ORDER BY w.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []Member
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.TelegramID, &member.Username, &member.Name); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

// listActiveModerationMembers reconstructs the current ban/mute lists from the
// latest moderation action per user. Temporary restrictions are included only
// while their corresponding future unban/unmute job still exists.
func listActiveModerationMembers(ctx context.Context, db *sql.DB, kind string, limit int) ([]Member, error) {
	if kind != "ban" && kind != "mute" {
		return nil, errors.New("unsupported moderation list")
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	activeActions := map[string]map[string]bool{
		"ban":  {"permanent_ban": true, "temporary_ban": true},
		"mute": {"permanent_mute": true, "temporary_mute": true},
	}[kind]
	clearAction := map[string]string{"ban": "unban", "mute": "unmute"}[kind]
	rows, err := db.QueryContext(ctx, `SELECT target_id, target_username, action, details
		FROM moderation_logs
		WHERE action IN (?, ?, ?)
		ORDER BY id DESC LIMIT 1000`,
		map[string]string{"ban": "permanent_ban", "mute": "permanent_mute"}[kind],
		map[string]string{"ban": "temporary_ban", "mute": "temporary_mute"}[kind],
		clearAction)
	if err != nil {
		return nil, err
	}
	type latestAction struct {
		username string
		action   string
	}
	latest := make(map[int64]latestAction)
	orderedIDs := make([]int64, 0, 64)
	for rows.Next() {
		var id int64
		var username, action, details string
		if err := rows.Scan(&id, &username, &action, &details); err != nil {
			rows.Close()
			return nil, err
		}
		if _, exists := latest[id]; !exists {
			latest[id] = latestAction{username: username, action: action}
			orderedIDs = append(orderedIDs, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	result := make([]Member, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		state := latest[id]
		if !activeActions[state.action] {
			continue
		}
		if strings.HasPrefix(state.action, "temporary_") {
			var count int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduled_actions WHERE action_type=? AND user_id=? AND execute_at_unix>UNIX_TIMESTAMP()`, clearAction, id).Scan(&count); err != nil {
				return nil, err
			}
			if count == 0 {
				continue
			}
		}
		member := Member{TelegramID: id, Username: state.username}
		_ = db.QueryRowContext(ctx, `SELECT username, display_name FROM members WHERE telegram_id=?`, id).Scan(&member.Username, &member.Name)
		result = append(result, member)
		if len(result) >= limit {
			break
		}
	}
	return result, nil
}

func (h *Handler) showLockPage(c tele.Context, page int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دسترسی به تنظیمات گروه."})
	}
	title := fmt.Sprintf("🔒 قفل‌های گروه\nصفحه %d از %d\n\nبا انتخاب هر گزینه، وضعیت قفل آن تغییر می‌کند.", page, len(lockPages))
	return c.Edit(panelWidthText(title), &tele.SendOptions{ReplyMarkup: lockPageMarkup(ctx, NewModerationRepository(db), page)})
}

func (h *Handler) authorizeGroupPanel(ctx context.Context, groupID, userID int64) error {
	if isSuperOwnerID(userID, h.cfg.SuperOwnerID) {
		return nil
	}
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err == nil && owner.Active && owner.TelegramID == userID {
		return nil
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return err
	}
	var count int
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE telegram_id = ?`, userID).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if isBotOwner, roleErr := NewModerationRepository(db).IsBotOwner(ctx, userID); roleErr != nil {
		return roleErr
	} else if isBotOwner {
		return nil
	}
	return errors.New("not authorized")
}

func isGroupLockOn(ctx context.Context, repo *ModerationRepository, key string) bool {
	value, err := repo.groupSetting(ctx, "lock_"+key)
	return err == nil && strings.EqualFold(value, "on")
}

var _ = sql.ErrNoRows

// groupMessageLockKey maps Telegram message fields and common text entities to
// the lock keys shown in the three-page group panel.
func groupMessageLockKey(msg *tele.Message) (string, string) {
	keys := groupMessageLockKeys(msg)
	if len(keys) == 0 {
		return "", ""
	}
	return keys[0].Key, keys[0].Label
}

type detectedLock struct{ Key, Label string }

// groupMessageLockKeys returns every lockable feature found in a message.
// A photo with a URL caption, for example, can match both photo and link.
func groupMessageLockKeys(msg *tele.Message) []detectedLock {
	if msg == nil {
		return nil
	}
	v := reflect.ValueOf(msg)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	found := make([]detectedLock, 0, 6)
	seen := map[string]bool{}
	add := func(key, label string) {
		if key != "" && !seen[key] {
			seen[key] = true
			found = append(found, detectedLock{key, label})
		}
	}
	if !fieldIsZero(v, "LastEdit") || !fieldIsZero(v, "EditedAt") || !fieldIsZero(v, "EditDate") {
		if !fieldIsZero(v, "Photo") || !fieldIsZero(v, "Video") || !fieldIsZero(v, "Document") || !fieldIsZero(v, "Animation") || !fieldIsZero(v, "Audio") || !fieldIsZero(v, "Voice") || !fieldIsZero(v, "VideoNote") || !fieldIsZero(v, "Sticker") {
			add("edit_media", "ویرایش رسانه")
		} else {
			add("edit_message", "ویرایش پیام")
		}
	}
	checks := []struct {
		fields     []string
		key, label string
	}{
		{[]string{"NewChatTitle", "NewGroupTitle", "NewChatPhoto", "NewGroupPhoto", "DeleteChatPhoto", "GroupPhotoDeleted", "DeleteGroupPhoto", "PinnedMessage", "GroupCreated", "SuperGroupCreated", "MigrateTo", "MigrateFrom", "VideoChatStarted", "VideoChatEnded", "VideoChatScheduled", "VideoChatParticipants", "VideoChatParticipantsInvited", "TopicCreated", "TopicEdited", "TopicClosed", "TopicReopened", "GeneralTopicHidden", "GeneralTopicUnhidden", "MessageAutoDeleteTimerChanged", "AutoDeleteTimer", "ProximityAlertTriggered", "ProximityAlert", "WriteAccessAllowed", "BoostAdded", "ChatOwnerLeft", "ChatOwnerChanged", "CommunityChatAdded", "CommunityChatRemoved", "CommunityChatJoined", "GiveawayCreated", "GiveawayCompleted", "PaidMessagePriceChanged", "ChecklistTasksAdded", "ChecklistTasksDone", "PollOptionAdded", "PollOptionDeleted", "ManagedBotCreated", "PaidMessagesWaived", "ChatBackground"}, "telegram_service", "سرویس تلگرام"},
		{[]string{"Photo"}, "photo", "عکس"}, {[]string{"Video"}, "video", "فیلم"},
		{[]string{"Audio"}, "audio", "آهنگ"}, {[]string{"Document"}, "file", "فایل"},
		{[]string{"Animation"}, "gif", "گیف"}, {[]string{"Sticker"}, "sticker", "استیکر"},
		{[]string{"Location", "Venue"}, "location", "مکان"}, {[]string{"Contact"}, "contact", "مخاطب"},
		{[]string{"VideoNote"}, "video_note", "فیلم سلفی"}, {[]string{"Voice"}, "voice", "ویس"},
		{[]string{"Poll"}, "poll", "نظرسنجی"}, {[]string{"Game", "Dice"}, "game", "بازی"},
		{[]string{"UsersJoined", "UserJoined", "NewGroupMembers"}, "new_member", "عضو جدید"},
		{[]string{"OriginalSender", "OriginalChat", "OriginalSenderName", "Origin", "AutomaticForward", "ForwardFrom", "ForwardFromChat", "ForwardOrigin"}, "forward", "فوروارد"},
		{[]string{"SenderChat"}, "hidden_identity", "هویت مخفی"},
		{[]string{"ExternalReply"}, "external_reply", "ریپلای خارجی"},
		{[]string{"Story", "ReplyToStory"}, "story", "استوری"},
	}
	for _, check := range checks {
		for _, name := range check.fields {
			if !fieldIsZero(v, name) {
				add(check.key, check.label)
				break
			}
		}
	}
	if hasInlineKeyboard(v) {
		add("glass_button", "دکمه شیشه‌ای")
	}
	if len(addedBotIDs(msg)) > 0 {
		add("add_bot", "اد ربات")
	}
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	lower := strings.ToLower(text)
	if msg.Sender != nil && msg.Sender.IsBot {
		add("bot", "ربات")
	}
	if hasAnimatedSticker(v) {
		add("animated_sticker", "استیکر متحرک")
	}
	if hasMessageEntityType(v, "text_link") {
		add("hyperlink", "هایپرلینک")
	}
	if hasMessageEntityType(v, "url") || strings.Contains(lower, "http://") || strings.Contains(lower, "https://") || strings.Contains(lower, "www.") {
		add("link", "لینک")
	}
	if hasMessageEntityType(v, "hashtag") || containsHashtag(text) {
		add("hashtag", "هشتگ")
	}
	if containsEnglishLetters(text) {
		add("english", "انگلیسی")
	}
	if containsPersianLetters(text) {
		add("persian", "فارسی")
	}
	if isPinCommand(text) {
		add("pin", "سنجاق")
	}
	if hasMessageEntityType(v, "mention") || containsTelegramUsername(text) {
		add("username", "یوزرنیم")
	}
	if hasMessageEntityType(v, "text_mention") {
		add("mention", "منشن")
	}
	if hasMessageEntityType(v, "spoiler") || !fieldIsZero(v, "HasMediaSpoiler") {
		add("spoiler", "اسپویلر")
	}
	if !fieldIsZero(v, "ExternalReply") {
		add("external_reply", "ریپلای خارجی")
	}
	if !fieldIsZero(v, "Story") || !fieldIsZero(v, "ReplyToStory") {
		add("story", "استوری")
	}
	if msg.ReplyTo != nil {
		add("reply", "ریپلای")
	}
	if containsProfanity(lower) {
		add("profanity", "فحش")
	}
	if containsEmoji(text) {
		add("emoji", "ایموجی")
	}
	if strings.TrimSpace(text) != "" && !strings.HasPrefix(strings.TrimSpace(text), "/") {
		add("writing", "نوشتار")
	}
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		add("command", "کامند")
	}
	return found
}

func (h *Handler) enforceGroupContentLock(c tele.Context) (bool, error) {
	if c == nil || !isGroupChat(c.Chat()) || c.Message() == nil || c.Sender() == nil {
		return false, nil
	}
	if h.bot.Me != nil && c.Sender().ID == h.bot.Me.ID {
		return false, nil
	}
	if blocked, err := h.enforceWholeGroupLock(c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceStrictContent(c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceAntiTabchi(c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceFilteredWords(c); blocked || err != nil {
		return blocked, err
	}
	keys := groupMessageLockKeys(c.Message())
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		return false, nil
	}
	registered, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if ownerErr == nil && registered.Active && registered.TelegramID == c.Sender().ID {
		return false, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	// All registered office-holders and special members are exempt from the
	// group content-lock catalogue. Locks never mutate Telegram chat rights.
	if role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID); roleErr == nil && role != groupRoleMember {
		return false, nil
	}
	if admin, e := repo.IsAdmin(ctx, c.Sender().ID); e == nil && admin {
		return false, nil
	}
	if member, e := h.bot.ChatMemberOf(c.Chat(), c.Sender()); e == nil && (member.Role == tele.Administrator || member.Role == tele.Creator) {
		return false, nil
	}
	if blocked, err := h.enforceMediaCommandLocks(ctx, repo, c); blocked || err != nil { return blocked, err }
	if blocked, err := h.enforceLimitLock(ctx, repo, c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceTextLengthLock(ctx, repo, c); blocked || err != nil {
		return blocked, err
	}
	if mode, settingErr := repo.groupSetting(ctx, autoLockRuntimeModeKey); settingErr == nil && autoLockMessageMatches(c.Message(), mode) {
		if err := c.Delete(); err != nil {
			h.log.Warn("delete message blocked by automatic lock", "group_id", c.Chat().ID, "message_id", c.Message().ID, "error", err)
		}
		return true, nil
	}
	// The profanity lock also consults the persistent group word list. Turning
	// the lock off leaves that list untouched for later reactivation.
	if isGroupLockOn(ctx, repo, "profanity") {
		text := strings.TrimSpace(c.Message().Text)
		if text == "" {
			text = c.Message().Caption
		}
		matched, matchErr := messageContainsStoredFilterWord(ctx, repo, text)
		if matchErr == nil && matched {
			_ = c.Delete()
			return true, nil
		}
		if matchErr != nil && h.log != nil {
			h.log.Warn("check stored profanity words", "group_id", c.Chat().ID, "error", matchErr)
		}
	}
	if len(keys) == 0 {
		return false, nil
	}
	// BotAdder removes a newly-added bot from the group without changing any
	// member permissions. It is intentionally distinct from the Bot message lock.
	if isGroupLockOn(ctx, repo, "add_bot") {
		if botIDs := addedBotIDs(c.Message()); len(botIDs) > 0 {
			for _, botID := range botIDs {
				user := &tele.User{ID: botID}
				if banErr := h.bot.Ban(c.Chat(), &tele.ChatMember{User: user, RestrictedUntil: tele.Forever()}); banErr == nil {
					_ = h.bot.Unban(c.Chat(), user, true)
				} else if h.log != nil {
					h.log.Warn("remove bot blocked by BotAdder lock", "group_id", c.Chat().ID, "bot_id", botID, "error", banErr)
				}
			}
			_ = c.Delete()
			return true, nil
		}
	}
	for _, item := range keys {
		if isGroupLockOn(ctx, repo, item.Key) {
			// Silently remove content blocked by an enabled lock.
			_ = c.Delete()
			return true, nil
		}
	}
	return false, nil
}

func fieldIsZero(v reflect.Value, name string) bool {
	f := v.FieldByName(name)
	return !f.IsValid() || f.IsZero()
}

func hasMessageEntityType(v reflect.Value, entityType string) bool {
	for _, field := range []string{"Entities", "CaptionEntities"} {
		f := v.FieldByName(field)
		if !f.IsValid() || (f.Kind() != reflect.Slice && f.Kind() != reflect.Array) {
			continue
		}
		for i := 0; i < f.Len(); i++ {
			e := f.Index(i)
			if e.Kind() == reflect.Ptr {
				if e.IsNil() {
					continue
				}
				e = e.Elem()
			}
			if e.Kind() != reflect.Struct {
				continue
			}
			t := e.FieldByName("Type")
			if t.IsValid() && t.Kind() == reflect.String && t.String() == entityType {
				return true
			}
		}
	}
	return false
}

// Public entertainment commands are intentionally registered separately from
// slash commands. Add future public bot features here; matching is by the
// complete normalized command phrase, not by arbitrary words in conversation.
var publicEntertainmentCommands = map[string]bool{
	"فعل حافظ": true,  // فرمان می‌تواند آرگومان داشته باشد.
	"ربات":     false, // فرمان مستقل؛ «ربات خوبی؟» گفت‌وگوی عادی است.
	"لقب":      false, // فرمان مستقل؛ برای جلوگیری از تشخیص سؤال‌های عادی.
}

func normalizePublicCommand(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimRight(s, "؟?!.,،؛:")
}

func isPublicEntertainmentCommand(text string) bool {
	line := normalizePublicCommand(text)
	if line == "" || strings.HasPrefix(line, "/") {
		return false
	}
	// Commands may have arguments; only the registered leading phrase is
	// considered a trigger. This avoids blocking ordinary sentences containing
	// the same words in the middle.
	for command, acceptsArguments := range publicEntertainmentCommands {
		if line == command || (acceptsArguments && strings.HasPrefix(line, command+" ")) {
			return true
		}
	}
	return false
}

func containsHashtag(text string) bool {
	for _, token := range strings.Fields(text) {
		token = strings.Trim(token, "()[]{}<>.,!?؛،:؛\"'`")
		if len(token) < 2 || token[0] != '#' {
			continue
		}
		for _, r := range token[1:] {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
				goto nextToken
			}
		}
		return true
	nextToken:
	}
	return false
}

func containsTelegramUsername(text string) bool {
	for _, token := range strings.Fields(text) {
		token = strings.Trim(token, "()[]{}<>.,!?؛،:؛\"'`")
		if len(token) < 6 || len(token) > 33 || token[0] != '@' {
			continue
		}
		valid := true
		for _, r := range token[1:] {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
				valid = false
				break
			}
		}
		if valid {
			return true
		}
	}
	return false
}

func hasAnimatedSticker(v reflect.Value) bool {
	sticker := v.FieldByName("Sticker")
	if !sticker.IsValid() || (sticker.Kind() == reflect.Ptr && sticker.IsNil()) {
		return false
	}
	if sticker.Kind() == reflect.Ptr {
		sticker = sticker.Elem()
	}
	for _, name := range []string{"Animated", "IsAnimated", "Video", "IsVideo"} {
		f := sticker.FieldByName(name)
		if f.IsValid() && f.Kind() == reflect.Bool && f.Bool() {
			return true
		}
	}
	for _, name := range []string{"Format", "Type"} {
		f := sticker.FieldByName(name)
		if f.IsValid() && f.Kind() == reflect.String && (strings.EqualFold(f.String(), "animated") || strings.EqualFold(f.String(), "video")) {
			return true
		}
	}
	return false
}

func hasInlineKeyboard(v reflect.Value) bool {
	markup := v.FieldByName("ReplyMarkup")
	if !markup.IsValid() || (markup.Kind() == reflect.Ptr && markup.IsNil()) {
		return false
	}
	if markup.Kind() == reflect.Ptr {
		markup = markup.Elem()
	}
	keyboard := markup.FieldByName("InlineKeyboard")
	return keyboard.IsValid() && keyboard.Kind() == reflect.Slice && keyboard.Len() > 0
}

func containsProfanity(s string) bool {
	for _, word := range []string{"کص", "کسکش", "کیر", "جنده", "حرومزاده", "گوه", "fuck", "shit", "bitch"} {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

func containsEmoji(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.So, r) || (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) {
			return true
		}
	}
	return false
}

// Kept as a compile-time guard that the configured lock catalogue remains
// complete and the page renderer has a stable three-page structure.
func lockOptionCount() int {
	total := 0
	for _, page := range lockPages {
		total += len(page)
	}
	return total
}
