package main

import (
	"strings"
	"testing"
	"time"

	tele "gopkg.in/telebot.v4"
)

func TestWelcomeMediaFromMessage(t *testing.T) {
	tests := []struct {
		name string
		msg  *tele.Message
		kind string
	}{
		{name: "photo", msg: &tele.Message{Photo: &tele.Photo{File: tele.File{FileID: "photo-id"}}}, kind: "photo"},
		{name: "animation", msg: &tele.Message{Animation: &tele.Animation{File: tele.File{FileID: "animation-id"}}}, kind: "animation"},
		{name: "sticker", msg: &tele.Message{Sticker: &tele.Sticker{File: tele.File{FileID: "sticker-id"}}}, kind: "sticker"},
		{name: "video", msg: &tele.Message{Video: &tele.Video{File: tele.File{FileID: "video-id"}}}, kind: "video"},
		{name: "document", msg: &tele.Message{Document: &tele.Document{File: tele.File{FileID: "document-id"}}}, kind: "document"},
		{name: "audio", msg: &tele.Message{Audio: &tele.Audio{File: tele.File{FileID: "audio-id"}}}, kind: "audio"},
		{name: "voice", msg: &tele.Message{Voice: &tele.Voice{File: tele.File{FileID: "voice-id"}}}, kind: "voice"},
		{name: "video note", msg: &tele.Message{VideoNote: &tele.VideoNote{File: tele.File{FileID: "note-id"}}}, kind: "video_note"},
		{name: "empty", msg: &tele.Message{}, kind: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, fileID := welcomeMediaFromMessage(tt.msg)
			if kind != tt.kind {
				t.Fatalf("kind = %q, want %q", kind, tt.kind)
			}
			if tt.kind == "" && fileID != "" {
				t.Fatalf("fileID = %q, want empty", fileID)
			}
			if tt.kind != "" && fileID == "" {
				t.Fatal("expected a file ID")
			}
		})
	}
}

func TestRejectedWelcomeMediaKinds(t *testing.T) {
	for _, kind := range []string{"video", "video_note"} {
		if !isRejectedWelcomeMediaKind(kind) {
			t.Errorf("kind %q should be rejected", kind)
		}
	}
	for _, kind := range []string{"photo", "animation", "sticker", "document", "audio", "voice"} {
		if isRejectedWelcomeMediaKind(kind) {
			t.Errorf("kind %q should be accepted", kind)
		}
	}
}

func TestRenderWelcomeCaptionReplacesPlaceholders(t *testing.T) {
	user := &tele.User{FirstName: "Ali", LastName: "Test"}
	chat := &tele.Chat{Title: "My Group"}
	now := time.Date(2026, 12, 16, 12, 34, 0, 0, time.UTC)
	got := renderWelcomeCaption(user, chat, now)
	for _, placeholder := range []string{"{نام کاربر}", "{نام گروه}", "{تاریخ}", "{ساعت}"} {
		if strings.Contains(got, placeholder) {
			t.Fatalf("placeholder %q was not replaced in %q", placeholder, got)
		}
	}
	if !strings.Contains(got, "Ali Test") || !strings.Contains(got, "My Group") {
		t.Fatalf("caption does not contain user and group names: %q", got)
	}
	if !strings.Contains(got, "۱۴۰۵/۰۹/۲۵") || !strings.Contains(got, "۱۶:۰۴") {
		t.Fatalf("date/time must be Solar Hijri with Persian digits in Tehran time: %q", got)
	}
}

func TestGregorianToJalali(t *testing.T) {
	jy, jm, jd := gregorianToJalali(2026, 12, 16)
	if jy != 1405 || jm != 9 || jd != 25 {
		t.Fatalf("gregorianToJalali(2026-12-16) = %04d/%02d/%02d, want 1405/09/25", jy, jm, jd)
	}
	jy, jm, jd = gregorianToJalali(2025, 3, 20)
	if jy != 1403 || jm != 12 || jd != 30 {
		t.Fatalf("gregorianToJalali(2025-03-20) = %04d/%02d/%02d, want 1403/12/30", jy, jm, jd)
	}
	if got := persianDigits("1405/09/25 16:04"); got != "۱۴۰۵/۰۹/۲۵ ۱۶:۰۴" {
		t.Fatalf("persianDigits() = %q", got)
	}
}
