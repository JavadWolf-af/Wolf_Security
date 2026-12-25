package app

import (
	"context"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Source: lock_commands.go
type groupLockCommand struct {
	Key     string
	Label   string
	Persian []string
	English []string
}

// The command aliases below come from the group-lock guide. Public/general
// commands are deliberately excluded; every alias updates the same lock_
// setting used by the corresponding group-panel button.
var groupLockCommands = []groupLockCommand{
	{Key: "link", Label: msgCentralized424324FC76C7837E, Persian: []string{msgCentralized424324FC76C7837E}, English: []string{"Link"}},
	{Key: "hyperlink", Label: msgCentralized412C34EA7354BB91, Persian: []string{msgCentralized8CBE0F60DF185F7E, msgCentralized412C34EA7354BB91}, English: []string{"Hyper"}},
	{Key: "username", Label: msgCentralized9BAD363049A82BFD, Persian: []string{msgCentralized9BAD363049A82BFD}, English: []string{"Username"}},
	{Key: "hashtag", Label: msgCentralizedEA5A673F13FFE7B9, Persian: []string{msgCentralizedEA5A673F13FFE7B9}, English: []string{"Hashtag"}},
	{Key: "english", Label: msgCentralized4445C2273CB50448, Persian: []string{msgCentralized4445C2273CB50448}, English: []string{"English"}},
	{Key: "persian", Label: msgCentralizedDE0ED5AB1A936C27, Persian: []string{msgCentralizedDE0ED5AB1A936C27}, English: []string{"Persian"}},
	{Key: "writing", Label: msgCentralized7BBA8F6E7D71582D, Persian: []string{msgCentralized57F7ADE8A3F57E3E}, English: []string{"Text"}},
	{Key: "profanity", Label: msgCentralized20A0A309949E0A25, Persian: []string{msgCentralized20A0A309949E0A25}, English: []string{"badword"}},
	{Key: "game", Label: msgCentralizedF9CD1792ED201C14, Persian: []string{msgCentralizedF9CD1792ED201C14}, English: []string{"Game"}},
	{Key: "telegram_service", Label: msgCentralizedD9F487013712D05A, Persian: []string{msgCentralizedD9F487013712D05A}, English: []string{"TgService"}},
	{Key: "glass_button", Label: msgCentralized1BDACCD728342E11, Persian: []string{msgCentralizedE108EEFEE41CCFCB, msgCentralized1BDACCD728342E11}, English: []string{"Inline"}},
	{Key: "bot", Label: msgCentralizedD8D103FF7A7FEEC9, Persian: []string{msgCentralizedD8D103FF7A7FEEC9}, English: []string{"Bot"}},
	{Key: "add_bot", Label: msgCentralizedEC7CDA93DCEC3385, Persian: []string{msgCentralizedEC7CDA93DCEC3385}, English: []string{"BotAdder"}},
	{Key: "forward", Label: msgCentralized2907542A95BD340C, Persian: []string{msgCentralized2A852C7A06E163CC, msgCentralized2907542A95BD340C}, English: []string{"Forward"}},
	{Key: "emoji", Label: msgCentralizedB0421CE3FF21A48B, Persian: []string{msgCentralizedB0421CE3FF21A48B}, English: []string{"Emoji"}},
	{Key: "edit_message", Label: msgCentralized2EB405506C6558D1, Persian: []string{msgCentralized630BCF204FB5CE4D, msgCentralized2EB405506C6558D1}, English: []string{"Edit"}},
	{Key: "edit_media", Label: msgCentralized6D3F4ECBA4A8805B, Persian: []string{msgCentralized6D3F4ECBA4A8805B}, English: []string{"EditMedia"}},
	{Key: "photo", Label: msgCentralized3AFE16EF2D35BB7A, Persian: []string{msgCentralized3AFE16EF2D35BB7A}, English: []string{"Photo"}},
	{Key: "sticker", Label: msgCentralized3F9B00ED96AFBB53, Persian: []string{msgCentralized3F9B00ED96AFBB53}, English: []string{"Sticker"}},
	{Key: "animated_sticker", Label: msgCentralizedD62CDF7BCED0FA47, Persian: []string{msgCentralizedD62CDF7BCED0FA47}, English: []string{"AnimatedSticker"}},
	{Key: "gif", Label: msgCentralized6C05BB2E45074F95, Persian: []string{msgCentralized6C05BB2E45074F95}, English: []string{"Gif"}},
	{Key: "location", Label: msgCentralizedB3F692F373D26E0C, Persian: []string{msgCentralizedB3F692F373D26E0C}, English: []string{"Location"}},
	{Key: "contact", Label: msgCentralized8A92A251A3D1932E, Persian: []string{msgCentralized8A92A251A3D1932E}, English: []string{"Contact"}},
	{Key: "file", Label: msgCentralized20EFCC8C184DAF21, Persian: []string{msgCentralized20EFCC8C184DAF21}, English: []string{"Document"}},
	{Key: "pin", Label: msgCentralized6BD8766548957FE5, Persian: []string{msgCentralized6BD8766548957FE5}, English: []string{"Pin"}},
	{Key: "command", Label: msgCentralized0F7AA23E10B4239B, Persian: []string{msgCentralized0F7AA23E10B4239B}, English: []string{"Commend"}},
	{Key: "spoiler", Label: msgCentralizedD0F39097F6DDDBEE, Persian: []string{msgCentralizedD0F39097F6DDDBEE}, English: []string{"Spoiler"}},
	{Key: "video", Label: msgCentralized24F2F1367F5F544B, Persian: []string{msgCentralized24F2F1367F5F544B}, English: []string{"Video"}},
	{Key: "video_note", Label: msgCentralized0108EA0090A074CB, Persian: []string{msgCentralized0108EA0090A074CB}, English: []string{"VideoNote"}},
	{Key: "audio", Label: msgCentralized28C2352D66327B0D, Persian: []string{msgCentralized28C2352D66327B0D}, English: []string{"Audio"}},
	{Key: "voice", Label: msgCentralized72020E656A94F37C, Persian: []string{msgCentralized72020E656A94F37C}, English: []string{"Voice"}},
}

func normalizeGroupLockCommand(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(normalizeTelegramDigits(raw)))
	return strings.Join(strings.Fields(raw), " ")
}

