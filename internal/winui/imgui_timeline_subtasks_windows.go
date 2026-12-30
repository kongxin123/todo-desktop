//go:build cgo

package winui

import (
	"strconv"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

func timelineSubtaskID(ref tasks.Ref, childID string) string {
	return imguiBoardIDs.Replace(strconv.Quote(ref.TaskID) + "/" + strconv.Quote(childID) + "/" + string(ref.Day))
}

type imguiTimelineChildGesture struct {
	id       string
	ref      tasks.Ref
	press    ui.Vec
	row      imguiBoardRect
	scroll   ui.Vec
	canceled bool
}

// Child content selects the real parent occurrence, but never runs the parent's
// configured completion action or starts a parent schedule drag.
func (v *imguiView) handleTimelineSubtask(id string, row imguiBoardRect, item tasks.SubtaskTimelineItem, hit ui.HitState) {
	if hit.Left || hit.Right || hit.Middle {
		v.cancelClick()
		v.selected = item.Ref()
	}
	if hit.Left {
		ui.ClearPointerCanceled()
		v.timelineChildGesture = &imguiTimelineChildGesture{
			id: id, ref: item.Ref(), press: ui.MousePos(), row: row, scroll: ui.Scroll(),
		}
	}
	if gesture := v.timelineChildGesture; gesture != nil && gesture.id == id {
		mouse, slop := ui.MousePos(), ui.MouseClickSlop()
		dx, dy := mouse.X-gesture.press.X, mouse.Y-gesture.press.Y
		// Cancellation is sticky: returning to the row or press point cannot
		// turn a drag back into a click. Check release frames as well.
		if dx*dx+dy*dy > slop*slop || !hit.Hovered ||
			row != gesture.row || ui.Scroll() != gesture.scroll || ui.PointerCanceled() ||
			ui.MouseDown() && !hit.Active {
			gesture.canceled = true
		}
		if !ui.MouseDown() {
			v.timelineChildGesture = nil
			withinSlop := dx*dx+dy*dy <= slop*slop
			if (hit.Click || withinSlop && hit.Hovered) && !gesture.canceled {
				v.cancelClick()
				v.selected = gesture.ref
				v.subtaskChecklist(gesture.ref)
				return
			}
		}
	}
	if hit.Focused && !hit.Active && !ui.InputActive() && ui.KeyPressed(ui.Enter) {
		v.cancelClick()
		v.selected = item.Ref()
		v.subtaskChecklist(item.Ref())
	}
}

// Keep measurement and drawing in agreement after indenting the child labels.
// Use the available viewport width, not a fixed label cap: widening date cells
// should reveal more text at the same font size before it wraps.
func timelineChildTextWidth(width float32) float32 {
	return max(float32(1), width-38)
}

// Separate the child's real date rectangle from its visible intersection with
// the viewport. The data layer already clamps a legacy start to the parent's
// start, but a child deadline may extend beyond the parent deadline and a child
// entirely outside the parent's interval must still render. The parent's block
// is never a clip boundary for its child's dates.
func timelineNestedChildRect(row imguiBoardRect, parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem, from, to tasks.Day, dayWidth float32) (imguiBoardRect, bool) {
	bar, ok := timelineBarRect(row, tasks.TimelineItem{Start: child.Start, End: child.End}, from, to, dayWidth)
	if !ok {
		return imguiBoardRect{}, false
	}
	return timelineChildScheduleMarkRect(bar), true
}

const (
	timelineChildCompactHeight = float32(24)
	timelineChildMinLabelWidth = float32(24)
)

// A child block is clipped to the viewport, so its label can only use the date
// columns the block actually covers. Measuring against the whole pane reserved
// tall rows for titles that could never appear beside a short block.
func timelineChildLabelWidth(item tasks.SubtaskTimelineItem, from, to tasks.Day, dayWidth, textWidth float32) float32 {
	if dayWidth <= 0 || item.Start == "" || item.End == "" || item.End < from || item.Start > to {
		return 0
	}
	start, last := max(item.Start, from), min(item.End, to)
	if last < start {
		return 0
	}
	blockWidth := float32(timelineDayCount(start, last)) * dayWidth
	// The marker lane and trailing inset consume 28px of the block.
	return min(max(float32(0), blockWidth-28), timelineChildTextWidth(textWidth))
}

// Short blocks that cannot show a readable label stay compact instead of
// reserving wrapped-title height for text that is never drawn.
func timelineChildBandHeight(title string, labelWidth float32) float32 {
	if labelWidth < timelineChildMinLabelWidth {
		return timelineChildCompactHeight
	}
	return max(float32(32), ui.WrappedTextHeight(title, labelWidth, epFontSize)+18)
}

// timelineChildBlanked keeps the same line breaks as a wrapped title while
// removing its glyphs. Measurement tests use it as a geometry-preserving control.
func timelineChildBlanked(title string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return ' '
	}, title)
}

