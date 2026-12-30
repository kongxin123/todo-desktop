//go:build cgo

package winui

import (
	"sort"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// A task has one grid cell. Children are content inside that cell, never
// additional grid lines; both panes use this same measured geometry.
type timelineChildBand struct {
	subtask        tasks.Subtask
	offset, height float32
}

type timelineCell struct {
	top, height  float32
	headerHeight float32
	children     []timelineChildBand
}

// layoutCells measures each child band against the label width its own visible
// date block can show at the current day width. A short block reserves only a
// compact row; an inherited or long block still wraps its full title.
func (b *imguiBoardTimeline) layoutCells(textWidth float32, from, to tasks.Day, dayWidth float32) {
	b.layoutCellsGeom(textWidth, timelineGeometry{unit: timelineScaleDay, from: from, to: to, cells: timelineDayCount(from, to), dayWidth: dayWidth})
}

func (b *imguiBoardTimeline) layoutCellsGeom(textWidth float32, g timelineGeometry) {
	scale := ui.QuantizedPixels(100)
	if b.cells != nil && !b.cellAdaptive && b.cellTextWidth == textWidth && b.cellScale == scale &&
		b.cellFrom == g.from && b.cellTo == g.to && b.cellDayWidth == g.dayWidth && b.cellHourly == g.hourly &&
		b.cellUnit == g.unit && b.cellCells == g.cells {
		return
	}
	b.cellAdaptive = false
	b.cellTextWidth, b.cellScale = textWidth, scale
	b.cellFrom, b.cellTo, b.cellDayWidth, b.cellHourly = g.from, g.to, g.dayWidth, g.hourly
	b.cellUnit, b.cellCells = g.unit, g.cells
	b.cells = make([]timelineCell, len(b.lines))
	b.contentHeight = 0
	for index, line := range b.lines {
		cell := timelineCell{top: b.contentHeight, height: timelineRowHeight}
		if !line.isCategory {
			row := b.rows[b.rowByID[line.taskID]]
			for _, child := range row.task.Subtasks {
				// Match the widest visible occurrence's label width and reserve
				// a separate date-marker lane.
				labelWidth := float32(0)
				for _, item := range row.children[child.ID] {
					labelWidth = max(labelWidth, g.childLabelWidth(row, item, textWidth))
				}
				height := timelineChildBandHeight(child.Title, labelWidth)
				cell.children = append(cell.children, timelineChildBand{child, cell.height, height})
				cell.height += height
			}
			if len(cell.children) > 0 {
				cell.height += 4
			}
		}
		b.cells[index] = cell
		b.contentHeight += cell.height
	}
}

// A tall cell can intersect the viewport even when its top has scrolled off.
func (b *imguiBoardTimeline) visibleCells(scrollY, height float32) (first, last int) {
	return b.visibleCellsShifted(scrollY, height, 0)
}

// visibleCellsShifted culls against the effective row tops after a short body
// collapsed its leading category header space.
func (b *imguiBoardTimeline) visibleCellsShifted(scrollY, height, shift float32) (first, last int) {
	first = sort.Search(len(b.cells), func(i int) bool { return b.cells[i].top+b.cells[i].height > scrollY+shift })
	last = sort.Search(len(b.cells), func(i int) bool { return b.cells[i].top >= scrollY+shift+height })
	return first, max(first, last)
}

// shortBodyShift returns the height removed from the top of the list when a
// body too short for a category header plus a task row would otherwise show
// only the header and swallow every click. Normal heights never shift.
func (b *imguiBoardTimeline) shortBodyShift(viewportHeight float32) float32 {
	if viewportHeight <= 0 || viewportHeight >= 2*timelineRowHeight {
		return 0
	}
	first := float32(-1)
	for index, line := range b.lines {
		if !line.isCategory && index < len(b.cells) {
			first = b.cells[index].top
			break
		}
	}
	if first <= 0 || first+timelineRowHeight <= viewportHeight {
		return 0
	}
	return first
}

// Rebuild from every child, not just cached visible items: inherited endpoints
// can enter or leave the viewport during a drag. Only marker bounds are previews;
// the original occurrence remains the action/status reference, including fallback.
func timelineChildPreview(parent imguiTimelineTaskRow, drag *imguiTimelineDrag, from, to tasks.Day) imguiTimelineTaskRow {
	return timelineChildPreviewGeom(parent, drag, timelineGeometry{unit: timelineScaleDay, from: from, to: to, rangeFrom: from, cells: timelineDayCount(from, to)})
}

func timelineChildPreviewGeom(parent imguiTimelineTaskRow, drag *imguiTimelineDrag, g timelineGeometry) imguiTimelineTaskRow {
	from, to := g.from, g.to
	if drag == nil || !drag.moved || drag.kind == timelineResizeDisplay || drag.ref.TaskID != parent.task.ID || parent.task.Repeats() {
		return parent
	}
	preview := parent.task
	preview.Start, preview.Deadline = drag.previewStart, drag.previewDeadline
	if drag.hourly {
		preview.Clock, preview.DeadlineClock = drag.previewStartClock, drag.previewDeadlineClock
	}
	parent.items = append([]tasks.TimelineItem(nil), parent.items...)
	for index := range parent.items {
		parent.items[index] = timelineItemPreview(parent.items[index], drag)
	}
	parent.children = make(map[string][]tasks.SubtaskTimelineItem, len(parent.task.Subtasks))
	projected := tasks.Occurrence{Task: preview, Day: preview.Start}
	for _, child := range parent.task.Subtasks {
		start, end, ok := projected.SubtaskTimelineBounds(child)
		if ok && end >= from && start <= to {
			parent.children[child.ID] = []tasks.SubtaskTimelineItem{{
				Occurrence: parent.anchor, Subtask: child, Start: start, End: end,
			}}
		}
	}
	return parent
}

func (v *imguiView) drawTimelineTaskCell(row imguiBoardRect, cell timelineCell, taskRow imguiTimelineTaskRow, from, to tasks.Day, dayWidth, textX, textWidth float32, major, minor []timelineTick) {
	v.drawTimelineTaskCellGeom(row, cell, taskRow, timelineGeometry{unit: timelineScaleDay, from: from, to: to, rangeFrom: from, cells: timelineDayCount(from, to), dayWidth: dayWidth}, textX, textWidth)
}

func (v *imguiView) drawTimelineTaskCellGeom(row imguiBoardRect, cell timelineCell, taskRow imguiTimelineTaskRow, g timelineGeometry, textX, textWidth float32) {
	// There is no all-month substitute for the parent bar. Its real date fill
	// spans the entire cell height; children are overlays inside that container.
	// Today's guide stays behind the opaque schedule, visible in empty dates.
	v.drawTimelineTodayGeom(row, g)
	for _, item := range taskRow.items {
		v.drawTimelineItemHeaderGeom(row, item, g, cell.parentHeight(), textX-30, textWidth+60)
	}
	taskRow = timelineChildPreviewGeom(taskRow, v.timelineDrag, g)
	if len(cell.children) > 0 {
		// Inset only vertically: horizontal padding would trim the first/last
		// date columns, shifting child marker edges away from the shared axis.
		content := row.inset(0, 4)
		ui.PushClipRect(content.start(), content.end())
		defer ui.PopClipRect()
	}
	for _, band := range cell.children {
		child := imguiBoardRect{row.x, row.y + band.offset, row.w, band.height}
		v.drawTimelineChildContentGeom(child, taskRow, band.subtask, g, textX, textWidth)
	}
}
