package app

import "testing"

func TestParseStrictChatCommand(t *testing.T) {
	tests := []struct {
		input   string
		action  string
		key     string
		mode    string
		minutes int
	}{
		{"قفل سختگیرانه", "master_on", "", "", 0},
		{"بازکردن سختگیرانه", "master_off", "", "", 0},
		{"Strict On", "master_on", "", "", 0},
		{"Strict Off", "master_off", "", "", 0},
		{"قفل سختگیرانه فوروارد", "type_on", "forward", "", 0},
		{"باز کردن قفل سختگیرانه فوروارد", "type_off", "forward", "", 0},
		{"قفل سختگیرانه عکس", "type_on", "photo", "", 0},
		{"Lock Strict AnimatedSticker", "type_on", "animated_sticker", "", 0},
		{"Unlock Strict Document", "type_off", "file", "", 0},
		{"وضعیت سختگیرانه سکوت", "punishment", "", "temporary_mute", 30},
		{"وضعیت سختگیرانه سکوت ۴۵", "punishment", "", "temporary_mute", 45},
		{"وضعیت سختگیرانه بن", "punishment", "", "ban", 0},
		{"StrictMode Mute", "punishment", "", "temporary_mute", 30},
		{"StrictMode Ban", "punishment", "", "ban", 0},
		{"StrictMute 30", "punishment", "", "temporary_mute", 30},
	}
	for _, tt := range tests {
		got, ok := parseStrictChatCommand(tt.input)
		if !ok {
			t.Errorf("parseStrictChatCommand(%q) did not match", tt.input)
			continue
		}
		if got.Action != tt.action || got.Key != tt.key || got.Mode != tt.mode || got.MuteMinutes != tt.minutes {
			t.Errorf("parseStrictChatCommand(%q) = %+v, want action=%q key=%q mode=%q minutes=%d", tt.input, got, tt.action, tt.key, tt.mode, tt.minutes)
		}
	}
}

func TestParseStrictChatCommandRejectsWarnAndInvalidTypes(t *testing.T) {
	for _, input := range []string{
		"وضعیت سختگیرانه اخطار",
		"StrictMode Warn",
		"قفل سختگیرانه اخطار",
		"باز کردن قفل سختگیرانه ناموجود",
		"StrictMute 0",
	} {
		if _, ok := parseStrictChatCommand(input); ok {
			t.Errorf("parseStrictChatCommand(%q) must not match", input)
		}
	}
}
