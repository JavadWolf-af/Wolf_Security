package entertainment

import (
	"strings"
	"testing"
	"time"
)

func TestGregorianToJalaliKnownDates(t *testing.T) {
	tests := []struct{ y, m, d, jy, jm, jd int }{
		{2025, 3, 21, 1404, 1, 1},
		{2024, 3, 20, 1403, 1, 1},
		{2026, 12, 25, 1405, 10, 4},
	}
	for _, tt := range tests {
		jy, jm, jd := GregorianToJalali(tt.y, tt.m, tt.d)
		if jy != tt.jy || jm != tt.jm || jd != tt.jd {
			t.Errorf("%04d-%02d-%02d => %04d/%02d/%02d, want %04d/%02d/%02d",
				tt.y, tt.m, tt.d, jy, jm, jd, tt.jy, tt.jm, tt.jd)
		}
	}
}

func TestPersianCalendarLeapAndNonLeapEsfand(t *testing.T) {
	leap := PersianCalendarText(time.Date(2025, time.March, 1, 12, 0, 0, 0, tehranLocation()))
	if !strings.Contains(leap, "۳۰") {
		t.Fatalf("leap Esfand should include day 30: %s", leap)
	}
	nonLeap := PersianCalendarText(time.Date(2026, time.March, 1, 12, 0, 0, 0, tehranLocation()))
	if strings.Contains(nonLeap, "۳۰  ") {
		t.Fatalf("non-leap Esfand should not include day 30: %s", nonLeap)
	}
}

func TestPersianCalendarIncludesCurrentDay(t *testing.T) {
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, tehranLocation())
	got := PersianCalendarText(now)
	if !strings.Contains(got, "【۰۴】") {
		t.Fatalf("current Jalali day was not highlighted: %s", got)
	}
}

func TestNormalizeLanguage(t *testing.T) {
	for input, want := range map[string]string{
		"فارسی": "fa", "en": "en", "عربی": "ar", "روسی": "ru",
		"اسپانیایی": "es", "ترکی": "tr", "آذری": "az", "کردی": "ku", "ارمنی": "hy",
	} {
		got, ok := NormalizeLanguage(input)
		if !ok || got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, %v; want %q, true", input, got, ok, want)
		}
	}
}

func TestFormatCalendarOccasions(t *testing.T) {
	got := FormatCalendarOccasions([]CalendarOccasion{
		{Day: 1, Title: "نوروز - آغاز سال نو", IsHoliday: true},
		{Day: 13, Title: "روز طبیعت", IsHoliday: true},
		{Day: 13, IsFriday: true},
	})
	if !strings.Contains(got, "۰۱: نوروز - آغاز سال نو؛ تعطیل رسمی") {
		t.Fatalf("first holiday was not formatted: %s", got)
	}
	if !strings.Contains(got, "۱۳: روز طبیعت؛ جمعه؛ تعطیل هفتگی؛ تعطیل رسمی") {
		t.Fatalf("combined day events were not formatted: %s", got)
	}
}

func TestPersianDateInLocationUsesLocalCalendarDay(t *testing.T) {
	instant := time.Date(2026, time.March, 20, 23, 30, 0, 0, time.UTC)
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skipf("Europe/London timezone data unavailable: %v", err)
	}
	got := PersianDateInLocation(instant, london)
	if got != "۱۴۰۴/۱۲/۲۹" {
		t.Fatalf("London local Persian date = %q, want ۱۴۰۴/۱۲/۲۹", got)
	}
	tehran := PersianDate(instant)
	if tehran != "۱۴۰۵/۰۱/۰۱" {
		t.Fatalf("Tehran Persian date = %q, want ۱۴۰۵/۰۱/۰۱", tehran)
	}
}
