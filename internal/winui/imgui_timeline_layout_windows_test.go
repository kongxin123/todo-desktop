//go:build cgo && imguitest

package winui

import (
	"encoding/json"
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
			for name, rect := range map[string]imguiBoardRect{"title": l.title, "range": l.rangeRow, "presets": l.presetRow, "axis": l.axis, "names": l.names, "body": l.body, "actions": l.actions} {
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
		if !ok || bar.w != dayWidth || bar.y != row.y || bar.h != row.h || math.IsNaN(float64(bar.x)) {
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

func TestTimelineLongRangeAllowsHorizontalBrowsing(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-01-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "daily", Title: "Daily", Start: from, Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineYear, timelineAxisScale: timelineScaleDay}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	if width := float32(365) * v.timelineRenderedDayWidth; width <= l.body.w {
		t.Fatalf("year range still compressed into one viewport: %g", width)
	}
}

func TestTimelineTodayButtonRevealsToday(t *testing.T) {
	for _, tc := range []struct {
		name              string
		period            timelineRangePeriod
		from, to, today   tasks.Day
		wantFrom, wantTo  tasks.Day
		todayOffset, rows int
		dayWidth, width   float32
	}{
		{name: "same year after zoom and pan", period: timelineYear,
			from: "2026-01-01", to: "2026-12-31", today: "2026-12-23", wantFrom: "2026-01-01", wantTo: "2026-12-31", todayOffset: 356, rows: 36},
		{name: "same month after zoom and pan", period: timelineMonth,
			from: "2026-12-01", to: "2026-12-31", today: "2026-12-23", wantFrom: "2026-12-01", wantTo: "2026-12-31", todayOffset: 22, dayWidth: 128},
		{name: "return to current month", period: timelineMonth,
			from: "2024-02-01", to: "2024-02-29", today: "2026-12-23", wantFrom: "2026-12-01", wantTo: "2026-12-31", todayOffset: 22},
		{name: "return to current quarter", period: timelineQuarter,
			from: "2025-04-01", to: "2025-06-30", today: "2026-12-23", wantFrom: "2026-10-01", wantTo: "2026-12-31", todayOffset: 83},
		{name: "zoomed week", period: timelineWeek,
			from: "2026-12-21", to: "2026-12-27", today: "2026-12-23", wantFrom: "2026-12-21", wantTo: "2026-12-27", todayOffset: 2, dayWidth: 512},
		{name: "fitted week", period: timelineWeek,
			from: "2024-02-26", to: "2024-03-03", today: "2026-12-23", wantFrom: "2026-12-21", wantTo: "2026-12-27", todayOffset: 2},
		{name: "year start clamps to left edge", period: timelineYear,
			from: "2025-01-01", to: "2025-12-31", today: "2026-01-01", wantFrom: "2026-01-01", wantTo: "2026-12-31"},
		{name: "year end clamps to right edge", period: timelineYear,
			from: "2025-01-01", to: "2025-12-31", today: "2026-12-31", wantFrom: "2026-01-01", wantTo: "2026-12-31", todayOffset: 364},
		{name: "custom retains range length", period: timelineCustom,
			from: "2024-02-27", to: "2024-03-01", today: "2026-12-23", wantFrom: "2026-12-23", wantTo: "2026-12-26"},
		{name: "custom at supported upper boundary", period: timelineCustom,
			from: "2026-12-10", to: "2026-12-20", today: "9999-12-31", wantFrom: "9999-12-21", wantTo: "9999-12-31", todayOffset: 10, dayWidth: 128},
		{name: "compact Today button", period: timelineYear,
			from: "2026-01-01", to: "2026-12-31", today: "2026-12-23", wantFrom: "2026-01-01", wantTo: "2026-12-31", todayOffset: 356, width: 364},
	} {
		for _, scale := range []float32{1, 1.25} {
			t.Run(fmt.Sprintf("%s/scale=%g", tc.name, scale), func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}, Scale: scale})
				defer h.Close()
				state := tasks.DefaultState()
				for i := 0; i < tc.rows; i++ {
					state.Tasks = append(state.Tasks, tasks.Task{ID: fmt.Sprintf("today-task-%02d", i), Title: "Task", Start: "2026-01-01", Status: tasks.Pending})
				}
				before, err := json.Marshal(state)
				if err != nil {
					t.Fatal(err)
				}
				dayWidth, width := tc.dayWidth, tc.width
				if dayWidth == 0 {
					dayWidth = 64
				}
				if width == 0 {
					width = 1084
				}
				v := &imguiView{a: &app{today: tc.today, state: state}, mode: imguiTimeline,
					timelineStart: tc.from, timelineEnd: tc.to, timelinePeriod: tc.period,
					timelineAxisScale: timelineScaleDay,
					timelineDayWidth: dayWidth, selected: tasks.Ref{TaskID: "selected", Day: tc.today}}
				r := imguiBoardRect{48, 100, width, 608}
				l := layoutTimeline(r)
				viewportWidth, guideY := l.body.w, l.body.y+10
				if tc.rows > 0 {
					viewportWidth -= ui.ScrollbarSize()
					guideY += timelineRowHeight // Sample a task row, below the category header.
				}
				draw := func() { v.drawBoardTimeline(r) }
				idle := ui.Vec{X: -100, Y: -100}
				for frame := 0; frame < 4; frame++ {
					h.Frame(idle, false, draw)
				}
				v.timelineScrollX, v.timelineScrollReset = 3840, true
				for frame := 0; frame < 3; frame++ {
					h.Frame(idle, false, draw)
				}
				todayWidth := float32(70)
				if width < 440 {
					todayWidth = 32
				}
				mouse := ui.Vec{X: l.rangeRow.x + l.rangeRow.w - 32 - 6 - todayWidth/2, Y: l.rangeRow.y + 12}
				clickToday := func() {
					for frame := 0; frame < 2; frame++ {
						h.Frame(mouse, false, draw)
					}
					h.Frame(mouse, true, draw)
					h.Frame(mouse, false, draw)
				}
				assertTodayVisible := func() {
					t.Helper()
					if v.timelineStart != tc.wantFrom || v.timelineEnd != tc.wantTo || v.timelinePeriod != tc.period || v.timelineDayWidth != dayWidth {
						t.Fatalf("Today selected %s..%s period=%d zoom=%g, want %s..%s period=%d zoom=%g", v.timelineStart, v.timelineEnd, v.timelinePeriod, v.timelineDayWidth, tc.wantFrom, tc.wantTo, tc.period, dayWidth)
					}
					for frame := 0; frame < 3; frame++ {
						h.Frame(idle, false, draw)
						// Day offsets are worked calendar examples, independent of the
						// production date-to-offset calculation used for navigation.
						x := (float32(tc.todayOffset)+.5)*v.timelineRenderedDayWidth - v.timelineScrollX
						if x < 0 || x+2 > viewportWidth {
							t.Fatalf("Today button left today outside the viewport: x=%g width=%g scroll=%g", x, viewportWidth, v.timelineScrollX)
						}
						paints := h.SolidPaintsAt(ui.Vec{X: l.body.x + x + 1, Y: guideY})
						found := false
						for _, paint := range paints {
							found = found || paint == ui.ResolvePaint(ui.Accent)
						}
						if !found {
							t.Fatalf("today guide was not painted in the visible date pane: x=%g paints=%#v", x, paints)
						}
					}
					if v.selected != (tasks.Ref{}) || v.timelineReveal != "" {
						t.Fatalf("Today retained selection or a pending navigation request: selected=%+v reveal=%s", v.selected, v.timelineReveal)
					}
				}
				clickToday()
				if v.revision != 1 {
					t.Fatalf("Today button was not activated: revision=%d", v.revision)
				}
				assertTodayVisible()
				if float32(timelineDayCount(v.timelineStart, v.timelineEnd))*v.timelineRenderedDayWidth > viewportWidth+1 {
					// Focus is one-shot: a later pan must not snap back, and pressing
					// Today again in the same period must re-apply the focus.
					body := ui.Vec{X: l.body.x + viewportWidth/2, Y: l.body.y + 20}
					for frame := 0; frame < 2; frame++ {
						h.Frame(body, false, draw)
					}
					previous, wheel := v.timelineScrollX, float32(-1)
					if previous > 0 {
						wheel = 1
					}
					h.Shift(true)
					h.Wheel(0, wheel)
					h.Frame(body, false, draw)
					h.Shift(false)
					panned := v.timelineScrollX
					if panned == previous {
						t.Fatal("could not pan away after focusing Today")
					}
					for frame := 0; frame < 3; frame++ {
						h.Frame(idle, false, draw)
						if v.timelineScrollX != panned {
							t.Fatalf("consumed Today request overrode later scrolling: got %g want %g", v.timelineScrollX, panned)
						}
					}
					clickToday()
					assertTodayVisible()
				}
				after, err := json.Marshal(v.a.state)
				if err != nil || string(after) != string(before) {
					t.Fatalf("Today navigation changed saved task data: %v", err)
				}
			})
		}
	}
}

