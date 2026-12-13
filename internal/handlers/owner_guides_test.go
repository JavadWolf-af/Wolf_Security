package handlers

import (
	"strings"
	"testing"
)

func hasCopyCommand(commands []copyCommand, value string) bool {
	for _, command := range commands {
		if command.value == value {
			return true
		}
	}
	return false
}

func TestOwnerActionGuidesContainPairedCommands(t *testing.T) {
	tests := []struct {
		action   string
		commands []string
	}{
		{"add_admin", []string{"تنظیم مدیر @username", "حذف مدیر @username", "فهرست مدیران"}},
		{"remove_admin", []string{"تنظیم مدیر @username", "حذف مدیر @username"}},
		{"add_special", []string{"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username"}},
		{"add_special_timed", []string{"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username"}},
		{"remove_special", []string{"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username"}},
		{"ban", []string{"بن @username", "بن 60 @username", "حذف بن @username", "حذف سیک @username", "حذف اخراج @username", "حذف کیک @username"}},
		{"ban_timed", []string{"بن @username", "بن 60 @username", "رفع بن @username"}},
		{"unban", []string{"بن @username", "بن 60 @username", "رفع بن @username", "حذف بن @username"}},
		{"mute", []string{"سکوت @username", "سکوت 60 @username", "رفع سکوت @username", "حذف سکوت @username"}},
		{"mute_timed", []string{"سکوت @username", "سکوت 60 @username", "رفع سکوت @username"}},
		{"unmute", []string{"سکوت @username", "سکوت 60 @username", "رفع سکوت @username", "حذف سکوت @username"}},
		{"warn", []string{"اخطار @username تبلیغ", "حذف اخطار @username", "حذف اخطارها @username"}},
		{"clear_warnings", []string{"اخطار @username تبلیغ", "حذف اخطار @username", "حذف اخطارها @username"}},
	}

	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			_, description, commands, ok := ownerActionGuide(tt.action)
			if !ok || description == "" {
				t.Fatal("guide must exist and include a description")
			}
			for _, want := range tt.commands {
				if !hasCopyCommand(commands, want) {
					t.Errorf("guide %q is missing copy command %q", tt.action, want)
				}
			}
		})
	}
}

func TestGroupCommandGuideContainsAllInverseActions(t *testing.T) {
	commands := groupCommandGuide()
	for _, want := range []string{
		"تنظیم مدیر @username", "حذف مدیر @username",
		"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username",
		"بن @username", "بن 60 @username", "حذف بن @username",
		"سیک @username", "حذف سیک @username", "اخراج @username", "حذف اخراج @username", "حذف کیک @username",
		"سکوت @username", "سکوت 60 @username", "رفع سکوت @username", "حذف سکوت @username",
		"اخطار @username علت", "حذف اخطار @username", "حذف اخطارها @username",
	} {
		if !hasCopyCommand(commands, want) {
			t.Errorf("group guide is missing %q", want)
		}
	}
}

func TestGuideMessageShowsCommandsAsTextWithoutButtonInstructions(t *testing.T) {
	commands := []copyCommand{{label: "📋 افزودن مدیر", value: "تنظیم مدیر @username"}}
	message := buildCommandGuideMessage("<b>مدیریت مدیران</b>", "توضیح بخش", commands)
	if !strings.Contains(message, "<code>تنظیم مدیر @username</code>") {
		t.Fatal("guide must render the command as copyable monospace text")
	}
	if strings.Contains(message, "روی دکمه") || strings.Contains(message, "دکمه زیر") {
		t.Fatal("guide must not instruct users to press command-copy buttons")
	}
	if !strings.Contains(message, "ریپلای") || !strings.Contains(message, "شناسه عددی") || !strings.Contains(message, "یوزرنیم شناخته‌شده") {
		t.Fatal("guide must explain all supported target input methods")
	}
}
