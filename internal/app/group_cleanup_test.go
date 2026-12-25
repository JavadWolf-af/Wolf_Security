package app

import "testing"

func TestValidGroupCleanupSchedule(t *testing.T) {
	tests := []struct {
		name     string
		schedule groupCleanupSchedule
		want     bool
	}{
		{"midnight text report", groupCleanupSchedule{Hour: 0, Minute: 0, Report: "text"}, true},
		{"last minute pinned report", groupCleanupSchedule{Hour: 23, Minute: 59, Report: "pin"}, true},
		{"disabled report", groupCleanupSchedule{Hour: 12, Minute: 30, Report: "off"}, true},
		{"hour below range", groupCleanupSchedule{Hour: -1, Minute: 10, Report: "text"}, false},
		{"hour above range", groupCleanupSchedule{Hour: 24, Minute: 10, Report: "text"}, false},
		{"minute below range", groupCleanupSchedule{Hour: 12, Minute: -1, Report: "text"}, false},
		{"minute above range", groupCleanupSchedule{Hour: 12, Minute: 60, Report: "text"}, false},
		{"unknown report", groupCleanupSchedule{Hour: 12, Minute: 30, Report: "unknown"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validGroupCleanupSchedule(tt.schedule); got != tt.want {
				t.Fatalf("validGroupCleanupSchedule(%+v) = %v, want %v", tt.schedule, got, tt.want)
			}
		})
	}
}

func TestGroupCleanupClockAndKey(t *testing.T) {
	schedule := groupCleanupSchedule{Hour: 2, Minute: 8, Report: "pin"}
	if got, want := groupCleanupClock(schedule.Hour, schedule.Minute), "02:08"; got != want {
		t.Fatalf("groupCleanupClock() = %q, want %q", got, want)
	}
	if got, want := groupCleanupKey(schedule), "0208"; got != want {
		t.Fatalf("groupCleanupKey() = %q, want %q", got, want)
	}
}

func TestGroupCleanupReportLabels(t *testing.T) {
	tests := map[string]string{
		"pin":  "به‌صورت سنجاق",
		"text": "به‌صورت متن",
		"off":  "غیرفعال",
	}
	for report, want := range tests {
		if got := groupCleanupReportLabel(report); got != want {
			t.Errorf("groupCleanupReportLabel(%q) = %q, want %q", report, got, want)
		}
	}
}
