package app

import "testing"

func TestEchoCommandArgsDoNotRequireReplySyntax(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   string
		wantOK bool
	}{
		{name: "Persian echo", input: "اکو سلام", want: "سلام", wantOK: true},
		{name: "Persian speak alias", input: "بگوو من رسیدم", want: "من رسیدم", wantOK: true},
		{name: "English echo", input: "echo Hello there", want: "Hello there", wantOK: true},
		{name: "Persian digits in unrelated arguments", input: "اکو سلام ۱۲۳", want: "سلام ۱۲۳", wantOK: true},
		{name: "empty echo command", input: "اکو", want: "", wantOK: true},
		{name: "word beginning with echo is not a command", input: "اکوزیبا", want: "", wantOK: false},
		{name: "command inside ordinary sentence", input: "لطفاً اکو سلام", want: "", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := entertainmentCommandArgs(tt.input, "echo", "اکو", "بگوو", "بگو")
			if got != tt.want || ok != tt.wantOK {
				t.Fatalf("entertainmentCommandArgs(%q)=(%q,%v), want (%q,%v)", tt.input, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestEchoCommandReplyResponse(t *testing.T) {
	const botID int64 = 9001
	tests := []struct {
		name          string
		text          string
		replySenderID int64
		want          string
	}{
		{name: "without reply keeps original text", text: "سلام خوبی", want: "سلام خوبی"},
		{name: "reply to another member keeps original text", text: "سلام خوبی", replySenderID: 7001, want: "سلام خوبی"},
		{name: "reply to own bot message uses joke", text: "سلام خوبی", replySenderID: botID, want: "به تخمم دست نزن"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := entertainmentEchoResponse(tt.text, tt.replySenderID, botID); got != tt.want {
				t.Fatalf("entertainmentEchoResponse() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEchoCommandAliasesAreRecognized(t *testing.T) {
	for _, command := range []string{"اکو سلام", "بگو سلام", "بگوو سلام", "echo hello"} {
		if !isEchoCommandText(command) {
			t.Errorf("isEchoCommandText(%q) = false, want true", command)
		}
	}
	for _, text := range []string{"اکوزیبا", "این فقط یک پیام معمولی است"} {
		if isEchoCommandText(text) {
			t.Errorf("isEchoCommandText(%q) = true, want false", text)
		}
	}
}
