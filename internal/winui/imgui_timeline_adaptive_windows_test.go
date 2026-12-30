//go:build cgo && imguitest

package winui

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func adaptiveTimelineCell(t *testing.T, board *imguiBoardTimeline, id string) timelineCell {
	t.Helper()
	for index, line := range board.lines {
		if !line.isCategory && line.taskID == id {
			return board.cells[index]
		}
	}
	t.Fatalf("missing task cell %q", id)
	return timelineCell{}
}

func adaptiveTimelineState(t *testing.T, v *imguiView) string {
	t.Helper()
	data, err := json.Marshal(v.a.state.Tasks)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTimelineAdaptiveSharedWidthHasBoundsAndUsesVisibleDateSpans(t *testing.T) {
	if got := timelineAdaptiveWidthForSpan(200, 28, 1); got != 228 {
		t.Fatalf("one-day measured width = %g, want 228", got)
	}
	if got := timelineAdaptiveWidthForSpan(200, 28, 4); got != 57 {
		t.Fatalf("four-day measured width = %g, want 57", got)
	}
	if got := timelineAdaptiveWidthForSpan(10000, 28, 1); got != timelineAdaptiveMaxDayWidth {
		t.Fatalf("unbounded automatic day width %g", got)
	}
	if got := timelineAdaptiveWidthForSpan(1, 28, 365); got != timelineAdaptiveMinDayWidth {
		t.Fatalf("unreadable minimum day width %g", got)
	}
	if got := timelineAdaptiveWidthForSpan(200, 28, 0); got != 0 {
		t.Fatalf("invisible block affected width: %g", got)
	}
	if span := timelineVisibleSpan("2026-11-01", "2027-01-15", "2026-12-31", "2027-01-01"); span != 2 {
		t.Fatalf("cross-month clipped span = %d, want 2", span)
	}
	if span := timelineVisibleSpan("2026-11-01", "2026-11-30", "2026-12-01", "2027-01-01"); span != 0 {
		t.Fatalf("offscreen span = %d, want 0", span)
	}
}

func TestTimelineAdaptiveMeasuresFontWrappingAndExplicitNewlines(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		for _, title := range []string{
			"Short title", "A substantially longer English title with enough words to wrap clearly",
			"中英文混合任务标题，保持完整清晰的展示 mixed language task title",
			"first explicit line\nsecond explicit line\nthird explicit line",
		} {
			width := timelineAdaptivePreferredTextWidth(title)
			full := ui.TextSize(title, epFontSize)
			if width <= 0 || width > 420 || width > full.X+1 {
				t.Fatalf("invalid measured width %g for %q (actual font width %g)", width, title, full.X)
			}
			// When the bounded width can show the requested line count, its
			// measured text must fit; UTF-8 byte length is irrelevant here.
			target := max(float32(2*epFontSize), full.Y)
			if width < 420 && ui.WrappedTextHeight(title, width, epFontSize) > target+.01 {
				t.Fatalf("recommended width %g does not fit measured text %q", width, title)
			}
		}
		multiline := "first\nsecond\nthird\nfourth"
		if height := timelineAdaptiveTextHeight(multiline, 400); height < 4*epFontSize {
			t.Fatalf("explicit newlines collapsed: %g", height)
		}
		childTitle := strings.Repeat("Long child label needs several readable wrapped lines ", 5)
		mixedWidths := []float32{timelineChildMinLabelWidth - 2, 72}
		if height := timelineAdaptiveChildBandHeight(childTitle, mixedWidths); height < timelineAdaptiveTextHeight(childTitle, 72)+18 {
			t.Fatalf("narrow occurrence suppressed the readable occurrence's measured height: %g", height)
		}
		if height := timelineAdaptiveChildBandHeight(childTitle, []float32{timelineChildMinLabelWidth - 2}); height != timelineChildCompactHeight {
			t.Fatalf("only-unreadable occurrences reserved title height: %g", height)
		}
		if height := timelineAdaptiveTextHeight(strings.Repeat("line\n", 200), 400); height != timelineAdaptiveMaxLines*epFontSize {
			t.Fatalf("pathological title height is unbounded: %g", height)
		}
	})
}

