package main

import (
	"testing"
	"time"
)

func TestParseGuideDuration(t *testing.T) {
	tests := []struct {
		name  string
		input []string
		want  time.Duration
	}{
		{name: "default minutes", input: []string{"5"}, want: 5 * time.Minute},
		{name: "explicit minutes", input: []string{"5", "m"}, want: 5 * time.Minute},
		{name: "hours", input: []string{"5", "h"}, want: 5 * time.Hour},
		{name: "days", input: []string{"2", "d"}, want: 48 * time.Hour},
		{name: "weeks", input: []string{"1", "w"}, want: 7 * 24 * time.Hour},
		{name: "Persian minutes", input: []string{"۱۲", "دقیقه"}, want: 12 * time.Minute},
		{name: "Persian hours", input: []string{"۲", "ساعت"}, want: 2 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseGuideDuration(tt.input)
			if err != nil {
				t.Fatalf("parseGuideDuration() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("parseGuideDuration() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParseGuideDurationRejectsInvalidInput(t *testing.T) {
	for _, input := range [][]string{
		{},
		{"0"},
		{"-2"},
		{"3", "months"},
		{"3", "h", "extra"},
	} {
		if _, err := parseGuideDuration(input); err == nil {
			t.Errorf("parseGuideDuration(%v) expected an error", input)
		}
	}
}
