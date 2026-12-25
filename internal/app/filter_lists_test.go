package app

import (
	"strings"
	"testing"
)

func TestParseFilterChatCommand(t *testing.T) {
	tests := []struct {
		input  string
		action string
		value  string
		match  bool
	}{
		{"فیلتر کردن چت جی پی تی", "add", "چت جی پی تی", true},
		{"AddFilter Chat GPT", "add", "chat gpt", true},
		{"حذف فیلتر دلار", "remove", "دلار", true},
		{"RemFilter Dollar", "remove", "dollar", true},
		{"لیست فیلتر", "list", "", true},
		{"FilterList", "list", "", true},
		{"پاکسازی لیست فیلتر", "clear", "", true},
		{"Clean FilterList", "clear", "", true},
		{"فیلتر پی وی", "private", "", true},
		{"فیلتر پیوی", "private", "", true},
		{"فیلترپیوی", "private", "", true},
		{"FilterPV", "private", "", true},
		{"فیلتر کردن", "add", "", true},
		{"فیلتر اخطار دلار", "", "", false},
		{"فیلتر بن دلار", "", "", false},
		{"فیلتر سکوت دلار", "", "", false},
		{"FilterWarn dollar", "", "", false},
		{"FilterBan dollar", "", "", false},
		{"FilterMute dollar", "", "", false},
		{"Filter", "", "", false},
		{"این یک پیام عادی است", "", "", false},
	}
	for _, tt := range tests {
		got := parseFilterChatCommand(tt.input)
		if got.Matched != tt.match || got.Action != tt.action || got.Value != tt.value {
			t.Errorf("parseFilterChatCommand(%q) = %#v; want matched=%v action=%q value=%q",
				tt.input, got, tt.match, tt.action, tt.value)
		}
	}
}

func TestFormatFilterWordRosterUsesBotOwnerListStyleAndSpoilers(t *testing.T) {
	got := formatFilterWordRoster([]string{"چت جی پی تی", "dollar<&"})
	for _, want := range []string{
		"فهرست کلمات فیلترشده گروه",
		"✎﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏",
		"مدیریت هوشمند، امنیت پایدار",
		"WOLF SECURITY",
		"<tg-spoiler>چت جی پی تی</tg-spoiler>",
		"<tg-spoiler>dollar&lt;&amp;</tg-spoiler>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("filter roster missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "123") || strings.Contains(got, "1.") {
		t.Fatalf("filter roster must not show numeric IDs or numbered rows: %q", got)
	}
}

func TestFormatFilterWordRosterEmptyState(t *testing.T) {
	got := formatFilterWordRoster(nil)
	if !strings.Contains(got, "هنوز کلمه‌ای در فهرست فیلتر ثبت نشده است.") {
		t.Fatalf("expected clear empty-state text, got %q", got)
	}
	if !strings.Contains(got, "WOLF SECURITY") {
		t.Fatalf("expected branded roster footer, got %q", got)
	}
}
