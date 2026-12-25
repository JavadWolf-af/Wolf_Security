package app

import (
	"strings"
	"testing"
	"time"
)

func TestParseGuideDuration(t *testing.T) {
	tests := []struct {
		name  string
		input []string
		want  time.Duration
	}{
		{name: "default minutes", input: []string{"5"}, want: 5 * time.Minute},
		{name: "explicit minutes", input: []string{"5", "m"}, want: 5 * time.Minute},
		{name: "hours", input: []string{"5", "h"}, want: 5 * time.Hour},
		{name: "days", input: []string{"2", "d"}, want: 48 * time.Hour},
		{name: "weeks", input: []string{"1", "w"}, want: 7 * 24 * time.Hour},
		{name: "Persian minutes", input: []string{"۱۲", "دقیقه"}, want: 12 * time.Minute},
		{name: "Persian hours", input: []string{"۲", "ساعت"}, want: 2 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseGuideDuration(tt.input)
			if err != nil {
				t.Fatalf("parseGuideDuration() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("parseGuideDuration() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParseTemporaryAdminDuration(t *testing.T) {
	tests := []struct {
		name  string
		input []string
		want  time.Duration
	}{
		{name: "two days with Persian word", input: []string{"دو", "d"}, want: 48 * time.Hour},
		{name: "two days with Persian d pronunciation", input: []string{"دو", "دی"}, want: 48 * time.Hour},
		{name: "thirty minutes with Persian word", input: []string{"سی", "دقیقه"}, want: 30 * time.Minute},
		{name: "two weeks", input: []string{"2", "w"}, want: 14 * 24 * time.Hour},
		{name: "default minutes", input: []string{"30"}, want: 30 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTemporaryAdminDuration(tt.input)
			if err != nil {
				t.Fatalf("parseTemporaryAdminDuration() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("parseTemporaryAdminDuration() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParseTemporaryAdminDurationRejectsInvalidInput(t *testing.T) {
	for _, input := range [][]string{{}, {"0"}, {"-1"}, {"2", "month"}, {"2", "d", "extra"}, {"999999999999999999999999", "w"}} {
		if _, err := parseTemporaryAdminDuration(input); err == nil {
			t.Errorf("parseTemporaryAdminDuration(%v) expected an error", input)
		}
	}
}

func TestParseGuideDurationRejectsInvalidInput(t *testing.T) {
	for _, input := range [][]string{
		{},
		{"0"},
		{"-2"},
		{"3", "months"},
		{"3", "h", "extra"},
	} {
		if _, err := parseGuideDuration(input); err == nil {
			t.Errorf("parseGuideDuration(%v) expected an error", input)
		}
	}
}

func TestGuideModerationCommandRecognitionForTemporaryAdmin(t *testing.T) {
	for _, command := range []string{
		"تنظیم مدیر موقت ۲ روز",
		"SetTempMod 2 d @username",
		"settempmod 30 m",
	} {
		if !isGuideModerationCommandText(command) {
			t.Errorf("isGuideModerationCommandText(%q) = false, want true", command)
		}
	}
}

func TestGuideModerationSpecialMemberCommandRecognition(t *testing.T) {
	for _, command := range []string{
		"تنظیم ویژه @user",
		"حذف ویژه @user",
		"تنظیم ویژه موقت سی دقیقه @user",
		"تنظیم ویژه موقت دو دی @user",
		"لیست ویژه",
		"پاکسازی لیست ویژه",
		"SetVIP @user",
		"RemVIP @user",
		"SetTempVIP 30 m @user",
		"VIPList",
		"Clean VIPList",
	} {
		if !isGuideModerationCommandText(command) {
			t.Errorf("isGuideModerationCommandText(%q) = false, want true", command)
		}
	}
}

func TestFormatSpecialMemberRosterMatchesBotOwnerListStyle(t *testing.T) {
	message := formatSpecialMemberRoster([]Member{
		{TelegramID: 123456, Username: "sample_user", Name: "Sample User"},
	})

	for _, want := range []string{
		"❄️ <b>فهرست کاربران ویژه گروه</b> ❄️",
		"✎﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏﹏",
		"⭐ <b>کاربران ویژه ثبت‌شده در ربات:</b>",
		"⭐ Sample User ﹏ <code>123456</code>",
		"🧊 <b>مدیریت هوشمند، امنیت پایدار</b> 🧊",
		"🐺 <b>WOLF SECURITY</b>",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("special member list is missing %q", want)
		}
	}
	if strings.Contains(message, "مالک گروه") || strings.Contains(message, "1.") {
		t.Errorf("special member list must contain only special users and must not use the numbered manager-list format")
	}
}

func TestFormatSpecialMemberRosterEmptyState(t *testing.T) {
	message := formatSpecialMemberRoster(nil)
	if !strings.Contains(message, "هنوز کاربر ویژه‌ای در این گروه ثبت نشده است.") {
		t.Errorf("empty special member list must show its empty-state text")
	}
}
