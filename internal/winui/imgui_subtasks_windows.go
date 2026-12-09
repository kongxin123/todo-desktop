//go:build cgo

package winui

import (
	"fmt"
	"slices"
	"strconv"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Edit a separate draft so canceling either dialog never changes the saved task.
func (v *imguiView) editSubtaskDefinitions(draft *tasks.Task) {
	type entry struct {
		key  int
		item tasks.Subtask
	}
	items := make([]entry, 0, len(draft.Subtasks))
	for i, item := range draft.Subtasks {
		items = append(items, entry{i + 1, tasks.Subtask{ID: item.ID, Title: item.Title}})
	}
	nextKey := len(items) + 1
	v.open("编辑子任务", ui.Vec{X: 560, Y: 480}, func() {
		ui.Wrap("保存主任务后生效。周期任务的子任务清单适用于整个系列。", ui.TextMuted)
		focusKey := 0
		if ui.Button("＋ 添加子任务", 132, ui.Primary) {
			focusKey = nextKey
			items = append(items, entry{key: nextKey})
			nextKey++
		}
		remove := -1
		if ui.Child("subtask-definitions", imguiTaskDialogBodySize(), ui.ChildBorder|ui.ChildPadding) {
			if len(items) == 0 {
				ui.Text("暂无子任务", ui.TextMuted)
			}
			for i := range items {
				e := &items[i]
				ui.PushID(strconv.Itoa(e.key))
				ui.Text(strconv.Itoa(i+1)+".", ui.TextMuted)
				ui.SameLine()
				if focusKey == e.key {
					ui.FocusNext(false)
				}
				ui.Input("title", &e.item.Title, ui.Vec{X: max(1, ui.Available().X-72)}, 0)
				ui.SameLine()
				if ui.Button("移除", 64, ui.Plain) {
					remove = i
				}
				ui.PopID()
			}
		}
		ui.EndChild()
		if remove >= 0 {
			items = slices.Delete(items, remove, remove+1)
		}
		if v.taskDialogFooter("取消", "确定") {
			draft.Subtasks = nil
			for _, e := range items {
				draft.Subtasks = append(draft.Subtasks, e.item)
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
