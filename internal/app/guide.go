package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Source: guide.go
// Guide copy is maintained in messages.go alongside all other Persian bot text.
var groupGuideJSON = []byte(msgGroupGuideJSON)

type groupGuideEntry struct {
	ID   int      `json:"id"`
	Path []string `json:"path"`
	Text string   `json:"text"`
}

var (
	groupGuideEntries []groupGuideEntry
	groupGuideByID    map[int]groupGuideEntry
	groupGuideByPath  map[string]groupGuideEntry
)

func init() {
	if err := json.Unmarshal(groupGuideJSON, &groupGuideEntries); err != nil {
		panic(fmt.Errorf("decode group guide data: %w", err))
	}
	groupGuideByID = make(map[int]groupGuideEntry, len(groupGuideEntries))
	groupGuideByPath = make(map[string]groupGuideEntry, len(groupGuideEntries))
	for _, entry := range groupGuideEntries {
		groupGuideByID[entry.ID] = entry
		groupGuideByPath[groupGuidePathKey(entry.Path)] = entry
	}
}

func groupGuidePathKey(path []string) string {
	return strings.Join(path, "\x1f")
}

func groupGuideChildren(path []string) []groupGuideEntry {
	children := make([]groupGuideEntry, 0)
	for _, entry := range groupGuideEntries {
		if len(entry.Path) != len(path)+1 {
			continue
		}
		matches := true
		for i := range path {
			if entry.Path[i] != path[i] {
				matches = false
				break
			}
		}
		if matches {
			children = append(children, entry)
		}
	}
	sort.SliceStable(children, func(i, j int) bool { return children[i].ID < children[j].ID })
	return children
}

// groupGuideButtonRows arranges guide buttons by their visible label length.
// Short labels are paired; labels longer than 15 runes occupy a full row.
// After two paired rows, the next short label gets a row of its own.
func groupGuideButtonRows(children []groupGuideEntry) [][]groupGuideEntry {
	rows := make([][]groupGuideEntry, 0, len(children))
	pending := make([]groupGuideEntry, 0, 2)
	pairedRows := 0
	flushPending := func() {
		if len(pending) > 0 {
			row := append([]groupGuideEntry(nil), pending...)
			rows = append(rows, row)
			if len(pending) == 2 {
				pairedRows++
			}
			pending = pending[:0]
		}
	}

	for _, entry := range children {
		label := entry.Path[len(entry.Path)-1]
		if len([]rune(label)) > 15 {
			flushPending()
			rows = append(rows, []groupGuideEntry{entry})
			pairedRows = 0
			continue
		}
		if pairedRows == 2 {
			flushPending()
			rows = append(rows, []groupGuideEntry{entry})
			pairedRows = 0
			continue
		}
		pending = append(pending, entry)
		if len(pending) == 2 {
			flushPending()
		}
	}
	flushPending()
	return rows
}

// groupGuideHomeButtonRows keeps the main guide menu in the exact visual order
// requested for the reference layout. Inner pages use the length-based layout.
func groupGuideHomeButtonRows(children []groupGuideEntry) [][]groupGuideEntry {
	byLabel := make(map[string]groupGuideEntry, len(children))
	for _, entry := range children {
		byLabel[entry.Path[len(entry.Path)-1]] = entry
	}
	layout := [][]string{
		{msgCentralized1B4DFBBBADA4EE61},
		{msgCentralized46196FDB4B0F206B, msgCentralizedEC3BF1B127708ECC},
		{msgCentralized77173000EE080133, msgCentralized8532C71F41F3E991},
		{msgCentralized9F98C7667397A59A},
		{msgCentralizedD4CC5100C197352F, msgCentralized2AE0BF2ADFE3E490},
		{msgCentralizedBBC10204349C51C6, msgCentralized0A0307D613F7A2F2},
		{msgCentralizedB4519ECA7620BDF1, msgCentralizedE900DD8F5E50EAD1},
		{msgCentralizedCB51A0BAC175A475},
		{msgCentralized917EC646C550C281},
	}
	rows := make([][]groupGuideEntry, 0, len(layout))
	for _, labels := range layout {
		row := make([]groupGuideEntry, 0, len(labels))
		for _, label := range labels {
			if entry, ok := byLabel[label]; ok {
				row = append(row, entry)
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

func groupGuideMarkup(path []string, children []groupGuideEntry) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(children)+1)
	button := func(entry groupGuideEntry) tele.Btn {
		b := m.Data(entry.Path[len(entry.Path)-1], fmt.Sprintf("guide:open:%d", entry.ID), "")
		b.Style = tele.ButtonStylePrimary
		return b
	}
	buttonRows := groupGuideButtonRows(children)
	if len(path) == 0 {
		buttonRows = groupGuideHomeButtonRows(children)
	}
	for _, entries := range buttonRows {
		buttons := make([]tele.Btn, 0, len(entries))
		for _, entry := range entries {
			buttons = append(buttons, button(entry))
		}
		rows = append(rows, m.Row(buttons...))
	}

	parentID := 0
	if len(path) > 0 {
		if parent, ok := groupGuideByPath[groupGuidePathKey(path[:len(path)-1])]; ok {
			parentID = parent.ID
		}
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "guide:back:"+strconv.Itoa(parentID), "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

// groupGuideHTML keeps the extracted explanations intact and turns each
// individual command line into Telegram code formatting so it can be copied.
func groupGuideHTML(source string) string {
	lines := strings.Split(source, "\n")
	for i, line := range lines {
		commandLine := strings.TrimLeft(line, "\u200e\u200f")
		if strings.HasPrefix(commandLine, "❯") && !strings.HasPrefix(commandLine, "❯❯") {
			command := strings.TrimSpace(strings.TrimPrefix(commandLine, "❯"))
			if command != "" {
				// Keep the code entity limited to the exact command. An invisible
				// left-to-right mark inside <code> becomes part of copied text and
				// causes Telegram commands to fail when pasted into the group.
				lines[i] = "\u200e❯ <code>" + html.EscapeString(command) + "</code>"
				continue
			}
		}
		lines[i] = html.EscapeString(line)
	}
	return strings.Join(lines, "\n")
}

func (h *Handler) showGroupGuide(c tele.Context, entryID int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedDADC388DDBDA6CFC})
	}

	entry, ok := groupGuideByID[entryID]
	if !ok {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF1A18004542F5BC7})
	}
	children := groupGuideChildren(entry.Path)
	return c.Edit(groupGuideHTML(entry.Text), &tele.SendOptions{
		ParseMode:   tele.ModeHTML,
		ReplyMarkup: groupGuideMarkup(entry.Path, children),
	})
}

func (h *Handler) handleGroupGuideCallback(c tele.Context, data string) error {
	switch {
	case data == "guide:home":
		return h.showGroupGuide(c, 2)
	case strings.HasPrefix(data, "guide:open:"):
		id, err := strconv.Atoi(strings.TrimPrefix(data, "guide:open:"))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized3E2F4F4AADA236DA})
		}
		return h.showGroupGuide(c, id)
	case strings.HasPrefix(data, "guide:back:"):
		id, err := strconv.Atoi(strings.TrimPrefix(data, "guide:back:"))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized5F904792FE4AEF28})
		}
		if id == 0 {
			return h.showGroupPanelPlaceholder(c, msgCentralizedFC68E9CDFA841F39)
		}
		return h.showGroupGuide(c, id)
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC52A48FF9362A60C})
	}
}

// Source: guide_commands.go
const guideCommandTimeout = 8 * time.Second

