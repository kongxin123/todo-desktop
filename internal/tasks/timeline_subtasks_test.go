package tasks_test

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestSubtaskTimelineUsesEffectiveIndependentSubtaskDates(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "parent", Start: "2026-12-10", Deadline: "2026-12-20", Subtasks: []tasks.Subtask{
			{ID: "deadline", Deadline: "2026-12-25"},
			{ID: "start", Start: "2026-12-15"},
			{ID: "own-range", Start: "2026-12-12", Deadline: "2026-12-18"},
			{ID: "inherit"},
		}},
		{ID: "undated", Subtasks: []tasks.Subtask{
			{ID: "undated-child", Start: "2026-12-22", Deadline: "2026-12-24"},
			{ID: "deadline-only", Deadline: "2026-12-23"},
		}},
	}}
	got := s.SubtaskTimeline("2026-12-01", "2026-12-31", tasks.Filter{}, time.Time{})
	want := map[string][2]tasks.Day{
		"deadline":      {"2026-12-10", "2026-12-25"},
		"start":         {"2026-12-15", "2026-12-20"},
		"own-range":     {"2026-12-12", "2026-12-18"},
		"inherit":       {"2026-12-10", "2026-12-20"},
		"undated-child": {"2026-12-22", "2026-12-24"},
		"deadline-only": {"2026-12-23", "2026-12-23"},
	}
	if len(got) != len(want) {
		t.Fatalf("effective subtask timelines = %+v, want %d", got, len(want))
	}
	for _, item := range got {
		bounds, ok := want[item.Subtask.ID]
		if !ok || item.Start != bounds[0] || item.End != bounds[1] {
			t.Errorf("effective bounds for %q = %s..%s, want %v", item.Subtask.ID, item.Start, item.End, bounds)
		}
	}
}

func TestSubtaskTimelineInheritsFullParentBoundsAtInclusiveEdges(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "spanning", Start: "2026-11-01", Deadline: "2027-01-31", Subtasks: []tasks.Subtask{{ID: "follow"}}},
		{ID: "ends-at-from", Start: "2026-12-01", Deadline: "2026-12-10", Subtasks: []tasks.Subtask{{ID: "follow"}}},
		{ID: "starts-at-to", Start: "2026-12-20", Deadline: "2026-12-25", Subtasks: []tasks.Subtask{{ID: "follow"}}},
		{ID: "before", Start: "2026-12-01", Deadline: "2026-12-09", Subtasks: []tasks.Subtask{{ID: "follow"}}},
		{ID: "after", Start: "2026-12-21", Deadline: "2026-12-25", Subtasks: []tasks.Subtask{{ID: "follow"}}},
	}}
	got := s.SubtaskTimeline("2026-12-10", "2026-12-20", tasks.Filter{}, time.Time{})
	want := map[string][2]tasks.Day{
		"spanning":     {"2026-11-01", "2027-01-31"},
		"ends-at-from": {"2026-12-01", "2026-12-10"},
		"starts-at-to": {"2026-12-20", "2026-12-25"},
	}
	if len(got) != len(want) {
		t.Fatalf("inherited intervals = %+v, want three overlapping parents", got)
	}
	for _, item := range got {
		bounds, ok := want[item.Task.ID]
		if !ok || item.Start != bounds[0] || item.End != bounds[1] {
			t.Errorf("inherited bounds for %q = %s..%s, want %v", item.Task.ID, item.Start, item.End, bounds)
		}
		if item.Ref() != (tasks.Ref{TaskID: item.Task.ID, Day: item.Task.Start}) {
			t.Errorf("inherited interval changed the parent reference: %+v", item.Ref())
		}
	}
}