func TestTimelineAdaptiveHeadlessToggleRestoresLegacyGeometryWithoutScheduleChanges(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2027-01-31")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "adaptive-parent", Start: from, Deadline: from, Status: tasks.Pending,
		Title: "Very long 主任务标题 with readable English and 中文内容\nSecond explicit line of the parent task title",
		Subtasks: []tasks.Subtask{{ID: "child", Start: from, Deadline: from,
			Title: "子任务第一行 with English content\nSecond line of the single-day child\nThird line remains visible"}}}}
	v := &imguiView{a: &app{state: s, today: from}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineCustom, timelineAxisScale: timelineScaleDay}
	defer v.cancelClick()
	r := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(r) }
	settle := func() {
		for frame := 0; frame < 4; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
		}
	}
	before := adaptiveTimelineState(t, v)
	settle()
	board := v.boardTimeline(from, to)
	legacyWidth := v.timelineRenderedDayWidth
	legacyCell := adaptiveTimelineCell(t, board, "adaptive-parent")
	if legacyCell.parentHeight() != timelineRowHeight || board.cellAdaptive {
		t.Fatal("disabled setting did not use legacy geometry")
	}
	v.a.state.Settings.TimelineAdaptive = true // Do not invalidate the board: exercise the geometry cache.
	settle()
	if v.boardTimeline(from, to) != board {
		t.Fatal("toggle test unexpectedly replaced the board cache")
	}
	adaptiveCell := adaptiveTimelineCell(t, board, "adaptive-parent")
	if !board.cellAdaptive || v.timelineRenderedDayWidth <= legacyWidth || v.timelineRenderedDayWidth > timelineAdaptiveMaxDayWidth {
		t.Fatalf("adaptive width not measured/bounded: old=%g new=%g", legacyWidth, v.timelineRenderedDayWidth)
	}
	if adaptiveCell.parentHeight() <= timelineRowHeight || len(adaptiveCell.children) != 1 || adaptiveCell.children[0].height <= timelineChildCompactHeight {
		t.Fatalf("main/child multiline text did not receive measured height: %+v", adaptiveCell)
	}
	if adaptiveCell.children[0].offset != adaptiveCell.parentHeight() {
		t.Fatal("child band overlaps the expanded parent header")
	}
	// The entire newly enlarged header is an input target, not only the old 38px.
	l := layoutTimeline(r)
	mouse := ui.Vec{X: l.body.x + v.timelineRenderedDayWidth/2,
		Y: l.body.y + adaptiveCell.top + adaptiveCell.parentHeight() - 6}
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	if v.selected.TaskID != "adaptive-parent" || v.timelineDrag == nil || v.timelineDrag.barH != adaptiveCell.parentHeight() {
		t.Fatal("expanded parent header has a stale hit/drag rectangle")
	}
	v.timelineDrag = nil
	v.cancelClick()
	h.Frame(mouse, false, draw)
	v.a.state.Settings.TimelineAdaptive = false
	settle()
	restored := adaptiveTimelineCell(t, board, "adaptive-parent")
	if board.cellAdaptive || restored.height != legacyCell.height || restored.parentHeight() != legacyCell.parentHeight() || v.timelineRenderedDayWidth != legacyWidth {
		t.Fatalf("OFF failed to restore legacy geometry: before=%+v after=%+v widths=%g/%g", legacyCell, restored, legacyWidth, v.timelineRenderedDayWidth)
	}
	if before != adaptiveTimelineState(t, v) || v.revision != 0 || v.timelineStart != from || v.timelineEnd != to {
		t.Fatal("adaptive rendering or selection changed stored schedules or selected dates")
	}
}

