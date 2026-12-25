package app

import "testing"

func TestParseAutoLockChatCommand(t *testing.T) {
	tests := []struct {
		input   string
		command autoLockChatCommand
		matched bool
	}{
		{"تنظیم قفل خودکار", autoLockChatEnable, true},
		{"SetAutoLock", autoLockChatEnable, true},
		{"حذف قفل خودکار", autoLockChatDisable, true},
		{"RemAutoLock", autoLockChatDisable, true},
		{"وضعیت قفل خودکار", autoLockChatStatus, true},
		{"AutoLockStatus", autoLockChatStatus, true},
		{"تنظیم قفل خودکار گروه", "", false},
		{"وضعیت گروه", "", false},
	}
	for _, tt := range tests {
		got, matched := parseAutoLockChatCommand(tt.input)
		if got != tt.command || matched != tt.matched {
			t.Errorf("parseAutoLockChatCommand(%q) = (%q, %v); want (%q, %v)", tt.input, got, matched, tt.command, tt.matched)
		}
	}
}