func TestSubtaskTimelineRejectsInvalidAndUnsupportedRanges(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{{
		ID: "undated", Status: tasks.Pending,
		Subtasks: []tasks.Subtask{{ID: "deadline", Deadline: "2026-12-10"}},
	}}}
	if got := s.SubtaskTimeline("2026-12-10", "2026-12-10", tasks.Filter{}, time.Time{}); len(got) != 1 {
		t.Fatalf("valid single-day range lost its deadline: %+v", got)
	}
	before := timelineStateJSON(t, s)
	for _, bounds := range [][2]tasks.Day{
		{"", "2026-12-10"}, {"2026-12-10", ""}, {"", ""},
		{"2026-12-11", "2026-12-10"}, {"2026-02-30", "2026-12-10"},
		{"2026-12-10", "2026-12-32"}, {"1899-12-31", "2026-12-10"},
		{"2026-12-10", "10000-01-01"}, {"2026-12-10", "99999-01-01"},
		{"2026-12-09 ", "2026-12-11"},
	} {
		if got := s.SubtaskTimeline(bounds[0], bounds[1], tasks.Filter{}, time.Time{}); len(got) != 0 {
			t.Errorf("invalid range %v returned %+v", bounds, got)
		}
	}
	if timelineStateJSON(t, s) != before {
		t.Fatal("invalid range queries changed stored data")
	}
}

func TestSubtaskTimelineSkipsInvalidChildDeadlinesWithoutHidingSiblings(t *testing.T) {
	for _, deadline := range []tasks.Day{
		"2026-02-30", "2026-12-32", "2026-12-10 ", "bad", "1899-12-31", "10000-01-01",
	} {
		t.Run(string(deadline), func(t *testing.T) {
			s := tasks.State{Tasks: []tasks.Task{
				{ID: "dated", Start: "2026-12-10", Subtasks: []tasks.Subtask{
					{ID: "invalid", Deadline: deadline}, {ID: "valid", Deadline: "2026-12-12"},
				}},
				{ID: "undated", Subtasks: []tasks.Subtask{
					{ID: "invalid", Deadline: deadline}, {ID: "valid", Deadline: "2026-12-12"},
				}},
			}}
			before := timelineStateJSON(t, s)
			got := s.SubtaskTimeline("2026-12-01", "2026-12-31", tasks.Filter{}, time.Time{})
			if len(got) != 2 {
				t.Fatalf("deadline %q returned %+v, want only the two valid siblings", deadline, got)
			}
			for _, item := range got {
				wantStart := tasks.Day("2026-12-12")
				if item.Task.ID == "dated" {
					wantStart = "2026-12-10"
				}
				if item.Subtask.ID != "valid" || item.Start != wantStart || item.End != "2026-12-12" {
					t.Errorf("invalid deadline was displayed or inherited parent dates: %+v", item)
				}
			}
			if timelineStateJSON(t, s) != before {
				t.Fatal("invalid deadline query repaired or otherwise changed stored data")
			}
		})
	}
}

