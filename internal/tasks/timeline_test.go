package tasks_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestTimelineIncludesOverlappingIntervalsWithoutClipping(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "spanning", Title: "Spanning", Start: "2026-11-01", Deadline: "2027-01-31", Status: tasks.Pending},
		{ID: "ends-at-from", Title: "Ends at from", Start: "2026-12-01", Deadline: "2026-12-10", Status: tasks.Pending},
		{ID: "starts-at-to", Title: "Starts at to", Start: "2026-12-20", Deadline: "2026-12-25", Status: tasks.Pending},
		{ID: "before", Start: "2026-12-01", Deadline: "2026-12-09", Status: tasks.Pending},
		{ID: "after", Start: "2026-12-21", Deadline: "2026-12-25", Status: tasks.Pending},
	}}
	got := s.Timeline("2026-12-10", "2026-12-20", tasks.Filter{}, time.Time{})
	if len(got) != 3 {
		t.Fatalf("overlapping intervals = %+v, want three items", got)
	}
	want := []struct {
		id         string
		start, end tasks.Day
	}{
		{"spanning", "2026-11-01", "2027-01-31"},
		{"ends-at-from", "2026-12-01", "2026-12-10"},
		{"starts-at-to", "2026-12-20", "2026-12-25"},
	}
	for i, item := range got {
		if item.Task.ID != want[i].id || item.Start != want[i].start || item.End != want[i].end {
			t.Errorf("item %d = %+v, want %+v", i, item, want[i])
		}
		if item.Day != item.Task.Start || item.Ref() != (tasks.Ref{TaskID: item.Task.ID, Day: item.Task.Start}) {
			t.Errorf("one-off item must retain its actionable occurrence reference: %+v", item)
		}
	}
	// Querying the timeline is read-only, even for an interval extending past
	// both edges of the viewport.
	if s.Tasks[0].Start != "2026-11-01" || s.Tasks[0].Deadline != "2027-01-31" {
		t.Fatal("timeline query changed the stored interval")
	}
}

func TestTimelinePointsAndLegacyReversedBounds(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "deadline", Deadline: "2026-12-11", Status: tasks.Pending},
		{ID: "start", Start: "2026-12-12", Status: tasks.Pending},
		{ID: "same-day", Start: "2026-12-13", Deadline: "2026-12-13", Status: tasks.Pending},
		{ID: "reversed", Start: "2026-12-14", Deadline: "2025-01-01", Status: tasks.Pending},
		{ID: "undated", Status: tasks.Pending},
	}}
	got := s.Timeline("2026-12-10", "2026-12-15", tasks.Filter{}, time.Time{})
	if len(got) != 4 {
		t.Fatalf("dated points = %+v, want four items", got)
	}
	wantDays := []tasks.Day{"2026-12-11", "2026-12-12", "2026-12-13", "2026-12-14"}
	for i, item := range got {
		if item.Start != wantDays[i] || item.End != wantDays[i] {
			t.Errorf("point %s = %s..%s, want %s", item.Task.ID, item.Start, item.End, wantDays[i])
		}
		if _, ok := s.Occurrence(item.Ref(), time.Time{}); !ok {
			t.Errorf("point reference cannot be used for occurrence actions: %+v", item.Ref())
		}
	}
	if got[0].Day != "" {
		t.Errorf("deadline-only occurrence day = %q, want empty task-start reference", got[0].Day)
	}
	if got := s.Timeline("2025-06-01", "2026-01-01", tasks.Filter{}, time.Time{}); len(got) != 0 {
		t.Fatalf("reversed dates must not create an inferred interval: %+v", got)
	}
}

