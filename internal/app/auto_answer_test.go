package app

import (
	"strings"
	"testing"

	tele "gopkg.in/telebot.v4"
)

func TestParseAutoAnswerCommand(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		action  string
		trigger string
		matched bool
	}{
		{name: "Persian add", input: "تنظیم پاسخ قیمت محصولات", action: "add", trigger: "قیمت محصولات", matched: true},
		{name: "Persian add with Arabic Yeh in trigger", input: "تنظیم پاسخ قيمت محصولات", action: "add", trigger: "قيمت محصولات", matched: true},
		{name: "Persian add with extra spaces", input: "تنظیم پاسخ   قوانین گروه", action: "add", trigger: "قوانین گروه", matched: true},
		{name: "English add", input: "SetAnswer Price List", action: "add", trigger: "Price List", matched: true},
		{name: "Persian list", input: "لیست پاسخ", action: "list", matched: true},
		{name: "Persian list with Arabic Yeh", input: "ل\u064aست پاسخ", action: "list", matched: true},
		{name: "Persian panel with ZWNJ", input: "پنل پاسخ‌ها", action: "panel", matched: true},
		{name: "Persian panel without ZWNJ", input: "پنل پاسخها", action: "panel", matched: true},
		{name: "Persian panel with space", input: "پنل پاسخ ها", action: "panel", matched: true},
		{name: "Short Persian panel", input: "پنل پاسخ", action: "panel", matched: true},
		{name: "Persian delete all responses for trigger", input: "حذف پاسخ قیمت", action: "delete", trigger: "قیمت", matched: true},
		{name: "Persian delete multiword trigger", input: "حذف پاسخ قیمت محصولات", action: "delete", trigger: "قیمت محصولات", matched: true},
		{name: "English delete all responses for trigger", input: "DelAnswer Price List", action: "delete", trigger: "Price List", matched: true},
		{name: "English list", input: "AnswerList", action: "list", matched: true},
		{name: "Persian clear", input: "پاکسازی لیست پاسخ", action: "clear", matched: true},
		{name: "Persian clear with Arabic Yeh", input: "پاکساز\u064a ل\u064aست پاسخ", action: "clear", matched: true},
		{name: "English clear", input: "Clean AnswerList", action: "clear", matched: true},
		{name: "ordinary text", input: "قیمت محصولات", matched: false},
		{name: "invalid suffix", input: "AnswerList extra", matched: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := parseAutoAnswerCommand(test.input)
			if got.Matched != test.matched || got.Action != test.action || got.Trigger != test.trigger {

				t.Fatalf("parseAutoAnswerCommand(%q) = %#v, want action=%q trigger=%q matched=%v",
					test.input, got, test.action, test.trigger, test.matched)
			}
		})
	}
}

func TestAutoAnswerKeysMatchExactlyAfterNormalization(t *testing.T) {
	tests := []struct {
		left, right string
		want        bool
	}{
		{left: "قیمت", right: "قیمت", want: true},
		{left: "قیمت", right: "  قیمت  ", want: true},
		{left: "قیمت", right: "قيمت", want: true},
		{left: "کالا", right: "كالا", want: true},
		{left: "سلام   دنیا", right: "سلام دنیا", want: true},
		{left: "Price", right: "price", want: true},
		{left: "قیمت", right: "قیمت محصولات", want: false},
		{left: "قیمت", right: "قیمت؟", want: false},
		{left: "price", right: "price list", want: false},
	}
	for _, test := range tests {
		if got := autoAnswerKeysMatch(test.left, test.right); got != test.want {
			t.Errorf("autoAnswerKeysMatch(%q, %q) = %v, want %v", test.left, test.right, got, test.want)
		}
	}
}

func TestAutoAnswerManagementCommandsAreRestricted(t *testing.T) {
	for _, command := range []string{
		"تنظیم پاسخ قیمت",
		"لیست پاسخ",
		"پاکسازی لیست پاسخ",
		"ل\u064aست پاسخ",
		"پاکساز\u064a ل\u064aست پاسخ",
		"پنل پاسخ‌ها",
		"حذف پاسخ قیمت",
		"SetAnswer price",
		"AnswerList",
		"Clean AnswerList",
		"AnswerPanel",
		"DelAnswer price",
	} {
		if !isWolfManagementCommandText(command) {
			t.Errorf("auto-answer command %q was not classified as management", command)
		}
	}
}

func TestFormatAutoAnswerPanelNumbersResponses(t *testing.T) {
	got := formatAutoAnswerPanel([]autoAnswerPanelEntry{
		{Trigger: "قیمت", ResponsePreviews: []string{"سلام خسته نباشید.", "گیف", "ویدیو"}},
	})
	for _, want := range []string{"<b>قیمت:</b>", "<b>پاسخ‌ها:</b> ۱. سلام خسته نباشید.، ۲. گیف، ۳. ویدیو", "حذف پاسخ قیمت"} {
		if !strings.Contains(got, want) {
			t.Errorf("formatAutoAnswerPanel() missing %q in %q", want, got)
		}
	}
}

func TestFormatAutoAnswerPanelSeparatesTriggers(t *testing.T) {
	got := formatAutoAnswerPanel([]autoAnswerPanelEntry{
		{Trigger: "قیمت", ResponsePreviews: []string{"متن اول", "متن دوم"}},
		{Trigger: "کن", ResponsePreviews: []string{"عکس"}},
	})
	if !strings.Contains(got, "۲. متن دوم\n\n<b>کن:</b>") {
		t.Errorf("formatAutoAnswerPanel() should leave a blank line between triggers: %q", got)
	}
}

func TestAutoAnswerMessagePreview(t *testing.T) {
	tests := []struct {
		name    string
		message *tele.Message
		want    string
	}{
		{name: "plain text", message: &tele.Message{Text: "  سلام   خسته نباشید. "}, want: "سلام خسته نباشید."},
		{name: "sticker", message: &tele.Message{Sticker: &tele.Sticker{}}, want: "استیکر"},
		{name: "gif", message: &tele.Message{Animation: &tele.Animation{}}, want: "گیف"},
		{name: "video", message: &tele.Message{Video: &tele.Video{}}, want: "ویدیو"},
		{name: "photo", message: &tele.Message{Photo: &tele.Photo{}}, want: "عکس"},
		{name: "captioned gif", message: &tele.Message{Animation: &tele.Animation{}, Caption: "  نمونه   گیف "}, want: "گیف: نمونه گیف"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := autoAnswerMessagePreview(test.message); got != test.want {
				t.Errorf("autoAnswerMessagePreview() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestFormatAutoAnswerPanelEscapesPreviewHTML(t *testing.T) {
	got := formatAutoAnswerPanel([]autoAnswerPanelEntry{
		{Trigger: "قیمت", ResponsePreviews: []string{"<b>متن</b>"}},
	})
	if !strings.Contains(got, "&lt;b&gt;متن&lt;/b&gt;") {
		t.Fatalf("formatAutoAnswerPanel() did not escape preview HTML: %q", got)
	}
}