func parseGroupLockCommand(raw string) (key, label string, enabled, matched bool) {
	command := normalizeGroupLockCommand(raw)
	for _, item := range groupLockCommands {
		for _, alias := range item.Persian {
			if command == normalizeGroupLockCommand(msgCentralized2FF85F9990BD687E+alias) {
				return item.Key, item.Label, true, true
			}
			if command == normalizeGroupLockCommand(msgCentralizedA34A98237ADF8337+alias) {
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
		return true, h.replyGroup(c, msgCentralized2637B82A09BE1D2A)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized24CEFE74F38CF983)
	}
	value := "off"
	status := msgHandleCreatorFlow33
	if enabled {
		value = "on"
		status = msgHandleCreatorFlow32
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "lock_"+key, value); err != nil {
		return true, h.replyGroup(c, msgCentralized3B9AF81EDD105E57)
	}
	message := fmt.Sprintf(msgCentralized2A7E67B01CCF1987, label, status)
	if enabled {
		message += msgCentralizedB9B7F9EE2F398D35
	} else {
		message += msgCentralized44E8C8A59D92B04B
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
	first := strings.Trim(fields[0], msgCentralized206B79A825207271)
	if at := strings.IndexByte(first, '@'); at >= 0 {
		first = first[:at]
	}
	return first == msgCentralized6BD8766548957FE5 || first == msgCentralized5E78A3C0B1A13253 || first == "pin" || first == "/pin"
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

// Source: group_wide_lock.go
const (
	groupWideLockEnabledKey = "group_lock"
	groupWideLockExpiresKey = "group_lock_expires_at"
)

type groupWideLockCommand struct {
	Matched  bool
	Enabled  bool
	Duration time.Duration
}

func parseGroupWideLockCommand(raw string) groupWideLockCommand {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(normalizeTelegramDigits(raw))))
	if len(fields) == 2 && fields[0] == msgCentralized7256C54953E68E0E && fields[1] == msgCentralized274B1A8E81A9AFCE {
		return groupWideLockCommand{Matched: true, Enabled: true}
	}
	if len(fields) == 2 && fields[0] == "lock" && fields[1] == "group" {
		return groupWideLockCommand{Matched: true, Enabled: true}
	}
	// Accept the common Persian spellings for opening the group lock.
	// Keep the exact phrase matching so ordinary messages are not intercepted.
	persianUnlock := strings.Join(fields, " ")
	switch persianUnlock {
	case msgCentralizedE143435A2BBA5FCC, msgCentralizedB256E7A910B997EB, msgCentralized4C3CC03CDBDAF347, msgCentralizedF8272A59639EFF00:
		return groupWideLockCommand{Matched: true, Enabled: false}
	}
	if len(fields) == 2 && fields[0] == "unlock" && fields[1] == "group" {
		return groupWideLockCommand{Matched: true, Enabled: false}
	}
	if len(fields) != 4 {
		return groupWideLockCommand{}
	}
	persian := fields[0] == msgCentralized7256C54953E68E0E && fields[1] == msgCentralized274B1A8E81A9AFCE
	english := fields[0] == "lock" && fields[1] == "group"
	if !persian && !english {
		return groupWideLockCommand{}
	}
	n, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || n <= 0 {
		return groupWideLockCommand{}
	}
	var unit time.Duration
	switch fields[3] {
	case msgCentralized449BACB4AE302BBB, msgCentralizedD260C14D5104CD24, "m":
		unit = time.Minute
	case msgCentralizedD04FB27F5889A5DE, "h":
		unit = time.Hour
	case msgCentralizedB8E22587EE07EA98, "d":
		unit = 24 * time.Hour
	default:
		return groupWideLockCommand{}
	}
	if n > int64((time.Duration(1<<63-1))/unit) {
		return groupWideLockCommand{}
	}
	return groupWideLockCommand{Matched: true, Enabled: true, Duration: time.Duration(n) * unit}
}

func (h *Handler) authorizeGroupWideLockCommand(ctx context.Context, groupID, userID int64) error {
	return h.authorizeBotCommand(ctx, groupID, userID, botCommandCapabilityGroupLock)
}

func (h *Handler) handleWholeGroupLockCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command := parseGroupWideLockCommand(c.Message().Text)
	if !command.Matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupWideLockCommand(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return true, h.replyGroup(c, msgCentralized718C733DAA8C10C0)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized24CEFE74F38CF983)
	}
	repo := NewModerationRepository(db)
	if command.Enabled {
		expiresAt := int64(0)
		if command.Duration > 0 {
			expiresAt = time.Now().Add(command.Duration).Unix()
		}
		if err := repo.setGroupSetting(ctx, groupWideLockExpiresKey, strconv.FormatInt(expiresAt, 10)); err != nil {
			return true, h.replyGroup(c, msgCentralized5DD3326715878A6F)
		}
		if err := repo.setGroupSetting(ctx, groupWideLockEnabledKey, "on"); err != nil {
			return true, h.replyGroup(c, msgCentralized56439A398CD9CF98)
		}
		return true, h.replyGroup(c, msgCentralized5B99B84F0212CFA0)
	}
	if err := repo.setGroupSetting(ctx, groupWideLockEnabledKey, "off"); err != nil {
		return true, h.replyGroup(c, msgCentralized2AF9967F26A3BB25)
	}
	if err := repo.setGroupSetting(ctx, groupWideLockExpiresKey, "0"); err != nil {
		return true, h.replyGroup(c, msgCentralizedD054CC184FF6BF11)
	}
	return true, h.replyGroup(c, msgCentralized011E6FCB76706535)
}

// Only the three owner roles are exempt from the whole-group lock.
// Telegram administrator status, VIP/special status, and registered bot-admin
// status do not grant an exemption.
func groupWideLockRoleExempt(role string) bool {
	switch role {
	case groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner:
		return true
	default:
		return false
	}
}