func TestTimelineFiltersUseEffectiveStatusIncludingClosedTasks(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "pending", CategoryID: "work", Start: "2026-12-01", Deadline: "2026-12-20", Status: tasks.Pending},
		{ID: "active", CategoryID: "work", Start: "2026-12-02", Deadline: "2026-12-20", Status: tasks.Active},
		{ID: "overdue", CategoryID: "work", Start: "2026-12-03", Deadline: "2026-12-12", Status: tasks.Active},
		{ID: "done", CategoryID: "home", Start: "2026-12-04", Deadline: "2026-12-12", Status: tasks.Done},
		{ID: "canceled", Start: "2026-12-05", Deadline: "2026-12-12", Status: tasks.Canceled},
	}}
	now := reminderDate(15, 12, 0)
	before := timelineStateJSON(t, s)
	for _, tc := range []struct {
		name string
		f    tasks.Filter
		want []string
	}{
		{"unrestricted includes closed", tasks.Filter{}, []string{"pending", "active", "overdue", "done", "canceled"}},
		{"pending excludes derived overdue", tasks.Filter{Statuses: []tasks.Status{tasks.Pending}}, []string{"pending"}},
		{"active excludes derived overdue", tasks.Filter{Statuses: []tasks.Status{tasks.Active}}, []string{"active"}},
		{"overdue", tasks.Filter{Statuses: []tasks.Status{tasks.Overdue}}, []string{"overdue"}},
		{"closed", tasks.Filter{Statuses: []tasks.Status{tasks.Done, tasks.Canceled}}, []string{"done", "canceled"}},
		{"category and multiple statuses", tasks.Filter{CategoryIDs: []string{"work", "home"}, Statuses: []tasks.Status{tasks.Active, tasks.Done}}, []string{"active", "done"}},
		{"uncategorized", tasks.Filter{CategoryIDs: []string{""}}, []string{"canceled"}},
		{"missing category", tasks.Filter{CategoryIDs: []string{"missing"}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := s.Timeline("2026-12-10", "2026-12-15", tc.f, now)
			var ids []string
			for _, item := range got {
				ids = append(ids, item.Task.ID)
				if item.Task.ID == "overdue" && (item.Status != tasks.Overdue || item.StoredStatus() != tasks.Active) {
					t.Errorf("overdue item lost the effective/stored status distinction: %+v", item)
				}
			}
			if !slices.Equal(ids, tc.want) {
				t.Errorf("filtered timeline IDs = %v, want %v", ids, tc.want)
			}
		})
	}
	if timelineStateJSON(t, s) != before {
		t.Fatal("timeline filtering mutated the stored tasks")
	}
}

func TestTimelineRepeatsArePerOccurrenceAndHideCleanedDates(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{{
		ID: "daily", Title: "Daily", CategoryID: "work", Start: "2026-12-01", Status: tasks.Pending,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: "2026-12-14"},
		History: map[tasks.Day]tasks.Status{
			"2026-12-10": tasks.Done, "2026-12-11": tasks.Active, "2026-12-12": tasks.Canceled,
		},
		Cleaned: map[tasks.Day]struct{}{"2026-12-13": {}},
	}}}
	for _, tc := range []struct {
		name string
		f    tasks.Filter
		want []tasks.Day
	}{
		{"all", tasks.Filter{}, []tasks.Day{"2026-12-10", "2026-12-11", "2026-12-12", "2026-12-14"}},
		{"open and closed selections", tasks.Filter{Statuses: []tasks.Status{tasks.Active, tasks.Canceled}}, []tasks.Day{"2026-12-11", "2026-12-12"}},
		{"pending excludes history and cleanup", tasks.Filter{Statuses: []tasks.Status{tasks.Pending}}, []tasks.Day{"2026-12-14"}},
		{"done excludes cleaned", tasks.Filter{Statuses: []tasks.Status{tasks.Done}}, []tasks.Day{"2026-12-10"}},
		{"never overdue without a deadline", tasks.Filter{Statuses: []tasks.Status{tasks.Overdue}}, nil},
		{"category mismatch", tasks.Filter{CategoryIDs: []string{"home"}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := s.Timeline("2026-12-10", "2026-12-15", tc.f, reminderDate(20, 12, 0))
			var days []tasks.Day
			for _, item := range got {
				days = append(days, item.Day)
				if item.Start != item.Day || item.End != item.Day || item.Task.ID != "daily" {
					t.Errorf("series item must be a one-day occurrence: %+v", item)
				}
				if row, ok := s.Occurrence(item.Ref(), time.Time{}); !ok || row.Status != item.Status {
					t.Errorf("series occurrence status/ref mismatch: %+v", item)
				}
			}
			if !slices.Equal(days, tc.want) {
				t.Errorf("occurrence days = %v, want %v", days, tc.want)
			}
		})
	}
}

