//go:build cgo

package winui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Edit a separate draft so canceling either dialog never changes the saved task.
// Rows behave like a spreadsheet: Enter commits the row and moves to the next
// one, adding a row when the last one was used.
func (v *imguiView) editSubtaskDefinitions(draft *tasks.Task) {
	type entry struct {
		key  int
		item tasks.Subtask
	}
	items := make([]entry, 0, len(draft.Subtasks))
	for i, item := range draft.Subtasks {
		items = append(items, entry{i + 1, tasks.Subtask{ID: item.ID, Title: item.Title}})
	}
	// An empty task starts with one row so the user can type immediately.
	if len(items) == 0 {
		items = append(items, entry{key: 1})
	}
	nextKey := len(items) + 1
	// Compare saved titles to detect edits; a blank row added by Enter alone
	// is ignored on save and is not an edit.
	savedTitles := func() []string {
		var out []string
		for _, e := range items {
			if title := strings.TrimSpace(e.item.Title); title != "" {
				out = append(out, title)
			}
		}
		return out
	}
	initialTitles := strings.Join(savedTitles(), "\n")
	// A nonzero key requests keyboard focus for that row on the next frame.
	// Zero means the user is free to click elsewhere.
	focusKey := items[0].key
	v.open(tr("subtask.editor.title"), ui.Vec{X: 560, Y: 480}, func() {
		ui.Wrap(tr("subtask.editor.help"), ui.TextMuted)
		remove := -1
		if ui.Child("subtask-definitions", imguiTaskDialogBodySize(), ui.ChildBorder|ui.ChildPadding) {
			insertAt := -1
			for i := range items {
				e := &items[i]
				ui.PushID(strconv.Itoa(e.key))
				ui.Text(strconv.Itoa(i+1)+".", ui.TextMuted)
				ui.SameLine()
				if focusKey == e.key {
					ui.FocusNext(false)
					focusKey = 0
				}
				const removeWidth = 80
				submitted := ui.InputSubmitLines("title", &e.item.Title, ui.Vec{X: max(1, ui.Available().X-removeWidth-8), Y: 28})
				ui.SameLine()
				if ui.Button(tr("subtask.editor.remove")+"###remove", removeWidth, ui.Plain) {
					remove = i
				}
				ui.PopID()
				if !submitted {
					continue
				}
				if i == len(items)-1 {
					// Enter on the last row starts a new one below it.
					insertAt = i + 1
				} else {
					focusKey = items[i+1].key
				}
			}
			if insertAt >= 0 {
				items = slices.Insert(items, insertAt, entry{key: nextKey})
				focusKey = nextKey
				nextKey++
			}
		}
		ui.EndChild()
		if remove >= 0 {
			items = slices.Delete(items, remove, remove+1)
			if len(items) == 0 {
				items = append(items, entry{key: nextKey})
				nextKey++
				focusKey = items[0].key
			} else {
				focusKey = items[min(remove, len(items)-1)].key
			}
		}
		if v.taskDialogFooter(tr("common.cancel"), tr("common.confirm")) {
			draft.Subtasks = nil
			for _, e := range items {
				if strings.TrimSpace(e.item.Title) != "" {
					draft.Subtasks = append(draft.Subtasks, e.item)
				}
			}
			v.close()
		}
	})
	v.setBeforeClose(func() bool {
		if strings.Join(savedTitles(), "\n") == initialTitles {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}

// The read-only task view is separate from this dialog. Ticking an item here
// saves immediately against the occurrence the user opened.
func (v *imguiView) subtaskChecklist(ref tasks.Ref) {
	v.open(tr("subtask.checklist.title"), ui.Vec{X: 550, Y: 426}, func() {
		row, ok := v.a.state.Occurrence(ref, time.Now())
		if ui.Child("subtask-checklist", imguiTaskDialogBodySize(), ui.ChildPadding) {
			if !ok || len(row.Task.Subtasks) == 0 {
				ui.Text(tr("subtask.checklist.empty"), ui.TextMuted)
			} else {
				ui.Wrap(row.Task.Title, ui.TextTitle)
				if row.Task.Repeats() {
					ui.Wrap(tr("subtask.checklist.occurrence", imguiTaskDialogTime(row)), ui.TextMuted)
				}
				done, total := row.SubtaskProgress()
				ui.Text(tr("subtask.checklist.progress", done, total), ui.TextRegular)
				ui.Line()
				for _, item := range row.Task.Subtasks {
					checked := row.SubtaskDone(item)
					ui.PushID(imguiBoardIDs.Replace(item.ID))
					changed := ui.Check("", &checked)
					ui.SameLine()
					ink := ui.TextRegular
					if checked {
						ink = ui.TextMuted
					}
					ui.Wrap(item.Title, ink)
					ui.PopID()
					if changed {
						if err := v.update(func(s *tasks.State) error { return s.SetSubtaskDone(ref, item.ID, checked) }); err != nil {
							v.warn(trError(err))
						} else {
							v.notice(tr("subtask.checklist.saved"))
						}
					}
				}
			}
		}
		ui.EndChild()
		v.taskDialogFooter(tr("common.close"), "")
	})
}
