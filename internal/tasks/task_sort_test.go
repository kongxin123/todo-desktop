package tasks_test

import (
	_ "embed"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func sortTestState(t *testing.T) tasks.State {
	t.Helper()
	s := tasks.DefaultState()
	for _, task := range []tasks.Task{
		{Title: "Bravo", Start: "2026-12-10", Clock: "10:00", ColorID: tasks.DefaultColorID},
		{Title: "alpha", Start: "2026-12-10", Clock: "08:00", ColorID: tasks.DefaultColorID},
		{Title: "Charlie", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID, Status: tasks.Done},
		{Title: "Delta", Start: "2026-12-10", Clock: "07:00", ColorID: tasks.DefaultColorID, Status: tasks.Active},
	} {
		if err := s.PutTask(task); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func checklistTitles(rows []tasks.Occurrence) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.Task.Title
	}
	return out
}

func TestChecklistSortModesOrderRows(t *testing.T) {
	const today tasks.Day = "2026-12-10"
	for _, tt := range []struct {
		name string
		mode tasks.TaskSort
		want []string
	}{
		{"default keeps open tasks by time and closed last", tasks.TaskSortDefault, []string{"Delta", "alpha", "Bravo", "Charlie"}},
		{"manual keeps creation order", tasks.TaskSortManual, []string{"Bravo", "alpha", "Charlie", "Delta"}},
		{"title compares case-insensitively", tasks.TaskSortTitle, []string{"alpha", "Bravo", "Charlie", "Delta"}},
		{"status keeps pending then active then done, timed within each", tasks.TaskSortStatus, []string{"alpha", "Bravo", "Delta", "Charlie"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := sortTestState(t)
			s.Settings.TaskSort = tt.mode
			rows := s.Checklist(today, tasks.Filter{}, time.Time{})
			if got := checklistTitles(rows); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("order = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPinnedTasksSortFirstInEveryMode(t *testing.T) {
	const today tasks.Day = "2026-12-10"
	s := sortTestState(t)
	pinned := s.Tasks[2] // Charlie, done
	if err := s.SetTaskPinned(pinned.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTaskPinned("missing", true); err == nil {
		t.Fatal("pinning a missing task should fail")
	}
	for _, mode := range tasks.TaskSorts {
		s.Settings.TaskSort = mode
		rows := s.Checklist(today, tasks.Filter{}, time.Time{})
		if len(rows) == 0 || rows[0].Task.Title != "Charlie" || !rows[0].Task.Pinned {
			t.Fatalf("mode %q: pinned task not first: %v", mode, checklistTitles(rows))
		}
	}
	if err := s.SetTaskPinned(pinned.ID, false); err != nil {
		t.Fatal(err)
	}
	s.Settings.TaskSort = tasks.TaskSortDefault
	if rows := s.Checklist(today, tasks.Filter{}, time.Time{}); rows[0].Task.Title != "Delta" {
		t.Fatalf("unpinning did not restore the default order: %v", checklistTitles(rows))
	}
}

func TestMoveChecklistTaskStartsManualOrderFromDisplayedOrder(t *testing.T) {
	const today tasks.Day = "2026-12-10"
	for _, mode := range tasks.TaskSorts {
		t.Run(string(mode), func(t *testing.T) {
			s := sortTestState(t)
			if err := s.SetTaskPinned(s.Tasks[1].ID, true); err != nil {
				t.Fatal(err)
			}
			s.Settings.TaskSort = mode
			rows := s.Checklist(today, tasks.Filter{}, time.Time{})
			var unpinned []tasks.Occurrence
			for _, row := range rows {
				if !row.Task.Pinned {
					unpinned = append(unpinned, row)
				}
			}
			if len(unpinned) < 2 {
				t.Fatalf("not enough eligible rows for drag: %+v", unpinned)
			}
			before := checklistTitles(rows)
			if err := s.MoveChecklistTask(unpinned[0].Task.ID, "", unpinned[len(unpinned)-1].Task.ID, today, time.Time{}); err != nil {
				t.Fatal(err)
			}
			if s.Settings.TaskSort != tasks.TaskSortManual {
				t.Fatalf("drag left sort mode %q, want manual", s.Settings.TaskSort)
			}
			got := checklistTitles(s.Checklist(today, tasks.Filter{}, time.Time{}))
			want := append([]string(nil), before...)
			// The displayed source goes after the original last eligible row.
			sourceTitle := unpinned[0].Task.Title
			targetTitle := unpinned[len(unpinned)-1].Task.Title
			from := slices.Index(want, sourceTitle)
			want = slices.Delete(want, from, from+1)
			to := slices.Index(want, targetTitle)
			want = slices.Insert(want, to+1, sourceTitle)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("dragged order = %v, want %v", got, want)
			}
		})
	}
}

func TestMoveChecklistTaskKeepsOtherCategoriesInTheirDisplayedOrder(t *testing.T) {
	const today tasks.Day = "2026-12-10"
	s := sortTestState(t)
	if err := s.PutCategory("", "Work"); err != nil {
		t.Fatal(err)
	}
	work := s.Categories[0].ID
	for _, task := range s.Tasks {
		if task.Title == "Bravo" || task.Title == "Charlie" {
			if err := s.MoveTask(task.ID, work); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.Settings.TaskSort = tasks.TaskSortTitle
	before := s.Checklist(today, tasks.Filter{}, time.Time{})
	var workRows []tasks.Occurrence
	var otherBefore []string
	for _, row := range before {
		if row.Task.CategoryID == work {
			workRows = append(workRows, row)
		} else {
			otherBefore = append(otherBefore, row.Task.Title)
		}
	}
	if len(workRows) != 2 {
		t.Fatalf("work rows = %+v", workRows)
	}
	if err := s.MoveChecklistTask(workRows[0].Task.ID, "", workRows[1].Task.ID, today, time.Time{}); err != nil {
		t.Fatal(err)
	}
	var otherAfter []string
	for _, row := range s.Checklist(today, tasks.Filter{}, time.Time{}) {
		if row.Task.CategoryID != work {
			otherAfter = append(otherAfter, row.Task.Title)
		}
	}
	if !reflect.DeepEqual(otherAfter, otherBefore) {
		t.Fatalf("other category order changed from %v to %v", otherBefore, otherAfter)
	}
}

func TestMoveChecklistTaskRejectsCrossCategoryAndPinnedGroup(t *testing.T) {
	s := sortTestState(t)
	if err := s.PutCategory("", "Work"); err != nil {
		t.Fatal(err)
	}
	work := s.Categories[0].ID
	if err := s.MoveTask(s.Tasks[0].ID, work); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTaskPinned(s.Tasks[1].ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveChecklistTask(s.Tasks[0].ID, s.Tasks[1].ID, "", "2026-12-10", time.Time{}); err == nil {
		t.Fatal("cross-category drag should fail")
	}
	// Same category but different pinned group is still not a valid reorder.
	if err := s.MoveTask(s.Tasks[1].ID, work); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveChecklistTask(s.Tasks[0].ID, s.Tasks[1].ID, "", "2026-12-10", time.Time{}); err == nil {
		t.Fatal("cross-pinned-group drag should fail")
	}
	if err := s.MoveChecklistTask(s.Tasks[1].ID, s.Tasks[0].ID, "", "2026-12-10", time.Time{}); err == nil {
		t.Fatal("cross-category drag should fail")
	}
	if err := s.MoveChecklistTask(s.Tasks[0].ID, "", "", "2026-12-10", time.Time{}); err == nil {
		t.Fatal("drag without a target should fail")
	}
}

func TestMoveTaskWithinCategoryReordersOnlyTheCategory(t *testing.T) {
	s := sortTestState(t)
	if err := s.PutCategory("", "工作"); err != nil {
		t.Fatal(err)
	}
	work := s.Categories[0].ID
	// Move Charlie and Delta into the same category; Bravo and alpha stay uncategorized.
	for _, title := range []string{"Charlie", "Delta"} {
		for _, task := range s.Tasks {
			if task.Title == title {
				if err := s.MoveTask(task.ID, work); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	// [Bravo, alpha] uncategorized; [Charlie, Delta] in work.
	ids := func() []string {
		out := make([]string, len(s.Tasks))
		for i, task := range s.Tasks {
			out[i] = task.Title
		}
		return out
	}
	if err := s.MoveTaskWithinCategory(s.Tasks[3].ID, s.Tasks[2].ID, ""); err != nil {
		t.Fatal(err)
	}
	if got, want := ids(), []string{"Bravo", "alpha", "Delta", "Charlie"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("move before = %v, want %v", got, want)
	}
	if err := s.MoveTaskWithinCategory(s.Tasks[2].ID, "", s.Tasks[3].ID); err != nil {
		t.Fatal(err)
	}
	if got, want := ids(), []string{"Bravo", "alpha", "Charlie", "Delta"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("move after = %v, want %v", got, want)
	}
	// Moving across categories, or with no target, is rejected.
	if err := s.MoveTaskWithinCategory(s.Tasks[0].ID, s.Tasks[3].ID, ""); err == nil {
		t.Fatal("cross-category manual move should fail")
	}
	if err := s.MoveTaskWithinCategory(s.Tasks[0].ID, "", ""); err == nil {
		t.Fatal("manual move without a target should fail")
	}
	if err := s.MoveTaskWithinCategory("missing", s.Tasks[1].ID, ""); err == nil {
		t.Fatal("manual move of a missing task should fail")
	}
	if err := s.MoveTaskWithinCategory(s.Tasks[1].ID, s.Tasks[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	if got, want := ids(), []string{"alpha", "Bravo", "Charlie", "Delta"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("move within category = %v, want %v", got, want)
	}
	if err := s.DeleteTask(s.Tasks[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Tasks) != 3 {
		t.Fatalf("deleting after a move left %d tasks", len(s.Tasks))
	}
}

//go:embed schema_subtask_status.sql
var sqliteV29Migration string

//go:embed schema_task_sort.sql
var sqliteV30Migration string

func TestSQLiteUpgradesV29WithTaskSortDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration+
		sqliteV26Migration+sqliteV27Migration+sqliteV28Migration+sqliteV29Migration+sqliteV30Migration)
	store := openDB(t, path, "")
	got := store.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatal("v30 upgrade changed existing tasks, history or settings")
	}
	if got.Settings.TaskSort != tasks.TaskSortDefault || got.Tasks[0].Pinned {
		t.Fatalf("existing data should start unpinned in the default sort, got %q pinned=%t", got.Settings.TaskSort, got.Tasks[0].Pinned)
	}
	// Sorting, pinning and manual order all persist across restart.
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.TaskSort = tasks.TaskSortManual
		if err := s.SetTaskPinned("single", true); err != nil {
			return err
		}
		if err := s.MoveTask("single", "z"); err != nil {
			return err
		}
		return s.MoveTaskWithinCategory("single", "weekly", "")
	}); err != nil {
		t.Fatal(err)
	}
	want = store.Snapshot()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("reopening did not retain sort mode, pin and manual order: %+v", got.Tasks)
	}
	if err := store.Update(func(s *tasks.State) error { s.Settings.TaskSort = "bogus"; return nil }); err == nil {
		t.Fatal("invalid task sort mode should be rejected")
	}
}

func TestTaskSortPersistsAcrossLegacyJSONImport(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, tasks.LegacyName)
	writeFixture(t, legacy, `{"version":1,"categories":[],"tasks":[
		{"id":"a","title":"甲","color":"blue","status":"pending","repeat":{},"reminder":{},"pinned":true},
		{"id":"b","title":"乙","color":"blue","status":"pending","repeat":{},"reminder":{}}
	],"settings":{"singleClick":"view","rightClick":"edit","doubleClick":"finish","wheelClick":"none","wheelDoubleClick":"none","blankClick":"new-task","blankDoubleClick":"new-task","scheduleDays":7,"calendarLunar":true,"calendarWorkday":true,"calendarWheel":true,"taskSort":"title"}}`)
	store := openDB(t, filepath.Join(dir, tasks.DatabaseName), "")
	got := store.Snapshot()
	if got.Settings.TaskSort != tasks.TaskSortTitle || !got.Tasks[0].Pinned || got.Tasks[1].Pinned {
		t.Fatalf("legacy import lost sort/pin fields: %q %+v", got.Settings.TaskSort, got.Tasks)
	}
}
