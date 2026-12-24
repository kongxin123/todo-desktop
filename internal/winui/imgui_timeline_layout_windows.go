//go:build cgo

package winui

import (
	"fmt"
	"math"
	"strconv"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

var timelineScaleKeys = [...]string{"timeline.zoom.week", "timeline.zoom.month", "timeline.zoom.quarter", "timeline.zoom.year"}
var timelinePresetKeys = [...]string{"timeline.preset.week", "timeline.preset.month", "timeline.preset.quarter", "timeline.preset.year", "timeline.custom"}

type timelineLayout struct {
	title, rangeRow, scaleRow, names, axis, body, actions imguiBoardRect
	wide                                                  bool
	wrapActions                                           bool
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
	if remaining >= 80 {
		l.rangeRow = imguiBoardRect{r.x, headerY, r.w, 32}
		l.scaleRow = imguiBoardRect{r.x, headerY + 38, r.w, 32}
		headerY += 78
		remaining -= 78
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
		imguiBoardRect{l.title.x, l.title.y, l.title.w * .4, l.title.h}.text(tr("timeline.title"), ui.Ink, epFontSize, 0)
		imguiBoardRect{l.title.x + l.title.w*.4, l.title.y, l.title.w * .6, l.title.h}.text(tr("timeline.rangeSummary", count, timelineDayCount(from, to)), ui.MutedInk, epSmallFontSize, 1)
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
	ui.Tip(tr("timeline.rangeLabel") + " · " + tr("timeline.custom") + "\n" + string(from) + " – " + string(to))
	if l.wide {
		x := r.x + rangeWidth + 12
		width := min(float32(96), (r.w-rangeWidth-navWidth-36)/4)
		for i := 0; i < 4; i++ {
			kind := ui.Plain
			if timelineZoom(i) == v.timelinePeriod {
				kind = ui.SelectedTab
			}
			ui.Place(imguiBoardPoint(x, r.y))
			if ui.Button(tr(timelinePresetKeys[i])+"###timeline-preset/"+strconv.Itoa(i), width, kind) {
				v.setTimelinePreset(timelineZoom(i))
			}
			x += width + 4
		}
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
			} else {
				v.shiftTimelinePage(i - 1)
			}
		}
		ui.Tip(tr([]string{"timeline.previous", "timeline.today", "timeline.next"}[i]))
		x += width + navGap
	}
	r = l.scaleRow
	if l.wide {
		imguiBoardRect{r.x, r.y, 72, r.h}.text(tr("timeline.granularity"), ui.MutedInk, epSmallFontSize, 0)
		x = r.x + 76
		for i, key := range timelineScaleKeys {
			kind := ui.Plain
			if timelineZoom(i) == v.timelineZoom && !v.timelineFit {
				kind = ui.SelectedTab
			}
			ui.Place(imguiBoardPoint(x, r.y))
			if ui.Button(tr(key)+"###timeline-zoom/"+strconv.Itoa(i), 66, kind) {
				v.setTimelineZoom(timelineZoom(i))
			}
			x += 70
		}
	} else {
		// Compact comboboxes retain every option at high DPI and on small screens.
		presetWidth := max(float32(12), min(float32(165), (r.w-24)*.32))
		scaleWidth := max(float32(12), min(float32(150), (r.w-24)*.28))
		ui.Place(r.start())
		period := min(int(v.timelinePeriod), len(timelinePresetKeys)-1)
		openCustom := false
		if ui.Combo("timeline-preset", tr(timelinePresetKeys[period]), presetWidth) {
			for i, key := range timelinePresetKeys {
				if ui.Option(tr(key), i == period) {
					if i == int(timelineCustom) {
						openCustom = true
					} else {
						v.setTimelinePreset(timelineZoom(i))
					}
				}
			}
			ui.EndCombo()
		}
		if openCustom {
			v.timelineRangeEditor()
		}
		x = r.x + presetWidth + 8
		ui.Place(imguiBoardPoint(x, r.y))
		if ui.Combo("timeline-granularity", tr("timeline.granularity")+" · "+tr(timelineScaleKeys[min(int(v.timelineZoom), 3)]), scaleWidth) {
			for i, key := range timelineScaleKeys {
				if ui.Option(tr(key), timelineZoom(i) == v.timelineZoom && !v.timelineFit) {
					v.setTimelineZoom(timelineZoom(i))
				}
			}
			ui.EndCombo()
		}
		x += scaleWidth + 8
	}
	fitWidth := min(float32(122), max(float32(12), r.x+r.w-x))
	ui.Place(imguiBoardPoint(x, r.y))
	kind := ui.Plain
	if v.timelineFit {
		kind = ui.SelectedTab
	}
	if ui.Button(tr("timeline.fit")+"###timeline-fit", fitWidth, kind) {
		v.cancelClick()
		v.timelineDrag = nil
		v.timelineFit, v.timelineScrollX, v.timelineScrollReset = true, 0, true
	}
	ui.Tip(tr("timeline.fitHint"))
	if l.wide {
		x += fitWidth + 16
		imguiBoardRect{x, r.y, max(float32(0), r.x+r.w-x), r.h}.text(tr("timeline.dragHint"), ui.MutedInk, epSmallFontSize, 0)
	}
}

