package winui

import (
	"reflect"
	"testing"

	"todo-desktop/internal/tasks"
)

func TestNewSubtaskRowsAppendsBlankRow(t *testing.T) {
	rows, nextKey := newSubtaskRows([]tasks.Subtask{{ID: "a", Title: "第一项"}, {ID: "b", Title: "第二项"}})
	if len(rows) != 3 || !rows[2].ghost || rows[2].item.Title != "" {
		t.Fatalf("rows = %+v, want two saved rows and one trailing blank row", rows)
	}
	if rows[0].ghost || rows[1].ghost {
		t.Fatalf("saved rows are marked as blank rows: %+v", rows)
	}
	if !rows[2].ghost {
		t.Fatalf("trailing row is not the waiting blank row: %+v", rows[2])
	}
	if nextKey <= rows[2].key {
		t.Fatalf("nextKey = %d, want greater than the last row key %d", nextKey, rows[2].key)
	}
	// An empty task still shows the waiting blank row.
	rows, _ = newSubtaskRows(nil)
	if len(rows) != 1 || !rows[0].ghost {
		t.Fatalf("empty task rows = %+v, want a single blank row", rows)
	}
}

func TestNormalizeSubtaskGhostPromotesTypedRow(t *testing.T) {
	rows, nextKey := newSubtaskRows([]tasks.Subtask{{ID: "a", Title: "第一项"}})
	ghostKey := rows[len(rows)-1].key
	rows[len(rows)-1].item.Title = "第二项"
	newGhost, promoted := normalizeSubtaskGhost(&rows, &nextKey)
	if !promoted {
		t.Fatal("typing in the blank row did not promote it")
	}
	if len(rows) != 3 || rows[1].ghost || rows[1].item.Title != "第二项" || !rows[1].fresh {
		t.Fatalf("rows after promotion = %+v", rows)
	}
	if rows[1].key != ghostKey {
		t.Fatalf("promoted row key = %d, want the focused input key %d", rows[1].key, ghostKey)
	}
	if !rows[2].ghost || rows[2].key != newGhost || newGhost == ghostKey {
		t.Fatalf("new blank row = %+v, want a fresh keyed row after the typed row", rows[2])
	}
}

func TestNormalizeSubtaskGhostFoldsClearedFreshRow(t *testing.T) {
	rows, nextKey := newSubtaskRows([]tasks.Subtask{{ID: "a", Title: "第一项"}})
	rows[len(rows)-1].item.Title = "临时"
	ghostKey, _ := normalizeSubtaskGhost(&rows, &nextKey)
	rows[len(rows)-2].item.Title = "   "
	keptGhost, promoted := normalizeSubtaskGhost(&rows, &nextKey)
	if promoted || len(rows) != 2 || !rows[1].ghost {
		t.Fatalf("cleared fresh row did not fold back: %+v", rows)
	}
	// The blank row takes over the focused input's key so focus is not lost.
	if keptGhost != 2 || rows[1].key != 2 || rows[1].key == ghostKey {
		t.Fatalf("folded blank row key = %d (rows[1].key=%d), want the focused row key 2", keptGhost, rows[1].key)
	}
}

func TestNormalizeSubtaskGhostKeepsSavedBlankRow(t *testing.T) {
	// A saved row that happens to be blank is not folded away; only a row
	// created in this dialog folds back into the waiting row.
	rows := []subtaskRow{{key: 1, item: tasks.Subtask{ID: "a"}, fresh: false}, {key: 2, ghost: true}}
	nextKey := 3
	kept, promoted := normalizeSubtaskGhost(&rows, &nextKey)
	if promoted || len(rows) != 2 || kept != 2 || !rows[1].ghost {
		t.Fatalf("rows = %+v, kept = %d, promoted = %v", rows, kept, promoted)
	}
}

func TestRemoveSubtaskRowFocusTarget(t *testing.T) {
	rows, _ := newSubtaskRows([]tasks.Subtask{{ID: "a", Title: "一"}, {ID: "b", Title: "二"}})
	key := removeSubtaskRow(&rows, 0)
	if key != rows[0].key || rows[0].item.Title != "二" {
		t.Fatalf("removing the first row focused %d, want the following row key %d", key, rows[0].key)
	}
	// Removing the last real row lands on the waiting blank row.
	key = removeSubtaskRow(&rows, 0)
	if key != rows[0].key || !rows[0].ghost || len(rows) != 1 {
		t.Fatalf("removing the last real row focused %d, rows = %+v", key, rows)
	}
	// The blank row cannot be removed.
	if key := removeSubtaskRow(&rows, 0); key != 0 || len(rows) != 1 {
		t.Fatalf("removing the blank row changed rows: key=%d rows=%+v", key, rows)
	}
}

func TestSavedSubtasksSkipBlankRows(t *testing.T) {
	rows := []subtaskRow{
		{key: 1, item: tasks.Subtask{ID: "a", Title: " 第一项 "}},
		{key: 2, item: tasks.Subtask{Title: "   "}},
		{key: 3, ghost: true, item: tasks.Subtask{Title: "x"}},
		{key: 4, item: tasks.Subtask{Title: "第二项\n续行"}},
	}
	got := savedSubtasks(rows)
	want := []tasks.Subtask{{ID: "a", Title: " 第一项 "}, {Title: "第二项\n续行"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("savedSubtasks = %+v, want %+v", got, want)
	}
	if key := subtaskTitleKey(rows); key != "第一项\n第二项\n续行" {
		t.Fatalf("subtaskTitleKey = %q", key)
	}
}
