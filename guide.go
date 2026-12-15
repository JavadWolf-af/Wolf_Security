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

func groupGuideMarkup(path []string, children []groupGuideEntry) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, (len(children)+1)/2+1)
	for i := 0; i < len(children); i += 2 {
		left := children[i]
		leftButton := m.Data(left.Path[len(left.Path)-1], fmt.Sprintf("guide:open:%d", left.ID), "")
		leftButton.Style = tele.ButtonStylePrimary
		if i+1 < len(children) {
			right := children[i+1]
			rightButton := m.Data(right.Path[len(right.Path)-1], fmt.Sprintf("guide:open:%d", right.ID), "")
			rightButton.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(leftButton, rightButton))
		} else {
			rows = append(rows, m.Row(leftButton))
		}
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
				lines[i] = "❯ <code>" + html.EscapeString(command) + "</code>"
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
