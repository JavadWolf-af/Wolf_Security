package app

import (
	"testing"
	"time"
)

func TestLimitDurationUnitBounds(t *testing.T) {
	tests := []struct {
		unit   string
		amount int
		want   time.Duration
	}{
		{"m", 0, time.Minute}, {"m", 60, 60 * time.Minute}, {"m", 61, 60 * time.Minute},
		{"h", 1, time.Hour}, {"h", 24, 24 * time.Hour}, {"h", 25, 24 * time.Hour},
		{"d", 1, 24 * time.Hour}, {"d", 2, 48 * time.Hour}, {"d", 3, 48 * time.Hour},
	}
	for _, tt := range tests {
		if got := normalizeLimitDuration(tt.unit, tt.amount); got != tt.want {
			t.Errorf("normalizeLimitDuration(%q, %d) = %s, want %s", tt.unit, tt.amount, got, tt.want)
		}
	}
}

func TestLimitDurationParts(t *testing.T) {
	tests := []struct {
		duration time.Duration
		unit     string
		amount   int
		label    string
	}{
		{5 * time.Minute, "m", 5, "دقیقه"},
		{24 * time.Hour, "h", 24, "ساعت"},
		{48 * time.Hour, "d", 2, "روز"},
	}
	for _, tt := range tests {
		amount, label := limitDurationParts(tt.duration, tt.unit)
		if amount != tt.amount || label != tt.label {
			t.Errorf("limitDurationParts(%s, %q) = (%d, %q)", tt.duration, tt.unit, amount, label)
		}
	}
}

func TestLimitLockDefaultsAndBounds(t *testing.T) {
	if defaultLimitCount != 10 || minimumLimitCount != 1 || maximumLimitCount != 100 {
		t.Fatal("limit-lock message count must default to 10 and stay within 1..100")
	}
	if defaultLimitDuration != 5*time.Minute {
		t.Fatalf("default limit duration = %s, want 5m", defaultLimitDuration)
	}
	if minimumLimitReport != 10*time.Second || defaultLimitReport != time.Minute || maximumLimitReport != time.Hour {
		t.Fatal("unexpected report interval bounds/default")
	}
}

func TestFormatLimitDuration(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     string
	}{
		{time.Minute, "۱ دقیقه"},
		{time.Hour, "۱ ساعت"},
		{24 * time.Hour, "۱ روز"},
		{time.Minute + 38*time.Second, "۱ دقیقه و ۳۸ ثانیه"},
	}
	for _, tt := range tests {
		if got := formatLimitDuration(tt.duration); got != tt.want {
			t.Errorf("formatLimitDuration(%s) = %q, want %q", tt.duration, got, tt.want)
		}
	}
}

func TestLimitLockUserKeyIsScopedToGroupAndUser(t *testing.T) {
	if limitLockUserKey(-1001, 42) != "-1001:42" {
		t.Fatal("limit-lock runtime keys must include both group and user IDs")
	}
	if limitLockUserKey(-1001, 42) == limitLockUserKey(-1002, 42) {
		t.Fatal("the same user in different groups must have independent limit windows")
	}
}

func TestParseLimitLockCommands(t *testing.T) {
	tests := []struct {
		input, action string
		amount        int
	}{
		{"قفل لیمیت", "enable", 0},
		{"Limit On", "enable", 0},
		{"باز کردن لیمیت", "disable", 0},
		{"Limit Off", "disable", 0},
		{"تنظیم تعداد لیمیت 5", "count", 5},
		{"LimitCount 5", "count", 5},
		{"تنظیم زمان لیمیت 60", "time", 60},
		{"LimitTime 60", "time", 60},
		{"تنظیم تعداد لیمیت ۵", "count", 5},
	}
	for _, tt := range tests {
		got, ok := parseLimitLockCommand(tt.input)
		if !ok || got.Action != tt.action || got.Amount != tt.amount {
			t.Errorf("parseLimitLockCommand(%q) = (%+v, %v), want action=%q amount=%d", tt.input, got, ok, tt.action, tt.amount)
		}
	}
	for _, input := range []string{"سلام", "قفل لیمیت لطفا", "LimitCount 0", "LimitTime abc", "LimitCount 5 extra"} {
		if _, ok := parseLimitLockCommand(input); ok {
			t.Errorf("unrelated or invalid command %q must not match", input)
		}
	}
}
