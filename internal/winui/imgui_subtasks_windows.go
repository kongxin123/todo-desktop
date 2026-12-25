//go:build cgo

package winui

import (
	"strconv"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Edit a separate draft so canceling either dialog never changes the saved task.
// Rows behave like a spreadsheet: the trailing blank row waits for input,
// Enter moves to the next row, and rows grow with Alt+Enter line breaks.
func (v *imguiView) editSubtaskDefinitions(draft *tasks.Task, parent tasks.Task) {
	rows, nextKey := newSubtaskRows(draft.Subtasks)
	initialDefinitions := subtaskDefinitionsKey(rows)
	// A nonzero key requests keyboard focus for that row on the next frame.
	// Zero means the user is free to click elsewhere.
	focusKey := rows[0].key
	v.open(tr("subtask.editor.title"), ui.Vec{X: 560, Y: 480}, func() {
		ui.Wrap(tr("subtask.editor.help"), ui.TextMuted)
		remove, submittedAt := -1, -1
		ghostSubmitted := false
		if ui.Child("subtask-definitions", imguiTaskDialogBodySize(), ui.ChildBorder|ui.ChildPadding) {
			start := ui.Cursor()
			width := ui.Available().X
			const numberWidth, removeWidth, gap = float32(28), float32(80), float32(8)
			inputX := start.X + numberWidth + gap
			inputWidth := max(1, width-numberWidth-gap-removeWidth-gap)
			lineHeight := ui.TextLinesHeight("", inputWidth)
			removeX := start.X + width - removeWidth
			y := start.Y
			for i := range rows {
				row := &rows[i]
				height := lineHeight
				if !row.ghost {
					height = max(lineHeight, ui.TextLinesHeight(row.item.Title, inputWidth))
				}
				inputHeight := height
				if !row.ghost {
					height += 24
				}
				ui.PushID(strconv.Itoa(row.key))
				ink := ui.MutedInk
				if row.ghost {
					ink = ui.FaintInk
				}
				// Center the number on the first text line of the field.
				ui.TextAt(ui.Vec{X: start.X, Y: y}, ui.Vec{X: start.X + numberWidth, Y: y + lineHeight},
					strconv.Itoa(i+1)+".", ink, epFontSize, 1)
				ui.Place(ui.Vec{X: inputX, Y: y})
				if focusKey == row.key {
					ui.FocusNext(false)
					focusKey = 0
				}
				hint := ""
				if row.ghost {
					hint = tr("subtask.editor.placeholder")
				}
				if ui.InputSubmitLines("title", hint, &row.item.Title, ui.Vec{X: inputWidth, Y: inputHeight}) {
					if row.ghost {
						ghostSubmitted = true
					} else {
						submittedAt = i
					}
				}
				if !row.ghost {
					ui.Place(ui.Vec{X: inputX, Y: y + height - 24})
					if ui.Button(tr("subtask.schedule.editButton")+"###timing", 0, ui.Link) {
						v.editSubtaskDefinitionTiming(parent, row)
					}
					ui.Place(ui.Vec{X: removeX, Y: y})
					if ui.Button(tr("subtask.editor.remove")+"###remove", removeWidth, ui.Plain) {
						remove = i
					}
				}
				ui.PopID()
				y += height + gap
			}
		}
		ui.EndChild()
		newGhostKey, promoted := normalizeSubtaskGhost(&rows, &nextKey)
		switch {
		case remove >= 0:
			focusKey = removeSubtaskRow(&rows, remove)
		case ghostSubmitted && promoted:
			focusKey = newGhostKey
		case submittedAt >= 0 && submittedAt+1 < len(rows):
			focusKey = rows[submittedAt+1].key
		}
		if v.taskDialogFooter(tr("common.cancel"), tr("common.confirm")) {
			draft.Subtasks = savedSubtasks(rows)
			if err := draft.EnsureSubtaskIDs(); err != nil {
				v.warn(trError(err))
				return
			}
			v.close()
		}
	})
	v.setBeforeClose(func() bool {
		if subtaskDefinitionsKey(rows) == initialDefinitions {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}

// The read-only task view is separate from this dialog. Changing a subtask's
// status here saves immediately against the occurrence the user opened; the
// deadline and reminder of each item can be edited in place from the same
// dialog.
func (v *imguiView) subtaskChecklist(ref tasks.Ref) {
	v.open(tr("subtask.checklist.title"), ui.Vec{X: 600, Y: 470}, func() {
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
					status := row.SubtaskStatus(item)
					ui.PushID(imguiBoardIDs.Replace(item.ID))
					if imguiTaskDialogSubtaskStatus(item.Title, &status) {
						if err := v.update(func(s *tasks.State) error { return s.SetSubtaskStatus(ref, item.ID, status) }); err != nil {
							v.warn(trError(err))
						} else {
							v.notice(tr("subtask.status.updated", statusText(status)))
						}
					}
					ui.Space(2)
					// Long schedules wrap inside the dialog instead of pushing
					// the edit link past the right edge.
					ui.Wrap(subtaskOccurrenceScheduleSummary(row, item), ui.TextSmall)
					if ui.Button(tr("subtask.schedule.editButton")+"###subtask-schedule", 0, ui.Link) {
						v.editSubtaskSchedule(row, item)
					}
					ui.Space(6)
					ui.PopID()
				}
			}
		}
		ui.EndChild()
		v.taskDialogFooter(tr("common.close"), "")
	})
}