// isGuideModerationCommandText mirrors the exact command-prefix recognition
// used by the guide dispatcher so the central silent gate runs before handlers.
func isGuideModerationCommandText(raw string) bool {
	raw = strings.TrimSpace(normalizeTelegramDigits(raw))
	if raw == "" {
		return false
	}
	if isGroupCleanupTextCommand(raw) {
		return true
	}
	fields := strings.Fields(raw)
	command := strings.ToLower(fields[0])
	isSettings := command == msgCentralized0E7A81ECF6032C57 || command == msgCentralizedD98537905C3E2156 || command == "setwarn" || command == "setwarnban" || command == "setwarnmute"
	isRole := command == msgCentralizedD98537905C3E2156 || command == msgCentralized237FC9C1E35182C8 || command == msgHandleCreatorFlow17 || command == msgCentralized06D85FFD7A306F16 || command == msgCentralizedD214754422BE9F2D ||
		command == "promote" || command == "demote" || command == "setvip" || command == "remvip" || command == "settempvip" ||
		command == "modlist" || command == "viplist" || command == "addadmin" || command == "remadmin" || command == "adminlist" || command == "settempmod"
	isModeration := command == msgCentralized70C9BF7B42C0BFF3 || command == msgCentralizedF47D7B792AADE5CE || command == msgCentralized330F27D15AE19E81 || command == msgHandleCreatorFlow17 || command == msgCentralizedE34BCD88B0D309D3 || command == "mute" ||
		command == "unmute" || command == "silent" || command == "unsilent" || command == "ban" || command == "unban" || command == "kick" ||
		command == "unkick" || command == "ban+" || command == msgCentralized67A83D726D9A99CE || command == msgCentralizedFC000598A01A609D || command == "warn" || command == "remwarn" ||
		command == "remwarns" || command == "banlist" || command == "silentlist" || command == "warnlist" || command == "clean"
	if !isSettings && !isRole && !isModeration {
		return false
	}
	matched := false
	if len(fields) >= 2 {
		switch {
		case fields[0] == msgCentralizedD98537905C3E2156 && (fields[1] == msgCentralized0E5B4675BE67503C || fields[1] == msgCentralizedB78EC356043BE262):
			matched = true
		case fields[0] == msgCentralized237FC9C1E35182C8 && fields[1] == msgCentralized4AB2211B179827DA:
			matched = true
		case fields[0] == msgHandleCreatorFlow17 && (fields[1] == msgCentralized0E5B4675BE67503C || fields[1] == msgCentralized4AB2211B179827DA || fields[1] == msgCentralizedB78EC356043BE262 || fields[1] == msgCentralized70C9BF7B42C0BFF3 || fields[1] == msgCentralizedF47D7B792AADE5CE || fields[1] == msgCentralized330F27D15AE19E81 || fields[1] == msgCentralizedE34BCD88B0D309D3 || fields[1] == msgCentralizedFC000598A01A609D || fields[1] == msgCentralized3DC8A291F7DBDBFB):
			matched = true
		case fields[0] == msgCentralized06D85FFD7A306F16 && (fields[1] == msgCentralizedBCAA0E9D17618527 || (fields[1] == msgCentralized4AB2211B179827DA && len(fields) >= 3 && fields[2] == msgCentralized0B33FC7A7C6E1C83) || fields[1] == msgCentralizedB78EC356043BE262 || fields[1] == msgCentralized70C9BF7B42C0BFF3 || fields[1] == msgCentralizedE34BCD88B0D309D3 || fields[1] == msgCentralizedFC000598A01A609D):
			matched = true
		case strings.EqualFold(fields[0], "banlist") || strings.EqualFold(fields[0], "silentlist") || strings.EqualFold(fields[0], "warnlist") || strings.EqualFold(fields[0], "modlist") || strings.EqualFold(fields[0], "viplist") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") || strings.EqualFold(fields[0], "adminlist"):
			matched = true
		case fields[0] == msgCentralizedD214754422BE9F2D && fields[1] == msgCentralized06D85FFD7A306F16:
			matched = true
		case strings.EqualFold(fields[0], "clean"):
			matched = true
		case fields[0] == msgCentralized0E7A81ECF6032C57 && len(fields) >= 3 && fields[1] == msgCentralizedFC000598A01A609D:
			matched = true
		case fields[0] == msgCentralizedD98537905C3E2156 && len(fields) >= 3 && fields[1] == msgCentralizedFC000598A01A609D:
			matched = true
		case strings.EqualFold(fields[0], "setwarn") || strings.EqualFold(fields[0], "setwarnban") || strings.EqualFold(fields[0], "setwarnmute") ||
			strings.EqualFold(fields[0], "promote") || strings.EqualFold(fields[0], "demote") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") || strings.EqualFold(fields[0], "setvip") || strings.EqualFold(fields[0], "remvip") || strings.EqualFold(fields[0], "settempvip"):
			matched = true
		case strings.EqualFold(fields[0], "warn") || strings.EqualFold(fields[0], "mute") || strings.EqualFold(fields[0], "unmute") || strings.EqualFold(fields[0], "silent") || strings.EqualFold(fields[0], "unsilent") || strings.EqualFold(fields[0], "ban") || strings.EqualFold(fields[0], "unban") || strings.EqualFold(fields[0], "kick") || strings.EqualFold(fields[0], "unkick") || strings.EqualFold(fields[0], "remwarn") || strings.EqualFold(fields[0], "remwarns") || strings.EqualFold(fields[0], "ban+") || fields[0] == msgCentralized67A83D726D9A99CE:
			matched = true
		case fields[0] == msgCentralized70C9BF7B42C0BFF3 || fields[0] == msgCentralizedF47D7B792AADE5CE || fields[0] == msgCentralized330F27D15AE19E81 || fields[0] == msgCentralizedE34BCD88B0D309D3:
			matched = true
		}
	}
	switch command {
	case msgCentralized70C9BF7B42C0BFF3, msgCentralizedF47D7B792AADE5CE, msgCentralized330F27D15AE19E81, msgCentralizedE34BCD88B0D309D3, msgCentralizedFC000598A01A609D, "ban", "kick", "mute", "silent", "warn", "unban", "unkick", "unmute", "unsilent", "remwarn", "remwarns", "setwarnban", "setwarnmute", "ban+", msgCentralized67A83D726D9A99CE, "banlist", "silentlist", "warnlist", "modlist", "viplist", "adminlist", "settempmod":
		matched = true
	}
	return matched
}

