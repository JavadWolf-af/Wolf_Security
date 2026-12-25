package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Source: auto_answer.go
const (
	autoAnswerMaxResponses = 20
	autoAnswerCooldown     = 3 * time.Second
)

type autoAnswerCommand struct {
	Action  string
	Trigger string
	Matched bool
}

type autoAnswerListEntry struct {
	Trigger string
	Count   int64
}

// parseAutoAnswerCommand recognizes only the three documented management
// commands. The trigger phrase is retained verbatim apart from outer spaces.
func parseAutoAnswerCommand(raw string) autoAnswerCommand {
	// Normalize command spelling before matching. Persian and Arabic keyboards
	// may send different Unicode code points for ي/ی and ك/ک.
	rawFields := strings.Fields(strings.TrimSpace(raw))
	normalizedText := normalizeAutoAnswerKey(raw)
	fields := strings.Fields(normalizedText)
	if len(fields) == 0 {
		return autoAnswerCommand{}
	}

	if len(fields) >= 2 && fields[0] == msgCentralizedD98537905C3E2156 && fields[1] == msgCentralized8657D9139181E95F {
		return autoAnswerCommand{
			Action:  "add",
			Trigger: strings.Join(rawFields[2:], " "),
			Matched: true,
		}
	}
	if strings.EqualFold(fields[0], "setanswer") {
		return autoAnswerCommand{
			Action:  "add",
			Trigger: strings.Join(rawFields[1:], " "),
			Matched: true,
		}
	}
	if len(fields) >= 3 && fields[0] == msgHandleCreatorFlow17 && fields[1] == msgCentralized8657D9139181E95F {
		return autoAnswerCommand{Action: "delete", Trigger: strings.Join(rawFields[2:], " "), Matched: true}
	}
	if len(fields) >= 2 && strings.EqualFold(fields[0], "delanswer") {
		return autoAnswerCommand{Action: "delete", Trigger: strings.Join(rawFields[1:], " "), Matched: true}
	}
	switch normalizedText {
	case msgCentralizedDC6365182A45CFD3, msgCentralized538CD201F9ECED69, msgCentralizedA5936D6F1DC921FF:
		return autoAnswerCommand{Action: "panel", Matched: true}
	}
	if len(fields) == 1 && strings.EqualFold(fields[0], "answerpanel") {
		return autoAnswerCommand{Action: "panel", Matched: true}
	}
	if len(fields) == 2 && fields[0] == msgCentralized06D85FFD7A306F16 && fields[1] == msgCentralized8657D9139181E95F {
		return autoAnswerCommand{Action: "list", Matched: true}
	}
	if len(fields) == 1 && strings.EqualFold(fields[0], "answerlist") {
		return autoAnswerCommand{Action: "list", Matched: true}
	}
	if len(fields) == 3 && fields[0] == msgCentralizedD214754422BE9F2D && fields[1] == msgCentralized06D85FFD7A306F16 && fields[2] == msgCentralized8657D9139181E95F {
		return autoAnswerCommand{Action: "clear", Matched: true}
	}
	if len(fields) == 2 && strings.EqualFold(fields[0], "clean") && strings.EqualFold(fields[1], "answerlist") {
		return autoAnswerCommand{Action: "clear", Matched: true}
	}
	return autoAnswerCommand{}
}

func isAutoAnswerCommandText(raw string) bool {
	return parseAutoAnswerCommand(raw).Matched
}

