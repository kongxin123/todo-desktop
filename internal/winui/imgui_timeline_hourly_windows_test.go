//go:build cgo && imguitest

package winui

import (
	"math"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineHourlyGeometryPlacesBlocksByTaskTime(t *testing.T) {
	day := tasks.Day("2026-12-10")
	item := func(clock, deadlineClock string, repeat bool) tasks.TimelineItem {
		task := tasks.Task{ID: "t", Title: "Task", Start: day, Clock: clock, Deadline: day, DeadlineClock: deadlineClock, Status: tasks.Pending}
		if repeat {
			task.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
			task.Deadline = ""
			task.DeadlineClock = ""
		}
		return tasks.TimelineItem{Occurrence: tasks.Occurrence{Task: task, Day: day}, Start: day, End: day}
	}
	for _, tc := range []struct {
		name               string
		item               tasks.TimelineItem
		startHour, endHour float64
	}{
		{"timed interval", item("09:00", "11:30", false), 9, 11.5},
		{"date-only whole day", item("", "", false), 0, 24},
		{"deadline without time runs to midnight", item("14:00", "", false), 14, 24},
		{"repeating occurrence uses its clock", item("08:15", "", true), 8.25, 9.25},
		{"repeating without clock fills day", item("", "", true), 0, 24},
		{"equal clocks keep minimum block", item("10:00", "10:00", false), 10, 10.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const dayWidth = float32(960)
			g := timelineGeometry{unit: timelineScaleDay, from: day, to: day, cells: 1, dayWidth: dayWidth, hourly: true}
			bar, ok := g.barRect(imguiBoardRect{40, 20, dayWidth, timelineRowHeight}, tc.item)
			if !ok {
				t.Fatal("hourly block is not visible")
			}
			wantX := 40 + float32(tc.startHour)/24*dayWidth
			wantW := float32(tc.endHour-tc.startHour) / 24 * dayWidth
			if math.Abs(float64(bar.x-wantX)) > .01 || math.Abs(float64(bar.w-wantW)) > .01 || bar.y != 20 || bar.h != timelineRowHeight {
				t.Fatalf("block = %+v, want x=%.2f w=%.2f", bar, wantX, wantW)
			}
		})
	}
}

func TestTimelineHourlyChildGeometryUsesEffectiveTimes(t *testing.T) {
	const day = tasks.Day("2026-12-10")
	const dayWidth = float32(960)
	parent := tasks.Task{ID: "parent", Title: "Parent", Start: day, Clock: "09:00", Deadline: day, DeadlineClock: "18:00",
		Subtasks: []tasks.Subtask{{ID: "explicit", Title: "Explicit", Start: day, Clock: "10:00", Deadline: day, DeadlineClock: "12:00"},
			{ID: "inherit", Title: "Inherit"}}}
	anchor := tasks.Occurrence{Task: parent, Day: day, Status: tasks.Pending}
	row := imguiTimelineTaskRow{task: parent, anchor: anchor, children: map[string][]tasks.SubtaskTimelineItem{}}
	for _, child := range parent.Subtasks {
		start, end, ok := anchor.SubtaskTimelineBounds(child)
		if !ok {
			t.Fatalf("fixture child %s has no bounds", child.ID)
		}
		row.children[child.ID] = []tasks.SubtaskTimelineItem{{Occurrence: anchor, Subtask: child, Start: start, End: end}}
	}
	g := timelineGeometry{unit: timelineScaleDay, from: day, to: day, cells: 1, dayWidth: dayWidth, hourly: true}
	for _, tc := range []struct {
		id         string
		start, end float64
	}{
		{"explicit", 10, 12},
		{"inherit", 9, 18},
	} {
		block, ok := g.childRect(imguiBoardRect{0, 0, dayWidth, timelineRowHeight}, row, row.children[tc.id][0])
		if !ok {
			t.Fatalf("child %s has no hourly block", tc.id)
		}
		wantX := float32(tc.start) / 24 * dayWidth
		wantW := float32(tc.end-tc.start) / 24 * dayWidth
		if math.Abs(float64(block.x-wantX)) > .01 || math.Abs(float64(block.w-wantW)) > .01 {
			t.Fatalf("child %s block = %+v, want x=%.2f w=%.2f", tc.id, block, wantX, wantW)
		}
	}
}

