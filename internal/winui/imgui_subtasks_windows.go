//go:build cgo

package winui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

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
	// A nonzero key requests keyboard focus for that row on the next frame.
	// Zero means the user is free to click elsewhere.
	focusKey := items[0].key
	v.open("编辑子任务", ui.Vec{X: 560, Y: 480}, func() {
		ui.Wrap("按 Enter 保存本行并转到下一行；在最后一行按 Enter 会新增一行。Alt+Enter 在子任务名称中换行。保存主任务后生效，周期任务的子任务清单适用于整个系列。", ui.TextMuted)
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
				submitted := ui.InputSubmitLines("title", &e.item.Title, ui.Vec{X: max(1, ui.Available().X-72), Y: 28})
				ui.SameLine()
				if ui.Button("移除", 64, ui.Plain) {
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
		if v.taskDialogFooter("取消", "确定") {
			draft.Subtasks = nil
			for _, e := range items {
				if strings.TrimSpace(e.item.Title) != "" {
					draft.Subtasks = append(draft.Subtasks, e.item)
				}
			}
			v.close()
		}
	})
}

// The read-only task view is separate from this dialog. Ticking an item here
// saves immediately against the occurrence the user opened.
func (v *imguiView) subtaskChecklist(ref tasks.Ref) {
	v.open("子任务", ui.Vec{X: 550, Y: 426}, func() {
		row, ok := v.a.state.Occurrence(ref)
		if ui.Child("subtask-checklist", imguiTaskDialogBodySize(), ui.ChildPadding) {
			if !ok || len(row.Task.Subtasks) == 0 {
				ui.Text("没有可勾选的子任务", ui.TextMuted)
			} else {
				ui.Wrap(row.Task.Title, ui.TextTitle)
				if row.Task.Repeats() {
					ui.Text(imguiTaskDialogTime(row)+" · 仅勾选本次任务", ui.TextMuted)
				}
				done, total := row.SubtaskProgress()
				ui.Text(fmt.Sprintf("已完成 %d / %d", done, total), ui.TextRegular)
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
							v.warn(err.Error())
						} else {
							v.notice("子任务进度已保存")
						}
					}
				}
			}
		}
		ui.EndChild()
		v.taskDialogFooter("关闭", "")
	})
}