// normalizeAutoAnswerKey makes visually equivalent Persian/Arabic spellings
// compare equally while keeping punctuation significant.
func normalizeAutoAnswerKey(value string) string {
	value = strings.TrimSpace(strings.Join(strings.Fields(value), " "))
	value = normalizeTelegramDigits(value)
	var b strings.Builder
	for _, r := range value {
		switch r {
		case 'ي', 'ى':
			r = 'ی'
		case 'ك':
			r = 'ک'
		case '\u200c', '\u200d', '\u0640':
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return strings.TrimSpace(b.String())
}

func autoAnswerKeysMatch(left, right string) bool {
	leftKey := normalizeAutoAnswerKey(left)
	return leftKey != "" && leftKey == normalizeAutoAnswerKey(right)
}

func ensureAutoAnswerTables(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS group_auto_answers (
		id BIGINT NOT NULL AUTO_INCREMENT,
		trigger_key VARCHAR(255) NOT NULL,
		trigger_normalized VARCHAR(512) NOT NULL,
		source_chat_id BIGINT NOT NULL,
		source_message_id BIGINT NOT NULL,
		response_preview VARCHAR(512) NOT NULL DEFAULT '',
		created_by BIGINT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (id),
		UNIQUE KEY uq_auto_answer_source (trigger_normalized, source_chat_id, source_message_id),
		INDEX idx_auto_answer_trigger (trigger_normalized)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err != nil {
		return err
	}

	// Older group databases were created before response previews existed.
	var columnCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'group_auto_answers' AND COLUMN_NAME = 'response_preview'").Scan(&columnCount); err != nil {
		return err
	}
	if columnCount == 0 {
		_, err = db.ExecContext(ctx, "ALTER TABLE group_auto_answers ADD COLUMN response_preview VARCHAR(512) NOT NULL DEFAULT ''")
	}
	return err
}

func (h *Handler) ensureAutoAnswerTablesForGroup(ctx context.Context, groupID int64, db *sql.DB) error {
	h.autoAnswerMu.Lock()
	defer h.autoAnswerMu.Unlock()
	if h.autoAnswerReady[groupID] {
		return nil
	}
	if err := ensureAutoAnswerTables(ctx, db); err != nil {
		return err
	}
	h.autoAnswerReady[groupID] = true
	return nil
}

func (h *Handler) handleAutoAnswerCommand(c tele.Context) (bool, error) {
	if c == nil || c.Message() == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command := parseAutoAnswerCommand(c.Message().Text)
	if !command.Matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, c.Send(msgAutoAnswerDatabaseError)
	}
	if err := h.ensureAutoAnswerTablesForGroup(ctx, c.Chat().ID, db); err != nil {
		if h.log != nil {
			h.log.Error("prepare group auto-answer tables", "group_id", c.Chat().ID, "error", err)
		}
		return true, c.Send(msgAutoAnswerDatabaseError)
	}

	switch command.Action {
	case "add":
		if command.Trigger == "" {
			return true, c.Send(msgAutoAnswerUsage)
		}
		trigger := strings.TrimSpace(strings.Join(strings.Fields(command.Trigger), " "))
		normalized := normalizeAutoAnswerKey(trigger)
		if normalized == "" {
			return true, c.Send(msgAutoAnswerNeedKeyword)
		}
		if len([]rune(trigger)) > 255 || len([]rune(normalized)) > 512 {
			return true, c.Send(msgAutoAnswerKeywordTooLong)
		}
		reply := c.Message().ReplyTo
		if reply == nil || reply.ID <= 0 {
			return true, c.Send(msgAutoAnswerNeedReply)
		}

		var duplicateCount int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_auto_answers
			WHERE trigger_normalized=? AND source_chat_id=? AND source_message_id=?`,
			normalized, c.Chat().ID, reply.ID).Scan(&duplicateCount); err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		preview := autoAnswerMessagePreview(reply)
		if duplicateCount > 0 {
			result, err := db.ExecContext(ctx, `UPDATE group_auto_answers SET response_preview=?
				WHERE trigger_normalized=? AND source_chat_id=? AND source_message_id=?
				AND response_preview=''`, preview, normalized, c.Chat().ID, reply.ID)
			if err != nil {
				return true, c.Send(msgAutoAnswerDatabaseError)
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return true, c.Send(msgAutoAnswerDatabaseError)
			}
			if affected > 0 {
				return true, c.Send(fmt.Sprintf(msgAutoAnswerPreviewUpdated, html.EscapeString(trigger)), &tele.SendOptions{ParseMode: tele.ModeHTML})
			}
			return true, c.Send(msgAutoAnswerDuplicate)
		}

		var count int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM group_auto_answers WHERE trigger_normalized=?", normalized).Scan(&count); err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		if count >= autoAnswerMaxResponses {
			return true, c.Send(msgAutoAnswerLimitReached)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO group_auto_answers
			(trigger_key, trigger_normalized, source_chat_id, source_message_id, response_preview, created_by)
			VALUES (?, ?, ?, ?, ?, ?)`, trigger, normalized, c.Chat().ID, reply.ID, preview, c.Sender().ID)
		if err != nil {
			if h.log != nil {
				h.log.Warn("save group auto-answer", "group_id", c.Chat().ID, "trigger", trigger, "error", err)
			}
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		return true, c.Send(fmt.Sprintf(msgAutoAnswerAdded, html.EscapeString(trigger), count+1), &tele.SendOptions{ParseMode: tele.ModeHTML})

	case "list":
		rows, err := db.QueryContext(ctx, `SELECT MIN(trigger_key), COUNT(*)
			FROM group_auto_answers GROUP BY trigger_normalized ORDER BY MIN(trigger_key) LIMIT 100`)
		if err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		defer rows.Close()
		entries := make([]autoAnswerListEntry, 0)
		for rows.Next() {
			var entry autoAnswerListEntry
			if err := rows.Scan(&entry.Trigger, &entry.Count); err != nil {
				return true, c.Send(msgAutoAnswerDatabaseError)
			}
			entries = append(entries, entry)
		}
		if err := rows.Err(); err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		return true, c.Send(formatAutoAnswerList(entries), &tele.SendOptions{ParseMode: tele.ModeHTML})

	case "panel":
		rows, err := db.QueryContext(ctx, `SELECT trigger_key, trigger_normalized, id, response_preview
			FROM group_auto_answers ORDER BY trigger_normalized, id LIMIT 1000`)
		if err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		defer rows.Close()
		entries := make([]autoAnswerPanelEntry, 0)
		for rows.Next() {
			var trigger, normalized, preview string
			var id int64
			if err := rows.Scan(&trigger, &normalized, &id, &preview); err != nil {
				return true, c.Send(msgAutoAnswerDatabaseError)
			}
			if len(entries) == 0 || entries[len(entries)-1].Normalized != normalized {
				entries = append(entries, autoAnswerPanelEntry{Trigger: trigger, Normalized: normalized})
			}
			if strings.TrimSpace(preview) == "" {
				preview = msgCentralized0F943D40F63410EA
			}
			entries[len(entries)-1].ResponsePreviews = append(entries[len(entries)-1].ResponsePreviews, preview)
		}
		if err := rows.Err(); err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		return true, c.Send(formatAutoAnswerPanel(entries), &tele.SendOptions{ParseMode: tele.ModeHTML})

	case "delete":
		trigger := strings.TrimSpace(strings.Join(strings.Fields(command.Trigger), " "))
		normalized := normalizeAutoAnswerKey(trigger)
		if normalized == "" {
			return true, c.Send(msgAutoAnswerDeleteUsage)
		}
		result, err := db.ExecContext(ctx, "DELETE FROM group_auto_answers WHERE trigger_normalized=?", normalized)
		if err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		if affected == 0 {
			return true, c.Send(msgAutoAnswerResponseNotFound)
		}
		return true, c.Send(fmt.Sprintf(msgAutoAnswerDeleted, html.EscapeString(trigger), affected), &tele.SendOptions{ParseMode: tele.ModeHTML})

	case "clear":
		result, err := db.ExecContext(ctx, "DELETE FROM group_auto_answers")
		if err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return true, c.Send(msgAutoAnswerDatabaseError)
		}
		if affected == 0 {
			return true, c.Send(msgAutoAnswerClearEmpty)
		}
		return true, c.Send(msgAutoAnswerClearDone)
	}
	return true, nil
}

type autoAnswerPanelEntry struct {
	Trigger          string
	Normalized       string
	ResponsePreviews []string
}

