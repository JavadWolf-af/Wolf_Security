package main

import (
	"strings"
	"testing"
	"time"

	tele "gopkg.in/telebot.v4"
)

func TestAutoLockMessageMatchesEveryMediaFamily(t *testing.T) {
	messages := []*tele.Message{
		{Photo: &tele.Photo{}},
		{Video: &tele.Video{}},
		{Audio: &tele.Audio{}},
		{Voice: &tele.Voice{}},
		{Sticker: &tele.Sticker{}},
		{Animation: &tele.Animation{}},
		{Document: &tele.Document{}},
		{VideoNote: &tele.VideoNote{}},
	}
	for i, message := range messages {
		if !autoLockMessageMatches(message, "media") {
			t.Fatalf("media lock did not match media message %d", i)
		}
	}
	if autoLockMessageMatches(&tele.Message{Text: "سلام"}, "media") {
		t.Fatal("media lock must not match plain text")
	}
}

func TestAutoLockTextMatchesTextAndCaption(t *testing.T) {
	if !autoLockMessageMatches(&tele.Message{Text: "سلام"}, "text") {
		t.Fatal("text lock should match text messages")
	}
	if !autoLockMessageMatches(&tele.Message{Caption: "توضیح عکس"}, "text") {
		t.Fatal("text lock should match media captions")
	}
	if autoLockMessageMatches(&tele.Message{Document: &tele.Document{}}, "text") {
		t.Fatal("text lock must not match a document without a caption")
	}
}

func TestAutoLockAnnouncementUsesThreeMinutesAndBoldRestriction(t *testing.T) {
	schedule := autoLockSchedule{Mode: "media"}
	body := autoLockAnnouncementText(schedule)
	if !strings.Contains(body, "<b>۳ دقیقه</b>") {
		t.Fatalf("announcement must show the three-minute notice: %q", body)
	}
	if !strings.Contains(body, "<b>ارسال عکس، فیلم، ویس، استیکر، گیف و فایل</b>") {
		t.Fatalf("announcement must bold the restricted content in the sentence: %q", body)
	}
}

func TestAutoLockLockedMessageShowsPersianStartAndEndTimes(t *testing.T) {
	schedule := autoLockSchedule{StartHour: 1, StartMinute: 59, EndHour: 10, EndMinute: 22, Mode: "media"}
	body := autoLockLockedText(schedule)
	for _, want := range []string{"<b>۰۱:۵۹</b>", "<b>۱۰:۲۲</b>", "<b>ارسال عکس، فیلم، ویس، استیکر، گیف و فایل</b>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("locked message is missing %q: %s", want, body)
		}
	}
	if strings.Contains(autoLockOpenedText, "زمان") || strings.Contains(autoLockOpenedText, "⏰") {
		t.Fatal("unlock message must not include a time")
	}
}

func TestAutoLockOccurrenceFindsOvernightWindow(t *testing.T) {
	now := time.Date(2026, time.December, 18, 2, 0, 0, 0, tehranLocation)
	schedule := autoLockSchedule{StartHour: 23, StartMinute: 0, EndHour: 7, EndMinute: 0, Mode: "media"}
	start, end, ok := autoLockOccurrence(now, schedule)
	if !ok {
		t.Fatal("expected an overnight occurrence")
	}
	if start.Day() != 17 || start.Hour() != 23 || end.Day() != 18 || end.Hour() != 7 {
		t.Fatalf("unexpected overnight window: %s - %s", start, end)
	}
}

func TestAutoLockSchedulesRejectOverlapsButAllowAdjacentWindows(t *testing.T) {
	overlapping := []autoLockSchedule{
		{StartHour: 10, StartMinute: 0, EndHour: 11, EndMinute: 0, Mode: "text"},
		{StartHour: 10, StartMinute: 30, EndHour: 12, EndMinute: 0, Mode: "media"},
	}
	if !autoLockSchedulesOverlap(overlapping) {
		t.Fatal("overlapping daily schedules should be rejected")
	}
	adjacent := []autoLockSchedule{
		{StartHour: 10, StartMinute: 0, EndHour: 11, EndMinute: 0, Mode: "text"},
		{StartHour: 11, StartMinute: 0, EndHour: 12, EndMinute: 0, Mode: "media"},
	}
	if autoLockSchedulesOverlap(adjacent) {
		t.Fatal("adjacent schedules should be allowed")
	}
}

func TestAutoLockDeleteAllMatchesPlainText(t *testing.T) {
	if !autoLockMessageMatches(&tele.Message{Text: "سلام"}, "delete_all") {
		t.Fatal("delete-all mode must match ordinary text messages")
	}
	if !autoLockMessageMatches(&tele.Message{Document: &tele.Document{}}, "delete_all") {
		t.Fatal("delete-all mode must match media and file messages")
	}
}