func TestTimelineDisplayStartTrimsLeadingEmptyDatesOnly(t *testing.T) {
	from, to := tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	board := &imguiBoardTimeline{
		from: from, to: to,
		items: []tasks.TimelineItem{{Start: "2026-12-10", End: "2026-12-20"}},
		rows: []imguiTimelineTaskRow{{children: map[string][]tasks.SubtaskTimelineItem{
			"c": {{Start: "2026-12-08", End: "2026-12-09"}},
		}}},
	}
	if got := timelineDisplayStart(board, from, to, timelineScaleDay, false); got != "2026-12-08" {
		t.Fatalf("display start = %s, want earliest parent/child start 2026-12-08", got)
	}
	// A task that started before the range is clipped to the range start, so
	// nothing is trimmed.
	board.items[0].Start = "2026-11-20"
	if got := timelineDisplayStart(board, from, to, timelineScaleDay, false); got != from {
		t.Fatalf("display start with clipped task = %s, want range start %s", got, from)
	}
	// Empty boards keep the full range; the hourly axis never trims.
	empty := &imguiBoardTimeline{from: from, to: to}
	if got := timelineDisplayStart(empty, from, to, timelineScaleDay, false); got != from {
		t.Fatalf("empty board display start = %s, want %s", got, from)
	}
	if got := timelineDisplayStart(board, from, to, timelineScaleDay, true); got != from {
		t.Fatalf("hourly display start = %s, want %s", got, from)
	}
}

func TestTimelineHourTicksCoverTheDayWithReadableSteps(t *testing.T) {
	for _, width := range []float32{240, 480, 960, 1920} {
		major, minor := timelineHourTicks("2026-12-10", width)
		if len(major) != 1 || major[0].label == "" || major[0].span != 1 {
			t.Fatalf("width %g major = %+v", width, major)
		}
		if len(minor) < 2 || minor[0].offset != 0 || minor[0].label != "00:00" {
			t.Fatalf("width %g minor = %+v", width, minor)
		}
		last := minor[len(minor)-1]
		if last.offset+last.span > 1 {
			t.Fatalf("width %g ticks exceed the day: %+v", width, last)
		}
		stepWidth := minor[1].offset * width
		if stepWidth < 35.9 {
			t.Fatalf("width %g label step %.1fpx is too narrow", width, stepWidth)
		}
	}
}

// A single-day range draws a 00:00–24:00 axis and positions the task block by
// its start and deadline times instead of filling the whole day column.
func TestTimelineSingleDayRangeUsesHourlyAxis(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const day = tasks.Day("2026-12-10")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "timed", Title: "Timed", Start: day, Clock: "09:00", Deadline: day, DeadlineClock: "11:00", Status: tasks.Pending}}
	v := &imguiView{a: &app{today: day, state: s}, mode: imguiTimeline,
		timelineStart: day, timelineEnd: day, timelinePeriod: timelineDay}
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	dayWidth := v.timelineRenderedDayWidth
	board := v.boardTimeline(day, day)
	cell := timelineSubtasksTestCell(t, board, "timed")
	item := board.items[0]
	g := timelineGeometry{unit: timelineScaleDay, from: day, to: day, cells: 1, dayWidth: dayWidth, hourly: true}
	bar, ok := g.barRect(imguiBoardRect{l.body.x, l.body.y + cell.top, dayWidth, cell.parentHeight()}, item)
	if !ok {
		t.Fatal("hourly block is not visible")
	}
	if math.Abs(float64(bar.x-(l.body.x+dayWidth*9.0/24))) > 1 || math.Abs(float64(bar.w-dayWidth*2.0/24)) > 1 {
		t.Fatalf("timed block = %+v, want x=%.1f w=%.1f", bar, l.body.x+dayWidth*9.0/24, dayWidth*2.0/24)
	}
	// A point inside 09:00–11:00 selects the task; a point at 02:00 does not.
	inside := ui.Vec{X: l.body.x + dayWidth*10.0/24, Y: l.body.y + cell.top + timelineRowHeight/2}
	h.Frame(inside, false, draw)
	h.Frame(inside, true, draw)
	if v.selected.TaskID != "timed" {
		t.Fatalf("09:00–11:00 block was not hit at 10:00: selected=%+v", v.selected)
	}
	// Release the press before probing another point so no drag is in flight.
	h.Frame(inside, false, draw)
	v.cancelClick()
	v.selected = tasks.Ref{}
	h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	outside := ui.Vec{X: l.body.x + dayWidth*2.0/24, Y: l.body.y + cell.top + timelineRowHeight/2}
	h.Frame(outside, false, draw)
	h.Frame(outside, true, draw)
	if v.selected.TaskID == "timed" {
		t.Fatal("empty early-morning area selected the timed task")
	}
	h.Frame(outside, false, draw)
	// The axis uses clock labels rather than day labels.
	if len(board.axisMinor) == 0 || board.axisMinor[0].label != "00:00" || !board.axisHourly {
		t.Fatalf("single-day axis is not hourly: hourly=%t minor=%+v", board.axisHourly, board.axisMinor)
	}
}

