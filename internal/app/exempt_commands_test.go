package app

import "testing"

func TestExemptCommandRecognition(t *testing.T) {
	tests := []struct {
		command string
		want    bool
	}{
		{"معاف", true},
		{"معاف @sample_user", true},
		{"حذف معاف 123456", true},
		{"لیست معاف", true},
		{"فهرست معاف", true},
		{"پاکسازی لیست معاف", true},
		{"SetExempt 123456", true},
		{"RemExempt @sample_user", true},
		{"ExemptList", true},
		{"Clean ExemptList", true},
		{"معافیت", false},
		{"سلام به همه", false},
	}
	for _, test := range tests {
		if got := isExemptCommandText(test.command); got != test.want {
			t.Errorf("isExemptCommandText(%q) = %v, want %v", test.command, got, test.want)
		}
	}
}