func (h *Handler) enforceWholeGroupLock(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Message() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	enabled, err := repo.groupSetting(ctx, groupWideLockEnabledKey)
	if err != nil || !strings.EqualFold(enabled, "on") {
		return false, nil
	}
	rawExpiry, err := repo.groupSetting(ctx, groupWideLockExpiresKey)
	if err == nil {
		expiresAt, parseErr := strconv.ParseInt(rawExpiry, 10, 64)
		if parseErr == nil && expiresAt > 0 && expiresAt <= time.Now().Unix() {
			_ = repo.setGroupSetting(ctx, groupWideLockEnabledKey, "off")
			_ = repo.setGroupSetting(ctx, groupWideLockExpiresKey, "0")
			return false, nil
		}
	}
	role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if roleErr == nil && groupWideLockRoleExempt(role) {
		return false, nil
	}
	if err := c.Delete(); err != nil && h.log != nil {
		h.log.Warn("delete message blocked by group-wide lock", "group_id", c.Chat().ID, "message_id", c.Message().ID, "error", err)
	}
	return true, nil
}

// Source: limit_lock.go
const (
	limitEnabledKey      = "limit_lock_enabled"
	limitCountKey        = "limit_lock_count"
	limitDurationKey     = "limit_lock_duration_seconds"
	limitDurationUnitKey = "limit_lock_duration_unit"
	limitModeKey         = "limit_lock_mode"
	limitReportEveryKey  = "limit_lock_report_every_seconds"
	defaultLimitCount    = 10
	minimumLimitCount    = 1
	maximumLimitCount    = 100
	defaultLimitDuration = 5 * time.Minute
	minimumLimitReport   = 10 * time.Second
	defaultLimitReport   = time.Minute
	maximumLimitReport   = time.Hour
)

type limitLockSettings struct {
	Enabled     bool
	Count       int
	Duration    time.Duration
	Unit        string
	Mode        string
	ReportEvery time.Duration
}

type limitLockRuntimeState struct {
	Events        []time.Time
	LastMessageID int
	ActiveUntil   time.Time
	LastReportAt  time.Time
	Chat          *tele.Chat
	User          *tele.User
	Settings      limitLockSettings
}

var limitLockRuntime = struct {
	sync.Mutex
	users map[string]limitLockRuntimeState
}{users: make(map[string]limitLockRuntimeState)}

func normalizeLimitDuration(unit string, amount int) time.Duration {
	switch unit {
	case "h":
		if amount < 1 {
			amount = 1
		}
		if amount > 24 {
			amount = 24
		}
		return time.Duration(amount) * time.Hour
	case "d":
		if amount < 1 {
			amount = 1
		}
		if amount > 2 {
			amount = 2
		}
		return time.Duration(amount) * 24 * time.Hour
	default:
		if amount < 1 {
			amount = 1
		}
		if amount > 60 {
			amount = 60
		}
		return time.Duration(amount) * time.Minute
	}
}

func limitDurationParts(duration time.Duration, unit string) (int, string) {
	switch unit {
	case "h":
		n := int(duration / time.Hour)
		if n < 1 {
			n = 1
		}
		if n > 24 {
			n = 24
		}
		return n, msgCentralizedD04FB27F5889A5DE
	case "d":
		n := int(duration / (24 * time.Hour))
		if n < 1 {
			n = 1
		}
		if n > 2 {
			n = 2
		}
		return n, msgCentralizedB8E22587EE07EA98
	default:
		n := int(duration / time.Minute)
		if n < 1 {
			n = 1
		}
		if n > 60 {
			n = 60
		}
		return n, msgCentralized449BACB4AE302BBB
	}
}

func formatLimitDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	totalSeconds := int(duration.Round(time.Second).Seconds())
	days := totalSeconds / 86400
	totalSeconds %= 86400
	hours := totalSeconds / 3600
	totalSeconds %= 3600
	minutes := totalSeconds / 60
	seconds := totalSeconds % 60
	parts := make([]string, 0, 4)
	if days > 0 {
		parts = append(parts, persianDigits(strconv.Itoa(days))+msgCentralizedF51C1ABB5153807A)
	}
	if hours > 0 {
		parts = append(parts, persianDigits(strconv.Itoa(hours))+msgCentralized0B28A914BB4680D4)
	}
	if minutes > 0 {
		parts = append(parts, persianDigits(strconv.Itoa(minutes))+msgCentralizedB25DB010CB940421)
	}
	if seconds > 0 || len(parts) == 0 {
		parts = append(parts, persianDigits(strconv.Itoa(seconds))+msgCentralized90596B7410A97C32)
	}
	return strings.Join(parts, msgCentralizedA08435DE91864C17)
}

func readLimitLockSettings(ctx context.Context, repo *ModerationRepository) limitLockSettings {
	settings := limitLockSettings{
		Enabled:     advancedSettingOn(ctx, repo, limitEnabledKey),
		Count:       defaultLimitCount,
		Duration:    defaultLimitDuration,
		Unit:        "m",
		Mode:        "all",
		ReportEvery: defaultLimitReport,
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, limitCountKey, strconv.Itoa(defaultLimitCount))); err == nil && n >= minimumLimitCount && n <= maximumLimitCount {
		settings.Count = n
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, limitDurationKey, strconv.Itoa(int(defaultLimitDuration.Seconds())))); err == nil && n >= 60 && n <= int((48*time.Hour).Seconds()) {
		settings.Duration = time.Duration(n) * time.Second
	}
	switch advancedSetting(ctx, repo, limitDurationUnitKey, "m") {
	case "h":
		settings.Unit = "h"
	case "d":
		settings.Unit = "d"
	}
	switch advancedSetting(ctx, repo, limitModeKey, "all") {
	case "media":
		settings.Mode = "media"
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, limitReportEveryKey, strconv.Itoa(int(defaultLimitReport.Seconds())))); err == nil && n >= int(minimumLimitReport.Seconds()) && n <= int(maximumLimitReport.Seconds()) {
		settings.ReportEvery = time.Duration(n) * time.Second
	}
	return settings
}

// limitLockCommand represents a text command that changes one limit setting.
type limitLockCommand struct {
	Action string
	Amount int
}

