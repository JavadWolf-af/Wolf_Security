package app

import "testing"

func TestParseMediaDuration(t *testing.T) {
	tests := []struct {
		input string
		want  int64
		ok    bool
	}{
		{"15", 15, true}, {"۶ ساعت", 360, true}, {"6 h", 360, true}, {"6 d", 8640, true},
		{"2 روز", 2880, true}, {"0", 0, false}, {"3 weeks", 0, false}, {"", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseMediaDuration(tt.input)
		if got != tt.want || ok != tt.ok {
			t.Errorf("parseMediaDuration(%q)=(%d,%v), want (%d,%v)", tt.input, got, ok, tt.want, tt.ok)
		}
	}
}
func TestParseMediaLockCommand(t *testing.T) {
	tests := []struct {
		input, kind string
		minutes     int64
		matched     bool
	}{
		{"قفل رسانه", "permanent", 0, true},
		{"قفل رسانه 15", "timed", 15, true},
		{"قفل رسانه ۶ ساعت", "timed", 360, true},
		{"قفل رسانه 6 h", "timed", 360, true},
		{"قفل رسانه 6 d", "timed", 8640, true},
		{"قفل رسانه موقت ۱۵", "temporary", 15, true},
		{"قفل رسانه موقت 6 ساعت", "temporary", 360, true},
		{"Lock Media 2 d", "timed", 2880, true},
		{"Lock TMedia 15", "temporary", 15, true},
		{"بازکردن رسانه", "unlock", 0, true},
		{"قفل رسانه نامعتبر", "", 0, false},
	}
	for _, tt := range tests {
		got := parseMediaLockCommand(tt.input)
		if got.kind != tt.kind || got.minutes != tt.minutes || got.matched != tt.matched {
			t.Errorf("parseMediaLockCommand(%q)=%#v, want kind=%q minutes=%d matched=%v", tt.input, got, tt.kind, tt.minutes, tt.matched)
		}
	}
}