func TestTimelineAdaptiveSingleDayFillsPaneAndRendersMultilineTitles(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const day = tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Settings.TimelineAdaptive = true
	s.Tasks = []tasks.Task{{ID: "one-day", Title: "Parent first line\nParent second line\nParent third line", Start: day, Deadline: day,
		Subtasks: []tasks.Subtask{{ID: "single-child", Title: "Child first line\nChild second line\nChild third line\nChild fourth line", Start: day, Deadline: day}}}}
	v := &imguiView{a: &app{state: s, today: day}, mode: imguiTimeline,
		timelineStart: day, timelineEnd: day, timelinePeriod: timelineCustom, timelineAxisScale: timelineScaleDay}
	defer v.cancelClick()
	r := imguiBoardRect{48, 100, 1084, 608}
	before := adaptiveTimelineState(t, v)
	for frame := 0; frame < 4; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { v.drawBoardTimeline(r) })
	}
	l := layoutTimeline(r)
	if v.timelineRenderedDayWidth < l.body.w-ui.ScrollbarSize()-1 {
		t.Fatal("automatic width cap stopped a one-day range from filling its pane")
	}
	cell := adaptiveTimelineCell(t, v.boardTimeline(day, day), "one-day")
	if cell.parentHeight() < 3*epFontSize+8 || cell.children[0].height < 4*epFontSize+18 {
		t.Fatalf("single-day explicit line breaks were truncated by geometry: %+v", cell)
	}
	// A real draw-list regression: the old title path flattens/truncates text,
	// while the adaptive path must actually submit the later lines' glyphs.
	const title = "First line\nSecond line with more readable words\nThird line with additional readable words"
	box := imguiBoardRect{20, 20, 220, 120}
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		drawTimelineTitle(box, title, 0xffffff, false)
	})
	legacyVertices := h.VertexCount()
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		drawTimelineAdaptiveTitle(box, title, 0xffffff, false, box.x, box.w)
	})
	if h.VertexCount() <= legacyVertices {
		t.Fatal("adaptive renderer did not draw the extra wrapped/explicit title lines")
	}
	if before != adaptiveTimelineState(t, v) || v.revision != 0 {
		t.Fatal("single-day layout changed saved schedules")
	}
}

func TestTimelineAdaptiveHeadlessZoomScrollScaleAndContentInvalidation(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}, Scale: scale})
			defer h.Close()
			const from, to = tasks.Day("2026-12-01"), tasks.Day("2027-01-31")
			s := tasks.DefaultState()
			s.Settings.TimelineAdaptive = true
			for index := 0; index < 12; index++ {
				s.Tasks = append(s.Tasks, tasks.Task{ID: fmt.Sprintf("adaptive-%02d", index), Start: from, Deadline: to,
					Title: "Main task title\nSecond explicit line for readable content",
					Subtasks: []tasks.Subtask{{ID: "child", Start: from, Deadline: from,
						Title: "A long single-day 子任务 title that should remain readable while zooming"}}})
			}
			v := &imguiView{a: &app{state: s, today: from}, mode: imguiTimeline,
				timelineStart: from, timelineEnd: to, timelinePeriod: timelineCustom, timelineAxisScale: timelineScaleDay}
			defer v.cancelClick()
			r := imguiBoardRect{48, 100, 1084, 608}
			draw := func() { v.drawBoardTimeline(r) }
			frame := func(mouse ui.Vec) { h.Frame(mouse, false, draw) }
			before := adaptiveTimelineState(t, v)
			for index := 0; index < 4; index++ {
				frame(ui.Vec{X: -100, Y: -100})
			}
			l := layoutTimeline(r)
			mouse := ui.Vec{X: l.body.x + 200, Y: l.body.y + 90}
			v.timelineScrollX, v.timelineScrollReset = 100, true
			for index := 0; index < 3; index++ {
				frame(mouse)
			}
			oldWidth, oldScroll := v.timelineRenderedDayWidth, v.timelineScrollX
			h.Ctrl(true)
			h.Wheel(0, 1)
			frame(mouse)
			h.Ctrl(false)
			if v.timelineRenderedDayWidth <= oldWidth || v.timelineDayWidth != v.timelineRenderedDayWidth {
				t.Fatal("adaptive automatic width prevented explicit Ctrl-wheel zoom")
			}
			wantScroll := (oldScroll+200)/oldWidth*v.timelineRenderedDayWidth - 200
			if math.Abs(float64(v.timelineScrollX-wantScroll)) > 1 {
				t.Fatalf("zoom lost pointer's date coordinate: got=%g want=%g", v.timelineScrollX, wantScroll)
			}
			// Zooming back out must also work below the automatic recommendation.
			h.Ctrl(true)
			h.Wheel(0, -4)
			frame(mouse)
			h.Ctrl(false)
			if v.timelineRenderedDayWidth >= oldWidth {
				t.Fatal("automatic recommendation acts as an unwanted zoom-out floor")
			}
			oldX := v.timelineScrollX
			h.Wheel(-1, 0)
			frame(mouse)
			if v.timelineScrollX <= oldX {
				t.Fatal("adaptive timeline cannot scroll horizontally")
			}
			oldY := v.timelineScrollY
			h.Wheel(0, -1)
			frame(mouse)
			if v.timelineScrollY <= oldY {
				t.Fatal("adaptive measured rows cannot scroll vertically")
			}
			board := v.boardTimeline(from, to)
			previousCache := board.adaptiveLayout
			h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}, Scale: scale + .25})
			frame(mouse)
			if board.adaptiveLayout == previousCache || board.adaptiveLayout.scale == previousCache.scale {
				t.Fatal("DPI/font-scale change reused stale adaptive geometry")
			}
			if before != adaptiveTimelineState(t, v) || v.revision != 0 || v.timelineStart != from || v.timelineEnd != to {
				t.Fatal("zoom, pan or scale changed task schedules/range")
			}
			// Real content edits already invalidate the board by revision. The
			// new board must not retain a previous title's height/width cache.
			v.a.state.Tasks[0].Title = strings.Repeat("new line\n", 7)
			v.revision++
			frame(mouse)
			updated := v.boardTimeline(from, to)
			if updated == board || updated.adaptiveLayout == previousCache || adaptiveTimelineCell(t, updated, "adaptive-00").parentHeight() <= timelineRowHeight {
				t.Fatal("content revision retained stale adaptive geometry")
			}
		})
	}
}