func normalizeLimitLockCommand(raw string) string {
	raw = normalizeTelegramDigits(strings.TrimSpace(raw))
	raw = strings.NewReplacer(msgCentralizedCDED4617D27D54CD, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCDCEAC17D2635190, msgCentralizedCC9C9417D15F0F32, "\u200c", "", "\u200d", "", msgCentralized8E18CF0ABD27F66A, "").Replace(raw)
	return strings.Join(strings.Fields(strings.ToLower(raw)), " ")
}

func parseLimitLockCommand(raw string) (limitLockCommand, bool) {
	command := normalizeLimitLockCommand(raw)
	switch command {
	case msgCentralized38C2FFDFFD2FF0D9, "limit on":
		return limitLockCommand{Action: "enable"}, true
	case msgCentralized102DEB66B0D8C71E, msgCentralizedE18A29BCFCFEEBFA, "limit off":
		return limitLockCommand{Action: "disable"}, true
	}
	for _, prefix := range []struct{ text, action string }{
		{msgCentralized7509100F240C2B47, "count"},
		{"limitcount ", "count"},
		{msgCentralized0C0716F4D517F9FF, "time"},
		{"limittime ", "time"},
	} {
		if strings.HasPrefix(command, prefix.text) {
			value := strings.TrimSpace(strings.TrimPrefix(command, prefix.text))
			if value == "" || strings.Contains(value, " ") {
				return limitLockCommand{}, false
			}
			amount, err := strconv.Atoi(value)
			if err != nil || amount < 1 {
				return limitLockCommand{}, false
			}
			return limitLockCommand{Action: prefix.action, Amount: amount}, true
		}
	}
	return limitLockCommand{}, false
}

func (h *Handler) sendLimitCommandNotice(chat *tele.Chat, message string) {
	if h == nil || h.bot == nil || chat == nil || strings.TrimSpace(message) == "" {
		return
	}
	sent, err := h.bot.Send(chat, message)
	if err != nil {
		h.log.Warn("send limit-lock command notice", "group_id", chat.ID, "error", err)
		return
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
}

func (h *Handler) handleLimitLockCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseLimitLockCommand(c.Message().Text)
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		h.sendLimitCommandNotice(c.Chat(), msgCentralized102EA6E71947F2B1)
		return true, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.sendLimitCommandNotice(c.Chat(), msgCentralizedE021598CEFA5B284)
		return true, nil
	}
	repo := NewModerationRepository(db)
	settings := readLimitLockSettings(ctx, repo)
	var notice string
	switch command.Action {
	case "enable":
		if err := repo.setGroupSetting(ctx, limitEnabledKey, "on"); err != nil {
			h.sendLimitCommandNotice(c.Chat(), msgCentralizedE244A4BEE6FC044E)
			return true, nil
		}
		notice = msgCentralized19110D452F44B58F
	case "disable":
		if err := repo.setGroupSetting(ctx, limitEnabledKey, "off"); err != nil {
			h.sendLimitCommandNotice(c.Chat(), msgCentralized45D0163427B9E8D5)
			return true, nil
		}
		clearLimitLockGroup(c.Chat().ID)
		notice = msgCentralized0C218FC5A3E2EAD4
	case "count":
		if command.Amount > maximumLimitCount {
			h.sendLimitCommandNotice(c.Chat(), fmt.Sprintf(msgCentralizedCB3F0E034271F9C7, persianDigits(strconv.Itoa(maximumLimitCount))))
			return true, nil
		}
		if err := repo.setGroupSetting(ctx, limitCountKey, strconv.Itoa(command.Amount)); err != nil {
			h.sendLimitCommandNotice(c.Chat(), msgCentralized46F87F2DEFA72CBC)
			return true, nil
		}
		notice = fmt.Sprintf(msgCentralizedE1EA0B24A02DE9DA, persianDigits(strconv.Itoa(command.Amount)))
	case "time":
		amount, unit := command.Amount, settings.Unit
		max := 60
		if unit == "h" {
			max = 24
		} else if unit == "d" {
			max = 2
		}
		if amount > max {
			h.sendLimitCommandNotice(c.Chat(), fmt.Sprintf(msgCentralized5B11A5EB766B9559, persianDigits(strconv.Itoa(max))))
			return true, nil
		}
		duration := normalizeLimitDuration(unit, amount)
		if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(duration.Seconds()))); err != nil {
			h.sendLimitCommandNotice(c.Chat(), msgCentralized310FF4E2CC9D979A)
			return true, nil
		}
		_, unitLabel := limitDurationParts(duration, unit)
		notice = fmt.Sprintf(msgCentralizedED5AFC071B51B1C2, persianDigits(strconv.Itoa(amount)), unitLabel)
	}
	h.sendLimitCommandNotice(c.Chat(), notice)
	return true, nil
}

