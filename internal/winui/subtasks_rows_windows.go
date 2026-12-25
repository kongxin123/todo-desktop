package winui

import (
	"fmt"
	"slices"
	"strings"

	"todo-desktop/internal/tasks"
)

// subtaskRow is one line in the subtask editor. The last row is always a
// blank ghost row waiting for input: typing in it turns it into a real row and
// appends another blank row below.
type subtaskRow struct {
	key   int
	item  tasks.Subtask
	ghost bool
	fresh bool // created from the ghost row in this dialog; folds back when cleared
}

// cloneSubtaskDefinitions detaches editable scalar definitions from the saved
// task slice so nested editor saves stay draft-only until the parent commits.
func cloneSubtaskDefinitions(items []tasks.Subtask) []tasks.Subtask {
	return slices.Clone(items)
}

func newSubtaskRows(items []tasks.Subtask) ([]subtaskRow, int) {
	rows := make([]subtaskRow, 0, len(items)+1)
	for i, item := range items {
		// Keep the subtask's deadline and reminder while the definitions
		// dialog edits its title; the task editor owns those fields.
		item.Statuses, item.Receipts = nil, nil
		rows = append(rows, subtaskRow{key: i + 1, item: item})
	}
	nextKey := len(rows) + 1
	rows = append(rows, subtaskRow{key: nextKey, ghost: true})
	return rows, nextKey + 1
}

// normalizeSubtaskGhost keeps the trailing blank row in step with its text:
// typing promotes it to a real row and appends a new blank row; clearing a
// freshly added row folds it back into the blank row. The ghost row keeps the
// focused input's key in both directions so focus and caret are not lost.
func normalizeSubtaskGhost(rows *[]subtaskRow, nextKey *int) (ghostKey int, promoted bool) {
	n := len(*rows)
	if n == 0 {
		*rows = append(*rows, subtaskRow{key: *nextKey, ghost: true})
		*nextKey++
		return (*rows)[0].key, false
	}
	last := &(*rows)[n-1]
	if !last.ghost {
		*rows = append(*rows, subtaskRow{key: *nextKey, ghost: true})
		*nextKey++
		last = &(*rows)[n-1]
	}
	if strings.TrimSpace(last.item.Title) != "" {
		last.ghost = false
		last.fresh = true
		key := *nextKey
		*nextKey++
		*rows = append(*rows, subtaskRow{key: key, ghost: true})
		return key, true
	}
	if n >= 2 {
		prev := (*rows)[n-2]
		if prev.fresh && strings.TrimSpace(prev.item.Title) == "" {
			ghost := *last
			ghost.key = prev.key
			*rows = append((*rows)[:n-2], ghost)
			return ghost.key, false
		}
	}
	return last.key, false
}

// removeSubtaskRow deletes a real row and returns the key of the row that
// should take focus: the row that moves into its place, or the blank row at
// the end.
func removeSubtaskRow(rows *[]subtaskRow, index int) int {
	if index < 0 || index >= len(*rows) || (*rows)[index].ghost {
		return 0
	}
	*rows = slices.Delete(*rows, index, index+1)
	real := len(*rows) - 1 // the ghost row stays last
	// Focus the row that took the deleted row's place; deleting the last real
	// row lands on the blank row waiting below it.
	if index >= real {
		return (*rows)[real].key
	}
	return (*rows)[index].key
}

func savedSubtasks(rows []subtaskRow) []tasks.Subtask {
	var out []tasks.Subtask
	for _, row := range rows {
		if row.ghost || strings.TrimSpace(row.item.Title) == "" {
			continue
		}
		out = append(out, row.item)
	}
	return out
}

// subtaskDefinitionsKey includes schedule fields so a timing-only edit in the
// definitions page receives the same discard warning as a title edit.
func subtaskDefinitionsKey(rows []subtaskRow) string {
	var b strings.Builder
	for _, row := range rows {
		if row.ghost {
			continue
		}
		fmt.Fprintf(&b, "%q|%q|%q|%q|%q|%#v\n", row.item.Title, row.item.Start, row.item.Clock,
			row.item.Deadline, row.item.DeadlineClock, row.item.Reminder)
	}
	return b.String()
}

// subtaskTitleKey compares the saved (non-blank) titles to detect edits; a
// blank row added by Enter or typing alone is ignored on save and not an edit.
func subtaskTitleKey(rows []subtaskRow) string {
	var titles []string
	for _, row := range rows {
		if row.ghost {
			continue
		}
		if title := strings.TrimSpace(row.item.Title); title != "" {
			titles = append(titles, title)
		}
	}
	return strings.Join(titles, "\n")
}
