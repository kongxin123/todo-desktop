package tasks_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"todo-desktop/internal/tasks"
)

func TestColumnWidthsPersistPerCategory(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutCategory("", "工作") })
	category := store.Snapshot().Categories[0].ID
	updateTaskState(t, store, func(s *tasks.State) error {
		s.Settings.ColumnWidths = map[string]int{category: 320, "": 180}
		return nil
	})
	want := store.Snapshot()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("reopening lost column widths: %+v", got.Settings.ColumnWidths)
	}
	if want.Settings.ColumnWidths[category] != 320 || want.Settings.ColumnWidths[""] != 180 {
		t.Fatalf("saved widths = %+v", want.Settings.ColumnWidths)
	}
}

func TestColumnWidthsAreRemovedWithTheirCategory(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutCategory("", "工作") })
	category := store.Snapshot().Categories[0].ID
	updateTaskState(t, store, func(s *tasks.State) error {
		s.Settings.ColumnWidths = map[string]int{category: 320}
		return nil
	})
	updateTaskState(t, store, func(s *tasks.State) error { return s.DeleteCategory(category) })
	if got := store.Snapshot().Settings.ColumnWidths; len(got) != 0 {
		t.Fatalf("deleting a category kept its width: %+v", got)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot().Settings.ColumnWidths; len(got) != 0 {
		t.Fatalf("reopening restored a width for a deleted category: %+v", got)
	}
}

func TestColumnWidthBoundsAreValidated(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	for _, width := range []int{tasks.MinColumnWidth - 1, tasks.MaxColumnWidth + 1, 0, -40} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.ColumnWidths = map[string]int{"": width}
			return nil
		}); err == nil {
			t.Fatalf("accepted column width %d outside %d–%d", width, tasks.MinColumnWidth, tasks.MaxColumnWidth)
		}
	}
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.ColumnWidths = map[string]int{"missing": 300}
		return nil
	}); err == nil {
		t.Fatal("accepted a width for a category that does not exist")
	}
	for _, width := range []int{tasks.MinColumnWidth, tasks.MaxColumnWidth, 260} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.ColumnWidths = map[string]int{"": width}
			return nil
		}); err != nil {
			t.Fatalf("rejected valid column width %d: %v", width, err)
		}
	}
}