func TestTimelineWheelAndShiftWheelScrollTimelineHorizontally(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-01-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineYear, timelineAxisScale: timelineScaleDay}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	mouse := ui.Vec{X: l.body.x + l.body.w/2, Y: l.body.y + timelineRowHeight/2}
	for _, tc := range []struct {
		name  string
		wheel ui.Vec
		shift bool
	}{
		{"horizontal wheel", ui.Vec{X: -1}, false},
		{"shift vertical wheel", ui.Vec{Y: -1}, true},
	} {
		v.timelineScrollX, v.timelineScrollY = 0, 0
		v.timelineScrollReset = true
		h.Frame(mouse, false, draw)
		h.Shift(tc.shift)
		h.Wheel(tc.wheel.X, tc.wheel.Y)
		h.Frame(mouse, false, draw)
		h.Shift(false)
		if v.timelineScrollX <= 0 {
			t.Errorf("%s did not move timeline horizontally: %g", tc.name, v.timelineScrollX)
		}
	}
}

func TestTimelineShortRangeAlwaysUsesAvailableTimelineWidth(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	s := tasks.DefaultState()
	task := tasks.Task{ID: "week-task", Title: "Whole week", Start: from, Deadline: to, Status: tasks.Pending}
	s.Tasks = append(s.Tasks, task)
	v := &imguiView{a: &app{today: "2026-12-23", state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { v.drawBoardTimeline(viewport) })
	}
	layout := layoutTimeline(viewport)
	chartWidth := float32(timelineDayCount(from, to)) * v.timelineRenderedDayWidth
	if chartWidth < layout.body.w-1 {
		t.Fatalf("short range did not fit the visible date pane: chart %.2fpx, available %.2fpx, day width %.2fpx", chartWidth, layout.body.w, v.timelineRenderedDayWidth)
	}
	if v.timelineStart != from || v.timelineEnd != to || v.timelinePeriod != timelineWeek {
		t.Fatalf("responsive rendering changed selected dates or range preset: %s..%s period=%d", v.timelineStart, v.timelineEnd, v.timelinePeriod)
	}
	bar, ok := timelineBarRect(imguiBoardRect{layout.body.x, layout.body.y + timelineRowHeight, chartWidth, timelineRowHeight}, tasks.TimelineItem{Occurrence: tasks.Occurrence{Task: task}, Start: task.Start, End: task.Deadline}, from, to, v.timelineRenderedDayWidth)
	if !ok || bar.w < layout.body.w-3 {
		t.Fatalf("whole-week task bar did not use the fitted plot width: bar=%+v ok=%t body=%+v", bar, ok, layout.body)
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
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek, timelineAxisScale: timelineScaleDay}
	// At 125% UI scale these heights quantize to the same physical row count:
	// 722 logical content pixels and a 721.6 logical body height both become 902.
	viewport := imguiBoardRect{48, 100, 1084, 881.6}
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
	viewport.h = 880.8 // body height = 720.8 logical pixels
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

func TestTimelineSmallDayWidthClickSlopDoesNotReschedule(t *testing.T) {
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
	v := &imguiView{a: &app{today: "2026-12-23", state: s}, mode: imguiTimeline, timelineStart: "2026-01-01", timelineEnd: "2026-12-31", timelinePeriod: timelineCustom, timelineAxisScale: timelineScaleDay}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, size := range []ui.Vec{{X: 930, Y: 565}, {X: 1920, Y: 1080}, {X: 600, Y: 450}, {X: 930, Y: 376}, {X: 1180, Y: 760}} {
			h.Configure(ui.HeadlessConfig{LogicalSize: size, Scale: scale})
			for frame := 0; frame < 2; frame++ {
				h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { v.drawBoardTimeline(imguiBoardRect{48, 100, size.X - 96, size.Y - 150}) })
			}
			if v.timelineStart != "2026-01-01" || v.timelineEnd != "2026-12-31" {
				t.Fatalf("resize changed range at scale %g, size %+v", scale, size)
			}
			layout := layoutTimeline(imguiBoardRect{48, 100, size.X - 96, size.Y - 150})
			if layout.body.w > 0 && layout.body.h > 0 {
				from, to := v.timelineRange()
				available := layout.body.w
				if timelineHasVerticalOverflow(v.boardTimeline(from, to).contentHeight, layout.body.h-ui.ScrollbarSize()) {
					available -= ui.ScrollbarSize()
				}
				want := max(float32(timelineDayCount(from, to)*32), available-.5)
				got := float32(timelineDayCount(from, to)) * v.timelineRenderedDayWidth
				if math.Abs(float64(got-want)) > 1 {
					t.Fatalf("horizontal content width at scale %g, size %+v = %.2fpx, want %.2fpx", scale, size, got, want)
				}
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

func TestTimelineTicksUseOnlyActualDayWidth(t *testing.T) {
	counts := make([]int, 0, 4)
	for _, width := range []float32{.03, .5, 1, 12, 76} {
		major, minor := timelineTicks("2026-01-01", 365, width)
		if len(major) == 0 || len(minor) == 0 || len(minor) > 365 {
			t.Fatalf("ticks at %.2fpx/day: %d/%d", width, len(major), len(minor))
		}
		for _, tick := range append(major, minor...) {
			if tick.span <= 0 || tick.offset < 0 || tick.offset+tick.span > 365 {
				t.Fatalf("bad tick: %+v", tick)
			}
		}
		counts = append(counts, len(minor))
	}
	for i := 1; i < len(counts); i++ {
		if counts[i] < counts[i-1] {
			t.Fatalf("tick density decreased as day width grew: %v", counts)
		}
	}
	if counts[0] > 2 || counts[len(counts)-1] < 300 {
		t.Fatalf("tick density did not follow geometry from sparse to daily: %v", counts)
	}
}

// Compressed month ticks must mark the year boundary: a range from November to
// February reads 11, 12, 2026, 02 instead of an ambiguous 01.
func TestTimelineCompressedTicksLabelTheNewYear(t *testing.T) {
	const from, to = tasks.Day("2025-11-15"), tasks.Day("2026-02-15")
	days := timelineDayCount(from, to)
	// 5px/day crosses the 30-day stride (7*5 < 42) while keeping monthly ticks
	// (monthWidth = 150 >= 30).
	major, minor := timelineTicks(from, days, 5)
	var labels []string
	for _, tick := range minor {
		labels = append(labels, tick.label)
	}
	want := []string{"11", "12", "2026", "02"}
	if len(labels) != len(want) {
		t.Fatalf("minor labels = %v, want %v (major=%+v)", labels, want, major)
	}
	for i := range want {
		if labels[i] != want[i] {
			t.Fatalf("minor labels = %v, want %v", labels, want)
		}
	}
	// The range's first tick keeps the month label, and the major axis still
	// names the year at its boundaries.
	if major[0].offset != 0 || major[0].label == "" {
		t.Fatalf("major ticks lost the range start: %+v", major)
	}
}

func TestTimelineNameMarkerIsVerticallyCenteredOnTaskTitle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		for _, status := range []tasks.Status{tasks.Pending, tasks.Active, tasks.Overdue, tasks.Done, tasks.Canceled, "mixed"} {
			for _, layout := range []struct {
				name                       string
				height, visibleTop, labelY float32
			}{
				{"normal", timelineRowHeight, 40, 40},
				{"sticky", 152, 90, 90},
				{"group-end", 152, 180, 154},
			} {
				t.Run(fmt.Sprintf("scale=%g/%s/%s", scale, status, layout.name), func(t *testing.T) {
					state := tasks.DefaultState()
					task := tasks.Task{ID: "parent", Title: "Task title", ColorID: "red"}
					occurrence := tasks.Occurrence{Task: task, Status: status}
					items := []tasks.TimelineItem{{Occurrence: occurrence}}
					if status == "mixed" {
						items[0].Status = tasks.Pending
						items = append(items, tasks.TimelineItem{Occurrence: tasks.Occurrence{Status: tasks.Done}})
					}
					board := &imguiBoardTimeline{
						rows:    []imguiTimelineTaskRow{{task: task, anchor: occurrence, items: items}},
						rowByID: map[string]int{task.ID: 0},
					}
					v := &imguiView{a: &app{state: state}}
					row := imguiBoardRect{40, 40, 240, layout.height}
					for frame := 0; frame < 2; frame++ {
						h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
							v.drawTimelineName(row, board, imguiTimelineLine{taskID: task.ID}, layout.visibleTop)
						})
					}
					// The circle adds an opaque background layer compared with the
					// adjacent empty marker lane, even when both use the same paint.
					// Inspect its vertical centerline; the title occupies y+2..22.
					minY, maxY := float32(math.Inf(1)), float32(math.Inf(-1))
					for y := layout.labelY + .125; y < layout.labelY+30; y += .25 {
						marker := h.SolidPaintsAt(ui.Vec{X: row.x + 17.125, Y: y})
						background := h.SolidPaintsAt(ui.Vec{X: row.x + 24.125, Y: y})
						if len(marker) > len(background) {
							minY, maxY = min(minY, y), max(maxY, y)
						}
					}
					if math.IsInf(float64(minY), 1) {
						t.Fatal("task marker was not drawn")
					}
					centerY, wantY := (minY+maxY)/2, layout.labelY+2+20/2
					if math.Abs(float64(centerY-wantY)) > .6 {
						t.Fatalf("marker center y=%g, want task title center y=%g (fill %g..%g)", centerY, wantY, minY, maxY)
					}
				})
			}
		}
	}
}