// handleGuideModerationCommand connects the documented group commands to the
// shared moderation engine and the same group_settings rows used by the panel.
func (h *Handler) handleGuideModerationCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	raw := strings.TrimSpace(normalizeTelegramDigits(c.Message().Text))
	if raw == "" {
		return false, nil
	}
	if handled, err := h.handleGroupCleanupTextCommand(c, raw); handled || err != nil {
		return handled, err
	}
	fields := strings.Fields(raw)
	command := strings.ToLower(fields[0])

	isSettings := command == msgCentralized0E7A81ECF6032C57 || command == msgCentralizedD98537905C3E2156 || command == "setwarn" || command == "setwarnban" || command == "setwarnmute"
	isRole := command == msgCentralizedD98537905C3E2156 || command == msgCentralized237FC9C1E35182C8 || command == msgHandleCreatorFlow17 || command == msgCentralized06D85FFD7A306F16 || command == msgCentralizedD214754422BE9F2D ||
		command == "promote" || command == "demote" || command == "setvip" || command == "remvip" || command == "settempvip" ||
		command == "modlist" || command == "viplist" || command == "addadmin" || command == "remadmin" || command == "adminlist" || command == "settempmod"
	isModeration := command == msgCentralized70C9BF7B42C0BFF3 || command == msgCentralizedF47D7B792AADE5CE || command == msgCentralized330F27D15AE19E81 ||
		command == msgHandleCreatorFlow17 || command == msgCentralizedE34BCD88B0D309D3 || command == "mute" ||
		command == "unmute" || command == "silent" || command == "unsilent" ||
		command == "ban" || command == "unban" || command == "kick" || command == "unkick" || command == "ban+" || command == msgCentralized67A83D726D9A99CE ||
		command == msgCentralizedFC000598A01A609D || command == "warn" || command == "remwarn" || command == "remwarns" ||
		command == "banlist" || command == "silentlist" || command == "warnlist" || command == "clean"
	if !isSettings && !isRole && !isModeration {
		return false, nil
	}

	// Only claim commands that match an exact documented command prefix.
	matched := false
	if len(fields) >= 2 {
		switch {
		case fields[0] == msgCentralizedD98537905C3E2156 && (fields[1] == msgCentralized0E5B4675BE67503C || fields[1] == msgCentralizedB78EC356043BE262):
			matched = true
		case fields[0] == msgCentralized237FC9C1E35182C8 && fields[1] == msgCentralized4AB2211B179827DA:
			matched = true
		case fields[0] == msgHandleCreatorFlow17 && (fields[1] == msgCentralized0E5B4675BE67503C || fields[1] == msgCentralized4AB2211B179827DA || fields[1] == msgCentralizedB78EC356043BE262 || fields[1] == msgCentralized70C9BF7B42C0BFF3 || fields[1] == msgCentralizedF47D7B792AADE5CE || fields[1] == msgCentralized330F27D15AE19E81 || fields[1] == msgCentralizedE34BCD88B0D309D3 || fields[1] == msgCentralizedFC000598A01A609D || fields[1] == msgCentralized3DC8A291F7DBDBFB):
			matched = true
		case fields[0] == msgCentralized06D85FFD7A306F16 && (fields[1] == msgCentralizedBCAA0E9D17618527 || (fields[1] == msgCentralized4AB2211B179827DA && len(fields) >= 3 && fields[2] == msgCentralized0B33FC7A7C6E1C83) || fields[1] == msgCentralizedB78EC356043BE262 || fields[1] == msgCentralized70C9BF7B42C0BFF3 || fields[1] == msgCentralizedE34BCD88B0D309D3 || fields[1] == msgCentralizedFC000598A01A609D):
			matched = true
		case strings.EqualFold(fields[0], "banlist") || strings.EqualFold(fields[0], "silentlist") || strings.EqualFold(fields[0], "warnlist") || strings.EqualFold(fields[0], "modlist") || strings.EqualFold(fields[0], "viplist") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") || strings.EqualFold(fields[0], "adminlist"):
			matched = true
		case fields[0] == msgCentralizedD214754422BE9F2D && (fields[1] == msgCentralized06D85FFD7A306F16):
			matched = true
		case strings.EqualFold(fields[0], "clean") && len(fields) >= 2:
			matched = true
		case fields[0] == msgCentralized0E7A81ECF6032C57 && len(fields) >= 3 && fields[1] == msgCentralizedFC000598A01A609D:
			matched = true
		case fields[0] == msgCentralizedD98537905C3E2156 && len(fields) >= 3 && fields[1] == msgCentralizedFC000598A01A609D:
			matched = true
		case strings.EqualFold(fields[0], "setwarn") || strings.EqualFold(fields[0], "setwarnban") || strings.EqualFold(fields[0], "setwarnmute") ||
			strings.EqualFold(fields[0], "promote") || strings.EqualFold(fields[0], "demote") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") || strings.EqualFold(fields[0], "setvip") || strings.EqualFold(fields[0], "remvip") || strings.EqualFold(fields[0], "settempvip") || strings.EqualFold(fields[0], "settempmod"):
			matched = true
		case strings.EqualFold(fields[0], "warn") || strings.EqualFold(fields[0], "mute") || strings.EqualFold(fields[0], "unmute") || strings.EqualFold(fields[0], "silent") || strings.EqualFold(fields[0], "unsilent") || strings.EqualFold(fields[0], "ban") || strings.EqualFold(fields[0], "unban") || strings.EqualFold(fields[0], "kick") || strings.EqualFold(fields[0], "unkick") || strings.EqualFold(fields[0], "remwarn") || strings.EqualFold(fields[0], "remwarns") || strings.EqualFold(fields[0], "ban+") || fields[0] == msgCentralized67A83D726D9A99CE:
			matched = true
		case fields[0] == msgCentralized70C9BF7B42C0BFF3 || fields[0] == msgCentralizedF47D7B792AADE5CE || fields[0] == msgCentralized330F27D15AE19E81 || fields[0] == msgCentralizedE34BCD88B0D309D3:
			matched = true
		}
	}
	switch command {
	case msgCentralized70C9BF7B42C0BFF3, msgCentralizedF47D7B792AADE5CE, msgCentralized330F27D15AE19E81, msgCentralizedE34BCD88B0D309D3, msgCentralizedFC000598A01A609D, "ban", "kick", "mute", "silent", "warn",
		"unban", "unkick", "unmute", "unsilent", "remwarn", "remwarns", "setwarnban", "setwarnmute", "ban+", msgCentralized67A83D726D9A99CE, "banlist", "silentlist", "warnlist", "modlist", "viplist", "settempmod":
		matched = true
	}
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), guideCommandTimeout)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized0C7EA0237BBC5B91)
	}
	repo := NewModerationRepository(db)

	// Configuration shortcuts never execute a punishment; they only update
	// the exact setting read by the advanced-settings panel.
	if (fields[0] == msgCentralized0E7A81ECF6032C57 && len(fields) >= 3 && fields[1] == msgCentralizedFC000598A01A609D) ||
		strings.EqualFold(fields[0], "setwarn") {
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized2E26F9815DCB100A)
		}
		value := ""
		if fields[0] == msgCentralized0E7A81ECF6032C57 && len(fields) == 3 && fields[1] == msgCentralizedFC000598A01A609D {
			value = fields[2]
		} else if strings.EqualFold(fields[0], "setwarn") && len(fields) == 2 {
			value = fields[1]
		}
		count, parseErr := strconv.Atoi(normalizeTelegramDigits(value))
		if parseErr != nil || count < 1 {
			return true, h.replyGroup(c, msgCentralizedBF8298356989B22E)
		}
		if err := repo.setGroupSetting(ctx, warningCountSettingKey, strconv.Itoa(count)); err != nil {
			return true, h.replyGroup(c, msgCentralized34626E1676376075)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized048CA54CB01C7F77, persianDigits(strconv.Itoa(count))))
	}
	if strings.EqualFold(fields[0], "setwarnban") || strings.EqualFold(fields[0], "setwarnmute") {
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized2E26F9815DCB100A)
		}
		mode := "kick"
		if strings.EqualFold(fields[0], "setwarnmute") {
			mode = "permanent_mute"
		}
		if err := repo.setGroupSetting(ctx, warningModeSettingKey, mode); err != nil {
			return true, h.replyGroup(c, msgCentralizedF7A171195C4C8145)
		}
		return true, h.replyGroup(c, msgCentralizedD647BFAEE626436E)
	}
	if fields[0] == msgCentralizedD98537905C3E2156 && len(fields) >= 3 && fields[1] == msgCentralizedFC000598A01A609D {
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized2E26F9815DCB100A)
		}
		if len(fields) != 3 {
			return true, h.replyGroup(c, msgCentralized4923AAC7417FEC64)
		}
		var mode string
		switch fields[2] {
		case msgCentralized70C9BF7B42C0BFF3:
			mode = "kick"
		case msgCentralizedE34BCD88B0D309D3:
			mode = "permanent_mute"
		default:
			return true, h.replyGroup(c, msgCentralizedE347369948C606D3)
		}
		if err := repo.setGroupSetting(ctx, warningModeSettingKey, mode); err != nil {
			return true, h.replyGroup(c, msgCentralizedF7A171195C4C8145)
		}
		return true, h.replyGroup(c, msgCentralizedD647BFAEE626436E)
	}

	// Temporary special membership uses the same expiry field and core
	// special-member service as permanent special membership.
	if (fields[0] == msgCentralizedD98537905C3E2156 && len(fields) >= 3 && fields[1] == msgCentralizedB78EC356043BE262 && fields[2] == msgCentralized3656D8F600AF574A) || strings.EqualFold(fields[0], "settempvip") {
		if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized1D382981B30ACCDF)
		}
		var durationFields []string
		var target Member
		if fields[0] == msgCentralizedD98537905C3E2156 {
			if len(fields) < 4 {
				return true, h.replyGroup(c, msgCentralized18A4748DF4419BCE)
			}
			durationFields = fields[3:4]
			targetIndex := 4
			if len(fields) > 4 && isGuideTimeUnit(fields[4]) {
				durationFields = fields[3:5]
				targetIndex = 5
			}
			if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
				target, err = h.resolveGuideTarget(ctx, repo, c)
			} else if targetIndex < len(fields) {
				target, err = h.resolveGuideTargetAt(ctx, repo, c, targetIndex)
			} else {
				return true, h.replyGroup(c, msgCentralized21ACD0B0B16EE2F5)
			}
		} else {
			if len(fields) < 2 {
				return true, h.replyGroup(c, msgCentralizedBB2571A0975034CF)
			}
			durationFields = fields[1:]
			targetIndex := 2
			if len(fields) >= 3 && isGuideTimeUnit(fields[2]) {
				targetIndex = 3
				durationFields = fields[1:3]
			} else {
				durationFields = fields[1:2]
			}
			if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
				target, err = h.resolveGuideTarget(ctx, repo, c)
			} else if targetIndex < len(fields) {
				target, err = h.resolveGuideTargetAt(ctx, repo, c, targetIndex)
			} else {
				return true, h.replyGroup(c, msgCentralized21ACD0B0B16EE2F5)
			}
		}
		if err != nil {
			return true, h.replyGroup(c, err.Error())
		}
		duration, durationErr := parseGuideDuration(durationFields)
		if durationErr != nil {
			return true, h.replyGroup(c, durationErr.Error())
		}
		member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
		if memberErr != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
			return true, h.replyGroup(c, msgCentralizedCBAA79D4F18A8207)
		}
		targetRole, roleErr := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
		actorRole, actorErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil || actorErr != nil || roleRank(actorRole) <= roleRank(targetRole) {
			return true, h.replyGroup(c, msgCentralizedFD54F8EF1BF70AEF)
		}
		expires := time.Now().Add(duration)
		if err := h.CoreSystems().SpecialMembers.Add(ctx, c.Chat().ID, target, &expires); err != nil {
			return true, h.replyGroup(c, msgCentralized1E99E0122FA52D52)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedAF11726BA9BABFBD, htmlEscapeMember(target), formatJalaliDateTime(expires.Unix())))
	}

	// Temporary bot-admin registration; expiry is enforced by the role repository.
	if (fields[0] == msgCentralizedD98537905C3E2156 && len(fields) >= 3 && fields[1] == msgCentralized0E5B4675BE67503C && fields[2] == msgCentralized3656D8F600AF574A) || strings.EqualFold(fields[0], "settempmod") {
		if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized1D382981B30ACCDF)
		}
		var durationFields []string
		targetIndex := 0
		if fields[0] == msgCentralizedD98537905C3E2156 {
			if len(fields) < 4 {
				return true, h.replyGroup(c, msgCentralized209260FF7DE94970)
			}
			durationFields = fields[3:4]
			targetIndex = 4
			if len(fields) > 4 && isGuideTimeUnit(fields[4]) {
				durationFields = fields[3:5]
				targetIndex = 5
			}
		} else {
			if len(fields) < 2 {
				return true, h.replyGroup(c, msgCentralized1493CB7E7988C0AC)
			}
			durationFields = fields[1:2]
			targetIndex = 2
			if len(fields) > 2 && isGuideTimeUnit(fields[2]) {
				durationFields = fields[1:3]
				targetIndex = 3
			}
		}
		duration, durationErr := parseTemporaryAdminDuration(durationFields)
		if durationErr != nil {
			return true, h.replyGroup(c, durationErr.Error())
		}
		var target Member
		if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
			target, err = h.resolveGuideTarget(ctx, repo, c)
		} else if targetIndex < len(fields) {
			target, err = h.resolveGuideTargetAt(ctx, repo, c, targetIndex)
		} else {
			return true, h.replyGroup(c, msgCentralizedBBCA300E0E10DB88)
		}
		if err != nil {
			return true, h.replyGroup(c, err.Error())
		}
		member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
		if memberErr != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
			return true, h.replyGroup(c, msgCentralized22837A93CAB573BD)
		}
		targetRole, roleErr := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
		actorRole, actorErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil || actorErr != nil || roleRank(actorRole) <= roleRank(targetRole) {
			return true, h.replyGroup(c, msgCentralizedFD54F8EF1BF70AEF)
		}
		expires := time.Now().Add(duration)
		if err := repo.AddTemporaryAdmin(ctx, target, expires); err != nil {
			return true, h.replyGroup(c, msgCentralized3A34C24ED4B94EE8)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedDD5B24F33993957A, htmlEscapeMember(target), formatJalaliDateTime(expires.Unix())))
	}

	// Role management is deliberately separate from moderation permissions.
	roleAction, roleKind := "", ""
	if len(fields) >= 2 && (fields[0] == msgCentralizedD98537905C3E2156 || fields[0] == msgHandleCreatorFlow17) && (fields[1] == msgCentralized0E5B4675BE67503C || fields[1] == msgCentralized4AB2211B179827DA || fields[1] == msgCentralizedB78EC356043BE262) {
		roleAction, roleKind = fields[0], fields[1]
		if roleKind == msgCentralized4AB2211B179827DA {
			roleKind = msgCentralized0E5B4675BE67503C
		}
	} else if len(fields) >= 2 && fields[0] == msgCentralized237FC9C1E35182C8 && fields[1] == msgCentralized4AB2211B179827DA {
		roleAction, roleKind = msgCentralizedD98537905C3E2156, msgCentralized0E5B4675BE67503C
	} else if strings.EqualFold(fields[0], "promote") || strings.EqualFold(fields[0], "demote") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") {
		roleKind = msgCentralized0E5B4675BE67503C
		roleAction = msgCentralizedD98537905C3E2156
		if strings.EqualFold(fields[0], "demote") || strings.EqualFold(fields[0], "remadmin") {
			roleAction = msgHandleCreatorFlow17
		}
	} else if strings.EqualFold(fields[0], "setvip") || strings.EqualFold(fields[0], "remvip") {
		roleKind = msgCentralizedB78EC356043BE262
		roleAction = msgCentralizedD98537905C3E2156
		if strings.EqualFold(fields[0], "remvip") {
			roleAction = msgHandleCreatorFlow17
		}
	}
	if roleAction != "" {
		if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, msgCentralized1D382981B30ACCDF)
		}
		target, targetErr := h.resolveGuideTarget(ctx, repo, c)
		if targetErr != nil {
			return true, h.replyGroup(c, targetErr.Error())
		}
		if roleAction == msgCentralizedD98537905C3E2156 {
			member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
			if memberErr != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
				return true, h.replyGroup(c, msgCentralized67EFCCED9E52AE04)
			}
		}
		targetRole, roleErr := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
		if roleErr != nil {
			return true, h.replyGroup(c, msgCentralized248C591A0BB6032B)
		}
		actorRole, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil || roleRank(actorRole) <= roleRank(targetRole) {
			return true, h.replyGroup(c, msgCentralizedFD54F8EF1BF70AEF)
		}
		if roleKind == msgCentralized0E5B4675BE67503C {
			if roleAction == msgCentralizedD98537905C3E2156 {
				if err := repo.AddAdmin(ctx, target); err != nil {
					return true, h.replyGroup(c, msgCentralizedD475714ADADDA859)
				}
				return true, h.replyGroup(c, fmt.Sprintf(msgCentralized07BA472C9AD667F8, htmlEscapeMember(target)))
			}
			if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
				return true, h.replyGroup(c, msgCentralizedB73CCD6C73FF4D42)
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedCE3814E88D2211CA, htmlEscapeMember(target)))
		}
		if roleAction == msgCentralizedD98537905C3E2156 {
			if err := h.CoreSystems().SpecialMembers.Add(ctx, c.Chat().ID, target, nil); err != nil {
				return true, h.replyGroup(c, msgCentralizedB8FA253AB4123413)
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedAC993D4E86564FB6, htmlEscapeMember(target)))
		}
		if err := h.CoreSystems().SpecialMembers.Remove(ctx, c.Chat().ID, target.TelegramID); err != nil {
			return true, h.replyGroup(c, msgCentralized711CBB643ECF7BC6)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized5FD960F01BE0DDAB, htmlEscapeMember(target)))
	}

	// Each list and bulk-clear command checks its own role-management capability.
	if len(fields) >= 2 && fields[0] == msgCentralized06D85FFD7A306F16 {
		switch fields[1] {
		case msgCentralizedBCAA0E9D17618527, msgCentralized4AB2211B179827DA:
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized20EF9B450927DAE4)
			}
			items, err := repo.ListAdmins(ctx, 100)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized794765F502219C63)
			}
			return true, h.replyGroup(c, formatMemberList(msgCentralized884522D732E8EFBF, items))
		case msgCentralizedB78EC356043BE262:
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedF5F130DBD51CEFD3)
			}
			items, err := h.CoreSystems().SpecialMembers.List(ctx, c.Chat().ID, 100)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized04234EF35CC2D35A)
			}
			return true, h.sendSpecialMemberList(c, items)
		case msgCentralizedFC000598A01A609D:
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedD22E3C5566D8D26B)
			}
			return true, h.replyGroup(c, h.formatWarningList(ctx, c.Chat().ID))
		case msgCentralized70C9BF7B42C0BFF3:
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized185AC298218CDF44)
			}
			return true, h.replyGroup(c, h.formatActiveBanList(ctx, repo))
		case msgCentralizedE34BCD88B0D309D3:
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedFFC6016EA0167D10)
			}
			return true, h.replyGroup(c, h.formatActiveMuteList(ctx, repo))
		}
	}
	if strings.EqualFold(fields[0], "banlist") || strings.EqualFold(fields[0], "silentlist") || strings.EqualFold(fields[0], "warnlist") || strings.EqualFold(fields[0], "modlist") || strings.EqualFold(fields[0], "viplist") || strings.EqualFold(fields[0], "adminlist") {
		switch strings.ToLower(fields[0]) {
		case "modlist", "adminlist":
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized20EF9B450927DAE4)
			}
			items, err := repo.ListAdmins(ctx, 100)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized794765F502219C63)
			}
			return true, h.replyGroup(c, formatMemberList(msgCentralized884522D732E8EFBF, items))
		case "viplist":
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedF5F130DBD51CEFD3)
			}
			items, err := h.CoreSystems().SpecialMembers.List(ctx, c.Chat().ID, 100)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized04234EF35CC2D35A)
			}
			return true, h.sendSpecialMemberList(c, items)
		case "warnlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedB43958C7E450A294)
			}
			return true, h.replyGroup(c, h.formatWarningList(ctx, c.Chat().ID))
		case "banlist":
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized185AC298218CDF44)
			}
			return true, h.replyGroup(c, h.formatActiveBanList(ctx, repo))
		case "silentlist":
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedFFC6016EA0167D10)
			}
			return true, h.replyGroup(c, h.formatActiveMuteList(ctx, repo))
		}
	}

	if len(fields) >= 3 && fields[0] == msgCentralizedD214754422BE9F2D && fields[1] == msgCentralized06D85FFD7A306F16 {
		listName := fields[2]
		switch listName {
		case msgCentralizedBCAA0E9D17618527:
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized21158BD1331B198B)
			}
			result, err := db.ExecContext(ctx, "DELETE FROM admins")
			if err != nil {
				return true, h.replyGroup(c, msgCentralized488958E8CC99E9D9)
			}
			n, _ := result.RowsAffected()
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized20C9920F866B0C02, persianDigits(strconv.FormatInt(n, 10))))
		case msgCentralizedB78EC356043BE262:
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized839576C20F396E00)
			}
			n, err := h.CoreSystems().SpecialMembers.Clear(ctx, c.Chat().ID)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized767509443A71F7C8)
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized858156E9DFA14367, persianDigits(strconv.FormatInt(n, 10))))
		case msgCentralizedFC000598A01A609D:
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedDC85611B51F5D524)
			}
			n, err := h.CoreSystems().Warnings.ClearAll(ctx, c.Chat().ID)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized7B9301207256193B)
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized82384E2DBC40C6F2, persianDigits(strconv.FormatInt(n, 10))))
		case msgCentralized70C9BF7B42C0BFF3:
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedA19FE6D8D88FBB2F)
			}
			n, err := h.clearActiveBans(ctx, c, repo)
			if err != nil {
				return true, h.replyGroup(c, msgCentralizedA1D8F79EBC0AE4C3+html.EscapeString(err.Error()))
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized2F32C2FD0667B073, persianDigits(strconv.Itoa(n))))
		case msgCentralizedE34BCD88B0D309D3:
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedB7A685896F650B63)
			}
			n, err := h.clearActiveMutes(ctx, c, repo)
			if err != nil {
				return true, h.replyGroup(c, msgCentralizedDB06730E453FFF83+html.EscapeString(err.Error()))
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized4E644AC89D68E7AB, persianDigits(strconv.Itoa(n))))
		}
	}
	if strings.EqualFold(fields[0], "clean") && len(fields) >= 2 {
		switch strings.ToLower(fields[1]) {
		case "modlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized21158BD1331B198B)
			}
			result, err := db.ExecContext(ctx, "DELETE FROM admins")
			if err != nil {
				return true, h.replyGroup(c, msgCentralized488958E8CC99E9D9)
			}
			n, _ := result.RowsAffected()
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized20C9920F866B0C02, persianDigits(strconv.FormatInt(n, 10))))
		case "viplist":
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralized839576C20F396E00)
			}
			n, err := h.CoreSystems().SpecialMembers.Clear(ctx, c.Chat().ID)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized767509443A71F7C8)
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized858156E9DFA14367, persianDigits(strconv.FormatInt(n, 10))))
		case "warnlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedBF3D89B065554555)
			}
			n, err := h.CoreSystems().Warnings.ClearAll(ctx, c.Chat().ID)
			if err != nil {
				return true, h.replyGroup(c, msgCentralized7B9301207256193B)
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized82384E2DBC40C6F2, persianDigits(strconv.FormatInt(n, 10))))
		case "banlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedA19FE6D8D88FBB2F)
			}
			n, err := h.clearActiveBans(ctx, c, repo)
			if err != nil {
				return true, h.replyGroup(c, msgCentralizedA1D8F79EBC0AE4C3+html.EscapeString(err.Error()))
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized2F32C2FD0667B073, persianDigits(strconv.Itoa(n))))
		case "silentlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, msgCentralizedB7A685896F650B63)
			}
			n, err := h.clearActiveMutes(ctx, c, repo)
			if err != nil {
				return true, h.replyGroup(c, msgCentralizedDB06730E453FFF83+html.EscapeString(err.Error()))
			}
			return true, h.replyGroup(c, fmt.Sprintf(msgCentralized4E644AC89D68E7AB, persianDigits(strconv.Itoa(n))))
		}
	}

	// Direct moderation commands use CoreSystems, not independent Telegram
	// implementations. Target selection supports reply, numeric ID and known @username.
	switch command {
	case msgCentralized70C9BF7B42C0BFF3, msgCentralizedF47D7B792AADE5CE, msgCentralized330F27D15AE19E81, msgCentralizedE34BCD88B0D309D3, "mute", "silent", "warn", msgCentralizedFC000598A01A609D, msgHandleCreatorFlow17, "ban", "kick", "unban", "unkick", "unmute", "unsilent", "ban+", msgCentralized67A83D726D9A99CE:
		return h.runGuideDirectCommand(ctx, c, repo, fields)
	}
	return false, nil
}

