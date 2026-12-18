package main

import "testing"

func TestTextLengthViolation(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		settings textLengthSettings
		want     bool
	}{
		{name: "minimum disabled", text: "x", settings: textLengthSettings{MinCount: 5, MaxCount: 500}, want: false},
		{name: "below minimum", text: "سلام", settings: textLengthSettings{MinEnabled: true, MinCount: 5, MaxCount: 500}, want: true},
		{name: "at minimum", text: "سلام!", settings: textLengthSettings{MinEnabled: true, MinCount: 5, MaxCount: 500}, want: false},
		{name: "above maximum", text: "123456", settings: textLengthSettings{MaxEnabled: true, MinCount: 5, MaxCount: 5}, want: true},
		{name: "at maximum", text: "12345", settings: textLengthSettings{MaxEnabled: true, MinCount: 5, MaxCount: 5}, want: false},
		{name: "inside range", text: "۱۲۳۴۵۶۷۸۹۰", settings: textLengthSettings{MinEnabled: true, MinCount: 5, MaxEnabled: true, MaxCount: 10}, want: false},
		{name: "unicode counts as characters", text: "سلام", settings: textLengthSettings{MinEnabled: true, MinCount: 5}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := textLengthViolation(tt.text, tt.settings); got != tt.want {
				t.Fatalf("textLengthViolation() = %v, want %v", got, tt.want)
			}
		})
	}
}
