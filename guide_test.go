package main

import (
	"strings"
	"testing"
)

func TestGroupGuideIncludesEveryExtractedTopLevelSection(t *testing.T) {
	want := []string{
		"• مدیریت قفل‌ها", "• تبچی ها", "• تنظیمی", "• مجازات کاربران",
		"• پنل کاربر", "• ارتقا و عزل کاربران", "• پاکسازی", "• فیلتر کلمات",
		"• خوش‌ آمدگویی", "• اد اجباری", "• آمار فعالیت‌ها", "• عضویت اجباری",
		"• پاسخ خودکار", "• سرگرمی و کاربردی",
	}
	for _, label := range want {
		if _, ok := groupGuideByPath[groupGuidePathKey([]string{label})]; !ok {
			t.Errorf("missing guide section %q", label)
		}
	}
}

func TestGroupGuideExcludesDigiAntiBrandPage(t *testing.T) {
	for _, entry := range groupGuideEntries {
		for _, segment := range entry.Path {
			if strings.Contains(segment, "دیجی آنتی اصلی کدومه") {
				t.Fatalf("unrelated DIGI ANTI brand page must not be included")
			}
		}
	}
}

func TestGroupGuideCommandsAreCopyable(t *testing.T) {
	got := groupGuideHTML("❯ Lock Link\n❯❯ دستورات فارسی:\n‎❯ قفل لینک")
	if !strings.Contains(got, "❯ <code>\u200eLock Link</code>") || !strings.Contains(got, "❯ <code>\u200eقفل لینک</code>") {
		t.Fatalf("commands must be wrapped in copyable code formatting: %s", got)
	}
	if strings.Contains(got, "<code>دستورات فارسی") {
		t.Fatalf("command section heading must not be formatted as a command")
	}
}
