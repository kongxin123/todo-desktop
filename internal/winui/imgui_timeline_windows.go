//go:build cgo

package winui

import (
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type timelineRangePeriod uint8

const (
	timelineDay timelineRangePeriod = iota
	timelineWeek
	timelineMonth
	timelineQuarter
	timelineYear
	timelineCustom
)

// timelineViewScale is the date-axis perspective chosen from the toolbar.
// Unlike timelineRangePeriod it never changes the browsed date range; it only
// selects the tick and grid granularity of the date axis.
type timelineViewScale uint8

const (
	timelineScaleAuto timelineViewScale = iota
	timelineScaleDay
	timelineScaleWeek
	timelineScaleMonth
	timelineScaleQuarter
	timelineScaleYear
)

const (
	timelineRowHeight    = float32(38)
	timelineHeaderHeight = float32(52)
)

type imguiTimelineDrag struct {
	ref                   tasks.Ref
	row                   tasks.Occurrence
	kind                  timelineDragKind
	pressX, pressY        float32
	barX, barY            float32
	barW, barH            float32
	dayWidth              float32
	unit                  timelineViewScale // Drag step: one cell of the current view unit.
	hourly                bool              // Single-day time axis: drag shifts clock times instead of dates.
	originalWidth         float32
	previewWidth          float32
	minimumWidth          float32
	fullTitleWidth        float32
	clickCanceled         bool
	originalStart         tasks.Day
	originalDeadline      tasks.Day
	originalStartClock    string
	originalDeadlineClock string
	previewStart          tasks.Day
	previewDeadline       tasks.Day
	previewStartClock     string
	previewDeadlineClock  string
	delta                 int
	moved, double         bool
}

type timelineDragKind uint8

const (
	timelineMove timelineDragKind = iota
	timelineResizeStart
	timelineResizeDisplay
	timelineTitleOnly // Caption overflow can be selected, but never changes dates.
)

type imguiTimelineTaskRow struct {
	categoryID, category string
	task                 tasks.Task
	anchor               tasks.Occurrence
	items                []tasks.TimelineItem
	children             map[string][]tasks.SubtaskTimelineItem
}

type imguiTimelineLine struct {
	categoryID, category string
	taskID               string
	isCategory           bool
}

type imguiBoardTimeline struct {
	key                  imguiBoardKey
	from, to             tasks.Day
	items                []tasks.TimelineItem
	categories           []imguiTimelineLine
	rows                 []imguiTimelineTaskRow
	lines                []imguiTimelineLine
	rowByID              map[string]int
	occurrenceRows       []tasks.Occurrence
	axisDayWidth         float32
	axisLanguage         string
	axisScale            timelineViewScale
	axisUnit             timelineViewScale
	axisCells            int
	axisHourly           bool
	axisFrom             tasks.Day
	axisMajor, axisMinor []timelineTick
	cells                []timelineCell
	cellTextWidth        float32
	cellScale            int
	cellFrom, cellTo     tasks.Day
	cellDayWidth         float32
	cellHourly           bool
	cellUnit             timelineViewScale
	cellCells            int
	contentHeight        float32
	cellAdaptive         bool
	adaptiveLayout       *timelineAdaptiveLayoutCache
}

func (v *imguiView) boardTimeline(from, to tasks.Day) *imguiBoardTimeline {
	key := imguiBoardKey{from, v.revision}
	if b := v.board.timeline; b != nil && b.key == key && b.from == from && b.to == to {
		return b
	}
	now := time.Now()
	b := &imguiBoardTimeline{key: key, from: from, to: to,
		items: v.a.state.Timeline(from, to, v.filter, now), rowByID: make(map[string]int)}
	groups := make(map[string]bool)
	categoryName := func(id string) string {
		if id == "" {
			return tr("category.uncategorized")
		}
		return v.a.state.CategoryName(id)
	}
	addRow := func(parent tasks.Occurrence) int {
		groups[parent.Task.CategoryID] = true
		if index, ok := b.rowByID[parent.Task.ID]; ok {
			return index
		}
		index := len(b.rows)
		b.rowByID[parent.Task.ID] = index
		b.rows = append(b.rows, imguiTimelineTaskRow{
			categoryID: parent.Task.CategoryID, category: categoryName(parent.Task.CategoryID),
			task: parent.Task, anchor: parent, children: make(map[string][]tasks.SubtaskTimelineItem),
		})
		return index
	}
	for _, item := range b.items {
		index := addRow(item.Occurrence)
		b.rows[index].items = append(b.rows[index].items, item)
	}
	for _, item := range v.a.state.SubtaskTimeline(from, to, v.filter, now) {
		index := addRow(item.Occurrence)
		children := b.rows[index].children
		children[item.Subtask.ID] = append(children[item.Subtask.ID], item)
	}
	ordered := make([]string, 0, len(groups))
	seen := make(map[string]bool, len(groups))
	for _, category := range v.a.state.Categories {
		if groups[category.ID] {
			ordered = append(ordered, category.ID)
			seen[category.ID] = true
		}
	}
	if groups[""] {
		ordered = append(ordered, "")
		seen[""] = true
	}
	for _, row := range b.rows {
		id := row.categoryID
		if !seen[id] {
			ordered = append(ordered, id)
			seen[id] = true
		}
	}
	for _, id := range ordered {
		category := imguiTimelineLine{categoryID: id, category: categoryName(id), isCategory: true}
		b.categories = append(b.categories, category)
		b.lines = append(b.lines, category)
		for _, row := range b.rows {
			if row.categoryID == id {
				b.lines = append(b.lines, imguiTimelineLine{
					categoryID: row.categoryID, category: row.category, taskID: row.task.ID})
			}
		}
	}
	v.board.timeline = b
	return b
}

func validTimelineDay(day tasks.Day) bool {
	if day == "" {
		return false
	}
	_, ok := tasks.ParseDay(string(day))
	return ok
}

func timelineItemIsPoint(item tasks.TimelineItem) bool {
	return item.Start == item.End
}

func timelineEndpointVisibility(item tasks.TimelineItem, from, to tasks.Day) (start, deadline bool) {
	validInterval := !item.Task.Repeats() && item.Task.Start != "" && item.Task.Deadline != "" &&
		item.Start != "" && item.End != "" && item.Start <= item.End
	if !validInterval {
		return false, false
	}
	return item.Start >= from, item.End <= to
}

func (board *imguiBoardTimeline) occurrences() []tasks.Occurrence {
	if board.occurrenceRows == nil {
		board.occurrenceRows = make([]tasks.Occurrence, len(board.items))
		for i, item := range board.items {
			board.occurrenceRows[i] = item.Occurrence
		}
		for _, row := range board.rows {
			if len(row.items) == 0 {
				board.occurrenceRows = append(board.occurrenceRows, row.anchor)
			}
		}
	}
	return board.occurrenceRows
}

func timelineRowStatus(items []tasks.TimelineItem) (tasks.Status, bool) {
	if len(items) == 0 {
		return tasks.Pending, false
	}
	status := items[0].Status
	for _, item := range items[1:] {
		if item.Status != status {
			return tasks.Pending, true
		}
	}
	return status, false
}

func timelineTaskIndex(board *imguiBoardTimeline, id string) int {
	index, ok := board.rowByID[id]
	if !ok {
		return -1
	}
	return index
}

func timelineDragMode(task tasks.Task, mouseX, barX, barWidth float32, from, to tasks.Day) timelineDragKind {
	// Padding enlarges the move target, not the visible resize handles.
	if barWidth <= 0 || mouseX < barX || mouseX > barX+barWidth {
		return timelineMove
	}
	handleWidth := min(float32(12), barWidth/3)
	leftHandle, rightHandle := mouseX <= barX+handleWidth, mouseX >= barX+barWidth-handleWidth
	if rightHandle {
		return timelineResizeDisplay
	}
	validInterval := task.Start != "" && task.Deadline != "" && task.Start <= task.Deadline
	if leftHandle && validInterval && task.Start >= from {
		return timelineResizeStart
	}
	return timelineMove
}

func timelineDragOffset(pixels, dayWidth float32) int {
	if dayWidth <= 0 {
		return 0
	}
	return int(pixels/dayWidth + signFloat(pixels)*.5)
}

func blendTimeline(a, b uint32, amount float32) uint32 {
	channel := func(shift uint) uint32 {
		x := float32((a >> shift) & 0xff)
		y := float32((b >> shift) & 0xff)
		return uint32(x + (y-x)*amount + .5)
	}
	return channel(16)<<16 | channel(8)<<8 | channel(0)
}

func (v *imguiView) updateTimelineDrag() {
	drag := v.timelineDrag
	if drag == nil {
		return
	}
	if ui.PointerCanceled() {
		v.timelineDrag = nil
		return
	}
	mouse := ui.MousePos()
	pixels := mouse.X - drag.pressX
	if pixels > ui.MouseClickSlop() || pixels < -ui.MouseClickSlop() ||
		mouse.Y-drag.pressY > ui.MouseClickSlop() || mouse.Y-drag.pressY < -ui.MouseClickSlop() ||
		mouse.X < drag.barX || mouse.X > drag.barX+drag.barW ||
		mouse.Y < drag.barY || mouse.Y > drag.barY+drag.barH {
		drag.clickCanceled = true
	}
	if drag.kind == timelineTitleOnly {
		return // Text outside the date interval has no scheduling gesture.
	}
	if drag.kind == timelineResizeDisplay {
		if pixels > ui.MouseClickSlop() || pixels < -ui.MouseClickSlop() {
			drag.moved = true
		}
		if drag.moved {
			drag.previewWidth = max(drag.minimumWidth, drag.originalWidth+pixels)
			if drag.previewWidth > drag.minimumWidth {
				// Expanding a short block must reveal the entire title, not a
				// slightly longer ellipsis. Users can extend it further afterward.
				drag.previewWidth = max(drag.previewWidth, drag.fullTitleWidth)
			}
		}
		return // Pure view geometry: never convert pixels to dates.
	}
	if drag.hourly {
		v.updateTimelineHourlyDrag(drag, pixels)
		return
	}
	delta := timelineDragOffset(pixels, drag.dayWidth)
	if delta != 0 && (pixels > ui.MouseClickSlop() || pixels < -ui.MouseClickSlop()) {
		drag.moved = true
	}
	if !drag.moved {
		return
	}
	drag.delta = delta
	unit := drag.unit
	if unit < timelineScaleDay || unit > timelineScaleYear {
		unit = timelineScaleDay
	}
	start, deadline := drag.originalStart, drag.originalDeadline
	legacyReversed := start != "" && deadline != "" && deadline < start
	switch drag.kind {
	case timelineMove:
		if start != "" {
			var ok bool
			start, ok = timelineShiftUnit(unit, start, drag.delta)
			if !ok {
				return
			}
		}
		if !legacyReversed && deadline != "" {
			var ok bool
			deadline, ok = timelineShiftUnit(unit, deadline, drag.delta)
			if !ok {
				return
			}
		}
	case timelineResizeStart:
		base := start
		if base == "" {
			base = deadline
		}
		var ok bool
		start, ok = timelineShiftUnit(unit, base, drag.delta)
		if !ok {
			return
		}
		if deadline != "" && start > deadline {
			start = deadline
		}
	}
	if legacyReversed {
		// Legacy reversed bounds are drawn at the known start date. Normalize
		// them to a same-day interval after moving so deadline clocks and
		// deadline reminders remain valid instead of being silently discarded.
		deadline = start
	}
	if start != "" && deadline != "" && deadline < start {
		return
	}
	if (drag.originalStart != "" && start == "") || (drag.originalDeadline != "" && deadline == "" && !legacyReversed) {
		return
	}
	drag.previewStart, drag.previewDeadline = start, deadline
}

func timelineShiftDay(day tasks.Day, delta int) (tasks.Day, bool) {
	if day == "" {
		return day, true
	}
	shifted := day.Add(delta)
	return shifted, shifted != ""
}

// timelineHourlyDragStep is the time granularity of a horizontal drag on the
// single-day axis. Snapping to five minutes absorbs pixel rounding so a
// one-hour drag commits exactly one hour.
const timelineHourlyDragStep = 5

// timelineDragMinutes rounds a horizontal drag to the nearest time step on a
// 24-hour day axis.
func timelineDragMinutes(pixels, dayWidth float32) int {
	if dayWidth <= 0 {
		return 0
	}
	steps := int(pixels*1440/dayWidth/float32(timelineHourlyDragStep) + signFloat(pixels)*.5)
	return steps * timelineHourlyDragStep
}

// updateTimelineHourlyDrag shifts clock times in the single-day time axis.
// Moving shifts every stored clock on the day by the same amount so the block
// keeps its duration; the left handle adjusts only the start time and stays
// within the day and before the deadline time. Untimed whole-day blocks stay.
func (v *imguiView) updateTimelineHourlyDrag(drag *imguiTimelineDrag, pixels float32) {
	delta := timelineDragMinutes(pixels, drag.dayWidth)
	if delta != 0 && (pixels > ui.MouseClickSlop() || pixels < -ui.MouseClickSlop()) {
		drag.moved = true
	}
	if !drag.moved {
		return
	}
	drag.delta = delta
	drag.previewStart, drag.previewDeadline = drag.originalStart, drag.originalDeadline
	drag.previewStartClock, drag.previewDeadlineClock = drag.originalStartClock, drag.originalDeadlineClock
	day := drag.row.Day
	if day == "" {
		day = drag.originalStart
		if day == "" {
			day = drag.originalDeadline
		}
	}
	if day == "" {
		return
	}
	startClock, startValid := timelineClockMinutes(drag.originalStartClock)
	deadlineClock, deadlineValid := timelineClockMinutes(drag.originalDeadlineClock)
	startOnDay := drag.originalStart == day && startValid
	deadlineOnDay := drag.originalDeadline == day && deadlineValid
	if !startOnDay && !deadlineOnDay {
		return // Whole-day or untimed block has no clock to shift.
	}
	switch drag.kind {
	case timelineMove:
		// Clamp the shift so every stored clock stays inside the day and the
		// start stays before the deadline when both share this day. A block
		// with only one clock (an all-day deadline or an untimed start) moves
		// that clock freely within the day.
		low, high := -1440, 1440
		if startOnDay {
			low, high = max(low, -startClock), min(high, 1439-startClock)
		}
		if deadlineOnDay {
			low, high = max(low, -deadlineClock), min(high, 1439-deadlineClock)
		}
		delta = min(max(delta, low), high)
		if startOnDay {
			drag.previewStartClock = timelineMinutesClock(startClock + delta)
		}
		if deadlineOnDay {
			drag.previewDeadlineClock = timelineMinutesClock(deadlineClock + delta)
		}
	case timelineResizeStart:
		if drag.originalStart != day {
			return
		}
		// The visible end is the deadline time, or the end of the day when the
		// deadline has no time.
		endClock := 1440
		if deadlineOnDay {
			endClock = deadlineClock
		}
		maxStart := min(endClock, 1439)
		base := 0
		if startValid {
			base = startClock
		}
		newStart := min(max(0, base+delta), maxStart)
		if newStart == 0 && drag.originalStartClock == "" {
			drag.previewStartClock = ""
		} else {
			drag.previewStartClock = timelineMinutesClock(newStart)
		}
	}
}

func signFloat(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}

func (v *imguiView) finishTimelineDrag() {
	drag := v.timelineDrag
	if drag == nil || ui.MouseDown() {
		return
	}
	v.timelineDrag = nil
	if drag.kind == timelineResizeDisplay && drag.moved {
		if v.timelineDisplayWidths == nil {
			v.timelineDisplayWidths = make(map[tasks.Ref]float32)
		}
		if drag.previewWidth <= drag.minimumWidth {
			delete(v.timelineDisplayWidths, drag.ref)
		} else {
			v.timelineDisplayWidths[drag.ref] = drag.previewWidth
		}
		return // No queued task action, database update, or reminder reschedule.
	}
	if !drag.moved {
		if drag.clickCanceled {
			return
		}
		if drag.double {
			v.perform(drag.ref, v.a.state.Settings.DoubleClick)
		} else {
			v.queueClick(drag.ref)
		}
		return
	}
	start, deadline := drag.previewStart, drag.previewDeadline
	startClock, deadlineClock := drag.previewStartClock, drag.previewDeadlineClock
	if !drag.hourly {
		startClock, deadlineClock = drag.originalStartClock, drag.originalDeadlineClock
	}
	if start == drag.originalStart && deadline == drag.originalDeadline &&
		(!drag.hourly || startClock == drag.originalStartClock && deadlineClock == drag.originalDeadlineClock) {
		return
	}
	if err := v.update(func(s *tasks.State) error {
		if drag.hourly {
			return s.RescheduleTaskTimes(drag.ref.TaskID, start, deadline, startClock, deadlineClock)
		}
		return s.RescheduleTask(drag.ref.TaskID, start, deadline)
	}); err != nil {
		v.warn(trError(err))
		return
	}
	keep := tasks.Ref{TaskID: drag.ref.TaskID, Day: start}
	if start == "" {
		keep.Day = ""
	}
	v.selected = keep
	v.setTimelineUndo(&imguiTimelineUndo{
		taskID: drag.ref.TaskID, oldStart: drag.originalStart, oldDeadline: drag.originalDeadline,
		newStart: start, newDeadline: deadline,
		oldStartClock: drag.originalStartClock, oldDeadlineClock: drag.originalDeadlineClock,
		newStartClock: startClock, newDeadlineClock: deadlineClock,
		hourly:   drag.hourly,
		revision: v.revision,
	})
	v.notice(tr("timeline.saved"))
}

// imguiTimelineUndo is a one-shot reversal of the most recent drag commit. It
// lives only on the view (never persisted) and is dropped on any other change.
type imguiTimelineUndo struct {
	taskID                string
	oldStart, oldDeadline tasks.Day
	newStart, newDeadline tasks.Day
	oldStartClock         string
	oldDeadlineClock      string
	newStartClock         string
	newDeadlineClock      string
	hourly                bool
	// revision is the board revision right after the drag committed. Any
	// later edit, status change, deletion or another drag bumps it and
	// invalidates the one-shot undo.
	revision uint64
}

// The undo entry is kept beside the view rather than in imguiView because the
// view struct lives in a file this change does not own. Entries are removed as
// soon as they are consumed or invalidated, so the map stays tiny.
var timelineUndoStates = make(map[*imguiView]*imguiTimelineUndo)

func (v *imguiView) timelineUndoEntry() *imguiTimelineUndo { return timelineUndoStates[v] }

func (v *imguiView) setTimelineUndo(u *imguiTimelineUndo) {
	if u == nil {
		delete(timelineUndoStates, v)
		return
	}
	timelineUndoStates[v] = u
}

func (v *imguiView) clearTimelineUndo() { delete(timelineUndoStates, v) }

// timelineUndoValid reports whether the recorded task still has the schedule the
// drag saved; an edit, undo or reload in between invalidates the entry.
func (v *imguiView) timelineUndoValid() bool {
	u := v.timelineUndoEntry()
	if u == nil || u.revision != v.revision {
		return false
	}
	for _, task := range v.a.state.Tasks {
		if task.ID == u.taskID {
			return !task.Repeats() && task.Start == u.newStart && task.Deadline == u.newDeadline &&
				(!u.hourly || task.Clock == u.newStartClock && task.DeadlineClock == u.newDeadlineClock)
		}
	}
	return false
}

func (v *imguiView) undoLastTimelineDrag() {
	if !v.timelineUndoValid() {
		v.clearTimelineUndo()
		return
	}
	u := v.timelineUndoEntry()
	if err := v.update(func(s *tasks.State) error {
		if u.hourly {
			return s.RescheduleTaskTimes(u.taskID, u.oldStart, u.oldDeadline, u.oldStartClock, u.oldDeadlineClock)
		}
		return s.RescheduleTask(u.taskID, u.oldStart, u.oldDeadline)
	}); err != nil {
		v.warn(trError(err))
		return
	}
	v.clearTimelineUndo()
	keep := tasks.Ref{TaskID: u.taskID, Day: u.oldStart}
	if u.oldStart == "" {
		keep.Day = u.oldDeadline
	}
	v.selected = keep
	v.notice(tr("timeline.saved"))
}

// pruneTimelineDisplayWidths drops session-only title widths whose task was
// deleted, or whose occurrence no longer exists in the current state.
func (v *imguiView) pruneTimelineDisplayWidths() {
	if len(v.timelineDisplayWidths) == 0 {
		return
	}
	exists := make(map[string]bool, len(v.a.state.Tasks))
	for _, task := range v.a.state.Tasks {
		exists[task.ID] = true
	}
	for ref := range v.timelineDisplayWidths {
		if !exists[ref.TaskID] {
			delete(v.timelineDisplayWidths, ref)
			continue
		}
		// A one-off task has a single anchor day; a repeating one keeps its
		// per-occurrence widths while the series still exists.
		for _, task := range v.a.state.Tasks {
			if task.ID != ref.TaskID || task.Repeats() {
				continue
			}
			if ref.Day != task.Start {
				delete(v.timelineDisplayWidths, ref)
			}
			break
		}
	}
}
