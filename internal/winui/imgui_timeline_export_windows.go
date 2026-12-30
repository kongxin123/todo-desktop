//go:build cgo

package winui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	unicodeUTF16 "unicode/utf16"

	"todo-desktop/internal/exportimg"
	"todo-desktop/internal/i18n"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type timelineExportFormat uint8

const (
	timelineExportPNG timelineExportFormat = iota
	timelineExportPDF
)

type timelineExportRequest struct {
	format   timelineExportFormat
	from, to tasks.Day
	// path is empty when the user must choose a destination through the
	// native save dialog. Tests and callers that already picked a file set it.
	path string
}

const (
	timelineExportMargin           = float32(24)
	timelineExportHeaderH          = float32(40)
	timelineExportGap              = float32(8)
	timelineExportNameW            = float32(240)
	timelineExportPageW            = float32(1120)
	timelineExportPageH            = float32(792)
	timelineExportPDFWidthPt       = 841.89 // A4 landscape
	timelineExportPDFHeightPt      = 595.28
	timelineExportMaxDim           = 16384 // D3D11_REQ_TEXTURE2D_U_OR_V_DIMENSION
	timelineExportMaxPNGWidth      = 8192  // Keep long-range PNGs openable in common viewers.
	timelineExportMaxPixels        = 48_000_000
	timelineExportPNGDefaultDayW   = float32(56)
	timelineExportPNGMaxHourlyDayW = float32(1440)
	timelineExportPDFBaseDayWidth  = float32(56)
	timelineExportMinDayWidth      = float32(0.25)
)

var getSaveFileName = commonDialogs.NewProc("GetSaveFileNameW")

func (v *imguiView) timelineExportAppearance() ui.Appearance {
	settings := v.a.state.Settings
	scale := v.a.imguiScale()
	if !(scale > 0) || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		scale = 1
	}
	return ui.Appearance{
		Theme: settings.EffectiveThemeFor(v.a.presets, v.a.darkMode()),
		Font:  imguiFontChoices[imguiFontIndex(settings.FontStyle)].font,
		Scale: scale,
	}
}

// timelineExportButtonRect is the link-style export action at the right end of
// the timeline title row. It stays inside the title allocation.
func timelineExportButtonRect(l timelineLayout) imguiBoardRect {
	if l.title.h <= 0 || l.title.w <= 0 {
		return imguiBoardRect{}
	}
	label := tr("timeline.export")
	width := max(float32(48), ui.TextSize(label, epSmallFontSize).X+12)
	width = min(width, l.title.w)
	return imguiBoardRect{l.title.x + l.title.w - width, l.title.y, width, l.title.h}
}

func (v *imguiView) timelineExportDialog() {
	from, to := v.timelineRange()
	format := timelineExportPNG
	v.cancelClick()
	v.timelineDrag = nil
	v.openLocalized("timeline.export.title", ui.Vec{X: 560, Y: 440}, func() {
		if ui.Child("timeline-export-form", imguiTaskDialogBodySize(), 0) {
			count := len(v.boardTimeline(from, to).rows)
			days := timelineDayCount(from, to)
			ui.Text(tr("timeline.export.format"), ui.TextMuted)
			at := ui.Cursor()
			keys := []string{"timeline.export.png", "timeline.export.pdf"}
			width := min(float32(360), max(float32(180), ui.Available().X))
			selected := drawImguiTabs(imguiBoardRect{at.X, at.Y, width, epTabsHeight}, "timeline-export-format/", keys, int(format))
			if selected >= 0 && selected < len(keys) {
				format = timelineExportFormat(selected)
			}
			ui.Place(ui.Vec{X: at.X, Y: at.Y + epTabsHeight + 8})
			ui.Space(0)
			ui.Wrap(tr("timeline.export.summary", from, to, count, days), ui.TextRegular)
			ui.Space(6)
			hint := "timeline.export.pngHint"
			if format == timelineExportPDF {
				hint = "timeline.export.pdfHint"
			}
			ui.Wrap(tr(hint), ui.TextSmall)
			if count == 0 {
				ui.Space(6)
				ui.Wrap(tr("timeline.export.emptyHint"), ui.TextMuted)
			}
		}
		ui.EndChild()
		ready := !v.timelineExportBusy && v.timelineExportPending == nil
		if v.taskDialogFooterEnabled(tr("common.cancel"), tr("timeline.export.action"), ready) && ready {
			v.scheduleTimelineExport(format, from, to)
		}
	})
}