func limitLockMarkup(settings limitLockSettings) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggleLabel, toggleStyle := msgCentralized640004C081FA85E9, tele.ButtonStylePrimary
	if settings.Enabled {
		toggleLabel, toggleStyle = msgCentralized642562C0821A41E0, tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:limit:toggle", "")
	toggle.Style = toggleStyle
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:limit:back", "")
	back.Style = tele.ButtonStyleDanger
	if !settings.Enabled {
		m.Inline(m.Row(toggle), m.Row(back))
		return m
	}

	countHeading := m.Data(fmt.Sprintf(msgCentralizedFEAA984C047E7B5D, persianDigits(strconv.Itoa(settings.Count))), "ga:limit:noop", "")
	countHeading.Style = tele.ButtonStylePrimary
	countMinusFive := m.Data("❮❮", "ga:limit:count:-5", "")
	countMinusOne := m.Data("❮", "ga:limit:count:-1", "")
	countPlusOne := m.Data("❯", "ga:limit:count:1", "")
	countPlusFive := m.Data("❯❯", "ga:limit:count:5", "")

	amount, unitLabel := limitDurationParts(settings.Duration, settings.Unit)
	durationHeading := m.Data(fmt.Sprintf(msgCentralized8807DF47674A7654, persianDigits(strconv.Itoa(amount)), unitLabel), "ga:limit:noop", "")
	durationHeading.Style = tele.ButtonStylePrimary
	timeMinusFive := m.Data("❮❮", "ga:limit:time:-5", "")
	timeMinusOne := m.Data("❮", "ga:limit:time:-1", "")
	timePlusOne := m.Data("❯", "ga:limit:time:1", "")
	timePlusFive := m.Data("❯❯", "ga:limit:time:5", "")
	reset := m.Data("⟲", "ga:limit:time:reset", "")
	minutes := m.Data("m", "ga:limit:unit:m", "")
	hours := m.Data("h", "ga:limit:unit:h", "")
	days := m.Data("d", "ga:limit:unit:d", "")
	for _, item := range []struct {
		button tele.Btn
		unit   string
	}{{minutes, "m"}, {hours, "h"}, {days, "d"}} {
		if settings.Unit == item.unit {
			item.button.Text = item.button.Text + "✅"
		}
	}

	modeLabel := msgCentralized20C81F6E8CD35755
	if settings.Mode == "media" {
		modeLabel = msgCentralizedFF63131DCE6DC408
	}
	mode := m.Data(modeLabel, "ga:limit:mode:toggle", "")
	mode.Style = tele.ButtonStylePrimary

	report := m.Data(msgCentralizedD946671D0EC8C0A3+formatLimitDuration(settings.ReportEvery), "ga:limit:noop", "")
	report.Style = tele.ButtonStylePrimary
	reportMinusMinute := m.Data("❮❮", "ga:limit:report:-60", "")
	reportMinusTen := m.Data("❮", "ga:limit:report:-10", "")
	reportPlusTen := m.Data("❯", "ga:limit:report:10", "")
	reportPlusMinute := m.Data("❯❯", "ga:limit:report:60", "")

	m.Inline(
		m.Row(toggle),
		m.Row(countHeading),
		m.Row(countMinusFive, countMinusOne, countPlusOne, countPlusFive),
		m.Row(durationHeading),
		m.Row(timeMinusFive, timeMinusOne, timePlusOne, timePlusFive),
		m.Row(reset, minutes, hours, days),
		m.Row(mode),
		m.Row(report),
		m.Row(reportMinusMinute, reportMinusTen, reportPlusTen, reportPlusMinute),
		m.Row(back),
	)
	return m
}

func (h *Handler) showLimitLock(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE8C432749C0DAC99})
	}
	settings := readLimitLockSettings(ctx, NewModerationRepository(db))
	body := msgCentralized81DF6B98450959E5
	if settings.Enabled {
		amount, unit := limitDurationParts(settings.Duration, settings.Unit)
		mode := msgCentralizedD60BC407DF7DF604
		if settings.Mode == "media" {
			mode = msgCentralized36A5FDC28562D96F
		}
		body = fmt.Sprintf(msgCentralized4C78DEB27853D8BD, persianDigits(strconv.Itoa(settings.Count)), persianDigits(strconv.Itoa(amount)), unit, mode)
	}
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: limitLockMarkup(settings)})
}

func (h *Handler) updateLimitLockSetting(c tele.Context, key, value, alert string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized370855DD18E59EB7})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: alert != ""}); err != nil {
		return err
	}
	return h.showLimitLock(c)
}

func (h *Handler) toggleLimitLock(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	value := "on"
	if advancedSettingOn(ctx, repo, limitEnabledKey) {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, limitEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized370855DD18E59EB7})
	}
	if value == "off" {
		clearLimitLockGroup(c.Chat().ID)
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showLimitLock(c)
}

func (h *Handler) adjustLimitCount(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	s := readLimitLockSettings(ctx, repo)
	n := s.Count + delta
	if n < minimumLimitCount {
		n = minimumLimitCount
	}
	if n > maximumLimitCount {
		n = maximumLimitCount
	}
	if err := repo.setGroupSetting(ctx, limitCountKey, strconv.Itoa(n)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedA62681AE519452B3})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showLimitLock(c)
}

func (h *Handler) adjustLimitDuration(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	s := readLimitLockSettings(ctx, repo)
	amount, _ := limitDurationParts(s.Duration, s.Unit)
	amount += delta
	switch s.Unit {
	case "h":
		if amount < 1 {
			amount = 1
		}
		if amount > 24 {
			amount = 24
		}
	case "d":
		if amount < 1 {
			amount = 1
		}
		if amount > 2 {
			amount = 2
		}
	default:
		if amount < 1 {
			amount = 1
		}
		if amount > 60 {
			amount = 60
		}
	}
	d := normalizeLimitDuration(s.Unit, amount)
	if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(d.Seconds()))); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showLimitLock(c)
}

func (h *Handler) selectLimitUnit(c tele.Context, unit string) error {
	if unit != "m" && unit != "h" && unit != "d" {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized38FDA00028D8A60A})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	if err := repo.setGroupSetting(ctx, limitDurationUnitKey, unit); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized57395FBF7D642972})
	}
	if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(normalizeLimitDuration(unit, 1).Seconds()))); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showLimitLock(c)
}

func (h *Handler) resetLimitDuration(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	if err := repo.setGroupSetting(ctx, limitDurationUnitKey, "m"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
	}
	if err := repo.setGroupSetting(ctx, limitDurationKey, strconv.Itoa(int(defaultLimitDuration.Seconds()))); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showLimitLock(c)
}

func (h *Handler) adjustLimitReport(c tele.Context, deltaSeconds int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	s := readLimitLockSettings(ctx, repo)
	n := int(s.ReportEvery.Seconds()) + deltaSeconds
	if n < int(minimumLimitReport.Seconds()) {
		n = int(minimumLimitReport.Seconds())
	}
	if n > int(maximumLimitReport.Seconds()) {
		n = int(maximumLimitReport.Seconds())
	}
	if err := repo.setGroupSetting(ctx, limitReportEveryKey, strconv.Itoa(n)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized42994BCB97EC537E})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showLimitLock(c)
}

func clearLimitLockGroup(groupID int64) {
	prefix := fmt.Sprintf("%d:", groupID)
	limitLockRuntime.Lock()
	for key := range limitLockRuntime.users {
		if strings.HasPrefix(key, prefix) {
			delete(limitLockRuntime.users, key)
		}
	}
	limitLockRuntime.Unlock()
}

