//go:build cgo

package winui

import (
	"fmt"
	"strconv"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

var timelineUnitKeys = [...]string{"timeline.unit.day", "timeline.unit.week", "timeline.unit.month", "timeline.unit.quarter", "timeline.unit.year", "timeline.custom"}
var timelinePresetKeys = [...]string{"timeline.preset.day", "timeline.preset.week", "timeline.preset.month", "timeline.preset.quarter", "timeline.preset.year"}

func timelineAxisScaleForPeriod(period timelineRangePeriod) timelineViewScale {
	switch period {
	case timelineDay:
		return timelineScaleDay
	case timelineWeek:
		return timelineScaleWeek
	case timelineQuarter:
		return timelineScaleQuarter
	case timelineYear:
		return timelineScaleYear
	default:
		return timelineScaleMonth
	}
}

type timelineLayout struct {
	title, rangeRow, presetRow, names, axis, body, actions imguiBoardRect
	wide                                                   bool
	wrapActions                                            bool
}

func timelineHasVerticalOverflow(contentHeight, viewportHeight float32) bool {
	return ui.QuantizedPixels(contentHeight) > ui.QuantizedPixels(viewportHeight)
}

func layoutTimeline(r imguiBoardRect) timelineLayout {
	l := timelineLayout{wide: r.w >= 860, wrapActions: r.w < 620}
	actionsHeight := float32(epControlHeight)
	if l.wrapActions {
		actionsHeight = 3*epControlHeight + 16
	}
	actionsHeight = min(max(0, r.h), actionsHeight)
	l.actions = imguiBoardRect{r.x, r.y + r.h - actionsHeight, r.w, actionsHeight}
	headerY := r.y
	// Reserve the footer first. Very short windows never paint controls over it.
	remaining := max(float32(0), r.h-actionsHeight-8)
	if remaining >= 220 {
		l.title = imguiBoardRect{r.x, headerY, r.w, 24}
		headerY += 28
		remaining -= 28
	}
	toolbarHeight := float32(40)
	if !l.wide {
		toolbarHeight += 38
	}
	if remaining >= toolbarHeight {
		l.rangeRow = imguiBoardRect{r.x, headerY, r.w, 32}
		if !l.wide {
			l.presetRow = imguiBoardRect{r.x, headerY + 38, r.w, 32}
		}
		headerY += toolbarHeight
		remaining -= toolbarHeight
	}
	if remaining < timelineHeaderHeight+12 || r.w < 180 {
		return l
	}
	labelWidth := min(float32(360), max(float32(142), r.w*.26))
	labelWidth = min(labelWidth, r.w*.45)
	plotX, plotWidth := r.x+labelWidth+1, r.w-labelWidth-1
	l.names = imguiBoardRect{r.x, headerY + timelineHeaderHeight, labelWidth, remaining - timelineHeaderHeight}
	l.axis = imguiBoardRect{plotX, headerY, plotWidth, timelineHeaderHeight}
	l.body = imguiBoardRect{plotX, l.names.y, plotWidth, l.names.h}
	return l
}

func (v *imguiView) drawTimelineToolbar(l timelineLayout, count int, from, to tasks.Day) {
	if l.title.h > 0 {
		export := timelineExportButtonRect(l)
		titleW := l.title.w
		if export.w > 0 {
			titleW = max(float32(0), export.x-l.title.x-8)
		}
		imguiBoardRect{l.title.x, l.title.y, titleW * .4, l.title.h}.text(tr("timeline.title"), ui.Ink, epFontSize, 0)
		imguiBoardRect{l.title.x + titleW*.4, l.title.y, titleW * .6, l.title.h}.text(tr("timeline.rangeSummary", count, timelineDayCount(from, to)), ui.MutedInk, epSmallFontSize, 1)
		if export.w > 0 {
			ui.Place(export.start())
			if ui.Button(tr("timeline.export")+"###timeline-export", export.w, ui.Link) {
				v.timelineExportDialog()
			}
			ui.Tip(tr("timeline.export.tip"))
		}
	}
	if l.rangeRow.h <= 0 || l.rangeRow.w < 112 {
		return
	}
	r := l.rangeRow
	navToday, navArrow, navGap := float32(70), float32(32), float32(6)
	if r.w < 440 {
		navToday = 32
	}
	if r.w < 180 {
		navArrow = max(float32(12), min(float32(24), (r.w-32)/3))
		navToday, navGap = navArrow, 4
	}
	navWidth := navToday + 2*navArrow + 2*navGap
	rangeMin := float32(50)
	if r.w < 180 {
		rangeMin = max(float32(0), r.w-navWidth-8)
	}
	rangeWidth := min(float32(250), max(rangeMin, r.w-navWidth-8))
	ui.Place(r.start())
	rangeLabel := string(from) + " – " + string(to)
	if rangeWidth < 140 {
		start, end := from.CalendarTime(), to.CalendarTime()
		switch {
		case start.Year() == end.Year() && start.Month() == end.Month():
			rangeLabel = fmt.Sprintf("%d/%d–%d", start.Month(), start.Day(), end.Day())
		case start.Year() == end.Year():
			rangeLabel = fmt.Sprintf("%d/%d–%d/%d", start.Month(), start.Day(), end.Month(), end.Day())
		default:
			rangeLabel = start.Format("06-01-02") + "–" + end.Format("06-01-02")
		}
	}
	if ui.Button(rangeLabel+"###timeline-range", rangeWidth, ui.Plain) {
		v.timelineRangeEditor()
	}
	ui.Tip(tr("timeline.rangeLabel") + " · " + tr("timeline.custom") + "\n" + string(from) + " – " + string(to) + "\n" + tr("timeline.wheelHint"))
	if l.wide {
		x := r.x + rangeWidth + 12
		width := min(float32(80), (r.w-rangeWidth-navWidth-40)/5)
		scale := v.effectiveTimelineAxisScale()
		for i := 0; i < int(timelineCustom); i++ {
			kind := ui.Plain
			period := timelineRangePeriod(i)
			if timelineAxisScaleForPeriod(period) == scale {
				kind = ui.SelectedTab
			}
			ui.Place(imguiBoardPoint(x, r.y))
			if ui.Button(tr(timelineUnitKeys[i])+"###timeline-preset/"+strconv.Itoa(i), width, kind) {
				v.setTimelineAxisScale(timelineAxisScaleForPeriod(period))
			}
			x += width + 4
		}
		imguiBoardRect{x, r.y, max(float32(0), r.x+r.w-navWidth-12-x), r.h}.text(tr("timeline.wheelHint"), ui.MutedInk, epSmallFontSize, 0)
	}
	x := r.x + r.w - navWidth
	for i, label := range []string{"‹", tr("common.today"), "›"} {
		width := navArrow
		if i == 1 {
			width = navToday
			if navToday == 32 {
				label = "•"
			}
		}
		ui.Place(imguiBoardPoint(x, r.y))
		if ui.Button(label+"###timeline-nav/"+strconv.Itoa(i), width, ui.Plain) {
			if i == 1 {
				v.setTimelinePage(v.a.today)
				v.timelineReveal = v.a.today
			} else {
				v.shiftTimelinePage(i - 1)
			}
		}
		ui.Tip(tr([]string{"timeline.previous", "timeline.today", "timeline.next"}[i]))
		x += width + navGap
	}
	if !l.wide && l.presetRow.h > 0 {
		r = l.presetRow
		// Keep all five view perspectives available in compact windows. The
		// range button above remains the way to pick a custom date range.
		presetWidth := min(float32(165), r.w)
		ui.Place(r.start())
		scale := v.effectiveTimelineAxisScale()
		active := int(scale) - 1
		if active < 0 || active >= int(timelineCustom) {
			active = 0
		}
		if ui.Combo("timeline-preset", tr(timelineUnitKeys[active]), presetWidth) {
			for i := 0; i < int(timelineCustom); i++ {
				if ui.Option(tr(timelineUnitKeys[i]), i == active) {
					v.setTimelineAxisScale(timelineAxisScaleForPeriod(timelineRangePeriod(i)))
				}
			}
			ui.EndCombo()
		}
	}
}

func (v *imguiView) drawBoardTimeline(r imguiBoardRect) int {
	v.pruneTimelineDisplayWidths()
	from, to := v.timelineRange()
	board := v.boardTimeline(from, to)
	l := layoutTimeline(r)
	ui.PushClipRect(r.start(), r.end())
	defer ui.PopClipRect()
	v.drawTimelineToolbar(l, len(board.rows), from, to)
	from, to = v.timelineRange()
	board = v.boardTimeline(from, to)
	if v.timelineDrag != nil {
		if _, found := board.rowByID[v.timelineDrag.ref.TaskID]; !found {
			v.timelineDrag = nil
		}
	}
	if l.body.w > 0 && l.body.h > 0 {
		v.drawTimelinePanes(l, board, from, to)
		board = v.boardTimeline(from, to)
	}
	if l.actions.h >= epControlHeight {
		v.drawBoardActions(l.actions, board.occurrences(), l.wrapActions)
	}
	v.drawTimelineUndo(l)
	return len(board.rows)
}

// drawTimelineUndo offers a one-shot reversal of the latest committed drag.
// It sits in the free space beside the action buttons, the compact preset row,
// or the third wrapped action row, depending on the available width.
func (v *imguiView) drawTimelineUndo(l timelineLayout) {
	if v.timelineUndoEntry() == nil {
		return
	}
	if !v.timelineUndoValid() {
		v.clearTimelineUndo()
		return
	}
	label := tr("timeline.undo")
	width := min(float32(120), max(float32(56), ui.TextSize(label, epFontSize).X+28))
	var r imguiBoardRect
	switch {
	case l.wrapActions:
		if l.actions.h < 3*epControlHeight+16 {
			return
		}
		r = imguiBoardRect{l.actions.x, l.actions.y + 2*(epControlHeight+8), min(width, l.actions.w), epControlHeight}
	case l.wide:
		if l.actions.w < 760 {
			return
		}
		r = imguiBoardRect{l.actions.x + l.actions.w - width, l.actions.y, width, epControlHeight}
	default:
		if l.presetRow.h <= 0 || l.presetRow.w < 200 {
			return
		}
		r = imguiBoardRect{l.presetRow.x + l.presetRow.w - width, l.presetRow.y, width, l.presetRow.h}
	}
	ui.Place(r.start())
	if ui.Button(label+"###timeline-undo", r.w, ui.Link) {
		v.cancelClick()
		v.undoLastTimelineDrag()
	}
}

// Caption overflow extends scrollable blank space, never the date range.
func (v *imguiView) timelineContentWidth(board *imguiBoardTimeline, from, to tasks.Day, chartWidth, dayWidth float32) float32 {
	return v.timelineContentWidthGeom(board, timelineGeometry{unit: timelineScaleDay, from: from, to: to, cells: timelineDayCount(from, to), dayWidth: dayWidth})
}

func (v *imguiView) timelineContentWidthGeom(board *imguiBoardTimeline, g timelineGeometry) float32 {
	chartWidth := g.chartWidth()
	width := chartWidth
	for _, item := range board.items {
		if bar, ok := g.barRect(imguiBoardRect{0, 0, chartWidth, timelineRowHeight}, item); ok {
			display := v.timelineDisplayRect(bar, item)
			if drag := v.timelineDrag; drag != nil && drag.kind == timelineResizeDisplay && drag.ref == item.Ref() {
				// Retain the original scroll limit until release so a shrinking
				// preview cannot clamp ScrollX and cancel its own gesture.
				display.w = max(display.w, drag.originalWidth)
			}
			if display.w > bar.w {
				width = max(width, display.x+display.w+4)
			}
		}
	}
	return width
}

// timelineRangeGeometry builds the cell geometry for the current view unit:
// one cell per day, week, month, quarter or year. A single-day range in day
// view uses the hourly time axis; multi-cell ranges trim leading empty cells.
// The stored range is never changed.
func (v *imguiView) timelineRangeGeometry(board *imguiBoardTimeline, from, to tasks.Day) timelineGeometry {
	unit := timelineCellUnit(v.effectiveTimelineAxisScale())
	hourly := unit == timelineScaleDay && timelineDayCount(from, to) == 1
	displayFrom := timelineDisplayStart(board, from, to, unit, hourly)
	cells := timelineCellCount(unit, displayFrom, to)
	return timelineGeometry{unit: unit, from: displayFrom, to: to, rangeFrom: from, cells: cells, hourly: hourly}
}

func (v *imguiView) drawTimelinePanes(l timelineLayout, board *imguiBoardTimeline, from, to tasks.Day) {
	if timelineDayCount(from, to) <= 0 {
		return
	}
	g := v.timelineRangeGeometry(board, from, to)
	// Reserve the possible scrollbar during text measurement, so its appearance
	// cannot cause a width/height feedback loop. Horizontal panning never changes
	// wrapping; child text stays within the visible part of its owning task cell.
	textWidth := max(float32(1), l.body.w-ui.ScrollbarSize()-60)
	var adaptive *timelineAdaptiveLayoutCache
	if v.a.state.Settings.TimelineAdaptive {
		adaptive = v.measureTimelineAdaptiveGeom(board, g, textWidth)
	}
	var dayWidth, fitWidth, chartWidth, contentWidth, contentHeight float32
	var wheelViewport ui.Vec
	measure := func() {
		// A horizontal scrollbar can itself require a vertical scrollbar. Child
		// heights also depend on the cell width, so settle both before using the fit.
		verticalOverflow := timelineHasVerticalOverflow(board.contentHeight, l.body.h)
		for attempt := 0; attempt < 3; attempt++ {
			available := l.body.w
			if verticalOverflow {
				available -= ui.ScrollbarSize()
			}
			fitWidth = max(float32(0), available-.5) / float32(g.cells)
			dayWidth = timelineDayWidthForView(v.timelineDayWidth, fitWidth)
			if adaptive != nil && v.timelineDayWidth <= 0 {
				dayWidth = max(dayWidth, adaptive.preferredDayWidth)
			}
			g.dayWidth = dayWidth
			chartWidth = dayWidth * float32(g.cells)
			if adaptive != nil {
				v.layoutTimelineAdaptiveCellsGeom(board, adaptive, l.names.w, g)
			} else {
				board.layoutCellsGeom(textWidth, g)
			}
			contentHeight = board.contentHeight
			contentWidth = v.timelineContentWidthGeom(board, g)
			horizontalOverflow := ui.QuantizedPixels(contentWidth) > ui.QuantizedPixels(available)
			needsVertical := timelineHasVerticalOverflow(contentHeight, l.body.h)
			if horizontalOverflow && timelineHasVerticalOverflow(contentHeight, l.body.h-ui.ScrollbarSize()) {
				needsVertical = true
			}
			wheelViewport = ui.Vec{X: max(float32(0), available), Y: l.body.h}
			if horizontalOverflow {
				wheelViewport.Y = max(float32(0), wheelViewport.Y-ui.ScrollbarSize())
			}
			if needsVertical == verticalOverflow {
				break
			}
			verticalOverflow = needsVertical
		}
	}
	measure()
	if len(v.modals) == 0 && v.alert == nil {
		mouse := ui.MousePos()
		region := timelineWheelRegionAt(mouse.X, mouse.Y, l.axis.x, l.axis.y, l.body.y, wheelViewport.X, wheelViewport.Y)
		if region != timelineWheelOutside {
			input := ui.TimelineWheel(l.axis.start(), ui.Vec{X: l.body.x + wheelViewport.X, Y: l.body.y + wheelViewport.Y}, wheelViewport)
			motion := routeTimelineWheel(input.Delta.X, input.Delta.Y, input.Ctrl, input.Shift, region)
			oldDayWidth := dayWidth
			cancelGesture := func() {
				if v.timelineDrag != nil || v.timelineChildGesture != nil {
					ui.ClearActive() // A navigation gesture must not release as a task click.
				}
				v.timelineDrag = nil
				if v.timelineChildGesture != nil {
					v.timelineChildGesture.canceled = true
				}
				v.cancelClick()
			}
			if motion.zoom != 0 {
				if width := timelineZoomWidth(dayWidth, fitWidth, motion.zoom); width != dayWidth {
					v.timelineDayWidth = width
					measure()
					v.timelineScrollX = timelineZoomScrollX(v.timelineScrollX, mouse.X-l.body.x, oldDayWidth, dayWidth, contentWidth, wheelViewport.X)
					// Any pixel-to-date gesture belongs to the old geometry.
					cancelGesture()
					v.timelineScrollReset = true
				}
			}
			if motion.horizontal != 0 || motion.vertical != 0 {
				x := timelineClampScroll(v.timelineScrollX-motion.horizontal*input.Step.X, contentWidth, wheelViewport.X)
				y := timelineClampScroll(v.timelineScrollY-motion.vertical*input.Step.Y, contentHeight, wheelViewport.Y)
				if x != v.timelineScrollX || y != v.timelineScrollY {
					cancelGesture()
				}
				v.timelineScrollX, v.timelineScrollY = x, y
				v.timelineScrollReset = true
			}
		}
	}
	// A body shorter than one task row cannot show a scrolled list normally;
	// collapse the leading category header so the first task remains clickable.
	headerShift := board.shortBodyShift(l.body.h)
	languageID := language().ID()
	scale := g.unit
	hourTicks := g.hourly
	if len(board.axisMajor) == 0 || board.axisDayWidth != dayWidth || board.axisLanguage != languageID ||
		board.axisScale != scale || board.axisHourly != hourTicks || board.axisFrom != g.from || board.axisCells != g.cells {
		board.axisMajor, board.axisMinor = g.axisTicks()
		board.axisDayWidth, board.axisLanguage, board.axisScale = dayWidth, languageID, scale
		board.axisHourly, board.axisFrom, board.axisCells = hourTicks, g.from, g.cells
	}
	// A resize during a drag invalidates its pixel/day mapping. Cancel instead
	// of committing an unintended schedule change on mouse release.
	if drag := v.timelineDrag; drag != nil && drag.dayWidth != dayWidth {
		if drag.kind == timelineResizeDisplay {
			// A title can add a scrollbar mid-gesture. Its width is measured
			// in pixels and has no date mapping to invalidate.
			drag.dayWidth = dayWidth
		} else {
			v.timelineDrag = nil
		}
	}
	v.timelineRenderedDayWidth = dayWidth
	if day := v.timelineReveal; day != "" && day >= g.from && day <= g.to {
		// Navigation must reveal the chosen date, not just its containing period.
		// Wait for the new range, zoom and scrollbar geometry before centering it.
		center := (float32(timelineCellIndexOf(g.unit, g.from, day)) + .5) * dayWidth
		v.timelineScrollX = timelineClampScroll(center-wheelViewport.X/2, contentWidth, wheelViewport.X)
		v.timelineScrollReset = true
	}
	if v.timelineScrollReset {
		ui.SetNextScroll(ui.Vec{X: v.timelineScrollX, Y: v.timelineScrollY})
	}
	ui.SetNextContentSize(ui.Vec{X: contentWidth, Y: contentHeight})
	ui.Place(l.body.start())
	viewport := l.body.size()
	// Route all wheel axes ourselves. NoScrollWithMouse also keeps ImGui's
	// Shift axis swap from running before this frame's draw; scrollbars remain native.
	if ui.Child("timeline-bars", l.body.size(), ui.ChildHorizontal|ui.ChildManualWheel) {
		viewport = ui.Viewport()
		scroll := ui.Scroll()
		// Observe scrolling even when it culls the pressed child's whole cell.
		// Its handler cannot cancel the gesture while that cell is not drawn.
		if gesture := v.timelineChildGesture; gesture != nil && (scroll != gesture.scroll || ui.PointerCanceled()) {
			gesture.canceled = true
		}
		// Scrolling during a schedule drag changes the content-to-pointer
		// mapping. Cancel the gesture rather than committing unintended dates.
		if v.timelineDrag != nil && scroll.X != v.timelineScrollX {
			v.timelineDrag = nil
			v.cancelClick()
		}
		v.timelineScrollX, v.timelineScrollY, v.timelineScrollReset = scroll.X, scroll.Y, false
		v.timelineReveal = ""
		// Collapsing the header only makes sense at the top of the list.
		shift := headerShift
		if scroll.Y != 0 {
			shift = 0
		}
		origin := ui.Cursor()
		ui.Content(ui.Vec{X: contentWidth, Y: contentHeight})
		shifted := imguiBoardRect{origin.X, origin.Y - shift, chartWidth, max(contentHeight, viewport.Y+shift)}
		v.drawTimelineGridGeom(shifted, g, board.cells, board.axisMajor, board.axisMinor)
		// Blank space keeps the guide; each task redraws it after its group
		// wash, then paints its opaque labels on top so glyphs stay readable.
		v.drawTimelineTodayGeom(shifted, g)
		firstRow, lastRow := board.visibleCellsShifted(scroll.Y, viewport.Y, shift)
		dragVisible := false
		for index := firstRow; index < lastRow; index++ {
			line, cell := board.lines[index], board.cells[index]
			y := origin.Y + cell.top - shift
			rowRect := imguiBoardRect{origin.X, y, chartWidth, cell.height}
			if line.isCategory {
				rowRect.box(ui.Field, ui.NoColor, 0)
				rowRect.bottomRule(ui.LightBorder)
				continue
			}
			row := board.rows[board.rowByID[line.taskID]]
			if v.selected.TaskID == line.taskID && len(row.task.Subtasks) == 0 {
				rowRect.box(ui.AccentSoft, ui.NoColor, 0)
			}
			if v.timelineDrag != nil && v.timelineDrag.ref.TaskID == line.taskID {
				dragVisible = true
				if v.timelineDrag.barY != rowRect.y || v.timelineDrag.barH != cell.parentHeight() {
					v.timelineDrag = nil
					v.cancelClick()
				}
			}
			v.drawTimelineTaskCellGeom(rowRect, cell, row, g, l.body.x+30, board.cellTextWidth)
			// A press can start a drag while drawing this visible cell. It must
			// not be mistaken for an existing drag whose row was scrolled away.
			if v.timelineDrag != nil && v.timelineDrag.ref.TaskID == line.taskID {
				dragVisible = true
			}
		}
		if v.timelineDrag != nil && !dragVisible {
			v.timelineDrag = nil
		}
		v.finishTimelineDrag()
	}
	ui.EndChild()
	// Visible child handlers have already processed release. A culled child
	// cannot activate, and must not retain a gesture after the button is up.
	if !ui.MouseDown() {
		v.timelineChildGesture = nil
	}
	// The bars are the single scroll source. Mirror X in the date axis and Y
	// in the fixed name column in the same frame, using the clamped offsets.
	if viewport.X > 0 {
		ui.Place(l.axis.start())
		ui.SetNextScroll(ui.Vec{X: v.timelineScrollX})
		ui.SetNextContentSize(ui.Vec{X: contentWidth, Y: timelineHeaderHeight})
		if ui.Child("timeline-date-axis", ui.Vec{X: viewport.X, Y: l.axis.h}, ui.ChildNoScroll) {
			origin := ui.Cursor()
			ui.Content(ui.Vec{X: contentWidth, Y: timelineHeaderHeight})
			v.drawTimelineAxisGeom(imguiBoardRect{origin.X, origin.Y, chartWidth, timelineHeaderHeight}, g, l.axis.x, viewport.X, board.axisMajor, board.axisMinor)
		}
		ui.EndChild()
	}
	head := imguiBoardRect{l.names.x, l.axis.y, l.names.w, l.axis.h}
	head.box(ui.Field, ui.NoColor, 0)
	head.inset(12, 0).text(tr("timeline.taskColumn"), ui.MutedInk, epSmallFontSize, 0)
	head.bottomRule(ui.Divider)
	if viewport.Y > 0 {
		ui.Place(l.names.start())
		ui.SetNextContentSize(ui.Vec{Y: contentHeight})
		ui.SetNextScroll(ui.Vec{Y: v.timelineScrollY})
		if ui.Child("timeline-names", ui.Vec{X: l.names.w, Y: viewport.Y}, ui.ChildNoScroll) {
			origin := ui.Cursor()
			ui.Content(ui.Vec{Y: contentHeight})
			first, last := board.visibleCellsShifted(v.timelineScrollY, viewport.Y, headerShift)
			for index := first; index < last; index++ {
				cell := board.cells[index]
				shift := headerShift
				if v.timelineScrollY != 0 {
					shift = 0
				}
				rect := imguiBoardRect{origin.X, origin.Y + cell.top - shift, l.names.w, cell.height}
				v.drawTimelineName(rect, board, board.lines[index], l.names.y)
			}
		}
		ui.EndChild()
	}
	imguiBoardRect{l.body.x - 1, l.axis.y, 1, l.axis.h + viewport.Y}.box(ui.Divider, ui.NoColor, 0)
	if len(board.rows) == 0 {
		imguiBoardRect{l.body.x, l.body.y, viewport.X, viewport.Y}.text(tr("timeline.empty"), ui.MutedInk, epFontSize, .5)
	}
}

func (v *imguiView) drawTimelineName(row imguiBoardRect, board *imguiBoardTimeline, line imguiTimelineLine, visibleTop float32) {
	if line.isCategory {
		row.box(ui.Field, ui.NoColor, 0)
		label := line.category
		if line.categoryID == "" {
			label = tr("category.uncategorized")
		}
		row.inset(12, 0).text(label, ui.Ink, epSmallFontSize, 0)
		row.bottomRule(ui.LightBorder)
		return
	}
	taskRow := board.rows[board.rowByID[line.taskID]]
	item := taskRow.anchor
	if v.selected.TaskID == line.taskID {
		for _, candidate := range taskRow.items {
			if candidate.Ref() == v.selected {
				item = candidate.Occurrence
				break
			}
		}
	}
	ui.Place(row.start())
	hit := ui.Hit("timeline-name/"+imguiBoardIDs.Replace(line.taskID), row.size())
	v.handleBoardRow(item, hit)
	rgb := v.a.state.Color(taskRow.task.ColorID).RGB
	bg := ui.Panel
	if len(taskRow.task.Subtasks) > 0 {
		amount := float32(.98)
		if v.selected.TaskID == line.taskID {
			amount = .95
		} else if hit.Hovered {
			amount = .96
		}
		bg = blendTimeline(rgb, ui.ResolvePaint(ui.Panel), amount)
	} else if v.selected.TaskID == line.taskID {
		bg = ui.AccentSoft
	} else if hit.Hovered {
		bg = ui.HoverFill
	}
	row.box(bg, ui.NoColor, 0)
	status, mixed := timelineRowStatus(taskRow.items)
	if len(taskRow.items) == 0 {
		status = item.Status
	}
	if v.a.state.Settings.TimelineAdaptive {
		statusLabel := statusText(status)
		if mixed {
			statusLabel = tr("timeline.mixedStatus")
		}
		drawTimelineAdaptiveName(row, visibleTop, taskRow.task, status, mixed, rgb, bg, statusLabel)
		if hit.Hovered {
			ui.Tip(taskRow.task.Title + "\n" + statusLabel)
		}
		row.bottomRule(ui.LightBorder)
		return
	}
	// Keep the parent's name readable while scrolling through a tall group,
	// without moving any of its bars or its name-cell hit region.
	labelY := min(max(row.y, visibleTop), row.y+row.h-timelineRowHeight)
	// The title gets almost all the column; status is a quiet second line, not
	// a permanently reserved 72px column that truncates long task names.
	label := imguiBoardRect{row.x + 30, labelY + 2, max(float32(0), row.w-40), 20}
	// Center the 10px status marker on the title, not the two-line label block.
	timelineBoardTaskMarker(row.x+12, label.y+(label.h-10)/2, status, mixed, rgb, bg)
	if !mixed && status == tasks.Done {
		ui.StruckTextAt(label.start(), label.end(), taskRow.task.Title, ui.MutedInk, epFontSize)
	} else {
		label.text(taskRow.task.Title, ui.Ink, epFontSize, 0)
	}
	statusLabel := statusText(status)
	if mixed {
		statusLabel = tr("timeline.mixedStatus")
	}
	imguiBoardRect{label.x, labelY + 20, label.w, 16}.text(statusLabel, ui.MutedInk, 10, 0)
	if hit.Hovered {
		ui.Tip(taskRow.task.Title + "\n" + statusLabel)
	}
	row.bottomRule(ui.LightBorder)
}

// timelineBoardTaskMarker draws the row status icon. Mixed rows have no single
// status, so they get a half-filled circle instead of a pending ring that would
// contradict the "mixed" label beside it.
func timelineBoardTaskMarker(x, y float32, status tasks.Status, mixed bool, edge, bg uint32) uint32 {
	if !mixed {
		return imguiBoardTaskMarker(x, y, status, edge, bg)
	}
	imguiBoardRect{x, y, 10, 10}.box(bg, edge, 5)
	// Left half filled: a distinct icon that reads as "partly done".
	imguiBoardRect{x + 3, y + 3, 2, 4}.box(ui.TextColor, ui.NoColor, 1)
	return ui.TextColor
}

type timelineTick struct {
	// offset and span are in day units. Hourly day-view ticks use fractions
	// of a day (for example 6:00 is offset 0.25 with span 1/24).
	offset, span float32
	label        string
	major        bool
}

// Tick density for the automatic perspective is based only on actual geometry.
// Long ranges skip weeks/days instead of drawing thousands of illegible labels
// and grid lines.
func timelineTicks(from tasks.Day, days int, dayWidth float32) (major, minor []timelineTick) {
	return timelineTicksForScale(from, days, dayWidth, timelineScaleAuto)
}

// timelineTicksForScale builds the two-row date axis. An explicit perspective
// (day/week/month/quarter/year) fixes the granularity regardless of day width;
// timelineScaleAuto keeps the geometry-based density.
func timelineTicksForScale(from tasks.Day, days int, dayWidth float32, scale timelineViewScale) (major, minor []timelineTick) {
	unit := int(scale) - 1 // 0 day, 1 week, 2 month, 3 quarter, 4 year.
	if scale == timelineScaleAuto || unit < 0 || unit > 4 {
		monthWidth := dayWidth * 30
		majorUnit := 0 // months
		if monthWidth < 70 {
			majorUnit = 1
		} // quarters
		if monthWidth*3 < 70 {
			majorUnit = 2
		} // years
		groups := []timelineTick{}
		for offset := 0; offset < days; offset++ {
			d := from.Add(offset).CalendarTime()
			boundary := d.Day() == 1
			label := fmt.Sprintf("%04d · %s", d.Year(), tr("month."+strconv.Itoa(int(d.Month()))))
			if majorUnit == 1 {
				boundary = boundary && (int(d.Month())-1)%3 == 0
				label = fmt.Sprintf("%04d · Q%d", d.Year(), (int(d.Month())-1)/3+1)
			}
			if majorUnit == 2 {
				boundary = boundary && d.Month() == 1
				label = strconv.Itoa(d.Year())
			}
			if offset == 0 || boundary {
				groups = append(groups, timelineTick{offset: float32(offset), label: label, major: true})
			}
		}
		for i := range groups {
			end := float32(days)
			if i+1 < len(groups) {
				end = groups[i+1].offset
			}
			groups[i].span = end - groups[i].offset
		}
		major = groups
		stride := 1
		if dayWidth < 46 {
			stride = 7
		}
		if dayWidth*7 < 42 {
			stride = 30
		}
		if stride == 30 && monthWidth < 30 {
			stride = 90
		}
		if stride == 90 && monthWidth*3 < 35 {
			stride = 365
		}
		for offset := 0; offset < days; offset++ {
			d := from.Add(offset).CalendarTime()
			show := offset == 0
			label := strconv.Itoa(d.Day())
			switch stride {
			case 1:
				show = true
				label = fmt.Sprintf("%02d %s", d.Day(), shortWeekday(tasks.WeekdayIndex(d)))
			case 7:
				show = show || tasks.WeekdayIndex(d) == 0
				label = fmt.Sprintf("%02d/%02d", d.Month(), d.Day())
			case 30:
				show = show || d.Day() == 1
				if int(d.Month()) == 1 {
					// A new year starts with a year label so cross-year ranges
					// read 11, 12, 2026, 02 instead of an ambiguous 01.
					label = strconv.Itoa(d.Year())
				} else {
					label = fmt.Sprintf("%02d", d.Month())
				}
			case 90:
				show = show || (d.Day() == 1 && (int(d.Month())-1)%3 == 0)
				label = fmt.Sprintf("Q%d", (int(d.Month())-1)/3+1)
			case 365:
				show = show || (d.Day() == 1 && d.Month() == 1)
				label = strconv.Itoa(d.Year())
			}
			if show {
				minor = append(minor, timelineTick{offset: float32(offset), label: label})
			}
		}
		for i := range minor {
			end := float32(days)
			if i+1 < len(minor) {
				end = minor[i+1].offset
			}
			minor[i].span = end - minor[i].offset
		}
		return
	}
	// Explicit perspective: the upper row groups by a coarser unit, the lower
	// row shows the selected unit. Labels are compact because the cell width is
	// controlled by the user's zoom, not by tick density.
	groups := []timelineTick{}
	for offset := 0; offset < days; offset++ {
		d := from.Add(offset).CalendarTime()
		boundary := false
		label := ""
		switch unit {
		case 0, 1: // day/week: months on top
			boundary = d.Day() == 1
			label = fmt.Sprintf("%04d · %s", d.Year(), tr("month."+strconv.Itoa(int(d.Month()))))
		default: // month/quarter/year: years on top
			boundary = d.Day() == 1 && d.Month() == 1
			label = strconv.Itoa(d.Year())
		}
		if offset == 0 || boundary {
			groups = append(groups, timelineTick{offset: float32(offset), label: label, major: true})
		}
	}
	for i := range groups {
		end := float32(days)
		if i+1 < len(groups) {
			end = groups[i+1].offset
		}
		groups[i].span = end - groups[i].offset
	}
	major = groups
	for offset := 0; offset < days; offset++ {
		d := from.Add(offset).CalendarTime()
		show := offset == 0
		label := ""
		switch unit {
		case 0:
			show = true
			label = fmt.Sprintf("%02d %s", d.Day(), shortWeekday(tasks.WeekdayIndex(d)))
		case 1:
			show = show || tasks.WeekdayIndex(d) == 0
			label = fmt.Sprintf("%02d/%02d", d.Month(), d.Day())
		case 2:
			show = show || d.Day() == 1
			label = fmt.Sprintf("%02d", d.Month())
		case 3:
			show = show || (d.Day() == 1 && (int(d.Month())-1)%3 == 0)
			label = fmt.Sprintf("Q%d", (int(d.Month())-1)/3+1)
		case 4:
			show = show || (d.Day() == 1 && d.Month() == 1)
			label = strconv.Itoa(d.Year())
		}
		if show {
			minor = append(minor, timelineTick{offset: float32(offset), label: label})
		}
	}
	for i := range minor {
		end := float32(days)
		if i+1 < len(minor) {
			end = minor[i+1].offset
		}
		minor[i].span = end - minor[i].offset
	}
	return
}

func (v *imguiView) drawTimelineAxis(r imguiBoardRect, from tasks.Day, days int, dayWidth, viewportLeft, viewportWidth float32, major, minor []timelineTick) {
	v.drawTimelineAxisGeom(r, timelineGeometry{unit: timelineScaleDay, from: from, to: from.Add(days - 1), cells: days, dayWidth: dayWidth}, viewportLeft, viewportWidth, major, minor)
}

func (v *imguiView) drawTimelineAxisGeom(r imguiBoardRect, g timelineGeometry, viewportLeft, viewportWidth float32, major, minor []timelineTick) {
	r.box(ui.Field, ui.NoColor, 0)
	for _, tick := range major {
		x, w := r.x+tick.offset*g.dayWidth, tick.span*g.dayWidth
		imguiBoardRect{x + 5, r.y + 1, max(float32(0), w-10), 23}.text(tick.label, ui.Ink, epSmallFontSize, .5)
		imguiBoardRect{x, r.y, 1, r.h}.box(ui.Divider, ui.NoColor, 0)
	}
	for _, tick := range minor {
		x, w := r.x+tick.offset*g.dayWidth, tick.span*g.dayWidth
		imguiBoardRect{x + 4, r.y + 25, max(float32(0), w-8), 23}.text(tick.label, ui.MutedInk, epSmallFontSize, .5)
	}
	// Only day cells can place today on the axis; coarser views have no today
	// marker at all.
	if g.showsTodayMarker() && v.a.today >= g.from && timelineDayCount(g.from, v.a.today) <= g.cells {
		x := r.x + float32(timelineDayCount(g.from, v.a.today)-1)*g.dayWidth + g.dayWidth/2
		if x >= viewportLeft && x < viewportLeft+viewportWidth {
			badge := imguiBoardRect{min(max(x-24, viewportLeft), viewportLeft+viewportWidth-48), r.y + 27, 48, 20}
			badge.box(ui.AccentSoft, ui.NoColor, 4)
			badge.text(tr("common.today"), ui.AccentText, epSmallFontSize, .5)
		}
	}
	r.bottomRule(ui.Divider)
}

func (v *imguiView) drawTimelineGrid(r imguiBoardRect, from tasks.Day, days int, dayWidth float32, cells []timelineCell, major, minor []timelineTick) {
	v.drawTimelineGridGeom(r, timelineGeometry{unit: timelineScaleDay, from: from, to: from.Add(days - 1), cells: days, dayWidth: dayWidth}, cells, major, minor)
}

func (v *imguiView) drawTimelineGridGeom(r imguiBoardRect, g timelineGeometry, cells []timelineCell, major, minor []timelineTick) {
	if !g.hourly && timelineCellUnit(g.unit) == timelineScaleDay && (g.dayWidth >= 18 || v.timelineExportPainting) {
		for offset := 0; offset < g.cells; offset++ {
			d := g.from.Add(offset).CalendarTime()
			if tasks.WeekdayIndex(d) >= 5 {
				imguiBoardRect{r.x + float32(offset)*g.dayWidth, r.y, g.dayWidth, r.h}.box(blendTimeline(ui.ResolvePaint(ui.Panel), ui.ResolvePaint(ui.Field), .5), ui.NoColor, 0)
			}
		}
	}
	if g.hourly {
		// Hourly day view: hour lines when each hour has room, otherwise only
		// the labeled ticks. The day's left edge always gets a divider.
		hourWidth := g.dayWidth / 24
		if hourWidth >= 12 || v.timelineExportPainting {
			for hour := 0; hour < 24; hour++ {
				x := float32(hour) * hourWidth
				ink := ui.LightBorder
				if hour == 0 {
					ink = ui.Divider
				}
				imguiBoardRect{r.x + x, r.y, 1, r.h}.box(ink, ui.NoColor, 0)
			}
		} else {
			imguiBoardRect{r.x, r.y, 1, r.h}.box(ui.Divider, ui.NoColor, 0)
		}
	} else {
		for _, group := range [][]timelineTick{minor, major} {
			for _, tick := range group {
				x := tick.offset * g.dayWidth
				ink := ui.LightBorder
				if tick.major {
					ink = ui.Divider
				}
				imguiBoardRect{r.x + x, r.y, 1, r.h}.box(ink, ui.NoColor, 0)
			}
		}
	}
	imguiBoardRect{r.x, r.y, r.w, 1}.box(ui.LightBorder, ui.NoColor, 0)
	for _, cell := range cells {
		imguiBoardRect{r.x, r.y + cell.top + cell.height - 1, r.w, 1}.box(ui.LightBorder, ui.NoColor, 0)
	}
}

func (v *imguiView) drawTimelineToday(r imguiBoardRect, from tasks.Day, days int, dayWidth float32) {
	v.drawTimelineTodayGeom(r, timelineGeometry{unit: timelineScaleDay, from: from, to: from.Add(days - 1), cells: days, dayWidth: dayWidth})
}

func (v *imguiView) drawTimelineTodayGeom(r imguiBoardRect, g timelineGeometry) {
	if !g.showsTodayMarker() || v.a.today < g.from {
		return
	}
	offset := timelineDayCount(g.from, v.a.today) - 1
	if offset < 0 || offset >= g.cells {
		return
	}
	imguiBoardRect{r.x + (float32(offset)+.5)*g.dayWidth, r.y, 2, r.h}.box(ui.Accent, ui.NoColor, 0)
}
