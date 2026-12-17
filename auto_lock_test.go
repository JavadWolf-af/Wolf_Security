package main

import (
	"testing"
	"time"
)

func TestAutoLockHourKeyboardHas24ValuesInFourColumns(t *testing.T) {
	markup := autoLockHourMarkup("test:hour", "test:back", 4)
	if len(markup.InlineKeyboard) != 7 {
		t.Fatalf("expected six hour rows and one Back row, got %d", len(markup.InlineKeyboard))
	}
	for i := 0; i < 6; i++ {
		if len(markup.InlineKeyboard[i]) != 4 {
			t.Fatalf("hour row %d should contain four buttons, got %d", i, len(markup.InlineKeyboard[i]))
		}
	}
	if len(markup.InlineKeyboard[6]) != 1 || markup.InlineKeyboard[6][0].Unique != "test:back" {
		t.Fatal("hour keyboard must end with a Back button")
	}
}

func TestAutoLockMinuteKeyboardHas60ValuesInFiveColumns(t *testing.T) {
	markup := autoLockMinuteMarkup("test:minute", "test:back")
	if len(markup.InlineKeyboard) != 13 {
		t.Fatalf("expected twelve minute rows and one Back row, got %d", len(markup.InlineKeyboard))
	}
	for i := 0; i < 12; i++ {
		if len(markup.InlineKeyboard[i]) != 5 {
			t.Fatalf("minute row %d should contain five buttons, got %d", i, len(markup.InlineKeyboard[i]))
		}
	}
	if len(markup.InlineKeyboard[12]) != 1 || markup.InlineKeyboard[12][0].Unique != "test:back" {
		t.Fatal("minute keyboard must end with a Back button")
	}
}

func TestAutoLockScheduleWindowCrossesIntoNextDay(t *testing.T) {
	location := time.FixedZone("Tehran", 3*60*60+30*60)
	day := time.Date(2026, time.December, 17, 0, 0, 0, 0, location)
	schedule := autoLockSchedule{
		StartHour: 23, StartMinute: 0,
		EndHour: 7, EndMinute: 0,
		Mode: "delete_all",
	}
	start, end, err := autoLockScheduleWindow(day, schedule)
	if err != nil {
		t.Fatalf("autoLockScheduleWindow returned error: %v", err)
	}
	if start.Day() != 17 || start.Hour() != 23 || start.Minute() != 0 {
		t.Fatalf("unexpected start time: %s", start)
	}
	if end.Day() != 18 || end.Hour() != 7 || end.Minute() != 0 {
		t.Fatalf("end time must be on the next day: %s", end)
	}
}

func TestAutoLockScheduleWindowKeepsSameDayEnd(t *testing.T) {
	location := time.FixedZone("Tehran", 3*60*60+30*60)
	day := time.Date(2026, time.December, 17, 0, 0, 0, 0, location)
	schedule := autoLockSchedule{
		StartHour: 10, StartMinute: 57,
		EndHour: 11, EndMinute: 16,
		Mode: "text",
	}
	start, end, err := autoLockScheduleWindow(day, schedule)
	if err != nil {
		t.Fatalf("autoLockScheduleWindow returned error: %v", err)
	}
	if start.Day() != end.Day() || end.Hour() != 11 || end.Minute() != 16 {
		t.Fatalf("same-day schedule was moved to another day: start=%s end=%s", start, end)
	}
}

func TestAutoLockScheduleRejectsInvalidTimeAndMode(t *testing.T) {
	invalid := []autoLockSchedule{
		{StartHour: 24, StartMinute: 0, EndHour: 7, EndMinute: 0, Mode: "text"},
		{StartHour: 10, StartMinute: 60, EndHour: 11, EndMinute: 0, Mode: "text"},
		{StartHour: 10, StartMinute: 0, EndHour: 11, EndMinute: 0, Mode: "warning"},
	}
	for _, schedule := range invalid {
		if validAutoLockSchedule(schedule) {
			t.Fatalf("invalid schedule was accepted: %#v", schedule)
		}
	}
}

func TestAutoLockScheduleWindowUsesNextDayForEveningToMorningRange(t *testing.T) {
	location := time.FixedZone("Tehran", 3*60*60+30*60)
	day := time.Date(2026, time.December, 17, 0, 0, 0, 0, location)
	schedule := autoLockSchedule{
		StartHour: 18, StartMinute: 42,
		EndHour: 10, EndMinute: 43,
		Mode: "delete_all",
	}
	start, end, err := autoLockScheduleWindow(day, schedule)
	if err != nil {
		t.Fatalf("autoLockScheduleWindow returned error: %v", err)
	}
	if start.Day() != 17 || start.Hour() != 18 || start.Minute() != 42 {
		t.Fatalf("unexpected start time: %s", start)
	}
	if end.Day() != 18 || end.Hour() != 10 || end.Minute() != 43 {
		t.Fatalf("18:42 to 10:43 must end on the following day: %s", end)
	}
}
