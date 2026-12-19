package main

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"

	tele "gopkg.in/telebot.v4"
)

type groupLockCommand struct {
	Key       string
	Label     string
	Persian   []string
	English   []string
}

// The command aliases below come from the group-lock guide. Public/general
// commands are deliberately excluded; every alias updates the same lock_
// setting used by the corresponding group-panel button.
var groupLockCommands = []groupLockCommand{
	{Key: "link", Label: "لینک", Persian: []string{"لینک"}, English: []string{"Link"}},
	{Key: "hyperlink", Label: "هایپرلینک", Persian: []string{"هایپر", "هایپرلینک"}, English: []string{"Hyper"}},
	{Key: "username", Label: "یوزرنیم", Persian: []string{"یوزرنیم"}, English: []string{"Username"}},
	{Key: "hashtag", Label: "هشتگ", Persian: []string{"هشتگ"}, English: []string{"Hashtag"}},
	{Key: "english", Label: "انگلیسی", Persian: []string{"انگلیسی"}, English: []string{"English"}},
	{Key: "persian", Label: "فارسی", Persian: []string{"فارسی"}, English: []string{"Persian"}},
	{Key: "writing", Label: "نوشتار", Persian: []string{"متن"}, English: []string{"Text"}},
	{Key: "profanity", Label: "فحش", Persian: []string{"فحش"}, English: []string{"badword"}},
	{Key: "game", Label: "بازی", Persian: []string{"بازی"}, English: []string{"Game"}},
	{Key: "telegram_service", Label: "سرویس تلگرام", Persian: []string{"سرویس تلگرام"}, English: []string{"TgService"}},
	{Key: "glass_button", Label: "دکمه شیشه‌ای", Persian: []string{"اینلاین", "دکمه شیشه‌ای"}, English: []string{"Inline"}},
	{Key: "bot", Label: "ربات", Persian: []string{"ربات"}, English: []string{"Bot"}},
	{Key: "add_bot", Label: "اد ربات", Persian: []string{"اد ربات"}, English: []string{"BotAdder"}},
	{Key: "forward", Label: "فوروارد", Persian: []string{"فروارد", "فوروارد"}, English: []string{"Forward"}},
	{Key: "emoji", Label: "ایموجی", Persian: []string{"ایموجی"}, English: []string{"Emoji"}},
	{Key: "edit_message", Label: "ویرایش پیام", Persian: []string{"ویرایش", "ویرایش پیام"}, English: []string{"Edit"}},
	{Key: "edit_media", Label: "ویرایش رسانه", Persian: []string{"ویرایش رسانه"}, English: []string{"EditMedia"}},
	{Key: "photo", Label: "عکس", Persian: []string{"عکس"}, English: []string{"Photo"}},
	{Key: "sticker", Label: "استیکر", Persian: []string{"استیکر"}, English: []string{"Sticker"}},
	{Key: "animated_sticker", Label: "استیکر متحرک", Persian: []string{"استیکر متحرک"}, English: []string{"AnimatedSticker"}},
	{Key: "gif", Label: "گیف", Persian: []string{"گیف"}, English: []string{"Gif"}},
	{Key: "location", Label: "مکان", Persian: []string{"مکان"}, English: []string{"Location"}},
	{Key: "contact", Label: "مخاطب", Persian: []string{"مخاطب"}, English: []string{"Contact"}},
	{Key: "file", Label: "فایل", Persian: []string{"فایل"}, English: []string{"Document"}},
	{Key: "pin", Label: "سنجاق", Persian: []string{"سنجاق"}, English: []string{"Pin"}},
	{Key: "command", Label: "کامند", Persian: []string{"کامند"}, English: []string{"Commend"}},
	{Key: "spoiler", Label: "اسپویلر", Persian: []string{"اسپویلر"}, English: []string{"Spoiler"}},
	{Key: "video", Label: "فیلم", Persian: []string{"فیلم"}, English: []string{"Video"}},
	{Key: "video_note", Label: "فیلم سلفی", Persian: []string{"فیلم سلفی"}, English: []string{"VideoNote"}},
	{Key: "audio", Label: "آهنگ", Persian: []string{"آهنگ"}, English: []string{"Audio"}},
	{Key: "voice", Label: "ویس", Persian: []string{"ویس"}, English: []string{"Voice"}},
}

func normalizeGroupLockCommand(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(normalizeTelegramDigits(raw)))
	return strings.Join(strings.Fields(raw), " ")
}