func TestSubtaskTimelineRangesRetainActionableParentReferences(t *testing.T) {
	for _, tc := range []struct {
		name            string
		start, deadline tasks.Day
	}{
		{"parent overlaps", "2026-12-01", "2026-12-31"},
		{"parent before viewport", "2026-12-01", "2026-12-02"},
		{"undated parent", "", ""},
		{"deadline-only parent outside viewport", "", "2026-12-02"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.State{Tasks: []tasks.Task{{
				ID: "parent", Start: tc.start, Deadline: tc.deadline, Status: tasks.Pending,
				Subtasks: []tasks.Subtask{
					{ID: "left", Start: "2026-12-10", Deadline: "2026-12-10", Statuses: map[tasks.Day]tasks.Status{"": tasks.Active}},
					{ID: "right", Start: "2026-12-10", Deadline: "2026-12-12", Statuses: map[tasks.Day]tasks.Status{"": tasks.Done}},
					{ID: "before", Start: "2026-12-09", Deadline: "2026-12-09"},
					{ID: "after", Start: "2026-12-13", Deadline: "2026-12-13"},
				},
			}}}
			before := timelineStateJSON(t, s)
			got := s.SubtaskTimeline("2026-12-10", "2026-12-12", tasks.Filter{}, time.Time{})
			if len(got) != 2 {
				t.Fatalf("child intervals = %+v, want exactly two inclusive overlapping children", got)
			}
			wantRef := tasks.Ref{TaskID: "parent", Day: tc.start}
			want := map[string][2]tasks.Day{
				"left":  {"2026-12-10", "2026-12-10"},
				"right": {"2026-12-10", "2026-12-12"},
			}
			for _, item := range got {
				bounds, ok := want[item.Subtask.ID]
				if !ok || item.Start != bounds[0] || item.End != bounds[1] {
					t.Errorf("child interval was not preserved: %+v, want %v", item, bounds)
				}
				delete(want, item.Subtask.ID)
				if item.Ref() != wantRef || item.Status != tasks.Pending {
					t.Errorf("child changed the parent occurrence: %+v", item.Occurrence)
				}
				if row, ok := s.Occurrence(item.Ref(), time.Time{}); !ok || row.Ref() != wantRef {
					t.Errorf("child has no actionable parent occurrence: %+v", item.Ref())
				}
			}
			if timelineStateJSON(t, s) != before {
				t.Fatal("timeline query changed stored data")
			}
			if err := s.SetSubtaskStatus(got[0].Ref(), "right", tasks.Canceled); err != nil {
				t.Fatalf("timeline reference cannot update its child: %v", err)
			}
			row, ok := s.Occurrence(wantRef, time.Time{})
			if !ok || row.Status != tasks.Pending || row.SubtaskStatus(row.Task.Subtasks[0]) != tasks.Active || row.SubtaskStatus(row.Task.Subtasks[1]) != tasks.Canceled {
				t.Fatalf("timeline child action changed its parent or sibling: %+v", row)
			}
		})
	}
}

func TestSubtaskTimelineRepeatsKeepOccurrenceStatusIsolationAndCleanup(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{{
		ID: "daily", Title: "Daily", CategoryID: "work", Start: "2026-12-01", Status: tasks.Pending,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: "2026-12-14"},
		History: map[tasks.Day]tasks.Status{
			"2026-12-10": tasks.Active,
			"2026-12-11": tasks.Done,
			"2026-12-12": tasks.Canceled,
		},
		Cleaned: map[tasks.Day]struct{}{"2026-12-13": {}},
		Subtasks: []tasks.Subtask{
			{ID: "follow", Statuses: map[tasks.Day]tasks.Status{"2026-12-10": tasks.Done, "2026-12-11": tasks.Active}},
		},
	}}}
	before := timelineStateJSON(t, s)
	got := s.SubtaskTimeline("2026-12-10", "2026-12-14", tasks.Filter{}, time.Time{})
	want := map[string]struct {
		start, end           tasks.Day
		parentStatus, status tasks.Status
	}{
		"follow@2026-12-10": {"2026-12-10", "2026-12-10", tasks.Active, tasks.Done},
		"follow@2026-12-11": {"2026-12-11", "2026-12-11", tasks.Done, tasks.Active},
		"follow@2026-12-12": {"2026-12-12", "2026-12-12", tasks.Canceled, tasks.Pending},
		"follow@2026-12-14": {"2026-12-14", "2026-12-14", tasks.Pending, tasks.Pending},
	}
	if len(got) != len(want) {
		t.Fatalf("repeating child occurrences = %+v, want four occurrence-child pairs", got)
	}
	for _, item := range got {
		key := item.Subtask.ID + "@" + string(item.Day)
		w, ok := want[key]
		if !ok || item.Start != w.start || item.End != w.end || item.Status != w.parentStatus || item.SubtaskStatus(item.Subtask) != w.status {
			t.Errorf("repeating child occurrence %s = %+v, want %+v", key, item, w)
		}
		delete(want, key)
		if item.Ref() != (tasks.Ref{TaskID: "daily", Day: item.Day}) {
			t.Errorf("repeating child lost occurrence-specific reference: %+v", item.Ref())
		}
	}
	if len(want) != 0 {
		t.Errorf("missing expected occurrence-child pairs: %v", want)
	}
	for _, tc := range []struct {
		name string
		f    tasks.Filter
		want []tasks.Day
	}{
		{"parent active, regardless of child state", tasks.Filter{Statuses: []tasks.Status{tasks.Active}}, []tasks.Day{"2026-12-10"}},
		{"parent done, regardless of child state", tasks.Filter{Statuses: []tasks.Status{tasks.Done}}, []tasks.Day{"2026-12-11"}},
		{"parent canceled, regardless of child state", tasks.Filter{Statuses: []tasks.Status{tasks.Canceled}}, []tasks.Day{"2026-12-12"}},
		{"category mismatch", tasks.Filter{CategoryIDs: []string{"home"}}, nil},
	} {
		var days []tasks.Day
		for _, item := range s.SubtaskTimeline("2026-12-10", "2026-12-14", tc.f, time.Time{}) {
			if item.Subtask.ID == "follow" {
				days = append(days, item.Day)
			}
		}
		if len(days) != len(tc.want) {
			t.Errorf("%s returned dates %v, want %v", tc.name, days, tc.want)
			continue
		}
		for i := range days {
			if days[i] != tc.want[i] {
				t.Errorf("%s returned dates %v, want %v", tc.name, days, tc.want)
				break
			}
		}
	}
	if timelineStateJSON(t, s) != before {
		t.Fatal("repeating timeline queries changed stored data")
	}
	ref := tasks.Ref{TaskID: "daily", Day: "2026-12-10"}
	if err := s.SetSubtaskStatus(ref, "follow", tasks.Canceled); err != nil {
		t.Fatal(err)
	}
	updated, ok := s.Occurrence(ref, time.Time{})
	if !ok || updated.SubtaskStatus(updated.Task.Subtasks[0]) != tasks.Canceled {
		t.Fatalf("repeating timeline reference cannot update its occurrence child: %+v", updated)
	}
	if other, ok := s.Occurrence(tasks.Ref{TaskID: "daily", Day: "2026-12-11"}, time.Time{}); !ok || other.SubtaskStatus(other.Task.Subtasks[0]) != tasks.Active {
		t.Fatalf("child status spilled into another parent occurrence: %+v", other)
	}
}

