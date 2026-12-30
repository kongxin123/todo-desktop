//go:build cgo

package winui

import (
	"math"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

const (
	timelineAdaptiveMinDayWidth = float32(56) // Child status marker plus a readable label.
	timelineAdaptiveMaxDayWidth = float32(240)
	timelineAdaptiveMaxLines    = float32(8)
)

// The board itself is replaced on content/revision changes. This additional
// cache follows the live font (including DPI), viewport and session-only title
// widths; switching back to the legacy layout explicitly invalidates its cells.
type timelineAdaptiveLayoutCache struct {
	scale               int
	fontStyle           tasks.FontStyle
	fontProbe           ui.Vec
	textWidth           float32
	displayKey          uint64
	preferredDayWidth   float32
	nameWidth, dayWidth float32
	laidOut             bool
}

// Aim for two measured lines, unless explicit newlines already need more. A
// bounded search uses ImGui's actual word/glyph wrapping, not UTF-8 byte counts.
func timelineAdaptivePreferredTextWidth(title string) float32 {
	full := ui.TextSize(title, epFontSize)
	lo, hi := min(float32(48), full.X), min(float32(420), full.X)
	targetHeight := max(float32(2*epFontSize), full.Y)
	for attempt := 0; attempt < 9 && hi-lo > 1; attempt++ {
		mid := (lo + hi) / 2
		if ui.WrappedTextHeight(title, max(float32(1), mid), epFontSize) <= targetHeight {
			hi = mid
		} else {
			lo = mid
		}
	}
	return float32(math.Ceil(float64(hi)))
}

func timelineVisibleSpan(start, end, from, to tasks.Day) int {
	if start == "" || end == "" || end < from || start > to {
		return 0
	}
	return timelineDayCount(max(start, from), min(end, to))
}

// A preferred pixel width is shared across every date column; neither a short
// task nor an exceptionally long title is allowed to distort the time scale.
func timelineAdaptiveWidthForSpan(textWidth, padding float32, days float32) float32 {
	if days <= 0 {
		return 0
	}
	return min(timelineAdaptiveMaxDayWidth, max(timelineAdaptiveMinDayWidth, (textWidth+padding)/days))
}

func (v *imguiView) timelineAdaptiveDisplayWidth(item tasks.TimelineItem) float32 {
	if item.Task.Repeats() {
		return 0
	}
	if drag := v.timelineDrag; drag != nil && drag.kind == timelineResizeDisplay && drag.ref == item.Ref() {
		// Reflow only after release. Shrinking the header under its own active
		// resize handle would change the gesture's hit rectangle mid-drag.
		return drag.originalWidth
	}
	return v.timelineDisplayWidths[item.Ref()]
}

func (v *imguiView) measureTimelineAdaptive(board *imguiBoardTimeline, textWidth float32) *timelineAdaptiveLayoutCache {
	return v.measureTimelineAdaptiveGeom(board, timelineGeometry{unit: timelineScaleDay, from: board.from, to: board.to, cells: timelineDayCount(board.from, board.to)}, textWidth)
}

func (v *imguiView) measureTimelineAdaptiveGeom(board *imguiBoardTimeline, g timelineGeometry, textWidth float32) *timelineAdaptiveLayoutCache {
	scale := ui.QuantizedPixels(100)
	fontStyle := v.a.state.Settings.FontStyle
	probe := ui.TextSize("MWil 汉字", epFontSize)
	// Occurrence order is stable for this board revision. No map iteration or
	// title measurement is needed to detect a committed display-width change.
	displayKey := uint64(14695981039346656037)
	for _, item := range board.items {
		displayKey ^= uint64(math.Float32bits(v.timelineAdaptiveDisplayWidth(item)))
		displayKey *= 1099511628211
	}
	displayKey ^= uint64(math.Float32bits(float32(g.cells)))
	displayKey *= 1099511628211
	displayKey ^= uint64(g.unit)
	displayKey *= 1099511628211
	if g.hourly {
		displayKey ^= 0x6872
	}
	cached := board.adaptiveLayout
	if cached != nil && cached.scale == scale && cached.fontStyle == fontStyle && cached.fontProbe == probe &&
		cached.textWidth == textWidth && cached.displayKey == displayKey {
		return cached
	}
	cached = &timelineAdaptiveLayoutCache{scale: scale, fontStyle: fontStyle, fontProbe: probe,
		textWidth: textWidth, displayKey: displayKey, preferredDayWidth: timelineAdaptiveMinDayWidth}
	for _, row := range board.rows {
		parentWidth := timelineAdaptivePreferredTextWidth(row.task.Title)
		for _, item := range row.items {
			span := g.itemSpanCells(item)
			cached.preferredDayWidth = max(cached.preferredDayWidth, timelineAdaptiveWidthForSpan(parentWidth, 16, span))
		}
		for _, child := range row.task.Subtasks {
			width := timelineAdaptivePreferredTextWidth(child.Title)
			for _, item := range row.children[child.ID] {
				span := g.childSpanCells(row, item)
				cached.preferredDayWidth = max(cached.preferredDayWidth, timelineAdaptiveWidthForSpan(width, 28, span))
			}
		}
	}
	board.adaptiveLayout = cached
	return cached
}

func timelineAdaptiveTextHeight(title string, width float32) float32 {
	if width <= 0 {
		return 0
	}
	return min(timelineAdaptiveMaxLines*epFontSize, ui.WrappedTextHeight(title, width, epFontSize))
}

func timelineAdaptiveChildBandHeight(title string, widths []float32) float32 {
	// A too-narrow occurrence is compact and draws no title, but must not suppress
	// the height needed by another occurrence that can display this same title.
	narrowestReadable := float32(0)
	for _, width := range widths {
		if width >= timelineChildMinLabelWidth && (narrowestReadable == 0 || width < narrowestReadable) {
			narrowestReadable = width
		}
	}
	if narrowestReadable == 0 {
		return timelineChildCompactHeight
	}
	return max(float32(32), timelineAdaptiveTextHeight(title, narrowestReadable)+18)
}

func timelineAdaptiveNameHeight(title string, nameWidth float32) float32 {
	return max(timelineRowHeight, timelineAdaptiveTextHeight(title, max(float32(1), nameWidth-40))+24)
}

func (v *imguiView) layoutTimelineAdaptiveCells(board *imguiBoardTimeline, cache *timelineAdaptiveLayoutCache, nameWidth float32, from, to tasks.Day, dayWidth float32) {
	v.layoutTimelineAdaptiveCellsGeom(board, cache, nameWidth, timelineGeometry{unit: timelineScaleDay, from: from, to: to, cells: timelineDayCount(from, to), dayWidth: dayWidth})
}

func (v *imguiView) layoutTimelineAdaptiveCellsGeom(board *imguiBoardTimeline, cache *timelineAdaptiveLayoutCache, nameWidth float32, g timelineGeometry) {
	if board.cellAdaptive && cache.laidOut && cache.nameWidth == nameWidth && cache.dayWidth == g.dayWidth &&
		board.cellHourly == g.hourly && board.cellFrom == g.from && board.cellUnit == g.unit && board.cellCells == g.cells {
		return
	}
	cache.nameWidth, cache.dayWidth, cache.laidOut = nameWidth, g.dayWidth, true
	board.cellAdaptive = true
	board.cellTextWidth, board.cellScale = cache.textWidth, cache.scale
	board.cellFrom, board.cellTo, board.cellDayWidth, board.cellHourly = g.from, g.to, g.dayWidth, g.hourly
	board.cellUnit, board.cellCells = g.unit, g.cells
	board.cells = make([]timelineCell, len(board.lines))
	board.contentHeight = 0
	for index, line := range board.lines {
		cell := timelineCell{top: board.contentHeight, height: timelineRowHeight, headerHeight: timelineRowHeight}
		if !line.isCategory {
			row := board.rows[board.rowByID[line.taskID]]
			cell.headerHeight = timelineAdaptiveNameHeight(row.task.Title, nameWidth)
			// Measure the narrowest occurrence, not the widest: a clipped single
			// day at a range edge still needs enough vertical space for its text.
			parentWidth := cache.textWidth + 60 - 16
			for _, item := range row.items {
				if span := g.itemSpanCells(item); span > 0 {
					width := max(span*g.dayWidth, v.timelineAdaptiveDisplayWidth(item))
					parentWidth = min(parentWidth, max(float32(1), width-16))
				}
			}
			cell.headerHeight = max(cell.headerHeight, timelineAdaptiveTextHeight(row.task.Title, parentWidth)+8)
			cell.height = cell.headerHeight
			for _, child := range row.task.Subtasks {
				widths := make([]float32, 0, len(row.children[child.ID]))
				for _, item := range row.children[child.ID] {
					widths = append(widths, g.childLabelWidth(row, item, cache.textWidth))
				}
				height := timelineAdaptiveChildBandHeight(child.Title, widths)
				cell.children = append(cell.children, timelineChildBand{child, cell.height, height})
				cell.height += height
			}
			if len(cell.children) > 0 {
				cell.height += 4
			}
		}
		board.cells[index] = cell
		board.contentHeight += cell.height
	}
}

func (cell timelineCell) parentHeight() float32 {
	if cell.headerHeight > 0 {
		return cell.headerHeight
	}
	return timelineRowHeight
}

func drawTimelineAdaptiveTitle(display imguiBoardRect, title string, fill uint32, done bool, viewportLeft, viewportWidth float32) {
	// The caption may stick inside its own date/display block while panning,
	// but cannot cover another occurrence or a child's band. Keep its wrap width
	// stable while scrolling; a tiny remaining intersection is simply clipped.
	content := timelineChildLabelRect(display, viewportLeft, viewportWidth)
	labelWidth := min(max(float32(0), display.w-16), max(float32(0), viewportWidth-16))
	label := imguiBoardRect{content.x + 8, content.y + 4, labelWidth, max(float32(0), content.h-8)}
	ui.PushClipRect(content.start(), content.end())
	defer ui.PopClipRect()
	ink := timelineTitleInk(fill, ui.ResolvePaint(ui.Ink))
	if done && ui.WrappedTextHeight(title, max(float32(1), label.w), epFontSize) <= epFontSize {
		ui.StruckTextAt(label.start(), imguiBoardPoint(label.x+label.w, label.y+epFontSize), title, ink, epFontSize)
	} else {
		ui.WrappedTextAt(label.start(), label.end(), title, ink, epFontSize)
	}
}

func drawTimelineAdaptiveName(row imguiBoardRect, visibleTop float32, task tasks.Task, status tasks.Status, mixed bool, rgb, bg uint32, statusLabel string) {
	height := timelineAdaptiveNameHeight(task.Title, row.w)
	y := min(max(row.y, visibleTop), row.y+row.h-height)
	label := imguiBoardRect{row.x + 30, y + 4, max(float32(0), row.w-40), height - 24}
	timelineBoardTaskMarker(row.x+12, label.y+2, status, mixed, rgb, bg)
	ink := ui.Ink
	if !mixed && status == tasks.Done {
		ink = ui.MutedInk
	}
	if !mixed && status == tasks.Done && label.h <= epFontSize {
		ui.StruckTextAt(label.start(), label.end(), task.Title, ink, epFontSize)
	} else {
		ui.WrappedTextAt(label.start(), label.end(), task.Title, ink, epFontSize)
	}
	imguiBoardRect{label.x, label.y + label.h + 2, label.w, 16}.text(statusLabel, ui.MutedInk, 10, 0)
}