func (h *Handler) resolveGuideTarget(ctx context.Context, repo *ModerationRepository, c tele.Context) (Member, error) {
	msg := c.Message()
	if msg != nil && msg.ReplyTo != nil && msg.ReplyTo.Sender != nil {
		u := msg.ReplyTo.Sender
		if u.IsBot || u.ID <= 0 {
			return Member{}, errors.New(msgCentralized9B59461AB6A7BCB3)
		}
		member := Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
		_ = repo.UpsertMember(ctx, member)
		return member, nil
	}
	fields := strings.Fields(strings.TrimSpace(normalizeTelegramDigits(msg.Text)))
	if len(fields) < 2 {
		return Member{}, errors.New(msgCentralizedFAF6AD5AD09B2153)
	}
	// The first two tokens are command words for multi-word Persian commands.
	index := 1
	if len(fields) >= 2 && (fields[0] == msgCentralizedD98537905C3E2156 || fields[0] == msgHandleCreatorFlow17 || fields[0] == msgCentralized06D85FFD7A306F16 || fields[0] == msgCentralized237FC9C1E35182C8) {
		index = 2
	}
	if (strings.EqualFold(fields[0], "mute") || fields[0] == msgCentralizedE34BCD88B0D309D3) && len(fields) >= 2 {
		if _, err := strconv.Atoi(normalizeTelegramDigits(fields[1])); err == nil {
			index = 2
			if len(fields) >= 4 && isGuideTimeUnit(fields[2]) {
				index = 3
			}
		}
	}
	if index >= len(fields) {
		return Member{}, errors.New(msgCentralizedFF6D13320CD80685)
	}
	token := strings.TrimSpace(fields[index])
	if strings.HasPrefix(token, "@") {
		token = strings.TrimPrefix(token, "@")
	}
	if id, err := strconv.ParseInt(token, 10, 64); err == nil && id > 0 {
		member, findErr := repo.FindMemberByID(ctx, id)
		if findErr != nil {
			member = Member{TelegramID: id}
		}
		return member, nil
	}
	member, err := h.resolveKnownGroupUsername(ctx, repo, c.Chat().ID, token)
	if err != nil {
		return Member{}, errors.New(msgCentralized7AA7E34AAC69F2D7)
	}
	return member, nil
}