// autoAnswerMessagePreview returns the actual text for text messages and a
// clear media label for media-only messages.
func autoAnswerMessagePreview(message *tele.Message) string {
	if message == nil {
		return msgCentralized0F943D40F63410EA
	}

	kind := ""
	switch {
	case message.Sticker != nil:
		kind = msgCentralized3F9B00ED96AFBB53
	case message.Animation != nil:
		kind = msgCentralized6C05BB2E45074F95
	case message.Video != nil:
		kind = msgCentralized5D3A80E304153224
	case message.Photo != nil:
		kind = msgCentralized3AFE16EF2D35BB7A
	case message.Document != nil:
		kind = msgCentralized20EFCC8C184DAF21
	case message.Audio != nil:
		kind = msgCentralized7BAB55647A9C808C
	case message.Voice != nil:
		kind = msgCentralized8CE624F13825180C
	case message.VideoNote != nil:
		kind = msgCentralizedCA359DD0D5FEE588
	}

	content := strings.TrimSpace(message.Text)
	if content == "" {
		content = strings.TrimSpace(message.Caption)
	}
	content = strings.Join(strings.Fields(content), " ")

	preview := content
	if kind != "" {
		preview = kind
		if content != "" {
			preview += ": " + content
		}
	}
	if preview == "" {
		preview = msgCentralized47EC206E7D528977
	}
	return truncateAutoAnswerPreview(preview, 80)
}

func truncateAutoAnswerPreview(value string, maxRunes int) string {
	runes := []rune(value)
	if maxRunes < 2 || len(runes) <= maxRunes {
		return value
	}
	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}

func formatAutoAnswerNumber(number int) string {
	ascii := strconv.Itoa(number)
	var b strings.Builder
	for _, digit := range ascii {
		if digit >= '0' && digit <= '9' {
			b.WriteRune('۰' + digit - '0')
		} else {
			b.WriteRune(digit)
		}
	}
	return b.String()
}

func formatAutoAnswerPanel(entries []autoAnswerPanelEntry) string {
	var b strings.Builder
	b.WriteString(msgAutoAnswerPanelTitle)
	if len(entries) == 0 {
		b.WriteString(msgAutoAnswerListEmpty)
		return b.String()
	}
	for _, entry := range entries {
		var section strings.Builder
		fmt.Fprintf(&section, msgCentralized7144F1EF1701E893, html.EscapeString(entry.Trigger))
		for i, preview := range entry.ResponsePreviews {
			if i > 0 {
				section.WriteString(msgCentralized5D085B7BC6C80789)
			}
			fmt.Fprintf(&section, "%s. %s", formatAutoAnswerNumber(i+1), html.EscapeString(preview))
		}
		section.WriteString("\n")
		if b.Len()+section.Len() > 3500 {
			b.WriteString(msgAutoAnswerPanelTruncated)
			break
		}
		b.WriteString(section.String())
	}
	b.WriteString("\n")
	b.WriteString(msgAutoAnswerPanelHint)
	return b.String()
}

func formatAutoAnswerList(entries []autoAnswerListEntry) string {
	var b strings.Builder
	b.WriteString(msgAutoAnswerListTitle)
	if len(entries) == 0 {
		b.WriteString(msgAutoAnswerListEmpty)
		return b.String()
	}
	for i, entry := range entries {
		fmt.Fprintf(&b, msgCentralized775CC084EC739DB4, i+1, html.EscapeString(entry.Trigger), entry.Count)
	}
	return b.String()
}

func (h *Handler) allowAutoAnswer(groupID, userID int64, trigger string) bool {
	now := time.Now()
	key := strconv.FormatInt(groupID, 10) + ":" + strconv.FormatInt(userID, 10) + ":" + trigger
	h.autoAnswerMu.Lock()
	defer h.autoAnswerMu.Unlock()

	if last, ok := h.autoAnswerLast[key]; ok && now.Sub(last) < autoAnswerCooldown {
		return false
	}
	h.autoAnswerLast[key] = now
	if len(h.autoAnswerLast) > 5000 {
		for entryKey, sentAt := range h.autoAnswerLast {
			if now.Sub(sentAt) > time.Minute {
				delete(h.autoAnswerLast, entryKey)
			}
		}
	}
	return true
}

func (h *Handler) handleAutoAnswerTrigger(c tele.Context) (bool, error) {
	if c == nil || c.Message() == nil || c.Chat() == nil || c.Sender() == nil ||
		!isGroupChat(c.Chat()) || strings.TrimSpace(c.Message().Text) == "" {
		return false, nil
	}
	normalized := normalizeAutoAnswerKey(c.Message().Text)
	if normalized == "" {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, registrationErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID); registrationErr != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		return false, nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	if err := h.ensureAutoAnswerTablesForGroup(ctx, c.Chat().ID, db); err != nil {
		if h.log != nil {
			h.log.Warn("prepare auto-answer lookup", "group_id", c.Chat().ID, "error", err)
		}
		return false, nil
	}

	var sourceChatID, sourceMessageID int64
	err = db.QueryRowContext(ctx, `SELECT source_chat_id, source_message_id
		FROM group_auto_answers WHERE trigger_normalized=? ORDER BY RAND() LIMIT 1`, normalized).
		Scan(&sourceChatID, &sourceMessageID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		if h.log != nil {
			h.log.Warn("lookup group auto-answer", "group_id", c.Chat().ID, "error", err)
		}
		return false, nil
	}
	if !h.allowAutoAnswer(c.Chat().ID, c.Sender().ID, normalized) {
		return true, nil
	}

	source := &tele.Message{
		ID:   int(sourceMessageID),
		Chat: &tele.Chat{ID: sourceChatID},
	}
	if _, err := h.bot.Copy(c.Chat(), source); err != nil {
		if h.log != nil {
			h.log.Warn("copy group auto-answer message", "group_id", c.Chat().ID, "source_message_id", sourceMessageID, "error", err)
		}
		return true, nil
	}
	return true, nil
}

// Source: filter_lists.go
const (
	filterModeDelete   = "delete"
	filterModeWarn     = "warn"
	filterModeBan      = "ban"
	filterModeMute     = "mute"
	filterModeTempMute = "temp_mute"
)

// Filter commands add/remove exact entries; moderation mode is selected once in the
// group filter settings page and applies to every active entry.
type filterChatCommand struct {
	Action  string
	Value   string
	Matched bool
}