// Mixed-status rows draw a distinct half-filled marker instead of the pending
// ring that contradicts the "mixed" status label.
func TestTimelineMixedRowMarkerDiffersFromPending(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}})
	defer h.Close()
	const bg, edge = uint32(0xffffff), uint32(0x64748b)
	marker := func(mixed bool) (paints []uint32) {
		for frame := 0; frame < 2; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
				timelineBoardTaskMarker(40, 40, tasks.Pending, mixed, edge, bg)
			})
		}
		// Inside the left half of the 10px marker: the pending ring leaves it
		// empty while the mixed icon fills it.
		return h.SolidPaintsAt(ui.Vec{X: 44, Y: 45})
	}
	pending, mixed := marker(false), marker(true)
	if len(pending) == 0 || len(mixed) == 0 {
		t.Fatalf("markers drew nothing: pending=%#v mixed=%#v", pending, mixed)
	}
	last := func(paints []uint32) uint32 { return paints[len(paints)-1] }
	if last(pending) == last(mixed) {
		t.Fatalf("mixed marker looks identical to pending: pending=%#v mixed=%#v", pending, mixed)
	}
	// The mixed half-circle is filled with the resolved text ink, while the
	// pending ring leaves only the background inside.
	if got := last(mixed); got != ui.ResolvePaint(ui.TextColor) {
		t.Fatalf("mixed marker fill = %#x, want text ink %#x", got, ui.ResolvePaint(ui.TextColor))
	}
	if last(pending) == ui.ResolvePaint(ui.TextColor) {
		t.Fatalf("pending marker unexpectedly drew the mixed icon: %#v", pending)
	}
}