func (v *imguiView) drawBoardTimeline(r imguiBoardRect) int {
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
	return len(board.rows)
}

func (v *imguiView) drawTimelinePanes(l timelineLayout, board *imguiBoardTimeline, from, to tasks.Day) {
	days := timelineDayCount(from, to)
	contentHeight := float32(len(board.lines)) * timelineRowHeight
	dayWidth := timelineScaleWidth(v.timelineZoom)
	// Reserve only an actual, DPI-rounded vertical scrollbar, not a guessed gutter.
	available := l.body.w
	if timelineHasVerticalOverflow(contentHeight, l.body.h) {
		available -= ui.ScrollbarSize()
	}
	if v.timelineFit {
		dayWidth = max(float32(.02), (available-.5)/float32(days))
	}
	// Preserve the selected pixels/day when the range is long, but avoid
	// collapsing a short range to a narrow strip (for example a week at yearly
	// zoom, where seven days would otherwise occupy only 21px). This expands
	// only the visible mapping; it never changes the date range or zoom.
	if !v.timelineFit && days > 0 && dayWidth*float32(days) < available {
		dayWidth = available / float32(days)
	}
	chartWidth := float32(days) * dayWidth
	if len(board.axisMajor) == 0 || board.axisDayWidth != dayWidth || board.axisZoom != v.timelineZoom || board.axisLanguage != language().ID() {
		board.axisMajor, board.axisMinor = timelineTicks(from, days, dayWidth, v.timelineZoom)
		board.axisDayWidth, board.axisZoom, board.axisLanguage = dayWidth, v.timelineZoom, language().ID()
	}
	// A resize during a drag invalidates its pixel/day mapping. Cancel instead
	// of committing an unintended schedule change on mouse release.
	if v.timelineDrag != nil && v.timelineDrag.dayWidth != dayWidth {
		v.timelineDrag = nil
	}
	v.timelineRenderedDayWidth = dayWidth
	if v.timelineScrollReset {
		ui.SetNextScroll(ui.Vec{X: v.timelineScrollX, Y: v.timelineScrollY})
	}
	ui.SetNextContentSize(ui.Vec{X: chartWidth, Y: contentHeight})
	ui.Place(l.body.start())
	viewport := l.body.size()
	if ui.Child("timeline-bars", l.body.size(), ui.ChildHorizontal) {
		viewport = ui.Viewport()
		scroll := ui.Scroll()
		v.timelineScrollX, v.timelineScrollY, v.timelineScrollReset = scroll.X, scroll.Y, false
		origin := ui.Cursor()
		ui.Content(ui.Vec{X: chartWidth, Y: contentHeight})
		v.drawTimelineGrid(imguiBoardRect{origin.X, origin.Y, chartWidth, max(contentHeight, viewport.Y)}, from, days, dayWidth, len(board.lines), scroll.X, viewport.X, board.axisMajor, board.axisMinor)
		visibleFrom := from.Add(max(0, int(scroll.X/dayWidth)-1))
		visibleTo := from.Add(min(days-1, int((scroll.X+viewport.X)/dayWidth)+1))
		firstRow := max(0, int(scroll.Y/timelineRowHeight))
		lastRow := min(len(board.lines), int((scroll.Y+viewport.Y)/timelineRowHeight)+1)
		dragVisible := false
		for index := firstRow; index < lastRow; index++ {
			line := board.lines[index]
			y := origin.Y + float32(index)*timelineRowHeight
			rowRect := imguiBoardRect{origin.X, y, chartWidth, timelineRowHeight}
			if line.isCategory {
				rowRect.box(ui.Field, ui.NoColor, 0)
				rowRect.bottomRule(ui.LightBorder)
				continue
			}
			row := board.rows[board.rowByID[line.taskID]]
			if v.selected.TaskID == line.taskID {
				rowRect.box(ui.AccentSoft, ui.NoColor, 0)
			}
			if v.timelineDrag != nil && v.timelineDrag.ref.TaskID == line.taskID {
				dragVisible = true
			}
			for _, item := range row.items {
				if (item.End < visibleFrom || item.Start > visibleTo) && (v.timelineDrag == nil || v.timelineDrag.ref != item.Ref()) {
					continue
				}
				v.drawTimelineItem(rowRect, item, from, to, dayWidth)
			}
		}
		if v.timelineDrag != nil && !dragVisible {
			v.timelineDrag = nil
		}
		v.finishTimelineDrag()
		v.drawTimelineToday(imguiBoardRect{origin.X, origin.Y, chartWidth, max(contentHeight, viewport.Y)}, from, days, dayWidth)
	}
	ui.EndChild()
	// Read the bars' current-frame viewport and scroll BEFORE BeginChild on the
	// companions. SetNextScroll applies immediately, including after a resize.
	if viewport.X > 0 {
		ui.Place(l.axis.start())
		ui.SetNextContentSize(ui.Vec{X: chartWidth, Y: timelineHeaderHeight})
		ui.SetNextScroll(ui.Vec{X: v.timelineScrollX})
		if ui.Child("timeline-date-axis", ui.Vec{X: viewport.X, Y: l.axis.h}, ui.ChildNoScroll) {
			origin := ui.Cursor()
			ui.Content(ui.Vec{X: chartWidth, Y: timelineHeaderHeight})
			v.drawTimelineAxis(imguiBoardRect{origin.X, origin.Y, chartWidth, timelineHeaderHeight}, from, days, dayWidth, v.timelineScrollX, viewport.X, board.axisMajor, board.axisMinor)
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
			first := max(0, int(v.timelineScrollY/timelineRowHeight))
			last := min(len(board.lines), int((v.timelineScrollY+viewport.Y)/timelineRowHeight)+1)
			for index := first; index < last; index++ {
				v.drawTimelineName(imguiBoardRect{origin.X, origin.Y + float32(index)*timelineRowHeight, l.names.w, timelineRowHeight}, board, board.lines[index])
			}
		}
		ui.EndChild()
	}
	imguiBoardRect{l.body.x - 1, l.axis.y, 1, l.axis.h + viewport.Y}.box(ui.Divider, ui.NoColor, 0)
	if len(board.rows) == 0 {
		imguiBoardRect{l.body.x, l.body.y, viewport.X, viewport.Y}.text(tr("timeline.empty"), ui.MutedInk, epFontSize, .5)
	}
}