func parseGroupLockCommand(raw string) (key, label string, enabled, matched bool) {
	command := normalizeGroupLockCommand(raw)
	for _, item := range groupLockCommands {
		for _, alias := range item.Persian {
			if command == normalizeGroupLockCommand("قفل "+alias) {
				return item.Key, item.Label, true, true
			}
			if command == normalizeGroupLockCommand("بازکردن "+alias) {
				return item.Key, item.Label, false, true
			}
		}
		for _, alias := range item.English {
			if command == normalizeGroupLockCommand("lock "+alias) {
				return item.Key, item.Label, true, true
			}
			if command == normalizeGroupLockCommand("unlock "+alias) {
				return item.Key, item.Label, false, true
			}
		}
	}
	return "", "", false, false
}

// handleGroupLockCommand changes only the database setting shared with the
// panel. It never calls Telegram restriction/permission APIs.
func (h *Handler) handleGroupLockCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	// Whole-group lock commands share this dispatcher with individual lock commands.
	if handled, err := h.handleWholeGroupLockCommand(c); handled || err != nil {
		return handled, err
	}
	key, label, enabled, matched := parseGroupLockCommand(c.Message().Text)
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, "⛔ فقط مالک سازنده، مالک گروه و مالک ربات می‌توانند وضعیت قفل‌ها را تغییر دهند.")
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, "❌ دسترسی به تنظیمات گروه ناموفق بود.")
	}
	value := "off"
	status := "غیرفعال"
	if enabled {
		value = "on"
		status = "فعال"
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "lock_"+key, value); err != nil {
		return true, h.replyGroup(c, "❌ ذخیره وضعیت قفل ناموفق بود.")
	}
	message := fmt.Sprintf("🎉 قفل %s %s گردید 🧊\n", label, status)
	if enabled {
		message += "🔐 امنیت گروه با موفقیت به‌روزرسانی شد."
	} else {
		message += "🔓 محدودیت این قابلیت برداشته شد."
	}
	return true, h.replyGroup(c, message)
}

func containsPersianLetters(value string) bool {
	for _, r := range value {
		if unicode.Is(unicode.Arabic, r) {
			return true
		}
	}
	return false
}

// messageContainsStoredFilterWord reads the group's persistent word list. The
// caller gates this check with lock_profanity, so disabling that lock never
// deletes or deactivates any stored words.
func messageContainsStoredFilterWord(ctx context.Context, repo *ModerationRepository, message string) (bool, error) {
	if repo == nil || repo.db == nil || strings.TrimSpace(message) == "" {
		return false, nil
	}
	var count int
	err := repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_filter_words
		WHERE is_active=1 AND word<>'' AND LOCATE(LOWER(word), LOWER(?))>0`, message).Scan(&count)
	return count > 0, err
}

// Pin is a command-only lock. It intentionally does not inspect Telegram
// pinned-message service events, so linked-channel auto-unpin behavior remains
// a separate feature.
func isPinCommand(value string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(value)))
	if len(fields) == 0 {
		return false
	}
	first := strings.Trim(fields[0], ".,!?؛،:()[]{}")
	if at := strings.IndexByte(first, '@'); at >= 0 {
		first = first[:at]
	}
	return first == "سنجاق" || first == "پین" || first == "pin" || first == "/pin"
}

// addedBotIDs extracts newly joined bot IDs from Telebot service-message
// fields without depending on a particular pointer/slice representation.
func addedBotIDs(msg *tele.Message) []int64 {
	if msg == nil {
		return nil
	}
	value := reflect.ValueOf(msg)
	if value.Kind() == reflect.Ptr {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	seen := make(map[int64]bool)
	var ids []int64
	for _, fieldName := range []string{"NewGroupMembers", "UsersJoined", "UserJoined"} {
		field := value.FieldByName(fieldName)
		if !field.IsValid() {
			continue
		}
		for field.Kind() == reflect.Ptr {
			if field.IsNil() {
				break
			}
			field = field.Elem()
		}
		if !field.IsValid() || (field.Kind() != reflect.Slice && field.Kind() != reflect.Array) {
			continue
		}
		for i := 0; i < field.Len(); i++ {
			user := field.Index(i)
			for user.Kind() == reflect.Ptr {
				if user.IsNil() {
					break
				}
				user = user.Elem()
			}
			if !user.IsValid() || user.Kind() != reflect.Struct {
				continue
			}
			isBot := user.FieldByName("IsBot")
			id := user.FieldByName("ID")
			if !isBot.IsValid() || isBot.Kind() != reflect.Bool || !isBot.Bool() || !id.IsValid() {
				continue
			}
			var userID int64
			switch id.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				userID = id.Int()
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				userID = int64(id.Uint())
			}
			if userID > 0 && !seen[userID] {
				seen[userID] = true
				ids = append(ids, userID)
			}
		}
	}
	return ids
}
