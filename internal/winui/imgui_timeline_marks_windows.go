//go:build cgo

package winui

import (
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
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
	bar := imguiBoardRect{x + min(float32(1), width*.1), row.y + (row.h-18)/2, max(float32(1), width-min(float32(2), width*.2)), 18}
	if timelineItemIsPoint(item) {
		width = min(float32(12), max(float32(8), dayWidth-2))
		if item.Task.Repeats() {
			width = min(width, max(float32(1), dayWidth-1))
		}
		bar.x = x + (dayWidth-width)/2
		bar.w = width
	}
	return bar, true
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

func (v *imguiView) drawTimelineItem(rowRect imguiBoardRect, item tasks.TimelineItem, from, to tasks.Day, dayWidth float32) {
	bar, ok := timelineBarRect(rowRect, item, from, to, dayWidth)
	if !ok {
		return
	}
	storedBar := bar
	ref := item.Ref()
	id := "timeline-bar/" + imguiBoardIDs.Replace(ref.TaskID) + "/" + string(ref.Day)
	hitRect := timelineHitRect(bar)
	if item.Task.Repeats() {
		// At subpixel/day scales even the visible mark can span several dates.
		// Keep the input target centered on this occurrence's own date cell.
		hitRect.w = min(hitRect.w, dayWidth)
		hitRect.x = bar.x + (bar.w-hitRect.w)/2
	}
	ui.Place(imguiBoardPoint(hitRect.x, rowRect.y))
	hit := ui.Hit(id, ui.Vec{X: hitRect.w, Y: rowRect.h})
	if hit.Left && !item.Task.Repeats() && v.timelineDrag == nil && len(v.modals) == 0 && v.alert == nil {
		mouse := ui.MousePos()
		kind := timelineDragMode(item.Task, mouse.X, bar.x, bar.w, from, to)
		double := hit.Double && v.clickRef == ref
		ui.ClearPointerCanceled()
		v.cancelClick()
		v.selected = ref
		v.timelineDrag = &imguiTimelineDrag{
			ref: ref, row: item.Occurrence, kind: kind, pressX: mouse.X, pressY: mouse.Y,
			barX: hitRect.x, barY: rowRect.y, barW: hitRect.w, barH: rowRect.h, dayWidth: dayWidth,
			originalStart: item.Task.Start, originalDeadline: item.Task.Deadline,
			previewStart: item.Task.Start, previewDeadline: item.Task.Deadline, double: double,
		}
	}
	if v.timelineDrag == nil || v.timelineDrag.ref != ref {
		v.handleBoardRow(item.Occurrence, hit)
	}
	if v.timelineDrag != nil && v.timelineDrag.ref == ref {
		v.updateTimelineDrag()
		if drag := v.timelineDrag; drag != nil && drag.moved {
			item.Start, item.End = drag.previewStart, drag.previewDeadline
			if item.Start == "" {
				item.Start = item.End
			}
			if item.End == "" {
				item.End = item.Start
			}
			bar, ok = timelineBarRect(rowRect, item, from, to, dayWidth)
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
	bar.box(fill, imguiColorEdge(fill, ui.Panel), 4)
	startEndpoint, deadlineEndpoint := timelineEndpointVisibility(item, from, to)
	if bar.w >= 10 && (hit.Hovered || v.selected == ref || v.timelineDrag != nil && v.timelineDrag.ref == ref) {
		if startEndpoint {
			imguiBoardRect{bar.x + 2, bar.y + 4, 2, bar.h - 8}.box(ui.Panel, ui.NoColor, 0)
		}
		if deadlineEndpoint {
			imguiBoardRect{bar.x + bar.w - 4, bar.y + 4, 2, bar.h - 8}.box(ui.Panel, ui.NoColor, 0)
		}
	}
	if v.selected == ref {
		bar.inset(-2, -2).box(ui.NoColor, ui.Focus, 5)
	}
	if hit.Hovered || v.timelineDrag != nil && v.timelineDrag.ref == ref {
		help := tr("timeline.dragHint")
		if item.Task.Repeats() {
			help = tr("timeline.repeatHint")
		}
		ui.Tip(tr("timeline.itemTip", item.Task.Title, item.Start, item.End, statusText(item.Status)) + "\n" + help)
	}
}