func isLimitLockMediaMessage(msg *tele.Message) bool {
	return msg != nil && (msg.Photo != nil || msg.Video != nil || msg.Animation != nil ||
		msg.Sticker != nil || msg.Document != nil || msg.Audio != nil || msg.Voice != nil ||
		msg.VideoNote != nil)
}

func limitLockUserKey(groupID, userID int64) string { return fmt.Sprintf("%d:%d", groupID, userID) }

func (h *Handler) enforceLimitLock(ctx context.Context, repo *ModerationRepository, c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || c.Chat() == nil || c.Sender() == nil {
		return false, nil
	}
	s := readLimitLockSettings(ctx, repo)
	if !s.Enabled {
		return false, nil
	}
	media := isLimitLockMediaMessage(msg)
	if s.Mode == "media" && !media {
		return false, nil
	}

	now := time.Now()
	key := limitLockUserKey(c.Chat().ID, c.Sender().ID)
	limitLockRuntime.Lock()
	for staleKey, stale := range limitLockRuntime.users {
		if !stale.ActiveUntil.IsZero() && !now.Before(stale.ActiveUntil) && len(stale.Events) == 0 {
			delete(limitLockRuntime.users, staleKey)
		}
	}
	state := limitLockRuntime.users[key]
	if !state.ActiveUntil.IsZero() && !now.Before(state.ActiveUntil) {
		state = limitLockRuntimeState{}
	}
	if !state.ActiveUntil.IsZero() && now.Before(state.ActiveUntil) {
		shouldReport := state.LastReportAt.IsZero() || now.Sub(state.LastReportAt) >= s.ReportEvery
		if shouldReport {
			state.LastReportAt = now
		}
		limitLockRuntime.users[key] = state
		limitLockRuntime.Unlock()
		if s.Mode == "all" || media {
			if err := c.Delete(); err != nil {
				h.log.Warn("delete message under limit lock", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
			}
		}
		if shouldReport {
			h.sendLimitLockNotice(c.Chat(), c.Sender(), s, time.Until(state.ActiveUntil))
		}
		return true, nil
	}

	// Some media handlers pass through this enforcement point twice. Count a
	// Telegram message ID only once so one post can never consume two slots.
	if state.LastMessageID != msg.ID {
		cutoff := now.Add(-s.Duration)
		kept := state.Events[:0]
		for _, event := range state.Events {
			if !event.Before(cutoff) {
				kept = append(kept, event)
			}
		}
		state.Events = append(kept, now)
		state.LastMessageID = msg.ID
	}
	if len(state.Events) > s.Count {
		state.ActiveUntil = now.Add(s.Duration)
		state.LastReportAt = now
		chatCopy, userCopy := *c.Chat(), *c.Sender()
		state.Chat, state.User, state.Settings = &chatCopy, &userCopy, s
		limitLockRuntime.users[key] = state
		limitLockRuntime.Unlock()
		if err := c.Delete(); err != nil {
			h.log.Warn("delete message that exceeded limit", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "error", err)
		}
		h.sendLimitLockNotice(c.Chat(), c.Sender(), s, s.Duration)
		return true, nil
	}
	limitLockRuntime.users[key] = state
	limitLockRuntime.Unlock()
	return false, nil
}

func (h *Handler) sendLimitLockNotice(chat *tele.Chat, user *tele.User, settings limitLockSettings, remaining time.Duration) {
	if chat == nil || user == nil {
		return
	}
	mode := msgCentralizedD60BC407DF7DF604
	if settings.Mode == "media" {
		mode = msgCentralized36A5FDC28562D96F
	}
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if user.Username != "" {
		name = "@" + user.Username
	}
	if name == "" {
		name = fmt.Sprintf(msgGroupStatsUnknownMemberName, user.ID)
	}
	amount, unit := limitDurationParts(settings.Duration, settings.Unit)
	body := fmt.Sprintf(msgCentralized6775850838C47FF4,
		html.EscapeString(name), map[bool]string{true: msgCentralized6B5A1C0FCB5468DD, false: msgCentralized47EC206E7D528977}[settings.Mode == "media"], mode,
		persianDigits(strconv.Itoa(settings.Count)), persianDigits(strconv.Itoa(amount)), unit, formatLimitDuration(remaining))
	sent, err := h.bot.Send(chat, body)
	if err != nil {
		h.log.Warn("send limit lock notice", "group_id", chat.ID, "user_id", user.ID, "error", err)
		return
	}
	if sent != nil {
		go func(message *tele.Message) {
			time.Sleep(30 * time.Second)
			if err := h.bot.Delete(message); err != nil {
				h.log.Debug("delete limit lock notice", "group_id", chat.ID, "message_id", message.ID, "error", err)
			}
		}(sent)
	}
}

type limitLockReport struct {
	chat      *tele.Chat
	user      *tele.User
	settings  limitLockSettings
	expiresAt time.Time
}

func (h *Handler) runLimitLockReporter(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			reports := make([]limitLockReport, 0)
			limitLockRuntime.Lock()
			for key, state := range limitLockRuntime.users {
				if !state.ActiveUntil.IsZero() {
					if !now.Before(state.ActiveUntil) {
						delete(limitLockRuntime.users, key)
						continue
					}
					if state.Chat != nil && state.User != nil && now.Sub(state.LastReportAt) >= state.Settings.ReportEvery {
						state.LastReportAt = now
						limitLockRuntime.users[key] = state
						reports = append(reports, limitLockReport{chat: state.Chat, user: state.User, settings: state.Settings, expiresAt: state.ActiveUntil})
					}
					continue
				}
				if len(state.Events) > 0 && now.Sub(state.Events[len(state.Events)-1]) > 48*time.Hour {
					delete(limitLockRuntime.users, key)
				}
			}
			limitLockRuntime.Unlock()
			for _, report := range reports {
				h.sendLimitLockNotice(report.chat, report.user, report.settings, time.Until(report.expiresAt))
			}
		}
	}
}

// Source: text_length_lock.go
const (
	textLengthMinEnabledKey = "text_length_min_enabled"
	textLengthMinCountKey   = "text_length_min_count"
	textLengthMaxEnabledKey = "text_length_max_enabled"
	textLengthMaxCountKey   = "text_length_max_count"

	defaultTextLengthMin = 5
	defaultTextLengthMax = 500
	maximumTextLength    = 1000000
)