func (v *imguiView) scheduleTimelineExport(format timelineExportFormat, from, to tasks.Day) {
	v.timelineExportPending = &timelineExportRequest{format: format, from: from, to: to}
	v.onFrame(v.runTimelineExportPending)
	invalidatePaint(v.a.h)
}

func (v *imguiView) runTimelineExportPending() {
	req := v.timelineExportPending
	v.timelineExportPending = nil
	if req == nil {
		return
	}
	v.runTimelineExport(*req)
}

// runTimelineExport asks for a destination when the request has no path and
// writes the encoded PNG/PDF document. It runs after the UI frame so the
// native save dialog and the offscreen renderer never nest inside ImGui.
func (v *imguiView) runTimelineExport(req timelineExportRequest) {
	if v.timelineExportBusy {
		return
	}
	v.timelineExportBusy = true
	defer func() {
		v.timelineExportBusy = false
		invalidatePaint(v.a.h)
	}()
	path := req.path
	if path == "" {
		chosen, err := v.chooseTimelineExportPath(req.format, req.from, req.to)
		if err != nil {
			v.warn(trError(err))
			return
		}
		if chosen == "" {
			return // Canceled: keep the export dialog open.
		}
		path = chosen
	}
	if err := v.writeTimelineExport(path, req.format, req.from, req.to); err != nil {
		v.warn(trError(err))
		return
	}
	if len(v.modals) > 0 {
		v.close()
	}
	v.notice(tr("timeline.export.done", path))
}

func timelineExportExtension(format timelineExportFormat) (ext, filterKey string) {
	if format == timelineExportPDF {
		return "pdf", "timeline.export.filter.pdf"
	}
	return "png", "timeline.export.filter.png"
}

func timelineExportDefaultName(format timelineExportFormat, from, to tasks.Day) string {
	ext, _ := timelineExportExtension(format)
	return fmt.Sprintf("timeline_%s_%s.%s", from, to, ext)
}

func ensureTimelineExportExtension(path string, format timelineExportFormat) string {
	ext, _ := timelineExportExtension(format)
	if strings.EqualFold(filepath.Ext(path), "."+ext) {
		return path
	}
	return path + "." + ext
}

func (v *imguiView) chooseTimelineExportPath(format timelineExportFormat, from, to tasks.Day) (string, error) {
	ext, filterKey := timelineExportExtension(format)
	const (
		overwritePrompt = 0x00000002
		hideReadOnly    = 0x00000004
		noChangeDir     = 0x00000008
		pathMustExist   = 0x00000800
		explorer        = 0x00080000
		dontAddToRecent = 0x02000000
	)
	filter := unicodeUTF16.Encode([]rune(tr(filterKey) + " (*." + ext + ")\x00*." + ext + "\x00\x00"))
	file := make([]uint16, 32768)
	copy(file, unicodeUTF16.Encode([]rune(timelineExportDefaultName(format, from, to))))
	params := openFileName{
		owner: v.a.h, filter: &filter[0], filterIndex: 1,
		file: &file[0], maxFile: uint32(len(file)),
		title:      windows.StringToUTF16Ptr(tr("timeline.export.saveTitle")),
		defaultExt: windows.StringToUTF16Ptr(ext),
		flags:      overwritePrompt | hideReadOnly | noChangeDir | pathMustExist | explorer | dontAddToRecent,
	}
	params.size = uint32(unsafe.Sizeof(params))
	ok, _, _ := getSaveFileName.Call(uintptr(unsafe.Pointer(&params)))
	runtime.KeepAlive(&params)
	if ok == 0 {
		code, _, _ := commonDialogError.Call()
		if code == 0 {
			return "", nil // Closed without choosing a path.
		}
		return "", i18n.Error("timeline.export.dialogFailed", fmt.Sprintf("%X", code))
	}
	end := slices.Index(file, 0)
	if end <= 0 {
		return "", i18n.Error("timeline.export.pathInvalid")
	}
	return ensureTimelineExportExtension(windows.UTF16ToString(file[:end]), format), nil
}