func TestTimelineFollowsRepeatRules(t *testing.T) {
	for _, tc := range []struct {
		name     string
		start    tasks.Day
		rule     tasks.Repeat
		from, to tasks.Day
		want     []tasks.Day
	}{
		{"daily interval", "2026-12-01", tasks.Repeat{Unit: tasks.Daily, Every: 3, Until: "2026-12-10"}, "2026-12-02", "2026-12-12", []tasks.Day{"2026-12-04", "2026-12-07", "2026-12-10"}},
		{"weekly weekdays", "2026-12-07", tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: 1 | 1<<4}, "2026-12-09", "2026-12-14", []tasks.Day{"2026-12-11", "2026-12-14"}},
		{"monthly short month", "2026-01-31", tasks.Repeat{Unit: tasks.Monthly, Every: 1}, "2026-02-01", "2026-03-31", []tasks.Day{"2026-02-28", "2026-03-31"}},
		{"yearly leap day", "2024-02-29", tasks.Repeat{Unit: tasks.Yearly, Every: 1}, "2025-01-01", "2028-03-01", []tasks.Day{"2025-02-28", "2026-02-28", "2027-02-28", "2028-02-29"}},
		{"ended series is not a duration", "2026-12-01", tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: "2026-12-05"}, "2026-12-10", "2026-12-15", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.State{Tasks: []tasks.Task{{ID: "series", Start: tc.start, Repeat: tc.rule}}}
			var days []tasks.Day
			for _, item := range s.Timeline(tc.from, tc.to, tasks.Filter{}, time.Time{}) {
				days = append(days, item.Day)
				if item.Start != item.Day || item.End != item.Day {
					t.Errorf("repeat expanded to an interval: %+v", item)
				}
			}
			if !slices.Equal(days, tc.want) {
				t.Errorf("repeat days = %v, want %v", days, tc.want)
			}
		})
	}
}

func TestTimelineOrderIsDateTitleIDDayNotChecklistOrder(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "z", Title: "Alpha", Start: "2026-12-10", Clock: "00:00", Status: tasks.Pending, Pinned: true},
		{ID: "b", Title: "Beta", Start: "2026-12-10", Deadline: "2026-12-11", Status: tasks.Active},
		{ID: "early", Title: "Zulu", Start: "2026-12-09", Deadline: "2026-12-20", Status: tasks.Done},
		{ID: "m", Title: "Alpha", Start: "2026-12-10", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: "2026-12-11"}},
		{ID: "a", Title: "Alpha", Start: "2026-12-10", Clock: "23:00", Status: tasks.Canceled},
	}}
	want := []tasks.Ref{
		{TaskID: "early", Day: "2026-12-09"},
		{TaskID: "a", Day: "2026-12-10"},
		{TaskID: "m", Day: "2026-12-10"},
		{TaskID: "z", Day: "2026-12-10"},
		{TaskID: "b", Day: "2026-12-10"},
		{TaskID: "m", Day: "2026-12-11"},
	}
	for _, mode := range []tasks.TaskSort{tasks.TaskSortDefault, tasks.TaskSortManual, tasks.TaskSortTitle, tasks.TaskSortStatus} {
		s.Settings.TaskSort = mode
		slices.Reverse(s.Tasks)
		var got []tasks.Ref
		for _, item := range s.Timeline("2026-12-10", "2026-12-11", tasks.Filter{}, time.Time{}) {
			got = append(got, item.Ref())
		}
		if !slices.Equal(got, want) {
			t.Errorf("timeline order with checklist mode %q = %v, want %v", mode, got, want)
		}
	}
}