// A label can move within the visible part of its own date block, but never
// become a separate card outside the child's real date range.
func timelineChildLabelRect(block imguiBoardRect, viewportLeft, viewportWidth float32) imguiBoardRect {
	left, right := max(block.x, viewportLeft), min(block.x+block.w, viewportLeft+viewportWidth)
	if right <= left || block.h <= 0 {
		return imguiBoardRect{}
	}
	return imguiBoardRect{left, block.y, right - left, block.h}
}

// Child dates are a quiet background, not a high-contrast rule. Mix toward the
// actual theme surface so pale parents never acquire an almost-black child.
// The nested label, status icon and date tooltip also convey identity and dates.
func timelineChildSchedulePaint(parent, panel uint32) (fill, edge uint32) {
	return blendTimeline(parent, panel, .82), ui.NoColor
}

func timelineChildOccurrencePaint(item tasks.SubtaskTimelineItem, parent, panel uint32) (fill, edge uint32) {
	if item.SubtaskStatus(item.Subtask).Closed() {
		parent = blendTimeline(parent, panel, .25)
	}
	return timelineChildSchedulePaint(parent, panel)
}

// Keep the exact date extent in a square-cornered block inside the child's band.
// It is not a bottom rule and has no separate track or endpoint decoration.
func timelineChildScheduleMarkRect(bar imguiBoardRect) imguiBoardRect {
	return imguiBoardRect{bar.x, bar.y + 4, bar.w, max(float32(0), bar.h-8)}
}

func timelineChildTextInk(status tasks.Status, fill, ink, muted uint32) uint32 {
	ink = timelineTitleInk(fill, ink)
	if !status.Closed() {
		return ink
	}
	// A subdued label still needs normal-text contrast on both card and hover
	// surfaces. Stop at the nearest readable shade rather than using pale MutedInk.
	for step := 0; step < 100; step++ {
		candidate := blendTimeline(muted, ink, float32(step)/100)
		if theme.Contrast(candidate, fill) >= 4.5 {
			return candidate
		}
	}
	return ink
}

func mergeTimelineChildHit(a, b ui.HitState) ui.HitState {
	return ui.HitState{
		Pressed: a.Pressed || b.Pressed, Left: a.Left || b.Left,
		Hovered: a.Hovered || b.Hovered, Active: a.Active || b.Active,
		Right: a.Right || b.Right, Double: a.Double || b.Double,
		Focused: a.Focused || b.Focused, Click: a.Click || b.Click,
		NavVisible: a.NavVisible || b.NavVisible,
		Middle:     a.Middle || b.Middle, MiddleDouble: a.MiddleDouble || b.MiddleDouble,
	}
}

// Children are painted over the matching full-height parent occurrence at their
// own effective dates, which may extend past the parent deadline or lie outside
// the parent interval entirely. Every occurrence owns its visible block, label,
// tooltip and input target; no white label card or detached date track exists.
func (v *imguiView) drawTimelineChildContent(row imguiBoardRect, parent imguiTimelineTaskRow, child tasks.Subtask, from, to tasks.Day, dayWidth, textX, textWidth float32) {
	v.drawTimelineChildContentGeom(row, parent, child, timelineGeometry{unit: timelineScaleDay, from: from, to: to, rangeFrom: from, cells: timelineDayCount(from, to), dayWidth: dayWidth}, textX, textWidth)
}

