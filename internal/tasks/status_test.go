package tasks_test

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestStatusOfSurvivingOccurrencePersistsWhenRepeatToggles(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to tasks.Repeat
		status   tasks.Status
	}{
		{"daily to one-off", tasks.Repeat{Unit: tasks.Daily, Every: 1}, tasks.Repeat{}, tasks.Done},
		{"one-off to daily", tasks.Repeat{}, tasks.Repeat{Unit: tasks.Daily, Every: 1}, tasks.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := tasks.DefaultState()
			task := tasks.Task{Title: "验收", Start: "2026-12-03", ColorID: "blue", Repeat: tc.from}
			if err := state.PutTask(task); err != nil {
				t.Fatal(err)
			}
			task.ID = state.Tasks[0].ID
			ref := tasks.Ref{TaskID: task.ID, Day: task.Start}
			if err := state.SetStatus(ref, tc.status); err != nil {
				t.Fatal(err)
			}
			task.Repeat = tc.to
			if err := state.PutTask(task); err != nil {
				t.Fatal(err)
			}
			item, ok := state.Occurrence(ref, time.Time{})
			if !ok || item.Status != tc.status {
				t.Fatalf("status after editing the repeat rule = %q, want %q", item.Status, tc.status)
			}
		})
	}
}

func TestReopenedPastOccurrenceStaysInPendingChecklist(t *testing.T) {
	state := tasks.DefaultState()
	if err := state.PutTask(tasks.Task{Title: "日报", Start: "2026-12-01", ColorID: "blue", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}); err != nil {
		t.Fatal(err)
	}
	reopened := tasks.Ref{TaskID: state.Tasks[0].ID, Day: "2026-12-07"}
	for _, status := range []tasks.Status{tasks.Done, tasks.Pending} {
		if err := state.SetStatus(reopened, status); err != nil {
			t.Fatal(err)
		}
	}
	items := state.Checklist("2026-12-08", tasks.Filter{Statuses: []tasks.Status{tasks.Pending}}, time.Time{})
	if len(items) != 2 || items[0].Ref() != reopened || items[1].Day != "2026-12-08" {
		t.Fatalf("pending checklist should include the reopened date and today, got %+v", items)
	}
}
