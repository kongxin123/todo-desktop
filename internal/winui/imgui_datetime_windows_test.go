package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestTypedDatesAndTimesAreValidatedBeforeSaving(t *testing.T) {
	// Surrounding spaces are trimmed, so they do not make a date invalid.
	for _, value := range []string{"2026-12-10", "2026-02-28", "1900-01-01", "", " 2026-12-10 "} {
		if got := dateProblem(value); got != "" {
			t.Errorf("dateProblem(%q) = %q, want no error", value, got)
		}
	}
	for _, value := range []string{"2026-2-3", "2026-02-30", "20260203", "2026/02/03", "2026-13-01", "2026-02-03x", "abc"} {
		if got := dateProblem(value); got == "" {
			t.Errorf("dateProblem(%q) accepted a badly formatted date", value)
		}
	}
	for _, value := range []string{"00:00", "09:05", "23:59", ""} {
		if got := clockProblem(value); got != "" {
			t.Errorf("clockProblem(%q) = %q, want no error", value, got)
		}
	}
	for _, value := range []string{"9:05", "24:00", "12:60", "12:5", "1200", "12：00"} {
		if got := clockProblem(value); got == "" {
			t.Errorf("clockProblem(%q) accepted a badly formatted time", value)
		}
	}
}

func TestClockOfOpensThePickerOnTheTypedTime(t *testing.T) {
	if hour, minute := clockOf("16:30", 9, 0); hour != 16 || minute != 30 {
		t.Fatalf("clockOf(16:30) = %02d:%02d", hour, minute)
	}
	if hour, minute := clockOf("not a time", 9, 0); hour != 9 || minute != 0 {
		t.Fatalf("clockOf(invalid) = %02d:%02d, want the fallback", hour, minute)
	}
	// The picker writes canonical text that the reminder editor accepts.
	if at, ok := tasks.ParseClock("07:05"); !ok || at != "07:05" {
		t.Fatalf("ParseClock(07:05) = %q, %v", at, ok)
	}
}