func (h *Handler) resolveGuideTargetAt(ctx context.Context, repo *ModerationRepository, c tele.Context, index int) (Member, error) {
	fields := strings.Fields(strings.TrimSpace(normalizeTelegramDigits(c.Message().Text)))
	if index < 0 || index >= len(fields) {
		return Member{}, errors.New(msgCentralizedFF6D13320CD80685)
	}
	token := strings.TrimPrefix(strings.TrimSpace(fields[index]), "@")
	if id, err := strconv.ParseInt(token, 10, 64); err == nil && id > 0 {
		member, findErr := repo.FindMemberByID(ctx, id)
		if findErr != nil {
			member = Member{TelegramID: id}
		}
		return member, nil
	}
	member, err := h.resolveKnownGroupUsername(ctx, repo, c.Chat().ID, token)
	if err != nil {
		return Member{}, errors.New(msgCentralized01E03BBF2D5F9456)
	}
	return member, nil
}

func (h *Handler) runGuideDirectCommand(ctx context.Context, c tele.Context, repo *ModerationRepository, fields []string) (bool, error) {
	cmd := fields[0]
	if strings.EqualFold(cmd, "ban+") || cmd == msgCentralized67A83D726D9A99CE {
		if c.Message().ReplyTo == nil || c.Message().ReplyTo.Sender == nil {
			return true, h.replyGroup(c, msgCentralized95E559E1E13D6E15)
		}
		role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if err != nil || role != groupRoleGroupOwner {
			return true, h.replyGroup(c, msgCentralized1E7A0DAB0F7D167C)
		}
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil {
			return true, h.replyGroup(c, err.Error())
		}
		_, err = h.CoreSystems().Ban.Ban(ctx, CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: role, Target: target})
		if err != nil {
			return true, h.replyGroup(c, msgCentralized495CE84F3B415265+html.EscapeString(err.Error()))
		}
		_ = h.bot.Delete(c.Message().ReplyTo)
		return true, c.Delete()
	}
	// Resolve multi-word removal commands separately so their action is not confused with "حذف اخطار".
	if strings.EqualFold(cmd, "unban") || strings.EqualFold(cmd, "unkick") || strings.EqualFold(cmd, "unmute") || strings.EqualFold(cmd, "unsilent") || strings.EqualFold(cmd, "remwarn") || strings.EqualFold(cmd, "remwarns") {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil {
			return true, h.replyGroup(c, err.Error())
		}
		kind := msgCentralized70C9BF7B42C0BFF3
		if strings.EqualFold(cmd, "unkick") {
			kind = msgCentralizedF47D7B792AADE5CE
		}
		if strings.EqualFold(cmd, "unmute") || strings.EqualFold(cmd, "unsilent") {
			kind = msgCentralizedE34BCD88B0D309D3
		}
		if strings.EqualFold(cmd, "remwarn") || strings.EqualFold(cmd, "remwarns") {
			return true, h.removeGuideWarnings(ctx, c, repo, target, strings.EqualFold(cmd, "remwarns"))
		}
		return true, h.unapplyGuideModeration(ctx, c, repo, target, kind)
	}
	if cmd == msgHandleCreatorFlow17 {
		if len(fields) < 2 {
			return false, nil
		}
		switch fields[1] {
		case msgCentralized70C9BF7B42C0BFF3, msgCentralizedF47D7B792AADE5CE, msgCentralized330F27D15AE19E81, msgCentralizedE34BCD88B0D309D3, msgCentralizedFC000598A01A609D, msgCentralized3DC8A291F7DBDBFB:
			target, err := h.resolveGuideTarget(ctx, repo, c)
			if err != nil {
				return true, h.replyGroup(c, err.Error())
			}
			if fields[1] == msgCentralizedFC000598A01A609D || fields[1] == msgCentralized3DC8A291F7DBDBFB {
				return true, h.removeGuideWarnings(ctx, c, repo, target, fields[1] == msgCentralized3DC8A291F7DBDBFB)
			}
			return true, h.unapplyGuideModeration(ctx, c, repo, target, fields[1])
		default:
			return false, nil
		}
	}
	if strings.EqualFold(cmd, "warn") || cmd == msgCentralizedFC000598A01A609D {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil {
			return true, h.replyGroup(c, err.Error())
		}
		return true, h.applyGuideWarning(ctx, c, repo, target)
	}
	if cmd == msgCentralized70C9BF7B42C0BFF3 || cmd == msgCentralizedF47D7B792AADE5CE || cmd == msgCentralized330F27D15AE19E81 || strings.EqualFold(cmd, "ban") || strings.EqualFold(cmd, "kick") {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil {
			return true, h.replyGroup(c, err.Error())
		}
		role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil {
			return true, h.replyGroup(c, msgCentralized1831F796140B1FA7)
		}
		req := CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: role, Target: target}
		var response string
		if cmd == msgCentralized330F27D15AE19E81 || cmd == msgCentralizedF47D7B792AADE5CE || strings.EqualFold(cmd, "kick") {
			if err := h.CoreSystems().Ban.Kick(ctx, req); err != nil {
				return true, h.replyGroup(c, msgCentralized496EDBDE5AF56281+html.EscapeString(err.Error()))
			}
			response = fmt.Sprintf(msgCentralized0C342F16743D0F5A, htmlEscapeMember(target))
		} else {
			response, err = h.CoreSystems().Ban.Ban(ctx, req)
			if err != nil {
				return true, h.replyGroup(c, msgCentralizedC5E500D86C09C148+html.EscapeString(err.Error()))
			}
		}
		return true, h.replyGroup(c, response)
	}
	if cmd == msgCentralizedE34BCD88B0D309D3 || strings.EqualFold(cmd, "mute") || strings.EqualFold(cmd, "silent") {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil {
			return true, h.replyGroup(c, err.Error())
		}
		role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil {
			return true, h.replyGroup(c, msgCentralized1831F796140B1FA7)
		}
		req := CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: role, Target: target}
		var response string
		durationIndex := 1
		if len(fields) > 1 {
			if _, parseErr := strconv.Atoi(normalizeTelegramDigits(fields[1])); parseErr != nil {
				durationIndex = -1
			}
		}
		if cmd == msgCentralizedE34BCD88B0D309D3 || strings.EqualFold(cmd, "silent") {
			response, err = h.CoreSystems().Mute.Mute(ctx, req)
		} else {
			if len(fields) == 1 || durationIndex == -1 {
				return true, h.replyGroup(c, msgCentralized552750B23337908E)
			}
			durationFields := fields[1:]
			if len(durationFields) > 1 && !isGuideTimeUnit(durationFields[1]) {
				durationFields = durationFields[:1]
			}
			if len(durationFields) > 2 {
				durationFields = durationFields[:2]
			}
			duration, parseErr := parseGuideDuration(durationFields)
			if parseErr != nil {
				return true, h.replyGroup(c, parseErr.Error())
			}
			req.Duration = duration
			response, err = h.CoreSystems().TemporaryMute.MuteFor(ctx, req)
		}
		if err != nil {
			return true, h.replyGroup(c, msgCentralized3B9723C43160C100+html.EscapeString(err.Error()))
		}
		return true, h.replyGroup(c, response)
	}
	return false, nil
}

