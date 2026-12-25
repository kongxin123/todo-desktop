//go:build cgo && imguitest

package winui

import (
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineTaskCellGeometryOmitsDetachedRailAndRetainsTodayGuide(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-07")
	const dayWidth = float32(100)
	vertices := func(draw func()) int {
		for frame := 0; frame < 2; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
		}
		return h.VertexCount()
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		for _, grouped := range []bool{false, true} {
			for _, today := range []tasks.Day{"2026-11-30", "2026-12-01", "2026-12-07", "2026-12-08"} {
				child := tasks.Subtask{ID: "child", Title: "Child", Start: from, Deadline: from}
				task := tasks.Task{ID: "parent", Title: "Parent", Start: from, Deadline: from, Status: tasks.Pending}
				cell := timelineCell{height: timelineRowHeight}
				if grouped {
					task.Subtasks = []tasks.Subtask{child}
					cell.children = []timelineChildBand{{subtask: child, offset: timelineRowHeight, height: 32}}
					cell.height += 36
				}
				state := tasks.DefaultState()
				state.Tasks = []tasks.Task{task}
				v := &imguiView{a: &app{state: state, today: today}}
				anchor := tasks.Occurrence{Task: task, Day: from, Status: tasks.Pending}
				item := tasks.TimelineItem{Occurrence: anchor, Start: from, End: from}
				taskRow := imguiTimelineTaskRow{task: task, anchor: anchor, items: []tasks.TimelineItem{item},
					children: map[string][]tasks.SubtaskTimelineItem{
						child.ID: {{Occurrence: anchor, Subtask: child, Start: from, End: from}},
					}}
				row := imguiBoardRect{40, 40, 700, cell.height}
				textX, textWidth := row.x+30, float32(600)
				want := vertices(func() {
					// Reference the same nested layering contract as the production cell:
					// the real parent fill spans the full cell before child overlays.
					if today >= from && today <= to {
						x := row.x + (float32(timelineDayCount(from, today)-1)+.5)*dayWidth
						imguiBoardRect{x, row.y, 2, row.h}.box(ui.Accent, ui.NoColor, 0)
					}
					v.drawTimelineItem(row, item, from, to, dayWidth)
					if grouped {
						content := row.inset(0, 4)
						ui.PushClipRect(content.start(), content.end())
						v.drawTimelineChildContent(imguiBoardRect{row.x, row.y + timelineRowHeight, row.w, 32}, taskRow, child, from, to, dayWidth, textX, textWidth)
						ui.PopClipRect()
					}
				})
				got := vertices(func() {
					v.drawTimelineTaskCell(row, cell, taskRow, from, to, dayWidth, textX, textWidth, nil, nil)
				})
				if got != want {
					t.Errorf("scale %g grouped %t today %s: cell submits %d vertices, want %d without a detached rail", scale, grouped, today, got, want)
				}
			}
		}
	}
}
