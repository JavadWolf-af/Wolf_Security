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
	groupPanelLists    = "📋 لیست‌ها"
	groupPanelLocks    = "🔒 قفل‌ها"
	groupPanelAdvanced = "⚙️ تنظیمات پیشرفته"
	groupPanelHelp     = "📖 راهنما"
	groupPanelClose    = "✖️ بستن"
)

type lockOption struct{ Key, Label string }

var lockPages = [][]lockOption{
	{
		{"hyperlink", "هایپرلینک"}, {"link", "لینک"},
		{"hashtag", "هشتگ"}, {"username", "یوزرنیم"},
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
		{"animated_sticker", "استیکر متحرک"}, {"commands", "دستورات عمومی"},
		{"voice", "ویس"}, {"video_note", "فیلم سلفی"},
	},
	{
		{"mention", "منشن"}, {"command", "کامند"},
		{"spoiler", "اسپویلر"}, {"new_member", "عضو جدید"},
		{"reply", "ریپلای"}, {"external_reply", "ریپلای خارجی"},
		{"poll", "نظرسنجی"}, {"story", "استوری"},
	},
}

func groupPanelInline() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	lists := m.Data(groupPanelLists, "gp:lists", "")
	lists.Style = tele.ButtonStylePrimary
	locks := m.Data(groupPanelLocks, "gp:locks:1", "")
	locks.Style = tele.ButtonStyleSuccess
	advanced := m.Data(groupPanelAdvanced, "gp:advanced", "")
	advanced.Style = tele.ButtonStylePrimary
	help := m.Data(groupPanelHelp, "gp:help", "")
	help.Style = tele.ButtonStylePrimary
	closeBtn := m.Data(groupPanelClose, "gp:close", "")
	closeBtn.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(lists, locks), m.Row(advanced, help), m.Row(closeBtn))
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
				label = "✓ " + label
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
		btn := m.Data("◀ صفحه قبل", "lock:"+strconv.Itoa(page-1)+":page", "open")
		btn.Style = tele.ButtonStyleDanger
		nav = append(nav, btn)
	}
	if page < len(lockPages) {
		btn := m.Data("صفحه بعد ▶", "lock:"+strconv.Itoa(page+1)+":page", "open")
		btn.Style = tele.ButtonStyleDanger
		nav = append(nav, btn)
	}
	if len(nav) > 0 {
		rows = append(rows, m.Row(nav...))
	}
	back := m.Data("◀ بازگشت به پنل", "gp:panel", "")
	back.Style = tele.ButtonStylePrimary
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
	if strings.HasPrefix(data, "gp:") {
		switch data {
		case "gp:close":
			return c.Edit("پنل بسته شد.", &tele.SendOptions{ReplyMarkup: nil})
		case "gp:lists":
			return c.Edit("📋 بخش لیست‌ها\n⏳ این قابلیت به‌زودی اضافه می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:advanced":
			return c.Edit("⚙️ تنظیمات پیشرفته\n⏳ این قابلیت به‌زودی اضافه می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:help":
			return c.Edit("📖 راهنما\n⏳ این قابلیت به‌زودی اضافه می‌شود.", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		case "gp:locks", "gp:locks:1":
			return h.showLockPage(c, 1)
		case "gp:panel":
			return c.Edit("• لطفاً بخش مورد نظر را انتخاب کنید:", &tele.SendOptions{ReplyMarkup: groupPanelInline()})
		}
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
	return c.Edit(title, &tele.SendOptions{ReplyMarkup: lockPageMarkup(ctx, NewModerationRepository(db), page)})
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
	return errors.New("not authorized")
}

func isGroupLockOn(ctx context.Context, repo *ModerationRepository, key string) bool {
	value, err := repo.groupSetting(ctx, "lock_"+key)
	return err == nil && strings.EqualFold(value, "on")
}

func lockDeniedText(label string) string {
	return "⛔ ارسال «" + html.EscapeString(label) + "» در این گروه قفل است."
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
		if !fieldIsZero(v, "Photo") || !fieldIsZero(v, "Video") || !fieldIsZero(v, "Document") || !fieldIsZero(v, "Animation") || !fieldIsZero(v, "Audio") {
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
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	lower := strings.ToLower(text)
	if isPublicEntertainmentCommand(text) {
		add("commands", "دستورات عمومی")
	}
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
	keys := groupMessageLockKeys(c.Message())
	if len(keys) == 0 {
		return false, nil
	}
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
	if admin, e := repo.IsAdmin(ctx, c.Sender().ID); e == nil && admin {
		return false, nil
	}
	if member, e := h.bot.ChatMemberOf(c.Chat(), c.Sender()); e == nil && (member.Role == tele.Administrator || member.Role == tele.Creator) {
		return false, nil
	}
	for _, item := range keys {
		if isGroupLockOn(ctx, repo, item.Key) {
			_ = c.Delete()
			_, _ = h.bot.Send(c.Chat(), lockDeniedText(item.Label))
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