func (v *imguiView) writeTimelineExport(path string, format timelineExportFormat, from, to tasks.Day) error {
	data, err := v.encodeTimelineExport(format, from, to)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return i18n.Wrap("timeline.export.failed", err)
	}
	return nil
}

func (v *imguiView) encodeTimelineExport(format timelineExportFormat, from, to tasks.Day) ([]byte, error) {
	if issue := timelineRangeIssue(from, to); issue != "" {
		return nil, i18n.Error(issue)
	}
	if v.main.surface == nil {
		return nil, i18n.Error("timeline.export.unavailable")
	}
	if format == timelineExportPDF {
		return v.encodeTimelineExportPDF(from, to)
	}
	return v.encodeTimelineExportPNG(from, to)
}

// timelineExportPhys converts a logical size to physical pixels exactly like
// imgui.Surface.BeginExport/EndExport.
func timelineExportPhys(logical, scale float32) int {
	return int(math.Round(float64(logical) * float64(scale)))
}

func timelineExportPNGDayWidth(days int, scale, nameWidth, margin float32) (float32, bool) {
	if days <= 0 || !(scale > 0) {
		return 0, false
	}
	maxLogicalW := float32(timelineExportMaxPNGWidth)/scale - 2*margin
	chartMax := maxLogicalW - nameWidth
	if chartMax <= 0 {
		return 0, false
	}
	dayWidth := timelineExportPNGDefaultDayW
	if float32(days)*dayWidth > chartMax {
		dayWidth = chartMax / float32(days)
	}
	dayWidth = float32(math.Floor(float64(dayWidth)*2)) / 2
	if dayWidth < timelineExportMinDayWidth {
		dayWidth = float32(math.Floor(float64(chartMax/float32(days))*100)) / 100
	}
	for dayWidth >= timelineExportMinDayWidth &&
		timelineExportPhys(2*margin+nameWidth+float32(days)*dayWidth, scale) > timelineExportMaxPNGWidth {
		dayWidth -= 0.5
	}
	if dayWidth < timelineExportMinDayWidth {
		return 0, false
	}
	return dayWidth, true
}

// timelineExportPDFColumns chooses the day width and how many date columns fit
// on one A4 landscape page. Pages are balanced so the last page is not a
// narrow remainder when a few columns move to an extra page.
func timelineExportPDFColumns(days int, chartWidth, baseDayWidth float32) (columns int, dayWidth float32) {
	if days <= 0 || chartWidth <= 0 || baseDayWidth <= 0 {
		return 0, 0
	}
	columns = int(chartWidth / baseDayWidth)
	if columns < 1 {
		columns = 1
	}
	if columns > days {
		columns = days
	}
	pages := (days + columns - 1) / columns
	columns = (days + pages - 1) / pages
	dayWidth = chartWidth / float32(columns)
	return columns, dayWidth
}

func timelineExportRowChunks(cells []timelineCell, lineCount int, bodyHeight float32) [][2]int {
	if lineCount <= 0 || bodyHeight <= 0 {
		return nil
	}
	var chunks [][2]int
	start := 0
	used := float32(0)
	for i := 0; i < lineCount; i++ {
		height := timelineRowHeight
		if i < len(cells) {
			height = cells[i].height
		}
		// A row taller than a whole page still occupies a page of its own
		// instead of disappearing.
		if i > start && used+height > bodyHeight+0.01 {
			chunks = append(chunks, [2]int{start, i})
			start, used = i, 0
		}
		used += height
	}
	return append(chunks, [2]int{start, lineCount})
}

// timelineExportLayout is measured inside an export ImGui frame because text
// wrapping uses the active font.
type timelineExportLayout struct {
	board         *imguiBoardTimeline
	from, to      tasks.Day // Displayed chart range: leading empty cells are trimmed.
	rangeFrom     tasks.Day // Selected range shown in the header summary.
	rangeTo       tasks.Day
	unit          timelineViewScale
	cells         int
	dayWidth      float32
	hourly        bool
	textWidth     float32
	nameWidth     float32
	contentHeight float32
}