// Multi-day ranges trim leading empty dates: a task that starts mid-range is
// drawn in the first column, while the selected range stays unchanged.
func TestTimelineMultiDayRangeTrimsLeadingEmptyDates(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "late", Title: "Late task", Start: "2026-12-20", Deadline: "2026-12-22", Status: tasks.Pending}}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineMonth, timelineAxisScale: timelineScaleDay}
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	dayWidth := v.timelineRenderedDayWidth
	if v.timelineStart != from || v.timelineEnd != to || v.timelinePeriod != timelineMonth {
		t.Fatalf("trimming changed the selected range: %s..%s period=%d", v.timelineStart, v.timelineEnd, v.timelinePeriod)
	}
	// 12 columns (Dec 20–31) fill the pane instead of 31.
	if want := l.body.w - .5; math.Abs(float64(float32(12)*dayWidth-want)) > 1 {
		t.Fatalf("trimmed chart width = %.2f, want %.2f (dayWidth=%g)", float32(12)*dayWidth, want, dayWidth)
	}
	board := v.boardTimeline(from, to)
	cell := timelineSubtasksTestCell(t, board, "late")
	g := timelineGeometry{unit: timelineScaleDay, from: "2026-12-20", to: to, cells: 12, dayWidth: dayWidth}
	bar, ok := g.barRect(imguiBoardRect{l.body.x, l.body.y + cell.top, 12 * dayWidth, cell.parentHeight()}, board.items[0])
	if !ok || bar.x != l.body.x || math.Abs(float64(bar.w-3*dayWidth)) > 1 {
		t.Fatalf("late task block = %+v, want first column width 3 days %.2f", bar, 3*dayWidth)
	}
	// The hit target starts at the left edge of the date pane, not 19 days in.
	press := ui.Vec{X: l.body.x + dayWidth*.5, Y: l.body.y + cell.top + timelineRowHeight/2}
	h.Frame(press, false, draw)
	h.Frame(press, true, draw)
	if v.selected.TaskID != "late" {
		t.Fatalf("trimmed first column did not hit the late task: selected=%+v", v.selected)
	}
}

// Dragging a block on the single-day axis shifts its clock times and records
// an undo entry that restores the original times.
func TestTimelineHourlyDragShiftsClockTimesAndUndoes(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const day = tasks.Day("2026-12-10")
	v := newTimelineUndoView(t, day, day,
		tasks.Task{ID: "timed", Title: "Timed", Start: day, Clock: "09:00", Deadline: day, DeadlineClock: "11:00", Status: tasks.Pending})
	v.timelineAxisScale = timelineScaleDay
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	dayWidth := v.timelineRenderedDayWidth
	cell := timelineSubtasksTestCell(t, v.boardTimeline(day, day), "timed")
	press := ui.Vec{X: l.body.x + dayWidth*10.0/24, Y: l.body.y + cell.top + timelineRowHeight/2}
	h.Frame(press, false, draw)
	h.Frame(press, true, draw)
	motion := ui.Vec{X: press.X + dayWidth/24, Y: press.Y} // +1 hour
	h.Frame(motion, true, draw)
	h.Frame(motion, false, draw)
	got := v.a.state.Tasks[0]
	if got.Start != day || got.Deadline != day || got.Clock != "10:00" || got.DeadlineClock != "12:00" {
		t.Fatalf("hourly drag rescheduled to %s %s..%s %s, want 10:00..12:00 on %s", got.Start, got.Clock, got.Deadline, got.DeadlineClock, day)
	}
	if u := v.timelineUndoEntry(); u == nil || !u.hourly || u.oldStartClock != "09:00" || u.oldDeadlineClock != "11:00" {
		t.Fatalf("hourly drag undo entry = %+v", u)
	}
	v.undoLastTimelineDrag()
	if got := v.a.state.Tasks[0]; got.Clock != "09:00" || got.DeadlineClock != "11:00" || got.Start != day || got.Deadline != day {
		t.Fatalf("undo restored %s %s..%s %s, want 09:00..11:00 on %s", got.Start, got.Clock, got.Deadline, got.DeadlineClock, day)
	}
}

