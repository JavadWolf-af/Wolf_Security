package app

import (
	"testing"
	"time"

	tele "gopkg.in/telebot.v4"
)

func TestParseGroupStatsCommands(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		kind      string
		ownerOnly bool
	}{
		{name: "daily", input: "آمار", kind: "today"},
		{name: "daily English", input: "Stats", kind: "today"},
		{name: "invites Persian", input: "آمار اد", kind: "invites"},
		{name: "invites English", input: "AddStats", kind: "invites"},
		{name: "roles Persian", input: "آمار مقامداران", kind: "roles"},
		{name: "roles English", input: "RankStats", kind: "roles"},
		{name: "top thirty Persian digits", input: "آمار ۳۰ نفر", kind: "top30"},
		{name: "top thirty words", input: "آمار سی نفر", kind: "top30"},
		{name: "top thirty English", input: "Stats 30 mem", kind: "top30"},
		{name: "total", input: "TotalStats", kind: "total"},
		{name: "weekly", input: "WeeklyStats", kind: "weekly"},
		{name: "user", input: "UserStats", kind: "user"},
		{name: "set daily", input: "تنظیم آمار خودکار روزانه ۲۰:۳۰ خلاصه", kind: "set_auto", ownerOnly: true},
		{name: "set English", input: "SetAutoStats weekly 21:00 full", kind: "set_auto", ownerOnly: true},
		{name: "remove", input: "RemAutoStats", kind: "remove_auto", ownerOnly: true},
		{name: "status", input: "وضعیت آمار خودکار", kind: "auto_status", ownerOnly: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseGroupStatsCommand(test.input)
			if !ok {
				t.Fatalf("parseGroupStatsCommand(%q) did not match", test.input)
			}
			if got.Kind != test.kind || got.OwnerOnly != test.ownerOnly {
				t.Fatalf("parseGroupStatsCommand(%q) = %#v, want kind=%q ownerOnly=%v",
					test.input, got, test.kind, test.ownerOnly)
			}
		})
	}
}

func TestGroupStatsScheduleParser(t *testing.T) {
	schedule, err := parseGroupStatsSchedule([]string{"روزانه", "۲۰:۳۰", "خلاصه"})
	if err != nil {
		t.Fatalf("parse Persian daily schedule: %v", err)
	}
	if schedule.Frequency != "daily" || schedule.Hour != 20 || schedule.Minute != 30 || schedule.Format != "short" {
		t.Fatalf("unexpected Persian schedule: %#v", schedule)
	}

	schedule, err = parseGroupStatsSchedule([]string{"weekly", "21:05", "full"})
	if err != nil {
		t.Fatalf("parse English weekly schedule: %v", err)
	}
	if schedule.Frequency != "weekly" || schedule.Hour != 21 || schedule.Minute != 5 || schedule.Format != "full" {
		t.Fatalf("unexpected English schedule: %#v", schedule)
	}

	invalid := [][]string{
		{"monthly", "20:30", "full"},
		{"daily", "24:00", "full"},
		{"weekly", "20:60", "short"},
		{"daily", "20.30", "short"},
		{"daily", "20:30", "compact"},
		{"daily"},
	}
	for _, args := range invalid {
		if _, err := parseGroupStatsSchedule(args); err == nil {
			t.Errorf("parseGroupStatsSchedule(%v) should reject invalid input", args)
		}
	}
}

