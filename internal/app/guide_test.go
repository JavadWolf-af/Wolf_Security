package app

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
	if !strings.Contains(got, "❯ <code>Lock Link</code>") || !strings.Contains(got, "❯ <code>قفل لینک</code>") {
		t.Fatalf("commands must be wrapped in copyable code formatting without hidden characters: %s", got)
	}
	for _, mark := range []rune{0x200e, 0x200f, 0x061c} {
		if strings.Contains(got, "<code>"+string(mark)) {
			t.Fatalf("copyable command entities must not contain invisible direction marks: %q", got)
		}
	}
	if strings.Contains(got, "<code>دستورات فارسی") {
		t.Fatalf("command section heading must not be formatted as a command")
	}
}

func TestGroupGuideButtonRowsByLabelLength(t *testing.T) {
	children := []groupGuideEntry{
		{ID: 1, Path: []string{"کوتاه۱"}},
		{ID: 2, Path: []string{"کوتاه۲"}},
		{ID: 3, Path: []string{"کوتاه۳"}},
		{ID: 4, Path: []string{"کوتاه۴"}},
		{ID: 5, Path: []string{"دکمه‌ای با متن طولانی‌تر از پانزده کاراکتر"}},
		{ID: 6, Path: []string{"کوتاه۵"}},
	}
	rows := groupGuideButtonRows(children)
	if len(rows) != 4 {
		t.Fatalf("expected 4 rows, got %d", len(rows))
	}
	wantSizes := []int{2, 2, 1, 1}
	for i, want := range wantSizes {
		if len(rows[i]) != want {
			t.Errorf("row %d: expected %d buttons, got %d", i+1, want, len(rows[i]))
		}
	}
	if len([]rune(rows[2][0].Path[0])) <= 15 {
		t.Fatalf("long label should occupy its own full-width row at row 3")
	}
	if len([]rune(rows[3][0].Path[0])) > 15 {
		t.Fatalf("last short label should occupy its own row after the long label")
	}
}

func TestGroupGuideFifteenCharacterLabelCanPair(t *testing.T) {
	label := "123456789012345"
	if len([]rune(label)) != 15 {
		t.Fatal("test label must contain exactly 15 runes")
	}
	rows := groupGuideButtonRows([]groupGuideEntry{
		{ID: 1, Path: []string{label}},
		{ID: 2, Path: []string{"کوتاه"}},
	})
	if len(rows) != 1 || len(rows[0]) != 2 {
		t.Fatalf("15-character labels should be paired, got %#v", rows)
	}
}

func TestGroupGuideHomeButtonRowsMatchReferenceLayout(t *testing.T) {
	children := groupGuideChildren(nil)
	rows := groupGuideHomeButtonRows(children)
	want := [][]string{
		{"• مدیریت قفل‌ها"},
		{"• تبچی ها", "• تنظیمی"},
		{"• مجازات کاربران", "• پنل کاربر"},
		{"• ارتقا و عزل کاربران"},
		{"• پاکسازی", "• فیلتر کلمات"},
		{"• خوش‌ آمدگویی", "• اد اجباری"},
		{"• آمار فعالیت‌ها", "• عضویت اجباری"},
		{"• پاسخ خودکار"},
		{"• سرگرمی و کاربردی"},
	}
	if len(rows) != len(want) {
		t.Fatalf("expected %d home rows, got %d", len(want), len(rows))
	}
	for i, row := range want {
		if len(rows[i]) != len(row) {
			t.Fatalf("row %d: expected %d buttons, got %d", i+1, len(row), len(rows[i]))
		}
		for j, label := range row {
			got := rows[i][j].Path[len(rows[i][j].Path)-1]
			if got != label {
				t.Errorf("row %d button %d: expected %q, got %q", i+1, j+1, label, got)
			}
		}
	}
}
