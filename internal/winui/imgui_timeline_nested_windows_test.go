//go:build cgo && imguitest

package winui

import (
	"encoding/json"
	"runtime"
	"slices"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

func TestTimelineNestedChildrenOverlayTheFullRealParentBlock(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-07")
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, preset := range theme.BuiltInPresets() {
			h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 600}, Scale: scale})
			h.SetTheme(preset.Scheme)
			for _, expanded := range []bool{false, true} {
				child := tasks.Subtask{ID: "child", Title: "Nested child", Start: from.Add(2), Deadline: from.Add(3)}
				task := tasks.Task{ID: "parent", Title: "Parent", Start: from.Add(1), Deadline: from.Add(4), ColorID: "red", Subtasks: []tasks.Subtask{child}}
				state := tasks.DefaultState()
				state.Tasks = []tasks.Task{task}
				v := &imguiView{a: &app{state: state, today: to.Add(1)}}
				board := v.boardTimeline(from, to)
				taskRow := board.rows[board.rowByID[task.ID]]
				cell := timelineCell{height: timelineRowHeight + 36, children: []timelineChildBand{{subtask: child, offset: timelineRowHeight, height: 32}}}
				row := imguiBoardRect{40, 40, 700, cell.height}
				if expanded {
					v.timelineDisplayWidths = map[tasks.Ref]float32{taskRow.anchor.Ref(): 600}
				}
				before, _ := json.Marshal(v.a.state)
				for frame := 0; frame < 2; frame++ {
					h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
						v.drawTimelineTaskCell(row, cell, taskRow, from, to, 100, 70, 600, nil, nil)
					})
				}
				parentFill := state.Color(task.ColorID).RGB
				// The real parent is Dec 2-5: x=140..540. Its fill must reach
				// the child content area, not stop at the 38px title header.
				paints := h.SolidPaintsAt(ui.Vec{X: 180, Y: 94})
				if len(paints) == 0 || paints[len(paints)-1] != parentFill {
					t.Fatalf("scale %g theme %s expanded %t: parent does not fill its real schedule below the header: %#v", scale, preset.ID, expanded, paints)
				}
				childFill, _ := timelineChildOccurrencePaint(taskRow.children[child.ID][0], parentFill, preset.Scheme.Palette().Panel)
				// Dec 3-4 is an overlay inside that same parent, not a panel card
				// pasted below it. Inspect actual submitted, scissored fill order.
				paints = h.SolidPaintsAt(ui.Vec{X: 320, Y: 100})
				if len(paints) == 0 || paints[len(paints)-1] != childFill || slices.Index(paints, parentFill) < 0 || slices.Index(paints, parentFill) >= slices.Index(paints, childFill) {
					t.Fatalf("scale %g theme %s expanded %t: child must overlay the full parent fill, got %#v", scale, preset.ID, expanded, paints)
				}
				band := cell.children[0]
				childRow := imguiBoardRect{row.x, row.y + band.offset, row.w, band.height}
				block, ok := timelineNestedChildRect(childRow, taskRow, taskRow.children[child.ID][0], from, to, 100)
				if !ok {
					t.Fatal("child block is not visible")
				}
				// The child fill must reach all four corners, unlike a rounded chip.
				for _, point := range []ui.Vec{
					{X: block.x + .75, Y: block.y + .75},
					{X: block.x + block.w - .75, Y: block.y + .75},
					{X: block.x + .75, Y: block.y + block.h - .75},
					{X: block.x + block.w - .75, Y: block.y + block.h - .75},
				} {
					paints = h.SolidPaintsAt(point)
					if len(paints) == 0 || paints[len(paints)-1] != childFill {
						t.Fatalf("scale %g theme %s expanded %t: child corner at %+v is not square: paints=%#v want %#x", scale, preset.ID, expanded, point, paints, childFill)
					}
				}
				for _, point := range []ui.Vec{{X: 120, Y: 94}, {X: 560, Y: 94}, {X: 320, Y: 120}} {
					paints = h.SolidPaintsAt(point)
					if slices.Contains(paints, parentFill) || slices.Contains(paints, childFill) {
						t.Fatalf("schedule color escaped the real parent bounds at %+v: %#v", point, paints)
					}
				}
				after, _ := json.Marshal(v.a.state)
				if string(after) != string(before) || v.revision != 0 {
					t.Fatal("nested display changed task data or revision")
				}
			}
		}
	}
}