func parseFilterChatCommand(raw string) filterChatCommand {
	text := normalizeFilterText(raw)
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return filterChatCommand{}
	}
	valueAfter := func(count int) string {
		if len(fields) <= count {
			return ""
		}
		return strings.TrimSpace(strings.TrimPrefix(text, strings.Join(fields[:count], " ")))
	}
	switch {
	case len(fields) >= 2 && fields[0] == msgCentralized378F0D9B0E71BB81 && fields[1] == msgCentralized51930C022FF87EF0:
		return filterChatCommand{Action: "add", Value: valueAfter(2), Matched: true}
	case strings.EqualFold(fields[0], "addfilter"):
		return filterChatCommand{Action: "add", Value: valueAfter(1), Matched: true}
	case len(fields) >= 2 && fields[0] == msgHandleCreatorFlow17 && fields[1] == msgCentralized378F0D9B0E71BB81:
		return filterChatCommand{Action: "remove", Value: valueAfter(2), Matched: true}
	case strings.EqualFold(fields[0], "remfilter"):
		return filterChatCommand{Action: "remove", Value: valueAfter(1), Matched: true}
	case len(fields) == 2 && fields[0] == msgCentralized06D85FFD7A306F16 && fields[1] == msgCentralized378F0D9B0E71BB81:
		return filterChatCommand{Action: "list", Matched: true}
	case len(fields) == 1 && strings.EqualFold(fields[0], "filterlist"):
		return filterChatCommand{Action: "list", Matched: true}
	case len(fields) == 3 && fields[0] == msgCentralizedD214754422BE9F2D && fields[1] == msgCentralized06D85FFD7A306F16 && fields[2] == msgCentralized378F0D9B0E71BB81:
		return filterChatCommand{Action: "clear", Matched: true}
	case len(fields) == 2 && strings.EqualFold(fields[0], "clean") && strings.EqualFold(fields[1], "filterlist"):
		return filterChatCommand{Action: "clear", Matched: true}
	// Private filter management is opened from the group but operated in DM.
	case len(fields) == 3 && fields[0] == msgCentralized378F0D9B0E71BB81 && fields[1] == msgCentralizedB407E57A4389EBEF && fields[2] == msgCentralized5A099F7AA46CA939:
		return filterChatCommand{Action: "private", Matched: true}
	case len(fields) == 2 && fields[0] == msgCentralized378F0D9B0E71BB81 && fields[1] == msgCentralized9940EF6E129FD5A3:
		return filterChatCommand{Action: "private", Matched: true}
	case len(fields) == 1 && fields[0] == msgCentralized131F019EE3B17157:
		return filterChatCommand{Action: "private", Matched: true}
	case len(fields) == 1 && strings.EqualFold(fields[0], "filterpv"):
		return filterChatCommand{Action: "private", Matched: true}
	}
	return filterChatCommand{}
}

func isFilterChatCommandText(raw string) bool {
	return parseFilterChatCommand(raw).Matched
}

// formatFilterWordRoster intentionally mirrors the bot-owner roster layout,
// but filter words have no numeric IDs and are always hidden behind spoilers.
func formatFilterWordRoster(words []string) string {
	var b strings.Builder
	b.WriteString(msgCentralizedA64713D3113FD1D4)
	b.WriteString("\n✎﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏\n")
	b.WriteString(msgCentralizedAB0B91EAC80BA236)
	if len(words) == 0 {
		b.WriteString(msgCentralized05DC8D9363086661)
	} else {
		for _, word := range words {
			fmt.Fprintf(&b, "⭐ <tg-spoiler>%s</tg-spoiler>\n", html.EscapeString(word))
		}
	}
	b.WriteString(msgCentralized2D50CA5D4C3EE6E8)
	b.WriteString("\n🐺 <b>WOLF SECURITY</b>")
	return rightAlignGroupAdminList(ensureRTL(b.String()))
}

func (h *Handler) loadFilterWords(ctx context.Context, db *sql.DB, limit int) ([]string, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, `SELECT word FROM group_filter_words WHERE is_active=1 ORDER BY word LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	words := make([]string, 0)
	for rows.Next() {
		var word string
		if err := rows.Scan(&word); err != nil {
			return nil, err
		}
		words = append(words, word)
	}
	return words, rows.Err()
}

func (h *Handler) sendFilterNotice(c tele.Context, body string, lifetime time.Duration) error {
	sent, err := h.bot.Send(c.Chat(), body, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(sent, lifetime)
	if c.Message() != nil {
		h.scheduleGroupMessageDeletion(c.Message(), lifetime)
	}
	return nil
}

func filterModeDescription(mode string, minutes int64) string {
	switch mode {
	case filterModeDelete:
		return msgCentralized4A12555327796483
	case filterModeWarn:
		return msgCentralizedC5A0CFB9DA3C6A87
	case filterModeBan:
		return msgCentralized00AA9484F0D672F9
	case filterModeMute:
		return msgCentralized618A05899320B7F2
	case filterModeTempMute:
		if minutes < 1 {
			minutes = 30
		}
		return fmt.Sprintf(msgCentralized0DB37AE30A20C9B3, minutes)
	default:
		return msgCentralized4A12555327796483
	}
}

func filterModeMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	items := []struct{ label, key string }{
		{msgCentralized30CE2B896B9B74C7, filterModeDelete},
		{msgCentralizedB5B00B7EC16D3428, filterModeWarn},
		{msgCentralizedF48A962FA951F526, filterModeBan},
		{msgCentralized6E578F176CF8328B, filterModeMute},
		{msgCentralizedAE86B21F16E9DB2E, filterModeTempMute},
	}
	rows := make([]tele.Row, 0, len(items)+1)
	for _, item := range items {
		b := m.Data(item.label, "gfw:mode:"+item.key, "")
		b.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(b))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "gfw:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func filterDurationMarkup(minutes int64) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	minus := m.Data("━", "gfw:duration:minus", "")

	value := m.Data(fmt.Sprintf(msgCentralizedB68B8A2B07F00E86, minutes), "gfw:duration:noop", "")
	value.Style = tele.ButtonStylePrimary
	plus := m.Data("✚", "gfw:duration:plus", "")

	confirm := m.Data(msgCentralizedE7E6B4A338E95872, "gfw:duration:confirm", "")
	confirm.Style = tele.ButtonStyleSuccess
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "gfw:choose", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(minus, value, plus), m.Row(confirm), m.Row(back))
	return m
}

func filterWordsManagementMarkup(hasWords ...bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	add := m.Data(msgCentralized76222FCD85A7F5BA, "gfw:add", "")
	add.Style = tele.ButtonStyleSuccess
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	rows := make([]tele.Row, 0, 4)
	if len(hasWords) > 0 && hasWords[0] {
		clear := m.Data(msgCentralizedC569600FAF375A2D, "gfw:clear", "")
		clear.Style = tele.ButtonStyleDanger
		remove := m.Data(msgCentralizedD96FB5CD16BE19C6, "gfw:remove", "")
		remove.Style = tele.ButtonStyleDanger
		rows = append(rows, m.Row(clear), m.Row(remove))
	}
	rows = append(rows, m.Row(add), m.Row(back))
	m.Inline(rows...)
	return m
}

func filterWordsCollectMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	close := m.Data(msgCentralizedAC92AA7832D5075A, "gfw:cancel", "")
	close.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(close))
	return m
}

func filterWordsBackMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(back))
	return m
}

func filterWordsClearConfirmMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	yes := m.Data(msgCentralizedD4B3E661F61100B9, "gfw:clear:confirm", "")
	yes.Style = tele.ButtonStyleDanger
	no := m.Data(msgPanelButton08, "gfw:clear:cancel", "")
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
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedDADC388DDBDA6CFC})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized364EE438FF5BF54C})
	}
	words, err := h.loadFilterWords(ctx, db, 100)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD078729061F8136C})
	}
	return c.Edit(formatFilterWordRoster(words), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterWordsManagementMarkup(len(words) > 0)})
}

func (h *Handler) sendFilterWordsManagement(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Send(msgCentralizedC8DC876FE908D453)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Send(msgCentralized0296B9E02B2C3A0C)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_filter_words WHERE is_active=1`).Scan(&count); err != nil {
		return c.Send(msgCentralized8451B8FF9C617594)
	}
	menuText := fmt.Sprintf(msgCentralizedCEA1297D7271A250, count)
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
		return h.replyGroup(c, msgCentralizedC8DC876FE908D453)
	}
	value := strings.TrimSpace(input)
	command := strings.ToLower(value)
	if at := strings.IndexByte(command, '@'); at >= 0 {
		command = command[:at]
	}
	if command == "/cancel" || command == "/done" || strings.EqualFold(value, msgCentralized4ABF04166F853825) {
		h.clearOwnerAction(c.Sender().ID)
		_ = c.Delete()
		return h.sendFilterWordsManagement(c)
	}
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return h.replyGroup(c, msgCentralized9D5BC37F160F83F3)
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return h.replyGroup(c, msgCentralized8C8F770558C6050B)
	}
	result, err := db.ExecContext(ctx, `DELETE FROM group_filter_words WHERE word=?`, normalizeFilterText(value))
	if err != nil {
		return h.replyGroup(c, msgCentralized3341895D9EB50372)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return h.replyGroup(c, msgCentralized9F2E47CC2A5524BE)
	}
	h.clearOwnerAction(c.Sender().ID)
	_ = c.Delete()
	return h.sendFilterWordsManagement(c)
}