func (v *imguiView) measureTimelineExport(from, to tasks.Day, dayWidth, nameWidth, chartWidth float32) timelineExportLayout {
	board := v.boardTimeline(from, to)
	geom := v.timelineRangeGeometry(board, from, to)
	geom.dayWidth = dayWidth
	textWidth := max(float32(1), chartWidth-60)
	if v.a.state.Settings.TimelineAdaptive {
		adaptive := v.measureTimelineAdaptiveGeom(board, geom, textWidth)
		v.layoutTimelineAdaptiveCellsGeom(board, adaptive, nameWidth, geom)
	} else {
		board.layoutCellsGeom(textWidth, geom)
	}
	return timelineExportLayout{
		board: board, from: geom.from, to: to, rangeFrom: from, rangeTo: to, unit: geom.unit, cells: geom.cells,
		dayWidth: dayWidth, hourly: geom.hourly,
		textWidth: textWidth, nameWidth: nameWidth, contentHeight: board.contentHeight,
	}
}

func (layout timelineExportLayout) geometry() timelineGeometry {
	return timelineGeometry{unit: layout.unit, from: layout.from, to: layout.to, rangeFrom: layout.rangeFrom, cells: layout.cells, dayWidth: layout.dayWidth, hourly: layout.hourly}
}

// exportMeasureFrame opens a 1x1 offscreen frame to run text measurement and
// immediately discards its pixels.
func (v *imguiView) exportMeasureFrame(appearance ui.Appearance, measure func()) error {
	canvas := ui.Vec{X: 1, Y: 1}
	if err := v.main.surface.BeginExport(appearance, canvas); err != nil {
		return i18n.Wrap("timeline.export.failed", err)
	}
	measure()
	if _, _, _, err := v.main.surface.EndExport(canvas); err != nil {
		return i18n.Wrap("timeline.export.failed", err)
	}
	return nil
}

