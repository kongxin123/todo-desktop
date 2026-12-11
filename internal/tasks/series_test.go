package tasks_test

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func seriesState(t *testing.T) tasks.State {
	t.Helper()
	state := tasks.DefaultState()
	for _, task := range []tasks.Task{
		{Title: "每周复盘", Start: "2026-12-01", ColorID: "blue", Repeat: tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: 1 << 4}},
		{Title: "月度报表", Start: "2026-12-01", ColorID: "blue", Repeat: tasks.Repeat{Unit: tasks.Monthly, Every: 1, Until: "2026-12-31"}},
		{Title: "一次性采购", Start: "2026-12-01", ColorID: "blue"},
	} {
		if err := state.PutTask(task); err != nil {
			t.Fatal(err)
		}
	}
	return state
}

func TestSeriesDateUsesNextOccurrenceOrEnds(t *testing.T) {
	state := seriesState(t)
	today := tasks.Day("2026-12-09")
	byTitle := make(map[string]tasks.Series)
	for _, item := range state.SeriesList(today, tasks.Filter{}) {
		byTitle[item.Task.Title] = item
	}
	if len(byTitle) != 2 {
		t.Fatalf("series list should only contain repeating tasks, got %d", len(byTitle))
	}
	if item := byTitle["每周复盘"]; item.Day != "2026-12-11" || item.Ended || item.Status != tasks.Pending {
		t.Fatalf("next Friday series = %+v", item)
	}
	// The monthly rule only produces 2026-12-01 before its end date, so it has
	// no future occurrence left even though the end date is still ahead.
	if item := byTitle["月度报表"]; item.Day != "2026-12-01" || !item.Ended || item.Status != tasks.Pending {
		t.Fatalf("bounded series with no future occurrence = %+v", item)
	}
	if item := byTitle["月度报表"]; item.Task.Repeat.Until != "2026-12-31" {
		t.Fatalf("series should keep the end date, got %+v", item.Task.Repeat)
	}

	// After the end date the series stays listed, represented by its last date.
	ended := state.SeriesList("2027-01-15", tasks.Filter{})
	if len(ended) != 2 {
		t.Fatalf("series list after the end date = %+v", ended)
	}
	for _, item := range ended {
		if item.Task.Title != "月度报表" {
			continue
		}
		if !item.Ended || item.Day != "2026-12-01" {
			t.Fatalf("ended series = %+v", item)
		}
	}
}

func TestSeriesListCountsAndStatusFilter(t *testing.T) {
	state := seriesState(t)
	// Closed history on earlier dates must not hide the series or change the
	// representative occurrence.
	state.Tasks[0].History = map[tasks.Day]tasks.Status{
		"2026-12-04": tasks.Done,
		"2026-12-11": tasks.Done,
		"2026-12-18": tasks.Canceled,
	}
	items := state.SeriesList("2026-12-09", tasks.Filter{})
	var found bool
	for _, item := range items {
		if item.Task.Title != "每周复盘" {
			continue
		}
		found = true
		if item.History != 3 || item.Done != 2 {
			t.Fatalf("series counts = history %d, done %d; want 3, 2", item.History, item.Done)
		}
		if item.Status != tasks.Pending || item.Day != "2026-12-25" {
			t.Fatalf("series representative = %s %s; want 2026-12-25 pending", item.Day, item.Status)
		}
	}
	if !found {
		t.Fatal("weekly series missing from list")
	}
	if items := state.SeriesList("2026-12-09", tasks.Filter{Statuses: []tasks.Status{tasks.Done}}); len(items) != 0 {
		t.Fatalf("done filter should match representative occurrences only, got %+v", items)
	}
}

func TestSeriesEndsWhenAllRemainingOccurrencesAreClosed(t *testing.T) {
	state := seriesState(t)
	// Close the only occurrence the bounded monthly series still has.
	monthly := state.Tasks[1]
	if err := state.SetStatus(tasks.Ref{TaskID: monthly.ID, Day: "2026-12-01"}, tasks.Done); err != nil {
		t.Fatal(err)
	}
	for _, item := range state.SeriesList("2026-12-09", tasks.Filter{}) {
		if item.Task.Title == "月度报表" && !item.Ended {
			t.Fatalf("series whose remaining dates are closed should be ended: %+v", item)
		}
	}
}