func TestRescheduleTaskTimesValidatesAndKeepsOtherData(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "Timed", Start: "2026-12-10", Clock: "09:00", Deadline: "2026-12-10", DeadlineClock: "11:00",
		ColorID: tasks.DefaultColorID, Status: tasks.Pending, Notes: "keep"}); err != nil {
		t.Fatal(err)
	}
	id := s.Tasks[0].ID
	if err := s.RescheduleTaskTimes(id, "2026-12-10", "2026-12-10", "10:00", "12:00"); err != nil {
		t.Fatal(err)
	}
	got := s.Tasks[0]
	if got.Clock != "10:00" || got.DeadlineClock != "12:00" || got.Notes != "keep" || got.Status != tasks.Pending {
		t.Fatalf("rescheduled task = %+v", got)
	}
	for _, tc := range []struct {
		name                 string
		start, deadline      tasks.Day
		startClock, endClock string
	}{
		{"bad start clock", "2026-12-10", "2026-12-10", "25:00", "12:00"},
		{"bad deadline clock", "2026-12-10", "2026-12-10", "10:00", "12:60"},
		{"clock without start date", "", "2026-12-10", "10:00", ""},
		{"clock without deadline date", "2026-12-10", "", "", "12:00"},
		{"reversed dates", "2026-12-11", "2026-12-10", "10:00", "12:00"},
	} {
		if err := s.RescheduleTaskTimes(id, tc.start, tc.deadline, tc.startClock, tc.endClock); err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		}
	}
	if got := s.Tasks[0]; got.Clock != "10:00" || got.DeadlineClock != "12:00" {
		t.Fatalf("rejected reschedule mutated the task: %+v", got)
	}
}

// In month view each column is a month, not a day: the current month range is
// one month cell, and the today badge/guide do not appear.
func TestTimelineMonthViewUsesMonthCellsAndHidesToday(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "mid", Title: "Mid month", Start: "2026-12-10", Deadline: "2026-12-20", Status: tasks.Pending}}
	v := &imguiView{a: &app{today: "2026-12-15", state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineMonth}
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	dayWidth := v.timelineRenderedDayWidth
	if v.effectiveTimelineAxisScale() != timelineScaleMonth {
		t.Fatalf("month period default scale = %d, want month", v.effectiveTimelineAxisScale())
	}
	// The single month cell fills the whole date pane.
	if math.Abs(float64(dayWidth-(l.body.w-.5))) > 1 {
		t.Fatalf("month cell width = %g, want pane width %g", dayWidth, l.body.w-.5)
	}
	board := v.boardTimeline(from, to)
	cell := timelineSubtasksTestCell(t, board, "mid")
	g := timelineGeometry{unit: timelineScaleMonth, from: from, to: to, cells: 1, dayWidth: dayWidth}
	bar, ok := g.barRect(imguiBoardRect{l.body.x, l.body.y + cell.top, dayWidth, cell.parentHeight()}, board.items[0])
	if !ok || bar.x != l.body.x || math.Abs(float64(bar.w-dayWidth)) > 1 {
		t.Fatalf("task inside the month cell = %+v, want the whole cell width %g", bar, dayWidth)
	}
	if board.axisHourly || len(board.axisMinor) != 1 || board.axisMinor[0].label != "12 月" {
		t.Fatalf("month axis = %+v (hourly=%t), want one month label", board.axisMinor, board.axisHourly)
	}
	// No today badge or today guide is drawn in month view.
	if g.showsTodayMarker() {
		t.Fatal("month cells must not show the today marker")
	}
	// No today badge is drawn on the axis row in month view. In day view the
	// badge's accent-soft rounded box sits on the lower axis row at the today
	// column; the month view's lower row carries only the month label.
	dayView := &imguiView{a: &app{today: "2026-12-15", state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineMonth, timelineAxisScale: timelineScaleDay}
	defer dayView.cancelClick()
	dayViewDraw := func() { dayView.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, dayViewDraw)
	}
	dayL := layoutTimeline(viewport)
	dayW := dayView.timelineRenderedDayWidth
	badge := ui.Vec{X: dayL.axis.x + 14.5*dayW, Y: dayL.axis.y + 37}
	soft := ui.ResolvePaint(ui.AccentSoft)
	found := false
	for _, paint := range h.SolidPaintsAt(badge) {
		found = found || paint == soft
	}
	if !found {
		t.Fatalf("day view did not paint the today badge at %+v: paints=%#v", badge, h.SolidPaintsAt(badge))
	}
	if dayGeometry := (timelineGeometry{unit: timelineScaleDay, from: from, to: to, cells: 31, dayWidth: dayW}); !dayGeometry.showsTodayMarker() {
		t.Fatal("day cells must show the today marker")
	}
}

