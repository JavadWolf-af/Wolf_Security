package main

import (
	"strings"
	"testing"

	tele "gopkg.in/telebot.v4"
)

func TestAntiTreasonActionRowUsesArrowSwitchWithoutNumericLabels(t *testing.T) {
	for _, tc := range []struct {
		action string
		want   string
	}{
		{action: "ban", want: "🚫 نوع خیانت : بن"},
		{action: "mute", want: "⏱ نوع خیانت : سکوت"},
	} {
		markup := &tele.ReplyMarkup{}
		row := antiTreasonActionRow(markup, tc.action)
		if len(row) != 3 {
			t.Fatalf("action %q: expected two arrows and one selector, got %d buttons", tc.action, len(row))
		}
		if row[0].Text != "<<" || row[2].Text != ">>" {
			t.Fatalf("action %q: unexpected arrow controls: %q, %q", tc.action, row[0].Text, row[2].Text)
		}
		if row[1].Text != tc.want {
			t.Fatalf("action %q: selector label = %q, want %q", tc.action, row[1].Text, tc.want)
		}
		if strings.Contains(row[0].Text, "1") || strings.Contains(row[2].Text, "1") {
			t.Fatal("arrow controls must not include numeric labels")
		}
	}
}

func TestAntiTreasonCountChangeAlertUsesRequestedPersianWording(t *testing.T) {
	got := antiTreasonCountChangeAlert(-1, 4, 15)
	want := "تعداد مجاز مسدودی ۱ نفر کاهش یافت ! ادمین گروه مجاز میباشد حداکثر ۴ نفر را در بازه ی زمانی ۱۵ دقیقه بن یا سکوت نماید"
	if got != want {
		t.Fatalf("count-change alert = %q, want %q", got, want)
	}
}

func TestAntiTreasonCountChangeAlertIncrease(t *testing.T) {
	got := antiTreasonCountChangeAlert(5, 8, 20)
	want := "تعداد مجاز مسدودی ۵ نفر افزایش یافت ! ادمین گروه مجاز میباشد حداکثر ۸ نفر را در بازه ی زمانی ۲۰ دقیقه بن یا سکوت نماید"
	if got != want {
		t.Fatalf("count-change alert = %q, want %q", got, want)
	}
}
