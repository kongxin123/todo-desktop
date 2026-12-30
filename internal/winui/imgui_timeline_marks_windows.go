//go:build cgo

package winui

import (
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

func timelineBarRect(row imguiBoardRect, item tasks.TimelineItem, from, to tasks.Day, dayWidth float32) (imguiBoardRect, bool) {
	if dayWidth <= 0 || item.Start == "" || item.End == "" || item.End < from || item.Start > to {
		return imguiBoardRect{}, false
	}
	start, last := max(item.Start, from), min(item.End, to)
	if last < start {
		return imguiBoardRect{}, false
	}
	x := row.x + float32(timelineDayCount(from, start)-1)*dayWidth
	width := float32(timelineDayCount(start, last)) * dayWidth
	return imguiBoardRect{x, row.y, width, row.h}, true
}

func timelineTitleLabel(title string, width, height float32) (string, bool) {
	if width <= 0 || height < epSmallFontSize || strings.ContainsRune(title, '\x00') {
		return "", false
	}
	title = strings.Join(strings.Fields(title), " ")
	runes := []rune(title)
	if len(runes) == 0 {
		return "", false
	}
	size := ui.TextSize(title, epSmallFontSize)
	if size.Y > height {
		return "", false
	}
	if size.X <= width {
		return title, true
	}
	// Use the space the bar actually has; never abbreviate a roomy bar to
	// three characters. Keep at least one complete rune before the ellipsis.
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if ui.TextSize(string(runes[:mid])+"…", epSmallFontSize).X <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return "", false
	}
	return string(runes[:lo]) + "…", true
}

// drawTimelineTitle skips TextAt entirely when a safe, readable label won't fit.
func drawTimelineTitle(bar imguiBoardRect, title string, fill uint32, done bool) {
	label := bar.inset(8, 4) // Keep text clear of endpoint handles in every state.
	title, ok := timelineTitleLabel(title, label.w, label.h)
	if !ok {
		return
	}
	ink := timelineTitleInk(fill, ui.ResolvePaint(ui.Ink))
	if done {
		ui.StruckTextAt(label.start(), label.end(), title, ink, epSmallFontSize)
	} else {
		label.text(title, ink, epSmallFontSize, 0)
	}
}

func timelineTitleInk(fill, ink uint32) uint32 {
	if theme.Contrast(ink, fill) >= 4.5 {
		return ink
	}
	if theme.Contrast(0, fill) >= theme.Contrast(0xffffff, fill) {
		return 0
	}
	return 0xffffff
}

// timelineHitRect keeps compressed marks usable without widening their visible
// geometry. Repeated occurrences share a row, so their callers must also clamp
// the target to a date cell to avoid stealing a neighboring occurrence's input.
func timelineHitRect(bar imguiBoardRect) imguiBoardRect {
	const minimum = float32(12)
	if bar.w >= minimum {
		return bar
	}
	return imguiBoardRect{bar.x + (bar.w-minimum)/2, bar.y, minimum, bar.h}
}

func timelineFullTitleWidth(title string) float32 {
	return ui.TextSize(strings.Join(strings.Fields(title), " "), epSmallFontSize).X + 24
}

// Date geometry is immutable. A user-expanded title has its own display bounds.
func (v *imguiView) timelineDisplayRect(bar imguiBoardRect, item tasks.TimelineItem) imguiBoardRect {
	if v.a.state.Settings.TimelineAdaptive && item.Task.Repeats() {
		return bar // A retained width must not cover the next occurrence's label.
	}
	width := v.timelineDisplayWidths[item.Ref()]
	if drag := v.timelineDrag; drag != nil && drag.ref == item.Ref() && drag.kind == timelineResizeDisplay {
		width = drag.previewWidth
	}
	if width > bar.w {
		if v.a.state.Settings.TimelineAdaptive {
			bar.w = width // Adaptive captions wrap instead of forcing a full unbroken line.
		} else {
			bar.w = max(width, timelineFullTitleWidth(item.Task.Title))
		}
	}
	return bar
}

// Preview changes date/time geometry only; the occurrence remains the action
// reference.
func timelineItemPreview(item tasks.TimelineItem, drag *imguiTimelineDrag) tasks.TimelineItem {
	if drag != nil && drag.ref == item.Ref() && drag.moved && drag.kind != timelineResizeDisplay && drag.kind != timelineTitleOnly {
		item.Start, item.End = drag.previewStart, drag.previewDeadline
		if drag.hourly {
			item.Task.Clock, item.Task.DeadlineClock = drag.previewStartClock, drag.previewDeadlineClock
		}
		if item.Start == "" {
			item.Start = item.End
		}
		if item.End == "" {
			item.End = item.Start
		}
	}
	return item
}

func (v *imguiView) drawTimelineItem(rowRect imguiBoardRect, item tasks.TimelineItem, from, to tasks.Day, dayWidth float32) {
	v.drawTimelineItemHeader(rowRect, item, from, to, dayWidth, timelineRowHeight, rowRect.x, rowRect.w)
}

func (v *imguiView) drawTimelineItemHeader(rowRect imguiBoardRect, item tasks.TimelineItem, from, to tasks.Day, dayWidth, headerHeight, viewportLeft, viewportWidth float32) {
	v.drawTimelineItemHeaderGeom(rowRect, item, timelineGeometry{unit: timelineScaleDay, from: from, to: to, rangeFrom: from, cells: timelineDayCount(from, to), dayWidth: dayWidth}, headerHeight, viewportLeft, viewportWidth)
}

