package app

import (
	"strings"
	"testing"

	"github.com/JavadWolf-af/Wolf_Security/entertainment"
)

func TestParseFontCommand(t *testing.T) {
	tests := []struct {
		name, input, wantText string
		wantMatch             bool
	}{
		{"Persian command", "فونت سلام دوستان", "سلام دوستان", true},
		{"English command", "font Hello there", "Hello there", true},
		{"English command case insensitive", "FONT Hello", "Hello", true},
		{"command without text", "فونت", "", true},
		{"unrelated word", "فونت‌شناسی", "", false},
		{"not a command prefix", "این فونت زیباست", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotText, gotMatch := entertainment.ParseFontCommand(test.input)
			if gotText != test.wantText || gotMatch != test.wantMatch {
				t.Fatalf("ParseFontCommand(%q) = (%q, %v), want (%q, %v)", test.input, gotText, gotMatch, test.wantText, test.wantMatch)
			}
		})
	}
}

func TestPersianStretchText(t *testing.T) {
	for input, want := range map[string]string{
		"سلام": "سـلـام", "خوب": "خـوب", "روز": "روز",
	} {
		if got := entertainment.PersianStretchText(input); got != want {
			t.Errorf("PersianStretchText(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRenderFontVariantsEscapesHTML(t *testing.T) {
	got := entertainment.RenderFontVariants("<سلام>")
	if !strings.Contains(got, "&lt;سلام&gt;") ||
		!strings.Contains(got, "<b>&lt;سلام&gt;</b>") ||
		!strings.Contains(got, "قاب‌دار") ||
		!strings.Contains(got, "جداکننده") {
		t.Fatalf("font variants are missing or unsafe: %q", got)
	}
}