func isGuideTimeUnit(value string) bool {
	switch strings.ToLower(value) {
	case "m", "h", "d", "w", msgCentralized449BACB4AE302BBB, msgCentralizedD04FB27F5889A5DE, msgCentralizedB8E22587EE07EA98, msgCentralized1F962BFDFDE80004, msgCentralized4C86EA7B2B4DF5FC:
		return true
	default:
		return false
	}
}

func parseTemporaryAdminDuration(fields []string) (time.Duration, error) {
	if len(fields) < 1 || len(fields) > 2 {
		return 0, errors.New(msgCentralizedA6B7400330A25B2D)
	}
	numberText := strings.TrimSpace(normalizeTelegramDigits(fields[0]))
	persianNumbers := map[string]int64{msgCentralizedE2E681781D03C18C: 1, msgCentralized4AE1C27B29E85AE0: 2, msgCentralizedCE28E87B7C0155A7: 3, msgCentralized8FE3A3912A6B6140: 4, msgCentralizedF25A3DBE387CCF0B: 5, msgCentralizedA1CD0B7B62954975: 6, msgCentralized7F90731FC647892D: 7, msgCentralizedF5918421B08DEEC2: 8, msgCentralized0521337A74D12768: 9, msgCentralized4AEBF47B29F1045B: 10, msgCentralized89227F6DD2365056: 11, msgCentralized8553BAC13BB4F2ED: 12, msgCentralizedBC5C31F8C759F0E2: 20, msgCentralizedCC943E7B7AA950D8: 30, msgCentralized7EE960DA151B5748: 40, msgCentralized779FCFA4C3BCA5E1: 50, msgCentralized704A527B3AF8823D: 100}
	n, err := strconv.ParseInt(numberText, 10, 64)
	if wordNumber, ok := persianNumbers[numberText]; ok {
		n, err = wordNumber, nil
	}
	if err != nil || n < 1 {
		return 0, errors.New(msgCentralized2FCEC8EBBC22B67E)
	}
	unit := "m"
	if len(fields) == 2 {
		unit = strings.ToLower(fields[1])
	}
	var multiplier int64
	switch unit {
	case "m", msgCentralized449BACB4AE302BBB:
		multiplier = int64(time.Minute)
	case "h", msgCentralizedD04FB27F5889A5DE:
		multiplier = int64(time.Hour)
	case "d", msgCentralizedB8E22587EE07EA98, msgCentralized4C86EA7B2B4DF5FC:
		multiplier = int64(24 * time.Hour)
	case "w", msgCentralized1F962BFDFDE80004:
		multiplier = int64(7 * 24 * time.Hour)
	default:
		return 0, errors.New(msgCentralized9C0D715F162ED9E8)
	}
	if n > int64(^uint64(0)>>1)/multiplier {
		return 0, errors.New(msgCentralized69371C6D47A62304)
	}
	return time.Duration(n * multiplier), nil
}

