package app

import "testing"

func TestEffectiveUserLockSetting(t *testing.T) {
	tests := []struct {
		name         string
		groupEnabled bool
		override     bool
		hasOverride  bool
		want         bool
	}{
		{name: "inherits enabled group lock", groupEnabled: true, want: true},
		{name: "inherits disabled group lock", groupEnabled: false, want: false},
		{name: "explicit enable overrides disabled group", groupEnabled: false, override: true, hasOverride: true, want: true},
		{name: "explicit disable overrides enabled group", groupEnabled: true, override: false, hasOverride: true, want: false},
		{name: "explicit enable remains enabled when group is disabled", groupEnabled: false, override: true, hasOverride: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := effectiveUserLockSetting(tt.groupEnabled, tt.override, tt.hasOverride); got != tt.want {
				t.Fatalf("effectiveUserLockSetting() = %v, want %v", got, tt.want)
			}
		})
	}
}
