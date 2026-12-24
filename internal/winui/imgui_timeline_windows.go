//go:build cgo

package winui

import (
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type timelineZoom uint8

const (
	timelineWeek timelineZoom = iota
	timelineMonth
	timelineQuarter
	timelineYear
	timelineCustom // Range kind only; never a display granularity.
)

const (
	timelineRowHeight    = float32(38)
	timelineHeaderHeight = float32(52)
)

type imguiTimelineDrag struct {
	ref              tasks.Ref
	row              tasks.Occurrence
	kind             timelineDragKind
	pressX, pressY   float32
	barX, barY       float32
	barW, barH       float32
	dayWidth         float32
	clickCanceled    bool
	originalStart    tasks.Day
	originalDeadline tasks.Day
	previewStart     tasks.Day
	previewDeadline  tasks.Day
	delta            int
	moved, double    bool
}

type timelineDragKind uint8

const (
	timelineMove timelineDragKind = iota
	timelineResizeStart
	timelineResizeDeadline
)

type imguiTimelineTaskRow struct {
	categoryID, category string
	task                 tasks.Task
	items                []tasks.TimelineItem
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
	axisZoom             timelineZoom
	axisLanguage         string
	axisMajor, axisMinor []timelineTick
}

func (v *imguiView) boardTimeline(from, to tasks.Day) *imguiBoardTimeline {
	key := imguiBoardKey{from, v.revision}
	if b := v.board.timeline; b != nil && b.key == key && b.from == from && b.to == to {
		return b
	}
	b := &imguiBoardTimeline{key: key, from: from, to: to,
		items: v.a.state.Timeline(from, to, v.filter, time.Now()), rowByID: make(map[string]int)}
	rowsByTask := b.rowByID
	groups := make(map[string]bool)
	categoryName := func(id string) string {
		if id == "" {
			return tr("category.uncategorized")
		}
		return v.a.state.CategoryName(id)
	}
	for _, item := range b.items {
		groups[item.Task.CategoryID] = true
		index, ok := rowsByTask[item.Task.ID]
		if !ok {
			index = len(b.rows)
			rowsByTask[item.Task.ID] = index
			b.rows = append(b.rows, imguiTimelineTaskRow{
				categoryID: item.Task.CategoryID,
				category:   categoryName(item.Task.CategoryID),
				task:       item.Task,
			})
		}
		b.rows[index].items = append(b.rows[index].items, item)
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
	for _, item := range b.items {
		id := item.Task.CategoryID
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
	validInterval := task.Start != "" && task.Deadline != "" && task.Start <= task.Deadline
	if validInterval && task.Start == task.Deadline && task.Start >= from && task.Deadline <= to {
		if mouseX <= barX+barWidth/2 {
			return timelineResizeStart
		}
		return timelineResizeDeadline
	}
	if leftHandle && validInterval && task.Start >= from {
		return timelineResizeStart
	}
	if rightHandle && validInterval && task.Deadline <= to {
		return timelineResizeDeadline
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
	delta := timelineDragOffset(pixels, drag.dayWidth)
	if pixels > ui.MouseClickSlop() || pixels < -ui.MouseClickSlop() ||
		mouse.Y-drag.pressY > ui.MouseClickSlop() || mouse.Y-drag.pressY < -ui.MouseClickSlop() ||
		mouse.X < drag.barX || mouse.X > drag.barX+drag.barW ||
		mouse.Y < drag.barY || mouse.Y > drag.barY+drag.barH {
		drag.clickCanceled = true
	}
	if delta != 0 && (pixels > ui.MouseClickSlop() || pixels < -ui.MouseClickSlop()) {
		drag.moved = true
	}
	if !drag.moved {
		return
	}
	drag.delta = delta
	start, deadline := drag.originalStart, drag.originalDeadline
	legacyReversed := start != "" && deadline != "" && deadline < start
	switch drag.kind {
	case timelineMove:
		if start != "" {
			var ok bool
			start, ok = timelineShiftDay(start, drag.delta)
			if !ok {
				return
			}
		}
		if !legacyReversed && deadline != "" {
			var ok bool
			deadline, ok = timelineShiftDay(deadline, drag.delta)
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
		start, ok = timelineShiftDay(base, drag.delta)
		if !ok {
			return
		}
		if deadline != "" && start > deadline {
			start = deadline
		}
	case timelineResizeDeadline:
		base := deadline
		if base == "" {
			base = start
		}
		var ok bool
		deadline, ok = timelineShiftDay(base, drag.delta)
		if !ok {
			return
		}
		if start != "" && deadline < start {
			deadline = start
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
	if start == drag.originalStart && deadline == drag.originalDeadline {
		return
	}
	if err := v.update(func(s *tasks.State) error {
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
	v.notice(tr("timeline.saved"))
}