type textLengthSettings struct {
	MinEnabled bool
	MinCount   int
	MaxEnabled bool
	MaxCount   int
}

func readTextLengthSettings(ctx context.Context, repo *ModerationRepository) textLengthSettings {
	settings := textLengthSettings{
		MinCount:   defaultTextLengthMin,
		MaxCount:   defaultTextLengthMax,
		MinEnabled: advancedSettingOn(ctx, repo, textLengthMinEnabledKey),
		MaxEnabled: advancedSettingOn(ctx, repo, textLengthMaxEnabledKey),
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, textLengthMinCountKey, strconv.Itoa(defaultTextLengthMin))); err == nil && n >= 1 && n <= maximumTextLength {
		settings.MinCount = n
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, textLengthMaxCountKey, strconv.Itoa(defaultTextLengthMax))); err == nil && n >= 1 && n <= maximumTextLength {
		settings.MaxCount = n
	}
	return settings
}

func textLengthSettingsMarkup(settings textLengthSettings) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	maxLabel := msgCentralizedBA1509EE9F0D4CFD
	if settings.MaxEnabled {
		maxLabel = msgCentralizedB9B277EE9EB98A8C
	}
	maxToggle := m.Data(maxLabel, "ga:text-length:max:toggle", "")
	maxToggle.Style = tele.ButtonStylePrimary
	rows := []tele.Row{m.Row(maxToggle)}
	if settings.MaxEnabled {
		count := m.Data(fmt.Sprintf(msgCentralized30BE65B7CADA0A81, persianDigits(strconv.Itoa(settings.MaxCount))), "ga:text-length:noop", "")
		count.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(count), textLengthAdjustRow(m, "max"))
	}

	minLabel := msgCentralized4B39A0B997BD9416
	if settings.MinEnabled {
		minLabel = msgCentralized4B2FAAB997B5508F
	}
	minToggle := m.Data(minLabel, "ga:text-length:min:toggle", "")
	minToggle.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(minToggle))
	if settings.MinEnabled {
		count := m.Data(fmt.Sprintf(msgCentralized30BE65B7CADA0A81, persianDigits(strconv.Itoa(settings.MinCount))), "ga:text-length:noop", "")
		count.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(count), textLengthAdjustRow(m, "min"))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:text-length:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func textLengthAdjustRow(m *tele.ReplyMarkup, kind string) tele.Row {
	minus20 := m.Data("━20", "ga:text-length:"+kind+":delta:-20", "")
	minus5 := m.Data("━5", "ga:text-length:"+kind+":delta:-5", "")
	plus5 := m.Data("✚5", "ga:text-length:"+kind+":delta:5", "")
	plus20 := m.Data("✚20", "ga:text-length:"+kind+":delta:20", "")
	return m.Row(minus20, minus5, plus5, plus20)
}

func textLengthPanelText() string {
	return msgCentralized4B2A1B58BE32E1FB +
		msgCentralizedC987E76F487161B7 +
		msgCentralized6D198D10FEAC501A +
		msgCentralized471C98A2BB020D7F +
		msgCentralized7A90A775C4933EF9 +
		msgCentralized6D97EF151C64447B +
		msgCentralized18006EADBE8C635D +
		msgCentralized767A724252E2802B +
		msgCentralized5198B4CE92A6BA33
}

func (h *Handler) textLengthRepository(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, nil, nil, fmt.Errorf(msgCentralized233553583AE0927D)
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf(msgCentralized305A5A79097C6155)
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			cancel()
			return nil, nil, nil, fmt.Errorf(msgCentralized8C616CBB79D331AC)
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf(msgCentralized5630B5D06605E10C)
	}
	return ctx, cancel, NewModerationRepository(db), nil
}

func (h *Handler) showTextLengthSettings(c tele.Context) error {
	ctx, cancel, repo, err := h.textLengthRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	settings := readTextLengthSettings(ctx, repo)
	return c.Edit(textLengthPanelText(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: textLengthSettingsMarkup(settings)})
}

func (h *Handler) toggleTextLengthSetting(c tele.Context, kind string) error {
	ctx, cancel, repo, err := h.textLengthRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	settings := readTextLengthSettings(ctx, repo)
	var key string
	var enabled bool
	var alert string
	switch kind {
	case "min":
		key, enabled = textLengthMinEnabledKey, settings.MinEnabled
		if !enabled && settings.MaxEnabled && settings.MinCount > settings.MaxCount {
			return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
		}
		alert = msgCentralizedF45BE3CDBE671B34
	case "max":
		key, enabled = textLengthMaxEnabledKey, settings.MaxEnabled
		if !enabled && settings.MinEnabled && settings.MinCount > settings.MaxCount {
			return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
		}
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized88C50F28762C7279, ShowAlert: true})
	}
	value := "on"
	if enabled {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899, ShowAlert: true})
	}
	if alert != "" && value == "on" {
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
			return err
		}
	} else if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showTextLengthSettings(c)
}

type textLengthChatCommand struct {
	Action string
	Count  int
}

func normalizeTextLengthChatCommand(raw string) string {
	raw = strings.TrimSpace(normalizeTelegramDigits(strings.ToLower(raw)))
	raw = strings.NewReplacer("\u200c", "", "\u200d", "", "\u200f", "", "\u200e", "", msgCentralizedCDED4617D27D54CD, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCDCEAC17D2635190, msgCentralizedCC9C9417D15F0F32, msgCentralizedCDCB4617D2606E67, "").Replace(raw)
	return strings.Join(strings.Fields(raw), " ")
}