func (h *Handler) handleFilterDurationCallback(c tele.Context, action string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB37E3C6E03440271})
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
		return c.Edit(fmt.Sprintf(msgCentralized25203D32542F14B7, minutes, filterModeDescription(filterModeTempMute, minutes)), &tele.SendOptions{ReplyMarkup: filterWordsCollectMarkup()})
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized9791BFBCADA06843})
	}
	if _, err := db.ExecContext(ctx, `UPDATE group_filter_config SET mute_minutes=? WHERE id=1`, minutes); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFCD1EFE286B5D42D})
	}
	markup := filterDurationMarkup(minutes)
	return c.Edit(fmt.Sprintf(msgCentralized3D2D1378FE052C19, minutes), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup})
}

func (h *Handler) showFilterModePage(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedDADC388DDBDA6CFC})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized636F5B1416EDAA3C})
	}
	var mode string
	_ = db.QueryRowContext(ctx, `SELECT action_mode FROM group_filter_config WHERE id=1`).Scan(&mode)
	labels := map[string]string{filterModeDelete: msgCentralized30CE2B896B9B74C7, filterModeWarn: msgCentralized883672FB18428439, filterModeBan: msgCentralizedE2E7A9340E59DABA, filterModeMute: msgCentralizedAA732B70B9B57487, filterModeTempMute: msgCentralized9F0B50422A61B662}
	current := msgCentralizedBF0B695CB2F7DF1E
	if labels[mode] != "" {
		current = labels[mode]
	}
	return c.Edit(msgCentralized8E0F729598E73677+html.EscapeString(current), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterModeMarkup()})
}

func (h *Handler) setFilterMode(c tele.Context, mode string) error {
	valid := map[string]bool{filterModeDelete: true, filterModeWarn: true, filterModeBan: true, filterModeMute: true, filterModeTempMute: true}
	if !valid[mode] {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4B6BBB6D3EFE9569})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB734529E7E0854DA})
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO group_filter_config (id, action_mode, mute_minutes) VALUES (1, ?, 30) ON DUPLICATE KEY UPDATE action_mode=VALUES(action_mode)`, mode); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedDFF6745F465E4470})
	}
	if mode == filterModeTempMute {
		if _, err := db.ExecContext(ctx, `UPDATE group_filter_config SET mute_minutes=30 WHERE id=1`); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized37CF3C062C172783})
		}
		return c.Edit(msgCentralizedDC600B76D5CD488F, &tele.SendOptions{ReplyMarkup: filterDurationMarkup(30)})
	}
	h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: "filter_words", Step: "collect", Section: mode})
	return c.Edit(msgCentralizedDC5D2E5CE4F279DD+filterModeDescription(mode, 30)+msgCentralizedD4D83557AA04B22D, &tele.SendOptions{ReplyMarkup: filterWordsCollectMarkup()})
}

func (h *Handler) handleFilterWordInput(c tele.Context, flow ownerActionFlow, input string) error {
	if c.Chat() == nil || c.Sender() == nil || c.Chat().ID != flow.GroupID {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return h.replyGroup(c, msgCentralizedC8DC876FE908D453)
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
	cancelCommand := command == "/cancel" || strings.EqualFold(value, msgCentralized4ABF04166F853825)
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
		return h.replyGroup(c, msgCentralizedC7C1E9DB2A9B3AD5)
	}
	if value == "" || len([]rune(value)) > 120 || strings.ContainsAny(value, "\r\n") {
		return h.replyGroup(c, msgCentralizedDC9FCA911CBA2240)
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return h.replyGroup(c, msgCentralized8C8F770558C6050B)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO group_filter_words (word, created_by) VALUES (?, ?) ON DUPLICATE KEY UPDATE is_active=1`, normalizeFilterText(value), c.Sender().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralizedCABC94D88BD32BC4)
	}
	return h.sendFilterNotice(c, msgCentralizedC2DE747697DF88D0+html.EscapeString(value)+msgCentralizedACA3573A8A4A24B5, 30*time.Second)
}

