package tasks_test

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestWeeklyOccurrencesRespectEffectiveDates(t *testing.T) {
	const friday, sunday = 1 << 4, 1 << 6
	for _, tt := range []struct {
		name         string
		start, until tasks.Day
		days         uint8
		present      []tasks.Day
		absent       []tasks.Day
	}{
		{
			name: "only Fridays within a range spanning two years", start: "2026-12-09", until: "2027-12-28", days: friday,
			present: []tasks.Day{"2026-12-11", "2027-01-01", "2027-12-24"},
			absent:  []tasks.Day{"2026-12-04", "2026-12-09", "2026-12-13", "2027-12-28", "2027-12-31"},
		},
		{
			name: "matching endpoints are included", start: "2026-12-11", until: "2026-12-18", days: friday,
			present: []tasks.Day{"2026-12-11", "2026-12-18"},
			absent:  []tasks.Day{"2026-12-04", "2026-12-25"},
		},
		{
			name: "Friday and Sunday without end date", start: "2026-12-09", days: friday | sunday,
			present: []tasks.Day{"2026-12-11", "2026-12-13", "2028-01-07", "2028-01-09"},
			absent:  []tasks.Day{"2026-12-06", "2026-12-12", "2028-01-08"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			state := tasks.DefaultState()
			if err := state.PutTask(tasks.Task{
				Title: "周期任务", Start: tt.start, ColorID: tasks.DefaultColorID,
				Repeat: tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: tt.days, Until: tt.until},
			}); err != nil {
				t.Fatal(err)
			}
			for _, day := range tt.present {
				if got := state.OnDate(day, tasks.Filter{}, time.Time{}); len(got) != 1 {
					t.Errorf("got %d occurrences on %s, want 1", len(got), day)
				}
			}
			for _, day := range tt.absent {
				if got := state.OnDate(day, tasks.Filter{}, time.Time{}); len(got) != 0 {
					t.Errorf("got %d occurrences on %s, want 0", len(got), day)
				}
			}
		})
	}
}

func TestWeeklyRecurrenceRejectsInvalidEffectiveRange(t *testing.T) {
	for _, until := range []tasks.Day{"2026-12-08", "2026-12-10", "2027-02-29"} {
		state := tasks.DefaultState()
		err := state.PutTask(tasks.Task{
			Title: "每周五", Start: "2026-12-09", ColorID: tasks.DefaultColorID,
			Repeat: tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: 1 << 4, Until: until},
		})
		if err == nil || len(state.Tasks) != 0 {
			t.Errorf("invalid end date %s saved a task (error: %v)", until, err)
		}
	}
}