func TestTimelineRejectsInvalidRangesAndSkipsInvalidStoredDates(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "point", Start: "2026-12-10", Status: tasks.Pending},
		{ID: "daily", Start: "2026-12-01", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}},
	}}
	for _, bounds := range [][2]tasks.Day{
		{"", "2026-12-10"}, {"2026-12-10", ""}, {"", ""},
		{"2026-12-11", "2026-12-10"}, {"2026-02-30", "2026-12-10"},
		{"2026-12-10", "2026-12-32"}, {"1899-12-31", "2026-12-10"},
		{"2026-12-10", "10000-01-01"}, {"2026-12-10 ", "2026-12-11"},
	} {
		if got := s.Timeline(bounds[0], bounds[1], tasks.Filter{}, time.Time{}); len(got) != 0 {
			t.Errorf("invalid range %v returned %+v", bounds, got)
		}
	}
	for _, task := range []tasks.Task{
		{Start: "2026-02-30"}, {Deadline: "2026-12-32"},
		{Start: "bad", Deadline: "2026-12-12"}, {Start: "2026-12-12", Deadline: "bad"},
		{Start: "1899-12-31", Deadline: "2026-12-12"},
		{Start: "bad", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}},
		{Start: "2026-12-01", Repeat: tasks.Repeat{Unit: tasks.Monthly, Every: 1, Until: "2026-02-30"}},
		{Start: "2026-12-01", Repeat: tasks.Repeat{Unit: tasks.Yearly, Every: int(^uint(0) >> 1)}},
		{Start: "2026-12-01", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 0}},
	} {
		s := tasks.State{Tasks: []tasks.Task{task}}
		if got := s.Timeline("2026-12-10", "2026-12-15", tasks.Filter{}, time.Time{}); len(got) != 0 {
			t.Errorf("unsafe stored task %+v returned %+v", task, got)
		}
	}
}

func TestTimelineCalendarLimitsTerminateRepeatExpansion(t *testing.T) {
	for _, tc := range []struct {
		from, to tasks.Day
		want     []tasks.Day
	}{
		{"1900-01-01", "1900-01-02", []tasks.Day{"1900-01-01", "1900-01-02"}},
		{"9999-12-30", "9999-12-31", []tasks.Day{"9999-12-30", "9999-12-31"}},
	} {
		s := tasks.State{Tasks: []tasks.Task{{ID: "daily", Start: tc.from, Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}}}
		var days []tasks.Day
		for _, item := range s.Timeline(tc.from, tc.to, tasks.Filter{}, time.Time{}) {
			days = append(days, item.Day)
		}
		if !slices.Equal(days, tc.want) {
			t.Errorf("calendar limit %s..%s = %v, want %v", tc.from, tc.to, days, tc.want)
		}
	}
}

func TestRescheduleTaskRejectsInvalidChangesWithoutMutation(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "single", Title: "Single", Start: "2026-12-10", Deadline: "2026-12-12", ColorID: tasks.DefaultColorID, Status: tasks.Pending},
		{ID: "daily", Title: "Daily", Start: "2026-12-10", ColorID: tasks.DefaultColorID, Status: tasks.Pending,
			Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}},
	}}
	before := timelineStateJSON(t, s)
	for _, tc := range []struct {
		name     string
		id       string
		from, to tasks.Day
	}{
		{"missing task", "missing", "2026-12-11", "2026-12-12"},
		{"all dates empty", "single", "", ""},
		{"bad start", "single", "2026-02-30", "2026-12-12"},
		{"bad deadline", "single", "2026-12-11", "2026-02-30"},
		{"reversed", "single", "2026-12-13", "2026-12-11"},
		{"repeating task", "daily", "2026-12-11", "2026-12-12"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := s.RescheduleTask(tc.id, tc.from, tc.to); err == nil {
				t.Fatal("invalid reschedule was accepted")
			}
			if got := timelineStateJSON(t, s); got != before {
				t.Fatal("failed reschedule mutated state")
			}
		})
	}
}