func (v *imguiView) encodeTimelineExportPNG(from, to tasks.Day) ([]byte, error) {
	if v.main.surface == nil {
		return nil, i18n.Error("timeline.export.unavailable")
	}
	appearance := v.timelineExportAppearance()
	if appearance.Scale > 4 {
		appearance.Scale = 4
	}
	// Leading empty dates are trimmed and one-day ranges use the time axis, so
	// measure the geometry once to size the chart columns.
	board := v.boardTimeline(from, to)
	geom := v.timelineRangeGeometry(board, from, to)
	days := geom.cells
	nameWidth := timelineExportNameW
	dayWidth, ok := timelineExportPNGDayWidth(days, appearance.Scale, nameWidth, timelineExportMargin)
	if !ok {
		return nil, i18n.Error("timeline.export.tooLarge")
	}
	if geom.hourly {
		// A single-day time axis exports wider so clock positions are readable.
		dayWidth = min(dayWidth, timelineExportPNGMaxHourlyDayW)
	}
	totalW := 2*timelineExportMargin + nameWidth + float32(days)*dayWidth
	var layout timelineExportLayout
	var totalH float32
	var widthPhys, heightPhys int
	for attempt := 0; attempt < 4; attempt++ {
		if err := v.exportMeasureFrame(appearance, func() {
			layout = v.measureTimelineExport(from, to, dayWidth, nameWidth, float32(days)*dayWidth)
		}); err != nil {
			return nil, err
		}
		contentH := layout.contentHeight
		if contentH <= 0 {
			contentH = 80
		}
		totalH = timelineExportMargin + timelineExportHeaderH + timelineExportGap +
			timelineHeaderHeight + contentH + timelineExportMargin
		widthPhys, heightPhys = timelineExportPhys(totalW, appearance.Scale), timelineExportPhys(totalH, appearance.Scale)
		if widthPhys <= 0 || heightPhys <= 0 || widthPhys > timelineExportMaxDim || heightPhys > timelineExportMaxDim {
			return nil, i18n.Error("timeline.export.tooLarge")
		}
		pixels := int64(widthPhys) * int64(heightPhys)
		if pixels <= timelineExportMaxPixels {
			break
		}
		factor := math.Sqrt(float64(timelineExportMaxPixels)/float64(pixels)) * 0.98
		appearance.Scale *= float32(factor)
		if appearance.Scale < 0.25 {
			appearance.Scale = 0.25
		}
	}
	// The layout wraps text with the active scale, so re-measure with the final
	// scale if the loop ended right after shrinking it.
	if err := v.exportMeasureFrame(appearance, func() {
		layout = v.measureTimelineExport(from, to, dayWidth, nameWidth, float32(days)*dayWidth)
	}); err != nil {
		return nil, err
	}
	contentH := layout.contentHeight
	if contentH <= 0 {
		contentH = 80
	}
	totalH = timelineExportMargin + timelineExportHeaderH + timelineExportGap +
		timelineHeaderHeight + contentH + timelineExportMargin
	widthPhys, heightPhys = timelineExportPhys(totalW, appearance.Scale), timelineExportPhys(totalH, appearance.Scale)
	if widthPhys <= 0 || heightPhys <= 0 || widthPhys > timelineExportMaxDim || heightPhys > timelineExportMaxDim ||
		int64(widthPhys)*int64(heightPhys) > timelineExportMaxPixels {
		return nil, i18n.Error("timeline.export.tooLarge")
	}
	tilePhys := timelineExportMaxPixels / widthPhys
	tilePhys = min(tilePhys, timelineExportMaxDim)
	if tilePhys < 1 {
		tilePhys = 1
	}
	image := make([]byte, widthPhys*heightPhys*4)
	savedSelected := v.selected
	v.selected = tasks.Ref{}
	defer func() { v.selected = savedSelected }()
	for topPhys := 0; topPhys < heightPhys; {
		tileH := min(tilePhys, heightPhys-topPhys)
		// BeginExport rounds the logical canvas to physical pixels; derive the
		// logical height from the physical tile so EndExport matches exactly.
		canvas := ui.Vec{X: totalW, Y: float32(tileH) / appearance.Scale}
		offsetY := float32(topPhys) / appearance.Scale
		if err := v.main.surface.BeginExport(appearance, canvas); err != nil {
			return nil, i18n.Wrap("timeline.export.failed", err)
		}
		v.drawTimelineExportPNGTile(layout, offsetY, canvas.Y)
		pixels, gotW, gotH, err := v.main.surface.EndExport(canvas)
		if err != nil {
			return nil, i18n.Wrap("timeline.export.failed", err)
		}
		if gotW != widthPhys || gotH != tileH {
			return nil, i18n.Error("timeline.export.tooLarge")
		}
		rowBytes := gotW * 4
		for y := 0; y < gotH; y++ {
			copy(image[(topPhys+y)*rowBytes:(topPhys+y+1)*rowBytes], pixels[y*rowBytes:(y+1)*rowBytes])
		}
		topPhys += gotH
	}
	return exportimg.EncodePNG(widthPhys, heightPhys, image)
}

func (v *imguiView) drawTimelineExportHeader(r imguiBoardRect, from, to tasks.Day, count int, extra string) {
	imguiBoardRect{r.x, r.y, r.w, 24}.text(tr("timeline.title"), ui.Ink, epTitleSize, 0)
	summary := tr("timeline.export.summary", from, to, count, timelineDayCount(from, to))
	if extra != "" {
		summary += " · " + extra
	}
	imguiBoardRect{r.x, r.y + 22, r.w, 16}.text(summary, ui.MutedInk, epSmallFontSize, 0)
}

func (v *imguiView) drawTimelineExportNamesHead(r imguiBoardRect) {
	r.box(ui.Field, ui.NoColor, 0)
	r.inset(12, 0).text(tr("timeline.taskColumn"), ui.MutedInk, epSmallFontSize, 0)
	r.bottomRule(ui.Divider)
}