func (v *imguiView) drawTimelineName(row imguiBoardRect, board *imguiBoardTimeline, line imguiTimelineLine) {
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
	item := taskRow.items[0].Occurrence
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
	bg := ui.Panel
	if v.selected.TaskID == line.taskID {
		bg = ui.AccentSoft
	} else if hit.Hovered {
		bg = ui.HoverFill
	}
	row.box(bg, ui.NoColor, 0)
	status, mixed := timelineRowStatus(taskRow.items)
	rgb := v.a.state.Color(taskRow.task.ColorID).RGB
	imguiBoardTaskMarker(row.x+12, row.y+14, status, rgb, bg)
	// The title gets almost all the column; status is a quiet second line, not
	// a permanently reserved 72px column that truncates long task names.
	label := imguiBoardRect{row.x + 30, row.y + 2, max(float32(0), row.w-40), 20}
	if !mixed && status == tasks.Done {
		ui.StruckTextAt(label.start(), label.end(), taskRow.task.Title, ui.MutedInk, epSmallFontSize)
	} else {
		label.text(taskRow.task.Title, ui.Ink, epSmallFontSize, 0)
	}
	statusLabel := statusText(status)
	if mixed {
		statusLabel = tr("timeline.mixedStatus")
	}
	imguiBoardRect{label.x, row.y + 20, label.w, 16}.text(statusLabel, ui.MutedInk, 10, 0)
	if hit.Hovered {
		ui.Tip(taskRow.task.Title + "\n" + statusLabel)
	}
	row.bottomRule(ui.LightBorder)
}

type timelineTick struct {
	offset, span int
	label        string
	major        bool
}

