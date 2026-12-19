package main

import (
	"testing"
	"time"
)

func TestParseGroupWideLockCommand(t *testing.T) {
	tests := []struct {
		input string
		matched bool
		enabled bool
		duration time.Duration
	}{
		{"قفل گروه", true, true, 0},
		{"قفل گروه ۱۰ دقیقه", true, true, 10*time.Minute},
		{"قفل گروه ۲ ساعت", true, true, 2*time.Hour},
		{"قفل گروه ۳ روز", true, true, 72*time.Hour},
		{"Lock Group", true, true, 0},
		{"Lock Group 10 m", true, true, 10*time.Minute},
		{"Lock Group 2 h", true, true, 2*time.Hour},
		{"Lock Group 3 d", true, true, 72*time.Hour},
		{"UnLock Group", true, false, 0},
		{"بازکردن گروه", true, false, 0},
		{"قفل گروه 0 دقیقه", false, false, 0},
		{"قفل گروه ۵ ماه", false, false, 0},
	}
	for _, tt := range tests {
		got := parseGroupWideLockCommand(tt.input)
		if got.Matched != tt.matched || got.Enabled != tt.enabled || got.Duration != tt.duration {
			t.Errorf("parseGroupWideLockCommand(%q) = %+v; want matched=%v enabled=%v duration=%v", tt.input, got, tt.matched, tt.enabled, tt.duration)
		}
	}
}