func normalizeFilterText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer(msgCentralizedCDED4617D27D54CD, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCDCEAC17D2635190, msgCentralizedCC9C9417D15F0F32, msgCentralizedCC184617D0EED9E7, msgCentralizedCDC11417D257C4EC, msgCentralizedCE4F9417D2D0A3B2, msgCentralizedCDC11417D257C4EC, "‌", " ", "‏", "", "‎", "").Replace(value)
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
	if botOwner, e := repo.IsBotOwner(ctx, c.Sender().ID); e == nil && botOwner {
		return false, nil
	}
	var mode string
	_ = db.QueryRowContext(ctx, `SELECT action_mode FROM group_filter_config WHERE id=1`).Scan(&mode)
	if mode == "" {
		// Adding a word without changing the panel mode defaults to delete-only.
		mode = filterModeDelete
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
		count, e := repo.AddWarning(ctx, member, actorID, msgCentralized319F207C4E5CD817)
		if e != nil {
			return true, e
		}
		warningLimit, limitErr := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
		if limitErr != nil || warningLimit < 1 {
			warningLimit = defaultWarningCount
		}
		if count < warningLimit {
			response = fmt.Sprintf(msgCentralized4BEACB7006121E76, memberDisplay(member), persianDigits(fmt.Sprintf("%d", count)), persianDigits(fmt.Sprintf("%d", warningLimit)))
			if advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey) {
				muteMinutes, parseErr := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
				if parseErr != nil || muteMinutes < 1 || muteMinutes > maxWarningMuteAfterEachMinutes {
					muteMinutes = defaultWarningMuteAfterEachMinutes
				}
				_, muteErr := h.applyMute(ctx, c.Chat().ID, repo, actorID, "warning_each", member, int64(muteMinutes))
				if muteErr != nil {
					response += msgCentralizedDA202AE6A03E8BAB + muteErr.Error()
				} else {
					response += msgCentralized1EBCAA2312B32996 + formatWarningMuteDuration(muteMinutes) + msgCentralizedD19DDC8F58DAB2FA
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
			response = fmt.Sprintf(msgCentralized0503BCD5FD761424, memberDisplay(member), persianDigits(fmt.Sprintf("%d", warningLimit)))
			if advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey) {
				muteMinutes, parseErr := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
				if parseErr != nil || muteMinutes < 1 || muteMinutes > maxWarningMuteAfterEachMinutes {
					muteMinutes = defaultWarningMuteAfterEachMinutes
				}
				_, muteErr := h.applyMute(ctx, c.Chat().ID, repo, actorID, "warning_each", member, int64(muteMinutes))
				if muteErr != nil {
					response += msgCentralizedDA202AE6A03E8BAB + muteErr.Error()
				} else {
					response += msgCentralized1EBCAA2312B32996 + formatWarningMuteDuration(muteMinutes) + msgCentralizedD19DDC8F58DAB2FA
				}
			}
			break
		}
		if warningMode == "kick" || warningMode == "permanent_mute" || warningMode == "temporary_mute" {
			if punishmentErr != nil {
				response = fmt.Sprintf(msgCentralized0A25F1E140A6001E, persianDigits(fmt.Sprintf("%d", warningLimit)), memberDisplay(member), punishmentErr.Error())
				break
			}
			if _, clearErr := repo.ClearWarnings(ctx, member.TelegramID); clearErr != nil && h.log != nil {
				h.log.Error("clear warnings after threshold punishment", "group_id", c.Chat().ID, "user_id", member.TelegramID, "error", clearErr)
			}
			response = fmt.Sprintf(msgCentralizedE4888879E5CA39BE, persianDigits(fmt.Sprintf("%d", warningLimit)), memberDisplay(member), punishment)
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
		response = msgCentralized19FDD4669B23C0F7 + err.Error()
	}
	if deleteErr != nil {
		if response == "" {
			response = msgCentralizedC667E2258B4A02B3
		} else {
			response += msgCentralizedF7D795E2DE9125CD
		}
	}
	if response != "" {
		sent, e := h.bot.Send(c.Chat(), response)
		if e == nil {
			h.scheduleGroupMessageDeletion(sent, 30*time.Second)
		}
	}
	return true, nil
}