func TestSubtaskTimelineSkipsUnsupportedRecurringChildDeadline(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{{
		ID: "daily", Start: "2026-12-10", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: "2026-12-11"},
		Subtasks: []tasks.Subtask{
			{ID: "invalid-deadline", Deadline: "2026-12-10"},
			{ID: "valid", Statuses: map[tasks.Day]tasks.Status{"2026-12-11": tasks.Active}},
		},
	}}}
	got := s.SubtaskTimeline("2026-12-10", "2026-12-11", tasks.Filter{}, time.Time{})
	if len(got) != 2 {
		t.Fatalf("recurring subtask items = %+v, want only the valid child on two parent occurrences", got)
	}
	wantDays := []tasks.Day{"2026-12-10", "2026-12-11"}
	for i, item := range got {
		if item.Subtask.ID != "valid" || item.Day != wantDays[i] || item.Start != wantDays[i] || item.End != wantDays[i] {
			t.Errorf("unsupported recurring child deadline was scheduled: %+v", item)
		}
	}
}

func TestSubtaskTimelineClampsLegacyBarsWithoutChangingStoredSchedules(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{{
		ID: "parent", Start: "2026-12-20", Deadline: "2026-12-25",
		Subtasks: []tasks.Subtask{
			{ID: "early", Start: "2026-12-10", Deadline: "2026-12-22"},
			{ID: "entirely-early", Start: "2026-12-10", Deadline: "2026-12-12"},
			{ID: "equal", Start: "2026-12-20", Deadline: "2026-12-23"},
			{ID: "later", Start: "2026-12-22", Deadline: "2026-12-28"},
		},
	}}}
	before := timelineStateJSON(t, s)
	if got := s.SubtaskTimeline("2026-12-10", "2026-12-19", tasks.Filter{}, time.Time{}); len(got) != 0 {
		t.Fatalf("early legacy bars entered a viewport before the parent start: %+v", got)
	}
	want := map[string][2]tasks.Day{
		"early":          {"2026-12-20", "2026-12-22"},
		"entirely-early": {"2026-12-20", "2026-12-20"},
		"equal":          {"2026-12-20", "2026-12-23"},
		"later":          {"2026-12-22", "2026-12-28"},
	}
	got := s.SubtaskTimeline("2026-12-20", "2026-12-31", tasks.Filter{}, time.Time{})
	if len(got) != len(want) {
		t.Fatalf("clamped bars = %+v, want four", got)
	}
	for _, item := range got {
		if bounds, ok := want[item.Subtask.ID]; !ok || item.Start != bounds[0] || item.End != bounds[1] {
			t.Errorf("unexpected projected child bounds: %+v", item)
		}
		if item.Ref() != (tasks.Ref{TaskID: "parent", Day: "2026-12-20"}) {
			t.Errorf("projection lost the actionable parent reference: %+v", item.Ref())
		}
	}
	if timelineStateJSON(t, s) != before {
		t.Fatal("display projection changed stored legacy schedules")
	}
}