// drawTimelineExportPNGTile paints the full-width PNG image shifted up by
// offsetY into the current export frame.
func (v *imguiView) drawTimelineExportPNGTile(layout timelineExportLayout, offsetY, tileHeight float32) {
	board := layout.board
	margin, nameWidth := timelineExportMargin, timelineExportNameW
	dayWidth, days := layout.dayWidth, layout.cells
	g := layout.geometry()
	chartX := margin + nameWidth
	chartW := float32(days) * dayWidth
	totalW := chartX + chartW + margin
	top := margin - offsetY
	v.timelineExportPainting = true
	defer func() { v.timelineExportPainting = false }()
	v.drawTimelineExportHeader(imguiBoardRect{margin, top, totalW - 2*margin, timelineExportHeaderH}, layout.rangeFrom, layout.rangeTo, len(board.rows), "")
	contentTop := top + timelineExportHeaderH + timelineExportGap
	v.drawTimelineExportNamesHead(imguiBoardRect{margin, contentTop, nameWidth, timelineHeaderHeight})
	axis := imguiBoardRect{chartX, contentTop, chartW, timelineHeaderHeight}
	major, minor := v.timelineExportAxisTicks(g)
	v.drawTimelineAxisGeom(axis, g, axis.x, axis.w, major, minor)
	bodyTop := contentTop + timelineHeaderHeight
	bodyH := layout.contentHeight
	if bodyH <= 0 {
		bodyH = 80
	}
	if len(board.lines) == 0 {
		imguiBoardRect{chartX, bodyTop, chartW, bodyH}.text(tr("timeline.empty"), ui.MutedInk, epFontSize, .5)
	} else {
		chartBody := imguiBoardRect{chartX, bodyTop, chartW, bodyH}
		ui.PushClipRect(chartBody.start(), chartBody.end())
		v.drawTimelineExportChartBody(chartBody, layout, 0, len(board.lines), g, major, minor)
		ui.PopClipRect()
		namesBody := imguiBoardRect{margin, bodyTop, nameWidth, bodyH}
		ui.PushClipRect(namesBody.start(), namesBody.end())
		v.drawTimelineExportNames(namesBody, layout, 0, len(board.lines))
		ui.PopClipRect()
	}
	imguiBoardRect{chartX - 1, contentTop, 1, timelineHeaderHeight + bodyH}.box(ui.Divider, ui.NoColor, 0)
}

func (v *imguiView) timelineExportAxisTicks(g timelineGeometry) (major, minor []timelineTick) {
	return g.axisTicks()
}

// drawTimelineExportChartBody paints the grid and the selected rows. Cell
// heights come from the full-range measurement; g clips bars to the current
// PNG image or PDF date chunk.
func (v *imguiView) drawTimelineExportChartBody(chartBody imguiBoardRect, layout timelineExportLayout, firstLine, lastLine int, g timelineGeometry, major, minor []timelineTick) {
	board := layout.board
	cells := make([]timelineCell, 0, max(0, lastLine-firstLine))
	top := float32(0)
	for i := firstLine; i < lastLine && i < len(board.cells); i++ {
		c := board.cells[i]
		c.top = top
		cells = append(cells, c)
		top += c.height
	}
	gridRect := imguiBoardRect{chartBody.x, chartBody.y, chartBody.w, top}
	v.drawTimelineGridGeom(gridRect, g, cells, major, minor)
	v.drawTimelineTodayGeom(gridRect, g)
	for idx, c := range cells {
		line := board.lines[firstLine+idx]
		rowRect := imguiBoardRect{chartBody.x, chartBody.y + c.top, chartBody.w, c.height}
		if line.isCategory {
			rowRect.box(ui.Field, ui.NoColor, 0)
			rowRect.bottomRule(ui.LightBorder)
			continue
		}
		row := board.rows[board.rowByID[line.taskID]]
		v.drawTimelineTaskCellGeom(rowRect, c, row, g, chartBody.x+30, layout.textWidth)
	}
}

func (v *imguiView) drawTimelineExportNames(namesBody imguiBoardRect, layout timelineExportLayout, firstLine, lastLine int) {
	board := layout.board
	y := namesBody.y
	for i := firstLine; i < lastLine && i < len(board.cells); i++ {
		c := board.cells[i]
		rect := imguiBoardRect{namesBody.x, y, namesBody.w, c.height}
		v.drawTimelineName(rect, board, board.lines[i], rect.y)
		y += c.height
	}
}

type timelineExportPDFPlan struct {
	layout       timelineExportLayout
	dayWidth     float32
	columns      int
	horizontal   int
	rowChunks    [][2]int
	namesWidth   float32
	chartWidth   float32
	pageW, pageH float32
	bodyHeight   float32
	pages        int
	appearance   ui.Appearance
}

