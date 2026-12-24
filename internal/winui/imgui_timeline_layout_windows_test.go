//go:build cgo && imguitest

package winui

import (
	"fmt"
	"math"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineResponsiveRegionsStayInsideTheirAllocation(t *testing.T) {
	for _, width := range []float32{180, 300, 440, 619, 620, 759, 859, 860, 1084, 1824, 2464} {
		for _, height := range []float32{32, 80, 160, 240, 350, 545, 865} {
			r := imguiBoardRect{48, 130, width, height}
			l := layoutTimeline(r)
			for name, rect := range map[string]imguiBoardRect{"title": l.title, "range": l.rangeRow, "scale": l.scaleRow, "axis": l.axis, "names": l.names, "body": l.body, "actions": l.actions} {
				if rect.w < 0 || rect.h < 0 {
					t.Fatalf("%gx%g negative %s: %+v", width, height, name, rect)
				}
				if rect.h == 0 || rect.w == 0 {
					continue
				}
				if rect.x < r.x || rect.y < r.y || rect.x+rect.w > r.x+r.w+.01 || rect.y+rect.h > r.y+r.h+.01 {
					t.Fatalf("%gx%g %s escaped allocation: %+v in %+v", width, height, name, rect, r)
				}
				if name != "actions" && rect.y+rect.h > l.actions.y+.01 {
					t.Fatalf("%gx%g %s overlaps actions", width, height, name)
				}
			}
			if l.body.h > 0 && (l.body.y != l.names.y || l.body.h != l.names.h || l.axis.x != l.body.x || l.axis.w != l.body.w) {
				t.Fatalf("pane allocation mismatch: %+v", l)
			}
		}
	}
	if narrow, wide := layoutTimeline(imguiBoardRect{w: 834, h: 545}), layoutTimeline(imguiBoardRect{w: 1824, h: 865}); wide.names.w <= narrow.names.w {
		t.Fatal("maximized view should give task names more width")
	}
}

func TestTimelinePointGeometryAndFractionalRangeEnd(t *testing.T) {
	row := imguiBoardRect{10, 20, 100, 38}
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	for _, dayWidth := range []float32{.025, 1.2, 3, 12, 30, 76, 100.0 / 31} {
		item := tasks.TimelineItem{Start: to, End: to}
		bar, ok := timelineBarRect(row, item, from, to, dayWidth)
		if !ok || bar.w < 8 || math.IsNaN(float64(bar.x)) {
			t.Fatalf("point at last date width %g: %+v %t", dayWidth, bar, ok)
		}
		item.Start = "2026-11-30"
		bar, ok = timelineBarRect(row, item, from, from, dayWidth)
		if !ok || bar.w <= 0 {
			t.Fatalf("clipped interval at width %g: %+v %t", dayWidth, bar, ok)
		}
	}
}

func TestTimelineCompressedIntervalsHaveAMoveTarget(t *testing.T) {
	task := tasks.Task{Start: "2026-12-10", Deadline: "2026-12-11"}
	if mode := timelineDragMode(task, 103, 100, 6, "2026-12-01", "2026-12-31"); mode != timelineMove {
		t.Fatalf("compressed bar center mode %v, want move", mode)
	}
}

func TestTimelineShortRangeAtYearZoomUsesAvailableTimelineWidth(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	s := tasks.DefaultState()
	task := tasks.Task{ID: "week-task", Title: "Whole week", Start: from, Deadline: to, Status: tasks.Pending}
	s.Tasks = append(s.Tasks, task)
	v := &imguiView{a: &app{today: "2026-12-23", state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek, timelineZoom: timelineYear}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { v.drawBoardTimeline(viewport) })
	}
	layout := layoutTimeline(viewport)
	chartWidth := float32(timelineDayCount(from, to)) * v.timelineRenderedDayWidth
	if chartWidth < layout.body.w-1 {
		t.Fatalf("short range collapsed at year zoom: chart %.2fpx, available %.2fpx, day width %.2fpx", chartWidth, layout.body.w, v.timelineRenderedDayWidth)
	}
	if v.timelineStart != from || v.timelineEnd != to || v.timelineZoom != timelineYear || v.timelineFit {
		t.Fatalf("layout changed user range, zoom, or fit preference: %s..%s zoom=%d fit=%t", v.timelineStart, v.timelineEnd, v.timelineZoom, v.timelineFit)
	}
	bar, ok := timelineBarRect(imguiBoardRect{layout.body.x, layout.body.y + timelineRowHeight, chartWidth, timelineRowHeight}, tasks.TimelineItem{Occurrence: tasks.Occurrence{Task: task}, Start: task.Start, End: task.Deadline}, from, to, v.timelineRenderedDayWidth)
	if !ok || bar.w < layout.body.w-2 {
		t.Fatalf("whole-week task bar did not use the expanded plot width: bar=%+v ok=%t body=%+v", bar, ok, layout.body)
	}
	// A point inside the far-right part of the visible plot must still hit the
	// real task row, not the blank remainder that caused the screenshot defect.
	mouse := ui.Vec{X: layout.body.x + layout.body.w*.75, Y: layout.body.y + timelineRowHeight*1.5}
	for frame := 0; frame < 2; frame++ {
		h.Frame(mouse, false, func() { v.drawBoardTimeline(viewport) })
	}
	h.Frame(mouse, true, func() { v.drawBoardTimeline(viewport) })
	if v.selected.TaskID != task.ID {
		t.Fatalf("far-right task bar did not receive a selection hit: selected=%+v", v.selected)
	}
	if v.timelineStart != from || v.timelineEnd != to || v.a.state.Tasks[0].Start != from || v.a.state.Tasks[0].Deadline != to || v.a.state.Tasks[0].Status != tasks.Pending {
		t.Fatal("timeline hit changed the range or the stored task schedule/status")
	}
}