func (v *imguiView) drawTimelineChildContentGeom(row imguiBoardRect, parent imguiTimelineTaskRow, child tasks.Subtask, g timelineGeometry, textX, textWidth float32) {
	items := parent.children[child.ID]
	if len(items) == 0 {
		return
	}
	color, panel := v.a.state.Color(parent.task.ColorID).RGB, ui.ResolvePaint(ui.Panel)
	type childBlock struct {
		item  tasks.SubtaskTimelineItem
		block imguiBoardRect
		hit   ui.HitState
	}
	mouse := ui.MousePos()
	var hit ui.HitState
	blocks := make([]childBlock, 0, len(items))
	var pointerItem, focusedItem tasks.SubtaskTimelineItem
	var hasPointer, hasFocused bool
	for _, candidate := range items {
		block, ok := g.childRect(row, parent, candidate)
		if !ok || block.w <= 0 || block.h <= 0 {
			continue
		}
		id := "timeline-child-content/" + timelineSubtaskID(parent.anchor.Ref(), child.ID)
		ui.Place(block.start())
		candidateHit := ui.Hit(id+"/date/"+string(candidate.Ref().Day), block.size())
		hit = mergeTimelineChildHit(hit, candidateHit)
		blocks = append(blocks, childBlock{item: candidate, block: block, hit: candidateHit})
		if candidateHit.Left || candidateHit.Right || candidateHit.Middle || candidateHit.Click || candidateHit.Pressed || candidateHit.Active {
			pointerItem, hasPointer = candidate, true
		} else if block.contains(mouse) {
			pointerItem, hasPointer = candidate, true
		}
		if candidateHit.Focused {
			focusedItem, hasFocused = candidate, true
		}
	}
	if len(blocks) == 0 {
		return
	}
	item := blocks[0].item
	if hasPointer {
		item = pointerItem
	}
	if hasFocused {
		item = focusedItem
	}
	id := "timeline-child-content/" + timelineSubtaskID(parent.anchor.Ref(), child.ID)
	v.handleTimelineSubtask(id, blocks[0].block, item, hit)
	for _, occurrence := range blocks {
		status := occurrence.item.SubtaskStatus(child)
		fill, edge := timelineChildOccurrencePaint(occurrence.item, color, panel)
		if occurrence.hit.Hovered || occurrence.hit.Focused && occurrence.hit.NavVisible {
			fill = blendTimeline(fill, panel, .15)
			if occurrence.hit.Focused && occurrence.hit.NavVisible {
				edge = ui.Focus
			}
		}
		block := occurrence.block
		ui.PushClipRect(block.start(), block.end())
		block.box(fill, edge, 0)
		content := timelineChildLabelRect(block, textX-30, textWidth+60)
		// Measure and draw with the same visible label width: a short block
		// stays compact and shows only its colored chip and status marker.
		labelWidth := g.childLabelWidth(parent, occurrence.item, textWidth)
		label := imguiBoardRect{content.x + 22, content.y + 3, min(max(float32(0), content.w-28), labelWidth), max(float32(0), content.h-6)}
		if v.a.state.Settings.TimelineAdaptive {
			// Panning clips a measured label instead of rewrapping it into a
			// narrower slice and overflowing its already-measured band height.
			label.w = labelWidth
			ui.PushClipRect(content.start(), content.end())
		}
		showLabel := labelWidth >= timelineChildMinLabelWidth && label.w >= timelineChildMinLabelWidth && label.h > 0
		if content.w >= 18 && content.h >= 14 {
			markerY := content.y + 4
			if showLabel {
				// WrappedTextAt is top-aligned. Center on its first line, not
				// the full paragraph, and retain the compact icon-only geometry.
				markerY = label.y + (ui.TextSize("M", epFontSize).Y-10)/2
			}
			imguiBoardTaskMarker(content.x+4, markerY, status, color, fill)
		}
		if showLabel {
			ink := timelineChildTextInk(status, fill, ui.ResolvePaint(ui.Ink), ui.ResolvePaint(ui.MutedInk))
			ui.WrappedTextAt(label.start(), label.end(), child.Title, ink, epFontSize)
		}
		if v.a.state.Settings.TimelineAdaptive {
			ui.PopClipRect()
		}
		ui.PopClipRect()
	}
	if hasPointer {
		ui.Tip(parent.task.Title + "\n" + child.Title + "\n" + statusText(pointerItem.SubtaskStatus(child)) + "\n" + subtaskOccurrenceScheduleSummary(pointerItem.Occurrence, child))
	}
}
