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

func TestPanelWidthTextWithWidth(t *testing.T) {
	body := "<b>عنوان</b>\nمتن"
	got := panelWidthTextWithWidth(body, 52)
	if strings.Contains(got, "\\n") {
		t.Fatalf("panel contains a literal escaped newline: %q", got)
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected a real line break, got %q", got)
	}
	if len([]rune(strings.TrimRight(lines[1], "\u2800"))) != len([]rune("متن")) {
		t.Fatalf("visible text changed while widening panel: %q", got)
	}
	if len([]rune(lines[1])) != 52 {
		t.Fatalf("last line width = %d, want 52", len([]rune(lines[1])))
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

func TestWelcomeAutoDeleteDuration(t *testing.T) {
	if defaultWelcomeAutoDeleteSeconds != 30 {
		t.Fatalf("default auto-delete duration = %d, want 30", defaultWelcomeAutoDeleteSeconds)
	}
	if minimumWelcomeAutoDeleteSeconds != 10 {
		t.Fatalf("minimum auto-delete duration = %d, want 10", minimumWelcomeAutoDeleteSeconds)
	}
	if got := formatWelcomeAutoDeleteDuration(30); got != "۰۰:۳۰" {
		t.Fatalf("30-second duration = %q, want ۰۰:۳۰", got)
	}
	if got := formatWelcomeAutoDeleteDuration(125); got != "۰۲:۰۵" {
		t.Fatalf("125-second duration = %q, want ۰۲:۰۵", got)
	}
}
