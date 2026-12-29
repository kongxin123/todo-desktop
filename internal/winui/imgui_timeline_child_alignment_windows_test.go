//go:build cgo && imguitest

package winui

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineChildMarkerCentersOnFirstTextLineAcrossScale(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	const from = tasks.Day("2026-12-01")
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 700}, Scale: scale})
		timelineChildBoundsTheme(h)
		for _, text := range []struct{ name, title string }{
			{"single-line", "Child title"},
			{"explicit-multiline", "First line\nSecond line\nThird line"},
			{"wrapped-latin", strings.Repeat("A wrapped child title. ", 8)},
			{"wrapped-cjk", strings.Repeat("子任务文字应与状态圆圈对齐", 8)},
		} {
			for _, status := range []tasks.Status{tasks.Pending, tasks.Active, tasks.Overdue, tasks.Done, tasks.Canceled} {
				t.Run(fmt.Sprintf("scale=%g/%s/%s", scale, status, text.name), func(t *testing.T) {
					title := text.title
					child := tasks.Subtask{ID: "child", Title: title, Statuses: map[tasks.Day]tasks.Status{from: status}, Start: from, Deadline: from}
					parent := tasks.Task{ID: "parent", Title: "Parent", Start: from, Deadline: from, Subtasks: []tasks.Subtask{child}}
					anchor := tasks.Occurrence{Task: parent, Day: from, Status: tasks.Pending}
					item := tasks.SubtaskTimelineItem{Occurrence: anchor, Subtask: child, Start: from, End: from}
					state := tasks.DefaultState()
					state.Tasks = []tasks.Task{parent}
					v := &imguiView{a: &app{state: state}}
					parentRow := imguiTimelineTaskRow{task: parent, anchor: anchor,
						children: map[string][]tasks.SubtaskTimelineItem{child.ID: {item}}}
					const dayWidth, textWidth = float32(256), float32(600)
					var row, block imguiBoardRect
					var lineHeight float32
					for frame := 0; frame < 2; frame++ {
						h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
							labelWidth := timelineChildLabelWidth(item, from, from, dayWidth, textWidth)
							row = imguiBoardRect{80, 60, dayWidth, timelineChildBandHeight(title, labelWidth)}
							block, _ = timelineNestedChildRect(row, parentRow, item, from, from, dayWidth)
							lineHeight = ui.TextSize("M", epFontSize).Y
							v.drawTimelineChildContent(row, parentRow, child, from, from, dayWidth, row.x+30, textWidth)
						})
					}
					// Inspect the real circle's solid fill at its centerline, relative
					// to the empty marker lane. The independent line-box contract is
					// a title beginning 3px below its date block; additional wrapped
					// lines must not drag the circle toward the paragraph's center.
					minY, maxY := float32(math.Inf(1)), float32(math.Inf(-1))
					for y := block.y + .125; y < block.y+28; y += .25 {
						marker := h.SolidPaintsAt(ui.Vec{X: block.x + 9.125, Y: y})
						lane := h.SolidPaintsAt(ui.Vec{X: block.x + 17.125, Y: y})
						if len(marker) > len(lane) {
							minY, maxY = min(minY, y), max(maxY, y)
						}
					}
					if math.IsInf(float64(minY), 1) {
						t.Fatal("child status circle was not drawn")
					}
					center, want := (minY+maxY)/2, block.y+3+lineHeight/2
					if math.Abs(float64(center-want)) > .6 {
						t.Fatalf("circle center y=%g, first text-line center y=%g (circle fill %g..%g)", center, want, minY, maxY)
					}
					actualMin, actualMax, ok := h.GlyphBounds(block.start(), block.end())
					if !ok {
						t.Fatal("readable child title did not submit any glyphs")
					}
					// The alignment fix must not shift, recenter, or rewrap the text
					// itself. Compare actual glyph geometry with a separately drawn
					// title using the existing 22/3/6px label insets and date width.
					label := imguiBoardRect{block.x + 22, block.y + 3, dayWidth - 28, block.h - 6}
					h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
						ui.WrappedTextAt(label.start(), label.end(), title, ui.Ink, epFontSize)
					})
					wantMin, wantMax, ok := h.GlyphBounds(block.start(), block.end())
					if !ok || actualMin != wantMin || actualMax != wantMax {
						t.Fatalf("child text geometry changed: got %v..%v, want %v..%v", actualMin, actualMax, wantMin, wantMax)
					}
				})
			}
		}
	}
}
