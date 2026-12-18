package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

//go:embed guide_data.json
var groupGuideJSON []byte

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
		{"• مدیریت قفل‌ها"},
		{"• تبچی ها", "• تنظیمی"},
		{"• مجازات کاربران", "• پنل کاربر"},
		{"• ارتقا و عزل کاربران"},
		{"• پاکسازی", "• فیلتر کلمات"},
		{"• خوش‌ آمدگویی", "• اد اجباری"},
		{"• آمار فعالیت‌ها", "• عضویت اجباری"},
		{"• پاسخ خودکار"},
		{"• سرگرمی و کاربردی"},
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
	buttonRows := groupGuideButtonRows(children)\n\tif len(path) == 0 {\n\t\tbuttonRows = groupGuideHomeButtonRows(children)\n\t}\n\tfor _, entries := range buttonRows {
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
	back := m.Data("◀ بازگشت", "guide:back:"+strconv.Itoa(parentID), "")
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
				lines[i] = "❯ <code>\u200e" + html.EscapeString(command) + "</code>"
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
		return c.Respond(&tele.CallbackResponse{Text: "این پنل متعلق به شما نیست."})
	}

	entry, ok := groupGuideByID[entryID]
	if !ok {
		return c.Respond(&tele.CallbackResponse{Text: "صفحه راهنما پیدا نشد."})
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
			return c.Respond(&tele.CallbackResponse{Text: "صفحه راهنما نامعتبر است."})
		}
		return h.showGroupGuide(c, id)
	case strings.HasPrefix(data, "guide:back:"):
		id, err := strconv.Atoi(strings.TrimPrefix(data, "guide:back:"))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "مسیر بازگشت نامعتبر است."})
		}
		if id == 0 {
			return h.showGroupPanelPlaceholder(c, "• لطفاً بخش مورد نظر را انتخاب کنید:")
		}
		return h.showGroupGuide(c, id)
	default:
		return c.Respond(&tele.CallbackResponse{Text: "درخواست راهنما نامعتبر است."})
	}
}
