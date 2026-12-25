//go:build cgo && imguitest

package winui

import (
	"math"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineBarUsesAvailableWidthForTitles(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}})
	defer h.Close()
	vertices := func(draw func()) int {
		for frame := 0; frame < 2; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
		}
		return h.VertexCount()
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		for _, tc := range []struct{ title, label string }{
			{"Task name", "Task name"},
			{"Task", "Task"},
			{"完整任务名称", "完整任务名称"},
			{"Keep ##literal", "Keep ##literal"},
			{"Task\nname", "Task name"},
			{" \tTask\r\n name ", "Task name"},
			{"  Go\n  ", "Go"},
			{"A", "A"},
			{"Go", "Go"},
			{"Run", "Run"},
			{"中文", "中文"},
		} {
			for _, done := range []bool{false, true} {
				bar := imguiBoardRect{40, 80, 300, timelineRowHeight}
				v := &imguiView{a: &app{state: tasks.DefaultState()}}
				item := tasks.TimelineItem{Start: "2026-12-10", End: "2026-12-10"}
				item.Task = tasks.Task{ID: "title", Title: tc.title, Start: item.Start, Deadline: item.End}
				fill := v.a.state.Color(item.Task.ColorID).RGB
				if done {
					item.Status = tasks.Done
					fill = blendTimeline(fill, ui.ResolvePaint(ui.Panel), .25)
				}
				drawBar := func() { bar.box(fill, imguiColorEdge(fill, ui.Panel), 4) }
				blank := vertices(drawBar)
				want := vertices(func() {
					drawBar()
					label := bar.inset(8, 4)
					ink := timelineTitleInk(fill, ui.ResolvePaint(ui.Ink))
					// Draw the expected literal directly; passing it through
					// drawTimelineTitle would truncate it a second time.
					if done {
						ui.StruckTextAt(label.start(), label.end(), tc.label, ink, epSmallFontSize)
					} else {
						label.text(tc.label, ink, epSmallFontSize, 0)
					}
				})
				got := vertices(func() { v.drawTimelineItem(bar, item, item.Start, item.End, bar.w) })
				if want <= blank || got != want {
					t.Errorf("scale %g %q done %t: title vertices %d, literal %q vertices %d, blank %d", scale, tc.title, done, got, tc.label, want, blank)
				}
			}
		}
	}
}

func TestTimelineBarOmitsEmptyAndNULTitles(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	bar := imguiBoardRect{40, 80, 300, timelineRowHeight}
	for _, title := range []string{"", " \t\r\n", "Task\x00name"} {
		vertices := func(label string) int {
			item := tasks.TimelineItem{Start: "2026-12-10", End: "2026-12-10"}
			item.Task = tasks.Task{ID: "invalid-title", Title: label, Start: item.Start, Deadline: item.End}
			v := &imguiView{a: &app{state: tasks.DefaultState()}}
			for frame := 0; frame < 2; frame++ {
				h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
					v.drawTimelineItem(bar, item, item.Start, item.End, bar.w)
				})
			}
			return h.VertexCount()
		}
		if blank, got := vertices(""), vertices(title); got != blank {
			t.Errorf("%q must emit no title geometry: got %d, blank %d", title, got, blank)
		}
	}
}

func TestTimelineTitlesFitFullTextThenEllipsis(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
			for _, title := range []string{"Task name", "完整任务名称", "A", "Go", "中"} {
				size := ui.TextSize(title, epSmallFontSize)
				if got, ok := timelineTitleLabel(title, size.X, size.Y); !ok || got != title {
					t.Errorf("scale %g: exact fit %q = %q, %t", scale, title, got, ok)
				}
				if got, ok := timelineTitleLabel(title, size.X, size.Y-1); ok || got != "" {
					t.Errorf("scale %g: too-short title was rendered: %q", scale, got)
				}
			}
			for _, tc := range []struct{ full, prefix, next string }{
				{"Task name", "Task", "Task "},
				{"完整任务名称", "完整任", "完整任务"},
			} {
				width := ui.TextSize(tc.prefix+"…", epSmallFontSize).X
				got, ok := timelineTitleLabel(tc.full, width, timelineRowHeight)
				if !ok || got != tc.prefix+"…" || ui.TextSize(got, epSmallFontSize).X > width {
					t.Errorf("scale %g: constrained title = %q, %t; want %q", scale, got, ok, tc.prefix+"…")
				}
			}
			if got, ok := timelineTitleLabel("Task", 0, timelineRowHeight); ok || got != "" {
				t.Errorf("zero width rendered %q", got)
			}
		})
	}
}

func TestTimelineBarsDrawWithRoundedCorners(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	vertices := func(draw func()) int {
		for frame := 0; frame < 2; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
		}
		return h.VertexCount()
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		for _, width := range []float32{3, 30, 76} {
			bar := imguiBoardRect{40, 80, width, timelineRowHeight}
			v := &imguiView{a: &app{state: tasks.DefaultState()}}
			item := tasks.TimelineItem{Start: "2026-12-10", End: "2026-12-10"}
			item.Task = tasks.Task{ID: "rounded", Start: item.Start, Deadline: item.End}
			fill := v.a.state.Color(item.Task.ColorID).RGB
			want := vertices(func() { bar.box(fill, imguiColorEdge(fill, ui.Panel), 4) })
			square := vertices(func() { bar.box(fill, imguiColorEdge(fill, ui.Panel), 0) })
			if want == square {
				t.Fatalf("scale %g width %g: rounded reference must differ from square geometry", scale, width)
			}
			got := vertices(func() { v.drawTimelineItem(bar, item, item.Start, item.End, width) })
			if got != want {
				t.Errorf("scale %g width %g: bar submits %d vertices, want four-rounded-corner reference %d (square %d)", scale, width, got, want, square)
			}
		}
	}
}

func TestTimelineBarsFillTheirDateCells(t *testing.T) {
	const from, to = tasks.Day("2026-12-10"), tasks.Day("2026-12-20")
	for _, dayWidth := range []float32{.025, 1.2, 3, 30, 76} {
		row := imguiBoardRect{40, 80, 11 * dayWidth, timelineRowHeight}
		for _, tc := range []struct {
			name         string
			start, end   tasks.Day
			offset, days int
			repeat       bool
		}{
			{"single day", "2026-12-12", "2026-12-12", 2, 1, false},
			{"interval", "2026-12-12", "2026-12-16", 2, 5, false},
			{"clipped start", "2026-12-01", "2026-12-12", 0, 3, false},
			{"clipped end", "2026-12-18", "2026-12-31", 8, 3, false},
			{"clipped both", "2026-12-01", "2026-12-31", 0, 11, false},
			{"repeat occurrence", "2026-12-12", "2026-12-12", 2, 1, true},
		} {
			item := tasks.TimelineItem{Start: tc.start, End: tc.end}
			if tc.repeat {
				item.Task.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
			}
			bar, ok := timelineBarRect(row, item, from, to, dayWidth)
			want := imguiBoardRect{row.x + float32(tc.offset)*dayWidth, row.y, float32(tc.days) * dayWidth, row.h}
			if !ok || math.Abs(float64(bar.x-want.x)) > .001 || math.Abs(float64(bar.w-want.w)) > .001 || bar.y != want.y || bar.h != want.h {
				t.Errorf("%s at %gpx/day: bar %+v visible %t, want full cell %+v", tc.name, dayWidth, bar, ok, want)
			}
		}
	}
}