// Tick density is based on actual geometry. At yearly/custom scales it skips
// weeks/days instead of drawing thousands of illegible labels and grid lines.
func timelineTicks(from tasks.Day, days int, dayWidth float32, zoom timelineZoom) (major, minor []timelineTick) {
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
			groups = append(groups, timelineTick{offset: offset, label: label, major: true})
		}
	}
	for i := range groups {
		end := days
		if i+1 < len(groups) {
			end = groups[i+1].offset
		}
		groups[i].span = end - groups[i].offset
	}
	major = groups
	stride := 1
	if dayWidth < 46 || zoom != timelineWeek {
		stride = 7
	}
	if dayWidth*7 < 42 || zoom == timelineYear {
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
			label = fmt.Sprintf("%02d", d.Month())
		case 90:
			show = show || (d.Day() == 1 && (int(d.Month())-1)%3 == 0)
			label = fmt.Sprintf("Q%d", (int(d.Month())-1)/3+1)
		case 365:
			show = show || (d.Day() == 1 && d.Month() == 1)
			label = strconv.Itoa(d.Year())
		}
		if show {
			minor = append(minor, timelineTick{offset: offset, label: label})
		}
	}
	for i := range minor {
		end := days
		if i+1 < len(minor) {
			end = minor[i+1].offset
		}
		minor[i].span = end - minor[i].offset
	}
	return
}

func (v *imguiView) drawTimelineAxis(r imguiBoardRect, from tasks.Day, days int, dayWidth, scrollX, viewportWidth float32, major, minor []timelineTick) {
	r.box(ui.Field, ui.NoColor, 0)
	for _, tick := range major {
		x, w := r.x+float32(tick.offset)*dayWidth, float32(tick.span)*dayWidth
		if x+w < r.x+scrollX || x > r.x+scrollX+viewportWidth {
			continue
		}
		left := max(x, r.x+scrollX)
		imguiBoardRect{left + 7, r.y + 1, max(float32(0), x+w-left-10), 23}.text(tick.label, ui.Ink, epSmallFontSize, 0)
		imguiBoardRect{x, r.y, 1, r.h}.box(ui.Divider, ui.NoColor, 0)
	}
	for _, tick := range minor {
		x, w := r.x+float32(tick.offset)*dayWidth, float32(tick.span)*dayWidth
		if x+w < r.x+scrollX || x > r.x+scrollX+viewportWidth {
			continue
		}
		imguiBoardRect{x + 5, r.y + 25, max(float32(0), w-8), 23}.text(tick.label, ui.MutedInk, epSmallFontSize, 0)
	}
	if v.a.today >= from && timelineDayCount(from, v.a.today) <= days {
		x := r.x + float32(timelineDayCount(from, v.a.today)-1)*dayWidth + dayWidth/2
		if x >= r.x+scrollX && x < r.x+scrollX+viewportWidth {
			badge := imguiBoardRect{min(max(x-24, r.x+scrollX), r.x+scrollX+viewportWidth-48), r.y + 27, 48, 20}
			badge.box(ui.AccentSoft, ui.NoColor, 4)
			badge.text(tr("common.today"), ui.AccentText, epSmallFontSize, .5)
		}
	}
	r.bottomRule(ui.Divider)
}

func (v *imguiView) drawTimelineGrid(r imguiBoardRect, from tasks.Day, days int, dayWidth float32, rowCount int, scrollX, viewportWidth float32, major, minor []timelineTick) {
	if dayWidth >= 18 {
		first := max(0, int(scrollX/dayWidth))
		last := min(days, int(math.Ceil(float64((scrollX+viewportWidth)/dayWidth))))
		for offset := first; offset < last; offset++ {
			d := from.Add(offset).CalendarTime()
			if tasks.WeekdayIndex(d) >= 5 {
				imguiBoardRect{r.x + float32(offset)*dayWidth, r.y, dayWidth, r.h}.box(blendTimeline(ui.ResolvePaint(ui.Panel), ui.ResolvePaint(ui.Field), .5), ui.NoColor, 0)
			}
		}
	}
	for _, group := range [][]timelineTick{minor, major} {
		for _, tick := range group {
			x := float32(tick.offset) * dayWidth
			if x < scrollX || x > scrollX+viewportWidth {
				continue
			}
			ink := ui.LightBorder
			if tick.major {
				ink = ui.Divider
			}
			imguiBoardRect{r.x + x, r.y, 1, r.h}.box(ink, ui.NoColor, 0)
		}
	}
	for row := 0; row <= rowCount; row++ {
		imguiBoardRect{r.x, r.y + float32(row)*timelineRowHeight, r.w, 1}.box(ui.LightBorder, ui.NoColor, 0)
	}
}

func (v *imguiView) drawTimelineToday(r imguiBoardRect, from tasks.Day, days int, dayWidth float32) {
	if v.a.today < from {
		return
	}
	offset := timelineDayCount(from, v.a.today) - 1
	if offset < 0 || offset >= days {
		return
	}
	imguiBoardRect{r.x + (float32(offset)+.5)*dayWidth, r.y, 2, r.h}.box(ui.Accent, ui.NoColor, 0)
}
