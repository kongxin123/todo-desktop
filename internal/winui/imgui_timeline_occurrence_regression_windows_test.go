//go:build cgo && imguitest

package winui

import (
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Each rendered child occurrence must derive its paint from its own date, not
// from the occurrence selected by the pointer (or from items[0]).
func TestTimelineRepeatedChildOccurrencesKeepIndependentPaint(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-22")
	child := tasks.Subtask{ID: "child", Title: "Child", Statuses: map[tasks.Day]tasks.Status{
		from: tasks.Done, from.Add(1): tasks.Pending,
	}}
	parent := tasks.Task{ID: "parent", Title: "Daily parent", Start: from,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{child}}
	state := tasks.DefaultState()
	state.Tasks = []tasks.Task{parent}
	v := &imguiView{a: &app{today: from, state: state}, mode: imguiTimeline}
	board := v.boardTimeline(from, to)
	row := board.rows[board.rowByID[parent.ID]]
	items := row.children[child.ID]
	if len(items) != 2 {
		t.Fatalf("fixture must contain two child occurrences, got %d", len(items))
	}
	box := imguiBoardRect{40, 40, 200, 100}
	draw := func() {
		for _, item := range row.items {
			v.drawTimelineItem(box, item, from, to, 100)
		}
		v.drawTimelineChildContent(box, row, child, from, to, 100, 70, 100)
	}
	panel := ui.ResolvePaint(ui.Panel)
	color := state.Color(parent.ColorID).RGB
	check := func(label string, hovered int) {
		for i, day := range []tasks.Day{from, from.Add(1)} {
			x := box.x + (float32(i)+.5)*100
			paints := h.SolidPaintsAt(ui.Vec{X: x, Y: 60})
			if len(paints) == 0 {
				t.Fatalf("%s: day %s has no submitted schedule paint", label, day)
			}
			want, _ := timelineChildOccurrencePaint(items[i], color, panel)
			if i == hovered {
				want = blendTimeline(want, panel, .15)
			}
			if got := paints[len(paints)-1]; got != want {
				t.Fatalf("%s: day %s child paint = %#x, want occurrence-specific %#x; paints=%#v", label, day, got, want, paints)
			}
		}
	}
	h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	check("pointer outside", -1)
	for i, day := range []tasks.Day{from, from.Add(1)} {
		h.Frame(ui.Vec{X: box.x + (float32(i)+.5)*100, Y: 60}, false, draw)
		check("hover " + string(day), i)
	}
}