func parseGuideDuration(fields []string) (time.Duration, error) {
	if len(fields) < 1 || len(fields) > 2 {
		return 0, errors.New(msgCentralized3DBFB2B4132D7F3A)
	}
	n, err := strconv.Atoi(normalizeTelegramDigits(fields[0]))
	if err != nil || n < 1 {
		return 0, errors.New(msgCentralized8A635A1DA78034AD)
	}
	unit := "m"
	if len(fields) == 2 {
		unit = strings.ToLower(fields[1])
	}
	switch unit {
	case "m", msgCentralized449BACB4AE302BBB:
		return time.Duration(n) * time.Minute, nil
	case "h", msgCentralizedD04FB27F5889A5DE:
		return time.Duration(n) * time.Hour, nil
	case "d", msgCentralizedB8E22587EE07EA98:
		return time.Duration(n) * 24 * time.Hour, nil
	case "w", msgCentralized1F962BFDFDE80004:
		return time.Duration(n) * 7 * 24 * time.Hour, nil
	default:
		return 0, errors.New(msgCentralized73B9DCBC5AD58B9E)
	}
}

func (h *Handler) unapplyGuideModeration(ctx context.Context, c tele.Context, repo *ModerationRepository, target Member, kind string) error {
	actorRole, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized1831F796140B1FA7)
	}
	req := CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: actorRole, Target: target}
	if kind == msgCentralizedE34BCD88B0D309D3 {
		response, unmuteErr := h.CoreSystems().Mute.Unmute(ctx, req)
		if unmuteErr != nil {
			return h.replyGroup(c, msgCentralizedE1CF2B3E6483A2CC+html.EscapeString(unmuteErr.Error()))
		}
		return h.replyGroup(c, response)
	}
	if kind == msgCentralizedF47D7B792AADE5CE || kind == msgCentralized330F27D15AE19E81 {
		req.Reason = "unkick"
	}
	if err := h.CoreSystems().Ban.Unban(ctx, req); err != nil {
		return h.replyGroup(c, msgCentralized01D8B87F49F809A2+html.EscapeString(err.Error()))
	}
	return h.replyGroup(c, fmt.Sprintf(msgCentralized9FDA4F5EDE9E5864, htmlEscapeMember(target)))
}

func (h *Handler) applyGuideWarning(ctx context.Context, c tele.Context, repo *ModerationRepository, target Member) error {
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized1831F796140B1FA7)
	}
	if err := h.authorizeWarningTarget(ctx, c.Chat().ID, c.Sender().ID, target.TelegramID); err != nil {
		return h.replyGroup(c, msgCentralizedC9E5E39DB4AA2E62)
	}
	if err := h.ensureTargetCanBeModerated(c.Chat().ID, target.TelegramID); err != nil {
		return h.replyGroup(c, err.Error())
	}
	req := CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: role, Target: target, Reason: msgCentralizedEF96226F6F2CA3DF}
	count, err := h.CoreSystems().Warnings.Add(ctx, req)
	if err != nil {
		return h.replyGroup(c, msgCentralizedF86CE73FB05F011E+html.EscapeString(err.Error()))
	}
	limit, parseErr := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
	if parseErr != nil || limit < 1 {
		limit = defaultWarningCount
	}

	muteAfterEach := advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey)
	muteEach := func() string {
		if !muteAfterEach {
			return ""
		}
		minutes, e := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
		if e != nil || minutes < 1 || minutes > maxWarningMuteAfterEachMinutes {
			minutes = defaultWarningMuteAfterEachMinutes
		}
		muteReq := req
		muteReq.Duration = time.Duration(minutes) * time.Minute
		if _, muteErr := h.CoreSystems().TemporaryMute.MuteFor(ctx, muteReq); muteErr != nil {
			return msgCentralizedDA202AE6A03E8BAB + html.EscapeString(muteErr.Error())
		}
		return msgCentralizedC618A3D7D28C2B5E
	}
	if count < limit {
		response := fmt.Sprintf(msgCentralized97C6C03CFE2B25DD, htmlEscapeMember(target), persianDigits(strconv.Itoa(count)), persianDigits(strconv.Itoa(limit)))
		response += muteEach()
		return h.replyGroup(c, response)
	}

	mode := advancedSetting(ctx, repo, warningModeSettingKey, "")
	var punishment string
	switch mode {
	case "kick":
		punishment, err = h.CoreSystems().Ban.Ban(ctx, req)
	case "permanent_mute":
		punishment, err = h.CoreSystems().Mute.Mute(ctx, req)
	case "temporary_mute":
		minutes, e := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
		if e != nil || minutes < 1 || minutes > maxWarningTemporaryMuteMinutes {
			minutes = defaultWarningTemporaryMuteMinutes
		}
		req.Duration = time.Duration(minutes) * time.Minute
		punishment, err = h.CoreSystems().TemporaryMute.MuteFor(ctx, req)
	default:
		punishment = msgCentralized24C2DB9D56ABBDF7
	}
	if err != nil {
		return h.replyGroup(c, fmt.Sprintf(msgCentralized33AF1A38F5C21F73, html.EscapeString(err.Error())))
	}
	if mode == "kick" || mode == "permanent_mute" || mode == "temporary_mute" {
		if _, clearErr := h.CoreSystems().Warnings.Clear(ctx, c.Chat().ID, target.TelegramID); clearErr != nil && h.log != nil {
			h.log.Error("clear warnings after threshold punishment", "group_id", c.Chat().ID, "user_id", target.TelegramID, "error", clearErr)
		}
	} else {
		punishment += muteEach()
	}
	return h.replyGroup(c, fmt.Sprintf(msgCentralizedE4888879E5CA39BE, persianDigits(strconv.Itoa(limit)), htmlEscapeMember(target), punishment))
}

func (h *Handler) removeGuideWarnings(ctx context.Context, c tele.Context, repo *ModerationRepository, target Member, all bool) error {
	if err := h.authorizeWarningTarget(ctx, c.Chat().ID, c.Sender().ID, target.TelegramID); err != nil {
		return h.replyGroup(c, msgCentralized7C6014A2FEA47A63)
	}
	var affected int64
	var err error
	if all {
		affected, err = h.CoreSystems().Warnings.Clear(ctx, c.Chat().ID, target.TelegramID)
	} else {
		affected, err = h.CoreSystems().Warnings.RemoveOne(ctx, c.Chat().ID, target.TelegramID)
	}
	if err != nil {
		return h.replyGroup(c, msgCentralizedA43C1ADDFE8272B3)
	}
	if affected == 0 {
		return h.replyGroup(c, msgCentralized0FBBEA326EBFAD78)
	}
	return h.replyGroup(c, fmt.Sprintf(msgCentralized76483A7997B49642, persianDigits(strconv.FormatInt(affected, 10)), htmlEscapeMember(target)))
}