func TestSubtaskTimelineDoesNotInventDatesFromNow(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{{
		ID: "undated", Status: tasks.Pending,
		Subtasks: []tasks.Subtask{{ID: "also-undated"}},
	}}}
	before := timelineStateJSON(t, s)
	now := time.Date(2026, 12, 10, 18, 30, 0, 0, time.UTC)
	if got := s.SubtaskTimeline("2026-12-01", "2026-12-31", tasks.Filter{}, now); len(got) != 0 {
		t.Fatalf("undated parent/child acquired synthetic now dates: %+v", got)
	}
	if timelineStateJSON(t, s) != before {
		t.Fatal("undated timeline query changed stored data")
	}
}

func TestSubtaskTimelineUsesDeadlinesAndInheritedDates(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{
		{ID: "parent", Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-20", Status: tasks.Done, Subtasks: []tasks.Subtask{
			{ID: "own", Title: "Own deadline", Deadline: "2026-12-25", Statuses: map[tasks.Day]tasks.Status{"": tasks.Active}},
			{ID: "follow", Title: "Follow parent"},
		}},
		{ID: "undated", Title: "Undated parent", Status: tasks.Pending, Subtasks: []tasks.Subtask{
			{ID: "dated-child", Title: "Dated child", Deadline: "2026-12-12"},
			{ID: "undated-child", Title: "Undated child"},
		}},
	}}
	before := timelineStateJSON(t, s)
	got := s.SubtaskTimeline("2026-12-01", "2026-12-31", tasks.Filter{}, time.Time{})
	if len(got) != 3 {
		t.Fatalf("want three scheduled subtasks, got %+v", got)
	}
	want := map[string]struct {
		start, end tasks.Day
		status     tasks.Status
		parentDay  tasks.Day
	}{
		"own":         {"2026-12-10", "2026-12-25", tasks.Active, "2026-12-10"},
		"follow":      {"2026-12-10", "2026-12-20", tasks.Pending, "2026-12-10"},
		"dated-child": {"2026-12-12", "2026-12-12", tasks.Pending, ""},
	}
	for _, item := range got {
		w, ok := want[item.Subtask.ID]
		if !ok || item.Start != w.start || item.End != w.end || item.SubtaskStatus(item.Subtask) != w.status || item.Ref().Day != w.parentDay {
			t.Errorf("unexpected subtask timeline item: %+v", item)
		}
	}
	// A child deadline remains visible even when the parent's interval is outside
	// the viewport. Filters still operate on its parent, not the child's status.
	outside := s.SubtaskTimeline("2026-12-24", "2026-12-26", tasks.Filter{Statuses: []tasks.Status{tasks.Done}}, time.Time{})
	if len(outside) != 1 || outside[0].Subtask.ID != "own" {
		t.Fatalf("child outside parent interval disappeared: %+v", outside)
	}
	if len(s.SubtaskTimeline("2026-12-24", "2026-12-26", tasks.Filter{Statuses: []tasks.Status{tasks.Active}}, time.Time{})) != 0 {
		t.Fatal("subtask status must not override parent filtering")
	}
	if timelineStateJSON(t, s) != before {
		t.Fatal("subtask timeline query changed stored data")
	}
}
