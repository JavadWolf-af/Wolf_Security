package handlers

import (
	"math"
	"reflect"
	"testing"
)

func TestParseGroupModerationCommand(t *testing.T) {
	tests := []struct {
		input   string
		command string
		args    []string
	}{
		{input: "تنظیم مدیر @example_user", command: "تنظیم مدیر", args: []string{"@example_user"}},
		{input: "فهرست مدیران", command: "فهرست مدیران", args: nil},
		{input: "تنظیم ویژه ۶۰", command: "تنظیم ویژه", args: []string{"۶۰"}},
		{input: "بن 24 123456789", command: "بن", args: []string{"24", "123456789"}},
		{input: "سیک ١٢ @example_user", command: "سیک", args: []string{"١٢", "@example_user"}},
		{input: "کیک @example_user", command: "کیک", args: []string{"@example_user"}},
		{input: "اخطار ارسال تبلیغ @example_user", command: "اخطار", args: []string{"ارسال", "تبلیغ", "@example_user"}},
		{input: "اخطار @example_user ارسال تبلیغ", command: "اخطار", args: []string{"@example_user", "ارسال", "تبلیغ"}},
		{input: "اخطار ارسال تبلیغ 123456789", command: "اخطار", args: []string{"ارسال", "تبلیغ", "123456789"}},
		{input: "اخطار", command: "اخطار", args: nil},
		{input: "بن", command: "بن", args: nil},
		{input: "بن ۲۴", command: "بن", args: []string{"۲۴"}},
		{input: "سکوت ۶۰", command: "سکوت", args: []string{"۶۰"}},
		{input: "تنظیم ویژه 1", command: "تنظیم ویژه", args: []string{"1"}},
		{input: "حذف ویژه @example_user", command: "حذف ویژه", args: []string{"@example_user"}},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			command, args, ok := parseGroupModerationCommand(tt.input)
			if !ok {
				t.Fatal("expected command to be recognized")
			}
			if command != tt.command {
				t.Fatalf("command = %q, want %q", command, tt.command)
			}
			if !reflect.DeepEqual(args, tt.args) {
				t.Fatalf("args = %#v, want %#v", args, tt.args)
			}
		})
	}
}

func TestParsePositiveMinutesSupportsPersianAndArabicDigits(t *testing.T) {
	cases := map[string]int64{
		"1":   1,
		"۶۰":  60,
		"١٢٣": 123,
	}
	for input, want := range cases {
		got, ok := parsePositiveMinutes(input)
		if !ok || got != want {
			t.Fatalf("parsePositiveMinutes(%q) = %d, %v; want %d, true", input, got, ok, want)
		}
	}
	if _, ok := parsePositiveMinutes("۰"); ok {
		t.Fatal("zero must not be accepted as a positive duration")
	}
	if _, ok := parsePositiveMinutes("abc"); ok {
		t.Fatal("non-numeric duration must be rejected")
	}
}

func TestMinutesFromNowRejectsInvalidAndOverflowDurations(t *testing.T) {
	if _, err := minutesFromNow(0); err == nil {
		t.Fatal("zero minutes must be rejected")
	}
	if _, err := minutesFromNow(-1); err == nil {
		t.Fatal("negative minutes must be rejected")
	}
	if _, err := minutesFromNow(math.MaxInt64); err == nil {
		t.Fatal("overflowing minutes must be rejected")
	}
	if _, err := minutesFromNow(60); err != nil {
		t.Fatalf("valid duration should be accepted: %v", err)
	}
}
