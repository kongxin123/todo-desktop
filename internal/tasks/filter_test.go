package tasks_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestMultiSelectFiltersAcrossTaskViews(t *testing.T) {
	const day tasks.Day = "2026-12-11"
	rule := tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: day}
	state := tasks.State{
		Categories: []tasks.Category{{ID: "work", Name: "Work"}, {ID: "home", Name: "Home"}},
		Tasks: []tasks.Task{
			{ID: "pending-work", CategoryID: "work", Start: day, Clock: "09:00", Repeat: rule},
			{ID: "done-uncategorized", Start: day, Clock: "10:00", Repeat: rule, History: map[tasks.Day]tasks.Status{day: tasks.Done}},
			{ID: "canceled-work", CategoryID: "work", Start: day, Clock: "11:00", Repeat: rule, History: map[tasks.Day]tasks.Status{day: tasks.Canceled}},
			{ID: "pending-home", CategoryID: "home", Start: day, Clock: "12:00", Repeat: rule},
		},
	}
	for _, tt := range []struct {
		name string
		f    tasks.Filter
		want []string
	}{
		{"multi-select in both groups", tasks.Filter{CategoryIDs: []string{"work", ""}, Statuses: []tasks.Status{tasks.Pending, tasks.Done}}, []string{"done-uncategorized", "pending-work"}},
		{"all categories", tasks.Filter{Statuses: []tasks.Status{tasks.Pending}}, []string{"pending-home", "pending-work"}},
		{"all statuses", tasks.Filter{CategoryIDs: []string{"work"}}, []string{"canceled-work", "pending-work"}},
		{"uncategorized only", tasks.Filter{CategoryIDs: []string{""}}, []string{"done-uncategorized"}},
		{"neither group restricted", tasks.Filter{}, []string{"canceled-work", "done-uncategorized", "pending-home", "pending-work"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertIDs := func(view string, ids []string) {
				t.Helper()
				slices.Sort(ids)
				if !slices.Equal(ids, tt.want) {
					t.Errorf("%s: got %v, want %v", view, ids, tt.want)
				}
			}
			assertRows := func(view string, rows []tasks.Occurrence) {
				t.Helper()
				ids := make([]string, 0, len(rows))
				for _, row := range rows {
					ids = append(ids, row.Task.ID)
				}
				assertIDs(view, ids)
			}
			assertRows("checklist", state.Checklist(day, tt.f, time.Time{}))
			assertRows("calendar day", state.OnDate(day, tt.f, time.Time{}))
			assertRows("calendar and schedule range", state.OnDates(day, day.Add(1), tt.f, time.Time{})[day])
			if counts := state.DayCounts(day, day.Add(1), tt.f, time.Time{}); !maps.Equal(counts, map[tasks.Day]int{day: len(tt.want)}) {
				t.Errorf("calendar counts: got %v, want %s: %d", counts, day, len(tt.want))
			}
			var ids []string
			for _, item := range state.SeriesList(day, tt.f) {
				ids = append(ids, item.Task.ID)
			}
			assertIDs("repeating tasks", ids)
		})
	}
}

func TestMultiSelectStatusesMatchEachOccurrence(t *testing.T) {
	const first, second, third tasks.Day = "2026-12-11", "2026-12-12", "2026-12-13"
	state := tasks.State{Tasks: []tasks.Task{{
		ID:      "daily",
		Start:   first,
		Repeat:  tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: third},
		History: map[tasks.Day]tasks.Status{first: tasks.Done, second: tasks.Active, third: tasks.Canceled},
	}}}
	f := tasks.Filter{Statuses: []tasks.Status{tasks.Active, tasks.Canceled}}
	got := state.DayCounts(first, third, f, time.Time{})
	want := map[tasks.Day]int{second: 1, third: 1}
	if !maps.Equal(got, want) {
		t.Errorf("counts by occurrence status: got %v, want %v", got, want)
	}
	items := state.SeriesList(first, f)
	if len(items) != 1 || items[0].Day != second || items[0].Status != tasks.Active {
		t.Errorf("series should match its active representative, got %+v", items)
	}
}
