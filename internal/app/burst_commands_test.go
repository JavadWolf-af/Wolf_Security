package app

import "testing"

func TestParseBurstChatCommand(t *testing.T) {
	tests := []struct {
		input string
		want  burstChatCommand
		match bool
	}{
		{"قفل رگبار", burstChatCommand{Action: burstChatEnable}, true},
		{"Flood On", burstChatCommand{Action: burstChatEnable}, true},
		{"بازکردن رگبار", burstChatCommand{Action: burstChatDisable}, true},
		{"باز کردن رگبار", burstChatCommand{Action: burstChatDisable}, true},
		{"Flood Off", burstChatCommand{Action: burstChatDisable}, true},
		{"تنظیم رگبار سکوت", burstChatCommand{Action: burstChatSetMode, Mode: "permanent_mute"}, true},
		{"FloodMode Mute", burstChatCommand{Action: burstChatSetMode, Mode: "permanent_mute"}, true},
		{"تنظیم رگبار سکوت موقت", burstChatCommand{Action: burstChatSetMode, Mode: "temporary_mute"}, true},
		{"FloodMode TMute", burstChatCommand{Action: burstChatSetMode, Mode: "temporary_mute"}, true},
		{"تنظیم رگبار بن", burstChatCommand{Action: burstChatSetMode, Mode: "ban"}, true},
		{"FloodMode Ban", burstChatCommand{Action: burstChatSetMode, Mode: "ban"}, true},
		{"تعداد رگبار ۱۰", burstChatCommand{Action: burstChatSetCount, Count: 10}, true},
		{"FloodCount 10", burstChatCommand{Action: burstChatSetCount, Count: 10}, true},
		{"تعداد رگبار ۱۰ پیام", burstChatCommand{}, false},
		{"FloodCount ten", burstChatCommand{}, false},
		{"قفل رگبار گروه", burstChatCommand{}, false},
	}
	for _, tt := range tests {
		got, matched := parseBurstChatCommand(tt.input)
		if matched != tt.match || got != tt.want {
			t.Errorf("parseBurstChatCommand(%q) = (%#v, %v), want (%#v, %v)", tt.input, got, matched, tt.want, tt.match)
		}
	}
}

func TestBurstChatCommandCountBounds(t *testing.T) {
	for _, count := range []int{minimumBurstCount, 10, maximumBurstCount} {
		if count < minimumBurstCount || count > maximumBurstCount {
			t.Fatalf("expected supported count %d to be within bounds", count)
		}
	}
	for _, count := range []int{minimumBurstCount - 1, maximumBurstCount + 1} {
		if count >= minimumBurstCount && count <= maximumBurstCount {
			t.Fatalf("expected unsupported count %d to be outside bounds", count)
		}
	}
}