func (h *Handler) formatWarningList(ctx context.Context, groupID int64) string {
	items, err := h.CoreSystems().Warnings.List(ctx, groupID)
	if err != nil {
		return msgCentralized66E5DC51B60F7BED
	}
	var b strings.Builder
	b.WriteString(msgCentralized7625AEBBEF3C826F)
	if len(items) == 0 {
		b.WriteString(msgCentralized1DAA5AD377AB6C9D)
		return b.String()
	}
	for i, item := range items {
		display := strings.TrimSpace(item.DisplayName)
		if display == "" && item.Username != "" {
			display = "@" + strings.TrimPrefix(item.Username, "@")
		}
		if display == "" {
			display = strconv.FormatInt(item.UserID, 10)
		}
		fmt.Fprintf(&b, msgCentralizedE79DDA6FEBE3A939, persianDigits(strconv.Itoa(i+1)), html.EscapeString(display), persianDigits(strconv.Itoa(item.Count)))
	}
	return b.String()
}

func formatMemberList(title string, items []Member) string {
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(title) + "</b>")
	if len(items) == 0 {
		b.WriteString(msgCentralized5048C4E2F993B3CA)
		return b.String()
	}
	for i, member := range items {
		fmt.Fprintf(&b, "\n%s. %s", persianDigits(strconv.Itoa(i+1)), htmlEscapeMember(member))
	}
	return b.String()
}

func (h *Handler) authorizeModerationListAccess(ctx context.Context, groupID, actorID int64) error {
	role, err := h.groupRole(ctx, groupID, actorID)
	if err != nil {
		return err
	}
	if roleRank(role) < roleRank(groupRoleAdmin) {
		return errors.New("moderation list access denied")
	}
	return nil
}

func (h *Handler) formatActiveBanList(ctx context.Context, repo *ModerationRepository) string {
	rows, err := repo.db.QueryContext(ctx, `SELECT l.target_id, l.target_username,
		COALESCE((SELECT m.display_name FROM members m WHERE m.telegram_id=l.target_id LIMIT 1), ''),
		l.action
		FROM moderation_logs l
		WHERE l.action IN ('permanent_ban','temporary_ban')
		AND NOT EXISTS (SELECT 1 FROM moderation_logs x WHERE x.target_id=l.target_id AND x.action='unban' AND x.id>l.id)
		AND (l.action='permanent_ban' OR EXISTS (SELECT 1 FROM scheduled_actions s WHERE s.action_type='unban' AND s.user_id=l.target_id AND s.execute_at_unix>UNIX_TIMESTAMP()))
		AND NOT EXISTS (SELECT 1 FROM moderation_logs newer WHERE newer.target_id=l.target_id AND newer.action IN ('permanent_ban','temporary_ban') AND newer.id>l.id)
		ORDER BY l.id DESC LIMIT 100`)
	if err != nil {
		return msgCentralized86E5DE04AB83337F
	}
	defer rows.Close()
	var b strings.Builder
	b.WriteString(msgCentralizedDEBD83EC108E062F)
	n := 0
	for rows.Next() {
		var id int64
		var username, name, action string
		if rows.Scan(&id, &username, &name, &action) != nil {
			return msgCentralized6B3694FB9AF66A9F
		}
		n++
		display := strings.TrimSpace(name)
		if display == "" && username != "" {
			display = "@" + strings.TrimPrefix(username, "@")
		}
		if display == "" {
			display = strconv.FormatInt(id, 10)
		}
		fmt.Fprintf(&b, "\n%s. %s", persianDigits(strconv.Itoa(n)), html.EscapeString(display))
	}
	if n == 0 {
		b.WriteString(msgCentralized5048C4E2F993B3CA)
	}
	return b.String()
}

func (h *Handler) formatActiveMuteList(ctx context.Context, repo *ModerationRepository) string {
	if err := repo.ensureMutePermissionTable(ctx); err != nil {
		return msgCentralized402D297F65244F4B
	}
	rows, err := repo.db.QueryContext(ctx, `SELECT s.user_id, COALESCE(m.username,''), COALESCE(m.display_name,'') FROM mute_permission_snapshots s LEFT JOIN members m ON m.telegram_id=s.user_id ORDER BY s.created_at DESC LIMIT 100`)
	if err != nil {
		return msgCentralized402D297F65244F4B
	}
	defer rows.Close()
	var b strings.Builder
	b.WriteString(msgCentralizedB2DAB58937AFEEE1)
	n := 0
	for rows.Next() {
		var id int64
		var username, name string
		if rows.Scan(&id, &username, &name) != nil {
			return msgCentralized5DB06B88B080DB6B
		}
		n++
		display := strings.TrimSpace(name)
		if display == "" && username != "" {
			display = "@" + strings.TrimPrefix(username, "@")
		}
		if display == "" {
			display = strconv.FormatInt(id, 10)
		}
		fmt.Fprintf(&b, "\n%s. %s", persianDigits(strconv.Itoa(n)), html.EscapeString(display))
	}
	if n == 0 {
		b.WriteString(msgCentralized5048C4E2F993B3CA)
	}
	return b.String()
}

func (h *Handler) clearActiveBans(ctx context.Context, c tele.Context, repo *ModerationRepository) (int, error) {
	rows, err := repo.db.QueryContext(ctx, `SELECT DISTINCT l.target_id FROM moderation_logs l
		WHERE l.action IN ('permanent_ban','temporary_ban')
		AND NOT EXISTS (SELECT 1 FROM moderation_logs x WHERE x.target_id=l.target_id AND x.action='unban' AND x.id>l.id)
		AND (l.action='permanent_ban' OR EXISTS (SELECT 1 FROM scheduled_actions s WHERE s.action_type='unban' AND s.user_id=l.target_id AND s.execute_at_unix>UNIX_TIMESTAMP()))`)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if roleErr != nil {
		return 0, roleErr
	}
	count := 0
	for _, id := range ids {
		target, findErr := repo.FindMemberByID(ctx, id)
		if findErr != nil {
			target = Member{TelegramID: id}
		}
		if err := h.CoreSystems().Ban.Unban(ctx, CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: role, Target: target, Reason: "clean ban list"}); err != nil {
			continue
		}
		count++
	}
	return count, nil
}

func (h *Handler) clearActiveMutes(ctx context.Context, c tele.Context, repo *ModerationRepository) (int, error) {
	if err := repo.ensureMutePermissionTable(ctx); err != nil {
		return 0, err
	}
	rows, err := repo.db.QueryContext(ctx, "SELECT user_id FROM mute_permission_snapshots")
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, id := range ids {
		target, findErr := repo.FindMemberByID(ctx, id)
		if findErr != nil {
			target = Member{TelegramID: id}
		}
		_, unmuteErr := h.CoreSystems().Mute.Unmute(ctx, CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: role, Target: target})
		if unmuteErr == nil {
			count++
		}
	}
	if role == groupRoleSuperOwner {
		owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
		if ownerErr == nil && owner.Active {
			if _, unmuteErr := h.CoreSystems().Mute.Unmute(ctx, CoreRequest{GroupID: c.Chat().ID, ActorID: c.Sender().ID, ActorRole: role, Target: Member{TelegramID: owner.TelegramID, Username: owner.Username, Name: strings.TrimSpace(owner.FirstName + " " + owner.LastName)}}); unmuteErr == nil {
				count++
			}
		}
	}
	return count, nil
}

// formatSpecialMemberRoster follows the exact visual structure of the bot-owner
// list while showing only special members (never the group owner or other roles).
func formatSpecialMemberRoster(items []Member) string {
	var b strings.Builder
	b.WriteString(msgCentralizedCF3D2763EEBA0E3B)
	b.WriteString("\n✎﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏\n")
	b.WriteString(msgCentralized86DB3C968EDF922D)
	if len(items) == 0 {
		b.WriteString(msgCentralizedD25D704BEC76859D)
	} else {
		for _, member := range items {
			fmt.Fprintf(&b, "⭐ %s ﹏ <code>%d</code>\n",
				groupListMemberLabel(member.Name, member.Username, member.TelegramID), member.TelegramID)
		}
	}
	b.WriteString(msgCentralized2D50CA5D4C3EE6E8)
	b.WriteString("\n🐺 <b>WOLF SECURITY</b>")
	return b.String()
}

func (h *Handler) sendSpecialMemberList(c tele.Context, items []Member) error {
	sent, err := h.bot.Send(c.Chat(), rightAlignGroupAdminList(ensureRTL(formatSpecialMemberRoster(items))),
		&tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(sent, groupAdminListDeleteAfter)
	return nil
}
