package tasks_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"todo-desktop/internal/tasks"
)

// The old JSON shape only had the disableBlankDoubleClick switch. It must map
// onto the two independent blank-area actions without losing other settings.
func TestSettingsJSONMapsLegacyBlankSwitch(t *testing.T) {
	for _, test := range []struct {
		name                  string
		settings              string
		wantClick, wantDouble tasks.Action
	}{
		{"legacy disabled", `{"singleClick":"view","doubleClick":"finish","disableBlankDoubleClick":true}`, tasks.NoAction, tasks.NoAction},
		{"legacy enabled", `{"singleClick":"view","doubleClick":"finish"}`, tasks.BlankNewTask, tasks.BlankNewTask},
		{"new fields", `{"singleClick":"view","doubleClick":"finish","blankClick":"clear-selection","blankDoubleClick":"none"}`, tasks.ClearSelection, tasks.NoAction},
	} {
		t.Run(test.name, func(t *testing.T) {
			var s tasks.Settings
			if err := json.Unmarshal([]byte(test.settings), &s); err != nil {
				t.Fatal(err)
			}
			if s.BlankClick != test.wantClick || s.BlankDoubleClick != test.wantDouble {
				t.Fatalf("blank actions = %q/%q, want %q/%q", s.BlankClick, s.BlankDoubleClick, test.wantClick, test.wantDouble)
			}
			if s.SingleClick != tasks.ViewTask || s.DoubleClick != tasks.FinishTask {
				t.Fatal("mapping the blank-area switch changed the task-row actions")
			}
		})
	}
}

// Blank-area gestures accept only actions that make sense without a task;
// task-row actions must be rejected so a stored setting cannot open a viewer
// for a task that is not there.
func TestBlankAreaActionsAreValidated(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	for _, actions := range [][2]tasks.Action{
		{tasks.BlankNewTask, tasks.ClearSelection},
		{tasks.NoAction, tasks.NoAction},
	} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.BlankClick, s.Settings.BlankDoubleClick = actions[0], actions[1]
			return nil
		}); err != nil {
			t.Fatalf("valid blank actions %+v were rejected: %v", actions, err)
		}
	}
	for _, action := range []tasks.Action{tasks.ViewTask, tasks.EditTask, tasks.FinishTask, tasks.ToggleDone, tasks.StartTask, ""} {
		err := store.Update(func(s *tasks.State) error {
			s.Settings.BlankClick = action
			return nil
		})
		if err == nil {
			t.Fatalf("task-row action %q was accepted for the blank area", action)
		}
	}
}

// Old JSON has no calendar switches; they default to lunar, work/rest and
// wheel on, festivals off, while an explicit false is preserved.
func TestSettingsJSONDefaultsCalendarMarks(t *testing.T) {
	for _, test := range []struct {
		settings                        string
		lunar, festival, workday, wheel bool
	}{
		{`{}`, true, false, true, true},
		{`{"calendarLunar":false,"calendarFestival":true,"calendarWorkday":false}`, false, true, false, true},
		{`{"calendarWheel":false}`, true, false, true, false},
	} {
		var s tasks.Settings
		if err := json.Unmarshal([]byte(test.settings), &s); err != nil {
			t.Fatal(err)
		}
		if s.CalendarLunar != test.lunar || s.CalendarFestival != test.festival ||
			s.CalendarWorkday != test.workday || s.CalendarWheel != test.wheel {
			t.Fatalf("%s calendar marks = %t/%t/%t/%t, want %t/%t/%t/%t", test.settings,
				s.CalendarLunar, s.CalendarFestival, s.CalendarWorkday, s.CalendarWheel,
				test.lunar, test.festival, test.workday, test.wheel)
		}
	}
}

func TestDefaultSettingsCreateTaskOnBlankArea(t *testing.T) {
	s := tasks.DefaultState()
	if s.Settings.BlankClick != tasks.BlankNewTask || s.Settings.BlankDoubleClick != tasks.BlankNewTask {
		t.Fatalf("default blank actions = %q/%q, want new task for both", s.Settings.BlankClick, s.Settings.BlankDoubleClick)
	}
	if s.Settings.BlankClick.BlankLabel() != "新建任务" || tasks.NoAction.BlankLabel() != "不执行动作" {
		t.Fatal("blank-area option labels changed")
	}
}