func (h *Handler) handleFilterChatCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	command := parseFilterChatCommand(c.Message().Text)
	if !command.Matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		// The early management-command gate normally blocks this silently.
		return true, nil
	}
	if command.Action == "private" {
		return true, h.handleFilterPVCommand(c)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized42C0C7035082B64B)
	}
	switch command.Action {
	case "add":
		value := strings.TrimSpace(command.Value)
		if value == "" || len([]rune(value)) > 120 || strings.ContainsAny(value, "\r\n") {
			return true, h.sendFilterNotice(c, msgCentralized68A8A5C442275E8A, 30*time.Second)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO group_filter_words (word, created_by) VALUES (?, ?) ON DUPLICATE KEY UPDATE is_active=1`, normalizeFilterText(value), c.Sender().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized57D73D91D212FD40)
		}
		return true, h.sendFilterNotice(c, fmt.Sprintf(msgCentralizedC9F759AA2F835476, html.EscapeString(value)), 30*time.Second)
	case "remove":
		value := strings.TrimSpace(command.Value)
		if value == "" || strings.ContainsAny(value, "\r\n") {
			return true, h.sendFilterNotice(c, msgCentralized8547C72363909DEC, 30*time.Second)
		}
		result, execErr := db.ExecContext(ctx, `DELETE FROM group_filter_words WHERE word=?`, normalizeFilterText(value))
		if execErr != nil {
			return true, h.replyGroup(c, msgCentralizedBC7D412916FB4C77)
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return true, h.sendFilterNotice(c, fmt.Sprintf(msgCentralized3B0A6882E0E60A3E, html.EscapeString(value)), 30*time.Second)
		}
		return true, h.sendFilterNotice(c, fmt.Sprintf(msgCentralized1FE92BD526425F64, html.EscapeString(value)), 30*time.Second)
	case "list":
		words, loadErr := h.loadFilterWords(ctx, db, 100)
		if loadErr != nil {
			return true, h.replyGroup(c, msgCentralizedABD7C93A6486FE91)
		}
		sent, sendErr := h.bot.Send(c.Chat(), formatFilterWordRoster(words), &tele.SendOptions{ParseMode: tele.ModeHTML})
		if sendErr != nil {
			return true, sendErr
		}
		h.scheduleGroupMessageDeletion(sent, groupAdminListDeleteAfter)
		h.scheduleGroupMessageDeletion(c.Message(), groupAdminListDeleteAfter)
		return true, nil
	case "clear":
		result, execErr := db.ExecContext(ctx, `DELETE FROM group_filter_words`)
		if execErr != nil {
			return true, h.replyGroup(c, msgCentralized2F1293A3D4BCC5AB)
		}
		count, _ := result.RowsAffected()
		return true, h.sendFilterNotice(c, fmt.Sprintf(msgCentralized7FDA7629A2C0C230, persianDigits(fmt.Sprintf("%d", count))), 30*time.Second)
	default:
		return true, nil
	}
}

func (h *Handler) handleExemptMemberInput(c tele.Context, flow ownerActionFlow, input string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return h.replyGroup(c, msgCentralizedFFF7E10EB81677D2)
	}
	if strings.EqualFold(strings.TrimSpace(input), "/done") {
		h.clearOwnerAction(c.Sender().ID)
		return h.replyGroup(c, msgCentralized905FB802C820F47B)
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return h.replyGroup(c, msgCentralizedCE9174878F01E99A)
	}
	value := strings.TrimSpace(input)
	if strings.HasPrefix(value, "/remove ") {
		id, e := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(value, "/remove ")), 10, 64)
		if e != nil {
			return h.replyGroup(c, msgCentralized227AAEDDBDE59B7E)
		}
		_, e = db.ExecContext(ctx, `DELETE FROM exempt_members WHERE telegram_id=?`, id)
		if e != nil {
			return h.replyGroup(c, msgCentralized7893B824AACF5C17)
		}
		return h.replyGroup(c, msgCentralized4BD73E46385F87AC)
	}
	var member Member
	if reply := c.Message().ReplyTo; reply != nil && reply.Sender != nil {
		u := reply.Sender
		member = Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
	} else if id, e := strconv.ParseInt(strings.TrimPrefix(value, "@"), 10, 64); e == nil && id > 0 {
		if found, e := NewModerationRepository(db).FindMemberByID(ctx, id); e == nil {
			member = found
		} else {
			member = Member{TelegramID: id, Name: fmt.Sprintf(msgGroupStatsUnknownMemberName, id)}
		}
	} else if strings.HasPrefix(value, "@") {
		member, err = h.resolveKnownGroupUsername(ctx, NewModerationRepository(db), flow.GroupID, value)
		if err != nil {
			return h.replyGroup(c, msgCentralizedB6466FC9EA2F0423)
		}
	} else {
		return h.replyGroup(c, msgCentralizedB6C7D395FD5ECC04)
	}
	if err := addExemptMember(ctx, db, member, c.Sender().ID); err != nil {
		return h.replyGroup(c, msgCentralized5C6D4FE69F87A802)
	}
	return h.replyGroup(c, memberDisplay(member)+msgCentralized9C88BB8A3593C06C)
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

// Source: filter_private.go
func filterPVMarkup(groupID int64) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	add := m.Data(msgCentralizedA1BB6C749AC922F3, fmt.Sprintf("gfw:pv:%d:add", groupID), "")
	remove := m.Data(msgCentralized5C4B96CCBC9A38E1, fmt.Sprintf("gfw:pv:%d:remove", groupID), "")
	list := m.Data(msgCentralized9B845EE45ADE89D4, fmt.Sprintf("gfw:pv:%d:list", groupID), "")
	close := m.Data(msgCentralized9FADB66D0CAFACC4, fmt.Sprintf("gfw:pv:%d:close", groupID), "")
	add.Style = tele.ButtonStyleSuccess
	remove.Style = tele.ButtonStyleDanger
	list.Style = tele.ButtonStylePrimary
	close.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(add), m.Row(remove), m.Row(list), m.Row(close))
	return m
}

func filterPVCollectMarkup(groupID int64) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	close := m.Data(msgCentralized9FADB66D0CAFACC4, fmt.Sprintf("gfw:pv:%d:close", groupID), "")
	close.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(close))
	return m
}

func (h *Handler) filterPVGroupTitle(groupID int64) string {
	chat, err := h.bot.ChatByID(groupID)
	if err == nil && chat != nil && strings.TrimSpace(chat.Title) != "" {
		return strings.TrimSpace(chat.Title)
	}
	return msgCentralized274B1A8E81A9AFCE
}

func (h *Handler) filterPVPanelText(groupTitle string) string {
	return fmt.Sprintf(msgCentralized6AE3FF509ED6CFAF, html.EscapeString(groupTitle))
}

func (h *Handler) openFilterPVFromStart(c tele.Context, groupID int64) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil || groupID >= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, groupID, c.Sender().ID); err != nil {
		return c.Send(msgCentralized2B7C717FABD5CF01)
	}
	h.clearOwnerAction(c.Sender().ID)
	return c.Send(h.filterPVPanelText(h.filterPVGroupTitle(groupID)), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterPVMarkup(groupID)})
}

func (h *Handler) handleFilterPVCommand(c tele.Context) error {
	groupID, userID := c.Chat().ID, c.Sender().ID
	if h.bot.Me != nil && h.bot.Me.Username != "" {
		deepLink := fmt.Sprintf("https://t.me/%s?start=filterpv_%d", h.bot.Me.Username, groupID)
		if _, err := h.bot.Send(&tele.User{ID: userID}, h.filterPVPanelText(c.Chat().Title), &tele.SendOptions{
			ParseMode: tele.ModeHTML, ReplyMarkup: filterPVMarkup(groupID),
		}); err == nil {
			sent, sendErr := h.bot.Send(c.Chat(), msgCentralized45F79B6AB94C44AC)
			if sendErr == nil {
				h.scheduleGroupMessageDeletion(sent, 30*time.Second)
			}
			h.scheduleGroupMessageDeletion(c.Message(), 30*time.Second)
			return sendErr
		}
		m := &tele.ReplyMarkup{}
		start := m.URL(msgCentralized56FA4DE1E46942C5, deepLink)
		start.Style = tele.ButtonStyleSuccess
		m.Inline(m.Row(start))
		sent, err := h.bot.Send(c.Chat(), msgCentralized3F2BD8EEA3CD23FE, &tele.SendOptions{ReplyMarkup: m})
		if err == nil {
			h.scheduleGroupMessageDeletion(sent, 60*time.Second)
			h.scheduleGroupMessageDeletion(c.Message(), 60*time.Second)
		}
		return err
	}
	sent, err := h.bot.Send(c.Chat(), msgCentralizedF6962BBC8A67E22D)
	if err == nil {
		h.scheduleGroupMessageDeletion(sent, 60*time.Second)
		h.scheduleGroupMessageDeletion(c.Message(), 60*time.Second)
	}
	return err
}

func (h *Handler) handleFilterPVCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized7A6EA0B594448E24})
	}
	parts := strings.Split(data, ":")
	if len(parts) != 4 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized33318F4B4B4FA0BD})
	}
	groupID, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || groupID >= 0 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedEB5C317A51C07387})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, groupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD42F8B88C7D4B122, ShowAlert: true})
	}
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized636F5B1416EDAA3C, ShowAlert: true})
	}
	switch parts[3] {
	case "add":
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: groupID, Action: "filter_pv_add", Step: "collect"})
		return c.Edit(msgCentralizedF79C399C0B4DE25D, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterPVCollectMarkup(groupID)})
	case "remove":
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: groupID, Action: "filter_pv_remove", Step: "collect"})
		return c.Edit(msgCentralized87A119D816975021, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterPVCollectMarkup(groupID)})
	case "list":
		h.clearOwnerAction(c.Sender().ID)
		words, loadErr := h.loadFilterWords(ctx, db, 100)
		if loadErr != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD078729061F8136C, ShowAlert: true})
		}
		m := &tele.ReplyMarkup{}
		back := m.Data(msgCentralizedBC3EBB94EB9F93A5, fmt.Sprintf("gfw:pv:%d:menu", groupID), "")
		back.Style = tele.ButtonStylePrimary
		m.Inline(m.Row(back))
		return c.Edit(formatFilterWordRoster(words), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: m})
	case "menu":
		h.clearOwnerAction(c.Sender().ID)
		return c.Edit(h.filterPVPanelText(h.filterPVGroupTitle(groupID)), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterPVMarkup(groupID)})
	case "close":
		h.clearOwnerAction(c.Sender().ID)
		return c.Edit(msgCentralizedB9D6AEAF29D78EC1, &tele.SendOptions{})
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedBE020FDCBE9E8F34})
	}
}

func (h *Handler) handleFilterPVInput(c tele.Context, flow ownerActionFlow, input string) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, flow.GroupID, c.Sender().ID); err != nil {
		h.clearOwnerAction(c.Sender().ID)
		return c.Send(msgCentralized948E66377597AED6)
	}
	value := strings.TrimSpace(input)
	if flow.Action == "filter_pv_add" {
		if strings.EqualFold(value, "/done") || strings.EqualFold(value, "done") {
			h.clearOwnerAction(c.Sender().ID)
			return c.Send(msgCentralizedD855DE13C10563C4, &tele.SendOptions{ReplyMarkup: filterPVMarkup(flow.GroupID)})
		}
		if strings.EqualFold(value, "/cancel") {
			h.clearOwnerAction(c.Sender().ID)
			return c.Send(msgCentralizedA4902C6F4D315B48, &tele.SendOptions{ReplyMarkup: filterPVMarkup(flow.GroupID)})
		}
		if value == "" || len([]rune(value)) > 120 || strings.ContainsAny(value, "\r\n") || strings.HasPrefix(value, "/") {
			return c.Send(msgCentralizedA929501057D121F1)
		}
		db, err := h.groups.Open(ctx, flow.GroupID)
		if err != nil {
			return c.Send(msgCentralized8C8F770558C6050B)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO group_filter_words (word, created_by) VALUES (?, ?) ON DUPLICATE KEY UPDATE is_active=1`, normalizeFilterText(value), c.Sender().ID); err != nil {
			return c.Send(msgCentralizedCABC94D88BD32BC4)
		}
		return c.Send(msgCentralized5E36BE755AEE19DF+html.EscapeString(value)+msgCentralizedB4C6F52DB8904D1C, &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	if flow.Action == "filter_pv_remove" {
		if strings.EqualFold(value, "/cancel") || strings.EqualFold(value, "/done") {
			h.clearOwnerAction(c.Sender().ID)
			return c.Send(msgCentralized04E8E18E42DA9FAC, &tele.SendOptions{ReplyMarkup: filterPVMarkup(flow.GroupID)})
		}
		if value == "" || len([]rune(value)) > 120 || strings.ContainsAny(value, "\r\n") {
			return c.Send(msgCentralized8A318CE6EBAA8348)
		}
		db, err := h.groups.Open(ctx, flow.GroupID)
		if err != nil {
			return c.Send(msgCentralized8C8F770558C6050B)
		}
		result, err := db.ExecContext(ctx, `DELETE FROM group_filter_words WHERE word=?`, normalizeFilterText(value))
		if err != nil {
			return c.Send(msgCentralized3341895D9EB50372)
		}
		affected, _ := result.RowsAffected()
		h.clearOwnerAction(c.Sender().ID)
		if affected == 0 {
			return c.Send(msgCentralized9F284530EC4CCA4F, &tele.SendOptions{ReplyMarkup: filterPVMarkup(flow.GroupID)})
		}
		return c.Send(msgCentralized5E36BE755AEE19DF+html.EscapeString(value)+msgCentralized614EF8EF31B40187, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: filterPVMarkup(flow.GroupID)})
	}
	return nil
}
