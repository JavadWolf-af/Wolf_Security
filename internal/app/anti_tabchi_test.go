package app

import "testing"

func TestAntiTabchiScore(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		advertiser   bool
		wantDetected bool
	}{
		{name: "invite link", body: "برای عضویت وارد گروه شوید https://t.me/+AbCdEf", wantDetected: true},
		{name: "promotional link", body: "تخفیف ویژه، از لینک خرید کنید https://example.com", advertiser: true, wantDetected: true},
		{name: "ordinary single link without advertiser lock", body: "اطلاعات بیشتر https://example.com", wantDetected: false},
		{name: "ordinary single link with advertiser lock", body: "اطلاعات بیشتر https://example.com", advertiser: true, wantDetected: false},
		{name: "plain message", body: "سلام دوستان روز بخیر", advertiser: true, wantDetected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score, _ := antiTabchiScore(tt.body, tt.advertiser)
			if got := score >= 4; got != tt.wantDetected {
				t.Fatalf("score=%d detected=%v, want %v", score, got, tt.wantDetected)
			}
		})
	}
}

func TestParseAntiTabchiCommandsChangeOnlyTheirOwnSetting(t *testing.T) {
	tests := []struct {
		command string
		key     string
		enabled bool
	}{
		{"قفل تبچی", antiTabchiEnabledKey, true},
		{"قفل تب", antiTabchiEnabledKey, true},
		{"بازکردن تبچی", antiTabchiEnabledKey, false},
		{"قفل تبلیغ‌گر", antiAdvertiserEnabledKey, true},
		{"قفل تبلیغگر", antiAdvertiserEnabledKey, true},
		{"بازکردن تبلیغگر", antiAdvertiserEnabledKey, false},
		{"قفل لینک در بیو", antiBioLinkEnabledKey, true},
		{"بازکردن لینک در بیو", antiBioLinkEnabledKey, false},
		{"Lock Tabchi", antiTabchiEnabledKey, true},
		{"Unlock Tabchi", antiTabchiEnabledKey, false},
		{"Lock Advertiser", antiAdvertiserEnabledKey, true},
		{"Unlock Advertiser", antiAdvertiserEnabledKey, false},
		{"Lock Bio Link", antiBioLinkEnabledKey, true},
		{"Unlock Bio Link", antiBioLinkEnabledKey, false},
		{"باز کردن لینک در بیو", antiBioLinkEnabledKey, false},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			got, ok := parseAntiTabchiCommand(tt.command)
			if !ok {
				t.Fatalf("command %q was not recognized", tt.command)
			}
			if got.SettingKey != tt.key || got.Enabled != tt.enabled {
				t.Fatalf("command %q changed (%q, %v), want (%q, %v)", tt.command, got.SettingKey, got.Enabled, tt.key, tt.enabled)
			}
		})
	}
}

func TestParseAntiTabchiCommandRejectsUnrelatedText(t *testing.T) {
	for _, command := range []string{
		"سلام دوستان",
		"قفل لینک",
		"بازکردن تبچی لطفا",
		"Lock something",
	} {
		if _, ok := parseAntiTabchiCommand(command); ok {
			t.Errorf("unrelated text %q must not match", command)
		}
	}
}