func TestRescheduleTaskZeroChangeAndPutSemanticsPreserveTaskData(t *testing.T) {
	s := tasks.DefaultState()
	task := tasks.Task{Title: "Move me", Notes: "notes", Start: "2026-12-10", Deadline: "2026-12-12",
		Clock: "18:00", DeadlineClock: "20:00", ColorID: tasks.DefaultColorID, Pinned: true, Status: tasks.Active,
		Reminder: tasks.ReminderOptions{Enabled: true, LeadMinutes: 60},
		Subtasks: []tasks.Subtask{{ID: "sub", Title: "Check"}}}
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	task = s.Tasks[0]
	if err := s.SetSubtaskDone(tasks.Ref{TaskID: task.ID, Day: task.Start}, "sub", true); err != nil {
		t.Fatal(err)
	}
	before := timelineStateJSON(t, s)
	if err := s.RescheduleTask(task.ID, task.Start, task.Deadline); err != nil {
		t.Fatal(err)
	}
	if got := timelineStateJSON(t, s); got != before {
		t.Fatal("zero-change reschedule changed state")
	}
	if err := s.RescheduleTask(task.ID, "2026-12-15", "2026-12-18"); err != nil {
		t.Fatal(err)
	}
	got := s.Tasks[0]
	if got.Start != "2026-12-15" || got.Deadline != "2026-12-18" || got.Clock != "18:00" || got.DeadlineClock != "20:00" ||
		got.Status != tasks.Active || !got.Pinned || got.ColorID != tasks.DefaultColorID || got.Notes != "notes" {
		t.Fatalf("reschedule changed non-date task data: %+v", got)
	}
	if len(got.Subtasks) != 1 || got.Subtasks[0].Title != "Check" || got.Subtasks[0].Statuses[""] != tasks.Done {
		t.Fatalf("reschedule lost subtask data: %+v", got.Subtasks)
	}
}

func TestRescheduleTaskRearmsReminderAndPersistsThroughStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	if err := store.Update(func(s *tasks.State) error {
		if err := s.PutTask(tasks.Task{Title: "Reminder", Start: "2026-12-10", Clock: "18:00", ColorID: tasks.DefaultColorID,
			Reminder: tasks.ReminderOptions{Enabled: true, LeadMinutes: 60}}); err != nil {
			return err
		}
		id := s.Tasks[0].ID
		old := s.DueNotifications(reminderDate(10, 17, 0))
		if len(old) != 1 {
			return errors.New("expected one old reminder")
		}
		if err := s.RecordReminder(old[0].Key, true, true, reminderZone); err != nil {
			return err
		}
		return s.RescheduleTask(id, "2026-12-20", "")
	}); err != nil {
		t.Fatal(err)
	}
	got := store.Snapshot().Tasks[0]
	if got.Start != "2026-12-20" || got.Clock != "18:00" {
		t.Fatalf("saved rescheduled task = %+v", got)
	}
	if due := store.Snapshot().DueNotifications(reminderDate(10, 17, 1)); len(due) != 0 {
		t.Fatalf("old reminder was not rearmed: %+v", due)
	}
	if due := store.Snapshot().DueNotifications(reminderDate(20, 17, 0)); len(due) != 1 || due[0].Key.TaskID != got.ID {
		t.Fatalf("new reminder = %+v", due)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	if saved := reopened.Snapshot().Tasks[0]; saved.Start != "2026-12-20" || saved.Clock != "18:00" {
		t.Fatalf("reopened task lost reschedule: %+v", saved)
	}
}

func timelineStateJSON(t *testing.T, s tasks.State) string {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