func parseTextLengthChatCommand(raw string) (textLengthChatCommand, bool) {
	command := normalizeTextLengthChatCommand(raw)
	fields := strings.Fields(command)
	if command == msgCentralizedE5CB0C75D6ACFB87 || command == msgCentralizedDBBE673882CCF473 || command == "unlock char" {
		return textLengthChatCommand{Action: "unlock"}, true
	}

	var action string
	var rawCount string
	switch {
	case len(fields) == 3 && fields[0] == msgCentralizedFEBF22FE62F71DA1 && fields[1] == msgCentralized18C581AA503503A1:
		action, rawCount = "max", fields[2]
	case len(fields) == 3 && fields[0] == msgCentralized44EBA23FD09400BE && fields[1] == msgCentralized18C581AA503503A1:
		action, rawCount = "min", fields[2]
	case len(fields) == 2 && fields[0] == "setmaxchar":
		action, rawCount = "max", fields[1]
	case len(fields) == 2 && fields[0] == "setminchar":
		action, rawCount = "min", fields[1]
	default:
		return textLengthChatCommand{}, false
	}
	count, err := strconv.Atoi(rawCount)
	if err != nil || count < 1 || count > maximumTextLength {
		return textLengthChatCommand{}, false
	}
	return textLengthChatCommand{Action: action, Count: count}, true
}

func (h *Handler) sendTextLengthCommandNotice(chat *tele.Chat, replyTo *tele.Message, message string) {
	if h == nil || h.bot == nil || chat == nil || strings.TrimSpace(message) == "" {
		return
	}
	options := &tele.SendOptions{ReplyTo: replyTo}
	sent, err := h.bot.Send(chat, message, options)
	if err != nil {
		if h.log != nil {
			h.log.Warn("send text-length command notice", "group_id", chat.ID, "error", err)
		}
		return
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
}

func (h *Handler) handleTextLengthChatCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command, matched := parseTextLengthChatCommand(c.Message().Text)
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralizedEBA9D7E45BBD34B2)
		return true, nil
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralized8F4403DF6B2A1888)
			return true, nil
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralized0A00A12109D14E55)
		return true, nil
	}
	repo := NewModerationRepository(db)
	settings := readTextLengthSettings(ctx, repo)

	var notice string
	switch command.Action {
	case "max":
		if settings.MinEnabled && settings.MinCount > command.Count {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), textLengthRangeError)
			return true, nil
		}
		if err := repo.setGroupSetting(ctx, textLengthMaxCountKey, strconv.Itoa(command.Count)); err != nil {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralized0A980338244B688F)
			return true, nil
		}
		if err := repo.setGroupSetting(ctx, textLengthMaxEnabledKey, "on"); err != nil {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralized342433F23434F95A)
			return true, nil
		}
		notice = fmt.Sprintf(msgCentralizedECC3AEDA44E0ED1B, persianDigits(strconv.Itoa(command.Count)))
	case "min":
		if settings.MaxEnabled && command.Count > settings.MaxCount {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), textLengthRangeError)
			return true, nil
		}
		if err := repo.setGroupSetting(ctx, textLengthMinCountKey, strconv.Itoa(command.Count)); err != nil {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralizedB403155BBAB46B94)
			return true, nil
		}
		if err := repo.setGroupSetting(ctx, textLengthMinEnabledKey, "on"); err != nil {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralizedEA5239627EC49463)
			return true, nil
		}
		notice = fmt.Sprintf(msgCentralized0B10C67E73399888, persianDigits(strconv.Itoa(command.Count)))
	case "unlock":
		if err := repo.setGroupSetting(ctx, textLengthMaxEnabledKey, "off"); err != nil {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralizedE4784CE51A7AE6B1)
			return true, nil
		}
		if err := repo.setGroupSetting(ctx, textLengthMinEnabledKey, "off"); err != nil {
			h.sendTextLengthCommandNotice(c.Chat(), c.Message(), msgCentralizedE4784CE51A7AE6B1)
			return true, nil
		}
		notice = msgCentralized55A37183C01E573A
	}
	h.sendTextLengthCommandNotice(c.Chat(), c.Message(), notice)
	return true, nil
}

const textLengthRangeError = msgCentralized7E22E4A9E3455F3E

func (h *Handler) adjustTextLength(c tele.Context, kind string, delta int) error {
	if delta != -20 && delta != -5 && delta != 5 && delta != 20 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized6696A9398B9828F2, ShowAlert: true})
	}
	ctx, cancel, repo, err := h.textLengthRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	settings := readTextLengthSettings(ctx, repo)
	var key string
	var current int
	switch kind {
	case "min":
		if !settings.MinEnabled {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized826C94ACCF064698, ShowAlert: true})
		}
		key, current = textLengthMinCountKey, settings.MinCount
	case "max":
		if !settings.MaxEnabled {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized5360419B7FD27279, ShowAlert: true})
		}
		key, current = textLengthMaxCountKey, settings.MaxCount
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized88C50F28762C7279, ShowAlert: true})
	}
	next := current + delta
	if next < 1 || next > maximumTextLength {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized8C16DFDAE219CAE6, ShowAlert: true})
	}
	if kind == "min" && settings.MaxEnabled && next > settings.MaxCount {
		return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
	}
	if kind == "max" && settings.MinEnabled && next < settings.MinCount {
		return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
	}
	if err := repo.setGroupSetting(ctx, key, strconv.Itoa(next)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showTextLengthSettings(c)
}

// enforceTextLengthLock is called only after the common group-lock bypass checks,
// so the bot creator, group owner, registered admins and Telegram admins remain exempt.
func (h *Handler) enforceTextLengthLock(ctx context.Context, repo *ModerationRepository, c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || msg.Text == "" {
		return false, nil
	}
	settings := readTextLengthSettings(ctx, repo)
	if !settings.MinEnabled && !settings.MaxEnabled {
		return false, nil
	}
	length := utf8.RuneCountInString(msg.Text)
	if (settings.MinEnabled && length < settings.MinCount) || (settings.MaxEnabled && length > settings.MaxCount) {
		if err := c.Delete(); err != nil && h.log != nil {
			h.log.Warn("delete message outside configured text length", "group_id", c.Chat().ID, "message_id", msg.ID, "characters", length, "error", err)
		}
		return true, nil
	}
	return false, nil
}

func textLengthViolation(text string, settings textLengthSettings) bool {
	length := utf8.RuneCountInString(text)
	return (settings.MinEnabled && length < settings.MinCount) || (settings.MaxEnabled && length > settings.MaxCount)
}