// In week view a week range is one week cell and tasks map to the cell of
// their week; switching units changes the cell width without changing range.
func TestTimelineWeekViewUsesWeekCells(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "wed", Title: "Wednesday", Start: "2026-12-23", Deadline: "2026-12-24", Status: tasks.Pending}}
	v := &imguiView{a: &app{today: "2026-12-23", state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek}
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	dayWidth := v.timelineRenderedDayWidth
	if math.Abs(float64(dayWidth-(l.body.w-.5))) > 1 {
		t.Fatalf("week cell width = %g, want pane width %g", dayWidth, l.body.w-.5)
	}
	board := v.boardTimeline(from, to)
	cell := timelineSubtasksTestCell(t, board, "wed")
	g := timelineGeometry{unit: timelineScaleWeek, from: from, to: to, cells: 1, dayWidth: dayWidth}
	bar, ok := g.barRect(imguiBoardRect{l.body.x, l.body.y + cell.top, dayWidth, cell.parentHeight()}, board.items[0])
	if !ok || bar.x != l.body.x || math.Abs(float64(bar.w-dayWidth)) > 1 {
		t.Fatalf("task inside the week cell = %+v, want the whole week cell %g", bar, dayWidth)
	}
	if board.axisHourly || len(board.axisMinor) != 1 || board.axisMinor[0].label != "12/21" {
		t.Fatalf("week axis = %+v, want one week label 12/21", board.axisMinor)
	}
	if g.showsTodayMarker() {
		t.Fatal("week cells must not show the today marker")
	}
}

// Month view drags move tasks by whole months; a task on Jan 31 clamps to the
// last day of the target month.
func TestTimelineMonthViewDragShiftsByMonths(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2027-01-31")
	v := newTimelineUndoView(t, from, to,
		tasks.Task{ID: "jan", Title: "Jan task", Start: "2027-01-31", Deadline: "2027-01-31", Status: tasks.Pending},
		tasks.Task{ID: "dec", Title: "Dec task", Start: "2026-12-10", Deadline: "2026-12-20", Status: tasks.Pending})
	v.timelineAxisScale = timelineScaleMonth
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	width := v.timelineRenderedDayWidth
	// Two month cells: Dec (index 0) and Jan (index 1). Drag the Jan task
	// left one month cell.
	cell := timelineSubtasksTestCell(t, v.boardTimeline(from, to), "jan")
	press := ui.Vec{X: l.body.x + width*1.5, Y: l.body.y + cell.top + timelineRowHeight/2}
	h.Frame(press, false, draw)
	h.Frame(press, true, draw)
	if v.timelineDrag == nil || v.timelineDrag.kind != timelineMove {
		t.Fatalf("month drag did not start on the Jan cell: drag=%+v", v.timelineDrag)
	}
	motion := ui.Vec{X: press.X - width*0.9, Y: press.Y}
	h.Frame(motion, true, draw)
	if d := v.timelineDrag; d != nil {
		t.Logf("month drag delta=%d preview=%s..%s", d.delta, d.previewStart, d.previewDeadline)
	}
	h.Frame(motion, false, draw)
	for _, task := range v.a.state.Tasks {
		if task.ID == "jan" {
			if task.Start != "2026-12-31" || task.Deadline != "2026-12-31" {
				t.Fatalf("month drag moved Jan 31 to %s..%s, want 2026-12-31 clamped", task.Start, task.Deadline)
			}
			return
		}
	}
	t.Fatal("Jan task missing after drag")
}