func (v *imguiView) drawTimelineItemHeaderGeom(rowRect imguiBoardRect, item tasks.TimelineItem, g timelineGeometry, headerHeight, viewportLeft, viewportWidth float32) {
	headerHeight = min(rowRect.h, headerHeight)
	bar, ok := g.barRect(rowRect, item)
	if !ok {
		return
	}
	storedBar := bar
	display := v.timelineDisplayRect(bar, item)
	display.h = headerHeight
	ref := item.Ref()
	id := "timeline-bar/" + imguiBoardIDs.Replace(ref.TaskID) + "/" + string(ref.Day)
	hitRect := timelineHitRect(display)
	if item.Task.Repeats() {
		// Never expand an occurrence's input target into a neighboring cell.
		// In the hourly day view a clock occurrence occupies one hour slot.
		cellWidth := g.dayWidth
		if g.hourly {
			cellWidth = g.dayWidth / 24
		}
		hitRect.w = min(hitRect.w, cellWidth)
		hitRect.x = bar.x + (bar.w-hitRect.w)/2
	}
	ui.Place(imguiBoardPoint(hitRect.x, rowRect.y))
	hit := ui.Hit(id, ui.Vec{X: hitRect.w, Y: headerHeight})
	if hit.Left && !item.Task.Repeats() && v.timelineDrag == nil && len(v.modals) == 0 && v.alert == nil {
		mouse := ui.MousePos()
		kind := timelineDragMode(item.Task, mouse.X, display.x, display.w, g.rangeFrom, g.to)
		if kind == timelineMove && display.w > bar.w && mouse.X >= bar.x+bar.w {
			kind = timelineTitleOnly
		}
		double := hit.Double && v.clickRef == ref
		ui.ClearPointerCanceled()
		v.cancelClick()
		v.selected = ref
		fullTitleWidth := timelineFullTitleWidth(item.Task.Title)
		if v.a.state.Settings.TimelineAdaptive {
			fullTitleWidth = bar.w // The measured multiline caption needs no single-line jump.
		}
		v.timelineDrag = &imguiTimelineDrag{
			ref: ref, row: item.Occurrence, kind: kind, pressX: mouse.X, pressY: mouse.Y,
			barX: hitRect.x, barY: rowRect.y, barW: hitRect.w, barH: headerHeight, dayWidth: g.dayWidth,
			unit: g.unit, hourly: g.hourly,
			originalStart: item.Task.Start, originalDeadline: item.Task.Deadline,
			originalStartClock: item.Task.Clock, originalDeadlineClock: item.Task.DeadlineClock,
			previewStart: item.Task.Start, previewDeadline: item.Task.Deadline,
			previewStartClock: item.Task.Clock, previewDeadlineClock: item.Task.DeadlineClock,
			double:        double,
			originalWidth: display.w, previewWidth: display.w, minimumWidth: bar.w,
			fullTitleWidth: fullTitleWidth,
		}
	}
	if v.timelineDrag == nil || v.timelineDrag.ref != ref {
		v.handleBoardRow(item.Occurrence, hit)
	}
	if v.timelineDrag != nil && v.timelineDrag.ref == ref {
		v.updateTimelineDrag()
		if drag := v.timelineDrag; drag != nil && drag.moved && drag.kind != timelineResizeDisplay && drag.kind != timelineTitleOnly {
			item = timelineItemPreview(item, drag)
			bar, ok = g.barRect(rowRect, item)
			if !ok {
				return
			}
		} else {
			bar = storedBar
		}
	}
	color := v.a.state.Color(item.Task.ColorID).RGB
	fill := color
	if item.Status == tasks.Done {
		fill = blendTimeline(color, ui.ResolvePaint(ui.Panel), .25)
	}
	// The real schedule is one full-height container, including its children.
	// Only its title/drag target is short; expanding that title never widens it.
	bar.box(fill, imguiColorEdge(fill, ui.Panel), 4)
	display = v.timelineDisplayRect(bar, item)
	display.h = headerHeight
	titleFill := fill
	if display.w > bar.w {
		panel := ui.ResolvePaint(ui.Panel)
		titleFill = blendTimeline(fill, panel, .9)
		display.box(titleFill, ui.Border, 4)
	}
	if v.a.state.Settings.TimelineAdaptive {
		drawTimelineAdaptiveTitle(display, item.Task.Title, titleFill, item.Status == tasks.Done, viewportLeft, viewportWidth)
	} else {
		drawTimelineTitle(display, item.Task.Title, titleFill, item.Status == tasks.Done)
	}
	startEndpoint, _ := timelineEndpointVisibility(item, g.rangeFrom, g.to)
	if bar.w >= 10 && (hit.Hovered || v.selected == ref || v.timelineDrag != nil && v.timelineDrag.ref == ref) {
		if startEndpoint {
			imguiBoardRect{bar.x + 2, bar.y + 4, 2, headerHeight - 8}.box(ui.Panel, ui.NoColor, 0)
		}
		if !item.Task.Repeats() {
			imguiBoardRect{display.x + display.w - 5, display.y + 7, 2, display.h - 14}.box(ui.MutedInk, ui.NoColor, 0)
		}
	}
	if v.selected == ref {
		display.inset(-2, -2).box(ui.NoColor, ui.Focus, 5)
	}
	if hit.Hovered || v.timelineDrag != nil && v.timelineDrag.ref == ref {
		help := tr("timeline.scheduleDragHint")
		if display.w > bar.w && ui.MousePos().X >= bar.x+bar.w {
			help = tr("timeline.displayHint")
		}
		if g.hourly {
			help = tr("timeline.hourDragHint")
		}
		if item.Task.Repeats() {
			help = tr("timeline.repeatHint")
		}
		span := string(item.Start) + " — " + string(item.End)
		if g.hourly {
			span = timelineHourlyTipSpan(item, g.from)
		}
		ui.Tip(tr("timeline.itemTip", item.Task.Title, span, statusText(item.Status)) + "\n" + help + "\n" + tr("timeline.wheelHint"))
	}
}
