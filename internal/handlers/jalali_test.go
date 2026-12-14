package handlers

import (
	"testing"
	"time"
)

func TestGregorianToJalali(t *testing.T) {
	tests := []struct {
		date time.Time
		want [3]int
	}{
		{time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC), [3]int{1405, 9, 23}},
		{time.Date(2024, time.March, 20, 0, 0, 0, 0, time.UTC), [3]int{1403, 1, 1}},
		{time.Date(2025, time.March, 20, 0, 0, 0, 0, time.UTC), [3]int{1403, 12, 30}},
	}
	for _, tt := range tests {
		gotY, gotM, gotD := gregorianToJalali(tt.date.Year(), int(tt.date.Month()), tt.date.Day())
		if got := [3]int{gotY, gotM, gotD}; got != tt.want {
			t.Errorf("gregorianToJalali(%s) = %v, want %v", tt.date.Format("2006-01-02"), got, tt.want)
		}
	}
}

func TestPersianDigits(t *testing.T) {
	if got, want := persianDigits("1405/09/23 - 21:05"), "۱۴۰۵/۰۹/۲۳ - ۲۱:۰۵"; got != want {
		t.Fatalf("persianDigits() = %q, want %q", got, want)
	}
}

func TestFormatJalaliDateTimeUsesTehranTime(t *testing.T) {
	// 2024-03-19 20:30 UTC is 2024-03-20 00:00 in Tehran (1403/01/01).
	got := formatJalaliDateTime(time.Date(2024, time.March, 19, 20, 30, 0, 0, time.UTC).Unix())
	if got != "۱۴۰۳/۰۱/۰۱ - ۰۰:۰۰" {
		t.Fatalf("formatJalaliDateTime() = %q", got)
	}
}