func TestTimelineShortRangeDoesNotReserveSubpixelScrollbarAt125DPI(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 1100}, Scale: 1.25})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	s := tasks.DefaultState()
	for i := 0; i < 18; i++ {
		s.Tasks = append(s.Tasks, tasks.Task{ID: fmt.Sprintf("week-task-%02d", i), Title: "Whole week", Start: from, Deadline: to, Status: tasks.Pending})
	}
	v := &imguiView{a: &app{today: "2026-12-23", state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek, timelineZoom: timelineYear}
	// At 125% UI scale these heights quantize to the same physical row count:
	// 722 logical content pixels and a 721.6 logical body height both become 902.
	viewport := imguiBoardRect{48, 100, 1084, 919.6}
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { v.drawBoardTimeline(viewport) })
	}
	layout := layoutTimeline(viewport)
	chartWidth := float32(timelineDayCount(from, to)) * v.timelineRenderedDayWidth
	if chartWidth < layout.body.w-1 {
		t.Fatalf("subpixel-only height difference reserved a nonexistent scrollbar: chart %.2fpx, available %.2fpx, body height %.2fpx", chartWidth, layout.body.w, layout.body.h)
	}
	if timelineHasVerticalOverflow(722, 721.6) || !timelineHasVerticalOverflow(722, 720.8) {
		t.Fatal("vertical overflow must follow ImGui's 125% pixel-quantized heights")
	}

	// A real one-pixel overflow still reserves the actual scrollbar and leaves
	// the short range aligned to the remaining visible date area.
	viewport.h = 918.8 // body height = 720.8 logical pixels
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { v.drawBoardTimeline(viewport) })
	}
	layout = layoutTimeline(viewport)
	chartWidth = float32(timelineDayCount(from, to)) * v.timelineRenderedDayWidth
	wantWidth := layout.body.w - ui.ScrollbarSize()
	if math.Abs(float64(chartWidth-wantWidth)) > 1 {
		t.Fatalf("real vertical overflow did not reserve the visible scrollbar: chart %.2fpx, want %.2fpx", chartWidth, wantWidth)
	}
}

func TestTimelineYearScaleClickSlopDoesNotReschedule(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	v := &imguiView{timelineDrag: &imguiTimelineDrag{kind: timelineMove, pressX: 100, pressY: 100, dayWidth: 1, barX: 90, barY: 90, barW: 40, barH: 38, originalStart: "2026-12-10", previewStart: "2026-12-10"}}
	h.Frame(ui.Vec{X: 101, Y: 100}, true, func() { v.updateTimelineDrag() })
	if v.timelineDrag.moved || v.timelineDrag.previewStart != "2026-12-10" {
		t.Fatalf("one-pixel click movement rescheduled task: %+v", v.timelineDrag)
	}
}

func TestTimelineResponsiveFramesKeepRangeAndTaskData(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	s := tasks.DefaultState()
	for i := 0; i < 30; i++ {
		s.Tasks = append(s.Tasks, tasks.Task{ID: fmt.Sprintf("task-%02d", i), Title: "A long task title to exercise responsive clipping", Start: "2026-12-10", Deadline: "2027-01-15", Status: tasks.Pending})
	}
	s.Tasks = append(s.Tasks, tasks.Task{ID: "repeat", Title: "Daily", Start: "2026-01-01", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}})
	v := &imguiView{a: &app{today: "2026-12-23", state: s}, mode: imguiTimeline, timelineStart: "2026-01-01", timelineEnd: "2026-12-31", timelinePeriod: timelineCustom, timelineZoom: timelineYear, timelineFit: true}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, size := range []ui.Vec{{X: 930, Y: 565}, {X: 1920, Y: 1080}, {X: 600, Y: 450}, {X: 930, Y: 376}, {X: 1180, Y: 760}} {
			h.Configure(ui.HeadlessConfig{LogicalSize: size, Scale: scale})
			for frame := 0; frame < 2; frame++ {
				h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { v.drawBoardTimeline(imguiBoardRect{48, 100, size.X - 96, size.Y - 150}) })
			}
			if v.timelineStart != "2026-01-01" || v.timelineEnd != "2026-12-31" {
				t.Fatalf("resize changed range at scale %g, size %+v", scale, size)
			}
			if v.timelineRenderedDayWidth <= 0 {
				t.Fatal("timeline did not calculate a positive day width")
			}
		}
	}
	for i := 0; i < 30; i++ {
		if v.a.state.Tasks[i].Start != "2026-12-10" || v.a.state.Tasks[i].Deadline != "2027-01-15" {
			t.Fatal("passive timeline frames changed task dates")
		}
	}
}

func TestTimelineTicksAvoidDenseDailyLabels(t *testing.T) {
	for _, width := range []float32{.03, 1, 3, 12, 30, 76} {
		major, minor := timelineTicks("2026-01-01", 365, width, timelineYear)
		if len(major) == 0 || len(minor) == 0 || len(minor) > 12 {
			t.Fatalf("year ticks at %g: %d/%d", width, len(major), len(minor))
		}
		for _, tick := range append(major, minor...) {
			if tick.span <= 0 || tick.offset < 0 || tick.offset+tick.span > 365 {
				t.Fatalf("bad tick: %+v", tick)
			}
		}
	}
}