func (v *imguiView) planTimelineExportPDF(from, to tasks.Day, appearance ui.Appearance) (timelineExportPDFPlan, error) {
	board := v.boardTimeline(from, to)
	geom := v.timelineRangeGeometry(board, from, to)
	days := geom.cells
	margin := timelineExportMargin
	namesWidth := timelineExportNameW
	chartX := margin + namesWidth + 1
	chartWidth := timelineExportPageW - margin - chartX
	columns, dayWidth := timelineExportPDFColumns(days, chartWidth, timelineExportPDFBaseDayWidth)
	if columns <= 0 || dayWidth <= 0 {
		return timelineExportPDFPlan{}, i18n.Error("timeline.export.tooLarge")
	}
	bodyTop := margin + timelineExportHeaderH + timelineExportGap + timelineHeaderHeight
	bodyHeight := timelineExportPageH - margin - bodyTop
	plan := timelineExportPDFPlan{
		dayWidth: dayWidth, columns: columns, horizontal: (days + columns - 1) / columns,
		namesWidth: namesWidth, chartWidth: chartWidth, pageW: timelineExportPageW, pageH: timelineExportPageH,
		bodyHeight: bodyHeight, appearance: appearance,
	}
	for attempt := 0; attempt < 4; attempt++ {
		if err := v.exportMeasureFrame(appearance, func() {
			plan.layout = v.measureTimelineExport(from, to, dayWidth, namesWidth, chartWidth)
		}); err != nil {
			return timelineExportPDFPlan{}, err
		}
		plan.rowChunks = timelineExportRowChunks(plan.layout.board.cells, len(plan.layout.board.lines), bodyHeight)
		vertical := max(1, len(plan.rowChunks))
		plan.pages = plan.horizontal * vertical
		pageWPhys := timelineExportPhys(plan.pageW, appearance.Scale)
		pageHPhys := timelineExportPhys(plan.pageH, appearance.Scale)
		if pageWPhys <= 0 || pageHPhys <= 0 || pageWPhys > timelineExportMaxDim || pageHPhys > timelineExportMaxDim {
			return timelineExportPDFPlan{}, i18n.Error("timeline.export.tooLarge")
		}
		pixels := int64(plan.pages) * int64(pageWPhys) * int64(pageHPhys)
		if pixels <= timelineExportMaxPixels {
			break
		}
		factor := math.Sqrt(float64(timelineExportMaxPixels)/float64(pixels)) * 0.98
		appearance.Scale *= float32(factor)
		if appearance.Scale < 0.25 {
			appearance.Scale = 0.25
		}
		plan.appearance = appearance
	}
	// Re-measure with the final scale so wrapped text heights and row chunks
	// match the appearance actually rendered.
	if err := v.exportMeasureFrame(plan.appearance, func() {
		plan.layout = v.measureTimelineExport(from, to, dayWidth, namesWidth, chartWidth)
	}); err != nil {
		return timelineExportPDFPlan{}, err
	}
	plan.rowChunks = timelineExportRowChunks(plan.layout.board.cells, len(plan.layout.board.lines), bodyHeight)
	if len(plan.rowChunks) == 0 {
		plan.rowChunks = [][2]int{{0, 0}}
	}
	vertical := max(1, len(plan.rowChunks))
	plan.pages = plan.horizontal * vertical
	pageWPhys := timelineExportPhys(plan.pageW, plan.appearance.Scale)
	pageHPhys := timelineExportPhys(plan.pageH, plan.appearance.Scale)
	if pageWPhys <= 0 || pageHPhys <= 0 || pageWPhys > timelineExportMaxDim || pageHPhys > timelineExportMaxDim ||
		int64(plan.pages)*int64(pageWPhys)*int64(pageHPhys) > timelineExportMaxPixels {
		return timelineExportPDFPlan{}, i18n.Error("timeline.export.tooLarge")
	}
	return plan, nil
}