func TestGroupStatsMessageKind(t *testing.T) {
	tests := []struct {
		name      string
		message   *tele.Message
		kind      string
		text      bool
		media     bool
		trackable bool
	}{
		{name: "text", message: &tele.Message{Text: "hello"}, kind: "text", text: true, trackable: true},
		{name: "photo", message: &tele.Message{Photo: &tele.Photo{}}, kind: "photo", media: true, trackable: true},
		{name: "photo with caption", message: &tele.Message{Photo: &tele.Photo{}, Caption: "image notes"}, kind: "photo", text: true, media: true, trackable: true},
		{name: "video", message: &tele.Message{Video: &tele.Video{}}, kind: "video", media: true, trackable: true},
		{name: "voice", message: &tele.Message{Voice: &tele.Voice{}}, kind: "voice", media: true, trackable: true},
		{name: "sticker", message: &tele.Message{Sticker: &tele.Sticker{}}, kind: "sticker", media: true, trackable: true},
		{name: "contact", message: &tele.Message{Contact: &tele.Contact{}}, kind: "other", trackable: true},
		{name: "empty", message: &tele.Message{}, trackable: false},
		{name: "service join", message: &tele.Message{UserJoined: &tele.User{ID: 1}}, trackable: false},
		{name: "service pinned", message: &tele.Message{PinnedMessage: &tele.Message{ID: 2}}, trackable: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind, isText, isMedia, ok := groupStatsMessageKind(test.message)
			if kind != test.kind || isText != test.text || isMedia != test.media || ok != test.trackable {
				t.Fatalf("groupStatsMessageKind() = (%q,%v,%v,%v), want (%q,%v,%v,%v)",
					kind, isText, isMedia, ok, test.kind, test.text, test.media, test.trackable)
			}
		})
	}
}

func TestDecodeGroupStatsMemberCount(t *testing.T) {
	count, err := decodeGroupStatsMemberCount([]byte("{\"ok\":true,\"result\":123}"))
	if err != nil {
		t.Fatalf("decode valid member count: %v", err)
	}
	if count != 123 {
		t.Fatalf("decoded member count = %d, want 123", count)
	}
	if _, err := decodeGroupStatsMemberCount([]byte("{\"ok\":true,\"result\":-1}")); err == nil {
		t.Fatal("negative Telegram member count should be rejected")
	}
	if _, err := decodeGroupStatsMemberCount([]byte("{\"ok\":true,\"result\":\"unknown\"}")); err == nil {
		t.Fatal("invalid Telegram member count response should be rejected")
	}
}

func TestGroupStatsScheduleValidationAndNextRun(t *testing.T) {
	valid := groupStatsSchedule{Frequency: "daily", Hour: 20, Minute: 30, Format: "short"}
	if !validGroupStatsSchedule(valid) {
		t.Fatal("valid daily schedule was rejected")
	}
	if validGroupStatsSchedule(groupStatsSchedule{Frequency: "monthly", Hour: 20, Minute: 30, Format: "short"}) {
		t.Fatal("unsupported schedule frequency was accepted")
	}

	loc := statsLocation()
	now := time.Date(2026, time.January, 5, 20, 0, 0, 0, loc) // Monday
	next := nextGroupStatsRun(valid, now)
	if next.Day() != 5 || next.Hour() != 20 || next.Minute() != 30 {
		t.Fatalf("daily next run = %v, want same day at 20:30", next)
	}

	weekly := groupStatsSchedule{Frequency: "weekly", Hour: 21, Minute: 0, Format: "full"}
	next = nextGroupStatsRun(weekly, now)
	if next.Day() != 5 || next.Weekday() != time.Monday || next.Hour() != 21 {
		t.Fatalf("weekly next run = %v, want this Monday at 21:00", next)
	}

	afterWeeklyTime := time.Date(2026, time.January, 5, 22, 0, 0, 0, loc)
	next = nextGroupStatsRun(weekly, afterWeeklyTime)
	if next.Day() != 12 || next.Weekday() != time.Monday || next.Hour() != 21 {
		t.Fatalf("weekly next run after Monday's time = %v, want following Monday at 21:00", next)
	}
}

func TestGroupStatsOwnerOnlyCommandsAreManagementCommands(t *testing.T) {
	for _, command := range []string{
		"تنظیم آمار خودکار روزانه ۲۰:۳۰ خلاصه",
		"حذف آمار خودکار",
		"وضعیت آمار خودکار",
		"SetAutoStats daily 20:30 short",
		"RemAutoStats",
		"StatsStatus",
	} {
		if !isWolfManagementCommandText(command) {
			t.Errorf("%q must be protected as an owner-only management command", command)
		}
	}
	for _, command := range []string{"آمار", "آمار اد", "آمار مقامداران", "Stats", "AddStats", "RankStats"} {
		if isWolfManagementCommandText(command) {
			t.Errorf("read-only report command %q must remain available to group members", command)
		}
	}
}