func TestTimelineAdaptiveManualCaptionWidthDoesNotExpandDatesOrJumpToOneLine(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Settings.TimelineAdaptive = true
	s.Tasks = []tasks.Task{{ID: "manual", Title: strings.Repeat("Long task title with 中英文内容 ", 25), Start: from, Deadline: from}}
	v := &imguiView{a: &app{state: s, today: from}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineMonth, timelineAxisScale: timelineScaleDay}
	defer v.cancelClick()
	r := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(r) }
	for frame := 0; frame < 4; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	board := v.boardTimeline(from, to)
	item := board.items[0]
	before := adaptiveTimelineState(t, v)
	width := v.timelineRenderedDayWidth
	v.timelineDisplayWidths = map[tasks.Ref]float32{item.Ref(): 360}
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	cell := adaptiveTimelineCell(t, board, "manual")
	l := layoutTimeline(r)
	bar, _ := timelineBarRect(imguiBoardRect{l.body.x, l.body.y + cell.top, width * 31, cell.height}, item, from, to, width)
	display := v.timelineDisplayRect(bar, item)
	if display.w != 360 || bar.w != width || v.timelineRenderedDayWidth != width {
		t.Fatalf("manual caption changed date geometry or grew to a huge one-line title: bar=%+v display=%+v", bar, display)
	}
	mouse := ui.Vec{X: display.x + display.w - 2, Y: display.y + cell.parentHeight()/2}
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	motion := ui.Vec{X: mouse.X + 20, Y: mouse.Y}
	h.Frame(motion, true, draw)
	h.Frame(motion, true, draw)
	if v.timelineDrag == nil || v.timelineDrag.kind != timelineResizeDisplay || !v.timelineDrag.moved {
		t.Fatal("adaptive caption reflow canceled its own manual width gesture")
	}
	h.Frame(motion, false, draw)
	if v.timelineDisplayWidths[item.Ref()] != 380 {
		t.Fatalf("adaptive resize jumped to a single-line title: %g", v.timelineDisplayWidths[item.Ref()])
	}
	if before != adaptiveTimelineState(t, v) || v.revision != 0 || v.timelineEnd != to {
		t.Fatal("manual caption resize changed task schedules or selected date range")
	}
	// Old session widths for a task later changed to repeating cannot paint over
	// the neighboring occurrence, even though the date scale remains unchanged.
	repeated := item
	repeated.Task.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
	if got := v.timelineDisplayRect(bar, repeated); got.w != bar.w {
		t.Fatalf("retained display width covers the next repeated occurrence: %+v", got)
	}
}