func (v *imguiView) encodeTimelineExportPDF(from, to tasks.Day) ([]byte, error) {
	if v.main.surface == nil {
		return nil, i18n.Error("timeline.export.unavailable")
	}
	appearance := v.timelineExportAppearance()
	if appearance.Scale > 1.5 {
		appearance.Scale = 1.5
	}
	plan, err := v.planTimelineExportPDF(from, to, appearance)
	if err != nil {
		return nil, err
	}
	appearance = plan.appearance
	days := plan.layout.cells
	board := plan.layout.board
	rows := max(1, len(plan.rowChunks))
	savedSelected := v.selected
	v.selected = tasks.Ref{}
	defer func() { v.selected = savedSelected }()
	pages := make([]exportimg.Page, 0, plan.pages)
	canvas := ui.Vec{X: plan.pageW, Y: plan.pageH}
	for h := 0; h < plan.horizontal; h++ {
		startOffset := h * plan.columns
		chunkDays := min(plan.columns, days-startOffset)
		chunkFrom := timelineCellAdd(plan.layout.unit, plan.layout.from, startOffset)
		chunkTo := min(plan.layout.to, timelineCellEnd(plan.layout.unit, timelineCellAdd(plan.layout.unit, chunkFrom, chunkDays-1)))
		chunkW := float32(chunkDays) * plan.dayWidth
		chunk := timelineGeometry{unit: plan.layout.unit, from: chunkFrom, to: chunkTo, rangeFrom: plan.layout.rangeFrom, cells: chunkDays, dayWidth: plan.dayWidth, hourly: plan.layout.hourly}
		major, minor := v.timelineExportAxisTicks(chunk)
		for rowIndex, rowChunk := range plan.rowChunks {
			pageIndex := h*rows + rowIndex
			if err := v.main.surface.BeginExport(appearance, canvas); err != nil {
				return nil, i18n.Wrap("timeline.export.failed", err)
			}
			v.drawTimelineExportPDFPage(plan, board, chunk, chunkW, rowChunk, pageIndex+1, plan.pages, major, minor)
			pixels, w, hpx, err := v.main.surface.EndExport(canvas)
			if err != nil {
				return nil, i18n.Wrap("timeline.export.failed", err)
			}
			pages = append(pages, exportimg.Page{
				Width: w, Height: hpx, Pixels: pixels,
				WidthPt: timelineExportPDFWidthPt, HeightPt: timelineExportPDFHeightPt,
			})
		}
	}
	return exportimg.EncodePDF(pages)
}

func (v *imguiView) drawTimelineExportPDFPage(plan timelineExportPDFPlan, board *imguiBoardTimeline, chunk timelineGeometry, chunkW float32, rowChunk [2]int, page, pageCount int, major, minor []timelineTick) {
	margin := timelineExportMargin
	v.timelineExportPainting = true
	defer func() { v.timelineExportPainting = false }()
	v.drawTimelineExportHeader(imguiBoardRect{margin, margin, plan.pageW - 2*margin, timelineExportHeaderH},
		plan.layout.rangeFrom, plan.layout.rangeTo, len(board.rows), tr("timeline.export.page", page, pageCount))
	contentTop := margin + timelineExportHeaderH + timelineExportGap
	v.drawTimelineExportNamesHead(imguiBoardRect{margin, contentTop, plan.namesWidth, timelineHeaderHeight})
	chartX := margin + plan.namesWidth + 1
	axis := imguiBoardRect{chartX, contentTop, chunkW, timelineHeaderHeight}
	v.drawTimelineAxisGeom(axis, chunk, 0, axis.w, major, minor)
	bodyTop := contentTop + timelineHeaderHeight
	bodyH := plan.bodyHeight
	chartBody := imguiBoardRect{chartX, bodyTop, chunkW, bodyH}
	namesBody := imguiBoardRect{margin, bodyTop, plan.namesWidth, bodyH}
	if len(board.lines) == 0 {
		chartBody.text(tr("timeline.empty"), ui.MutedInk, epFontSize, .5)
	} else {
		ui.PushClipRect(chartBody.start(), chartBody.end())
		v.drawTimelineExportChartBody(chartBody, plan.layout, rowChunk[0], rowChunk[1], chunk, major, minor)
		ui.PopClipRect()
		ui.PushClipRect(namesBody.start(), namesBody.end())
		v.drawTimelineExportNames(namesBody, plan.layout, rowChunk[0], rowChunk[1])
		ui.PopClipRect()
	}
	imguiBoardRect{chartX - 1, contentTop, 1, timelineHeaderHeight + bodyH}.box(ui.Divider, ui.NoColor, 0)
	imguiBoardRect{margin, bodyTop + bodyH, plan.pageW - 2*margin, 1}.box(ui.Divider, ui.NoColor, 0)
}
