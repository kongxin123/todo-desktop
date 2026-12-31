//go:build cgo

package winui

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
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
	timelineExportMargin       = float32(24)
	timelineExportHeaderH      = float32(44)
	timelineExportGap          = float32(10)
	timelineExportNameW        = float32(280)
	timelineExportPageW        = float32(1120)
	timelineExportPageH        = float32(792)
	timelineExportPDFWidthPt   = 841.89 // A4 landscape
	timelineExportPDFHeightPt  = 595.28
	timelineExportMaxDim       = 16384 // D3D11_REQ_TEXTURE2D_U_OR_V_DIMENSION
	timelineExportMaxPixels    = 24_000_000
	timelineExportPNGMaxPixels = 24_000_000
	timelineExportPNGMaxWPhys  = 4000 // Physical width cap per PNG page; fits a 1080p/2K screen at readable size.
	timelineExportPNGMaxPages  = 40
	timelineExportPDFMaxPages  = 120
	timelineExportMinScale     = float32(0.5)
	timelineExportPNGCellW     = float32(120) // Logical width of one date cell in PNG images.
	timelineExportPDFCellW     = float32(108) // Preferred logical width of one date cell in PDF pages.
	timelineExportChartX       = timelineExportMargin + timelineExportNameW + 1
	timelineExportChartW       = timelineExportPageW - timelineExportMargin - timelineExportChartX
	timelineExportBodyTop      = timelineExportMargin + timelineExportHeaderH + timelineExportGap + timelineHeaderHeight
	timelineExportBodyH        = timelineExportPageH - timelineExportMargin - timelineExportBodyTop
)

var getSaveFileName = commonDialogs.NewProc("GetSaveFileNameW")

// timelineExportScale is the logical-to-pixel scale used for exports. It is
// independent of the screen DPI and font-size setting: exported documents use
// the default 14 px type rendered at 2x for crisp text on any display.
const timelineExportScale = float32(2)

func (v *imguiView) timelineExportAppearance() ui.Appearance {
	settings := v.a.state.Settings
	return ui.Appearance{
		Theme: settings.EffectiveThemeFor(v.a.presets, v.a.darkMode()),
		Font:  imguiFontChoices[imguiFontIndex(settings.FontStyle)].font,
		Scale: timelineExportScale,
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
	v.openLocalized("timeline.export.title", ui.Vec{X: 580, Y: 470}, func() {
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
	paths, err := v.writeTimelineExport(path, req.format, req.from, req.to)
	if err != nil {
		v.warn(trError(err))
		return
	}
	if len(v.modals) > 0 {
		v.close()
	}
	if len(paths) > 1 {
		v.notice(tr("timeline.export.doneParts", len(paths), filepath.Dir(paths[0])))
	} else {
		v.notice(tr("timeline.export.done", paths[0]))
	}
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

// timelineExportPartPaths expands the chosen path into the files a multi-part
// export writes: the first part uses the chosen path and later parts append
// _2, _3, ... before the extension.
func timelineExportPartPaths(path string, count int) []string {
	if count <= 1 {
		return []string{path}
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	paths := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		if i == 1 {
			paths = append(paths, path)
		} else {
			paths = append(paths, stem+"_"+strconv.Itoa(i)+ext)
		}
	}
	return paths
}

func (v *imguiView) writeTimelineExport(path string, format timelineExportFormat, from, to tasks.Day) ([]string, error) {
	if issue := timelineRangeIssue(from, to); issue != "" {
		return nil, i18n.Error(issue)
	}
	if v.main.surface == nil {
		return nil, i18n.Error("timeline.export.unavailable")
	}
	if format == timelineExportPDF {
		data, err := v.encodeTimelineExportPDF(from, to)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			return nil, i18n.Wrap("timeline.export.failed", err)
		}
		return []string{path}, nil
	}
	images, err := v.encodeTimelineExportPNG(from, to)
	if err != nil {
		return nil, err
	}
	paths := timelineExportPartPaths(path, len(images))
	for i, data := range images {
		if err := os.WriteFile(paths[i], data, 0600); err != nil {
			return nil, i18n.Wrap("timeline.export.failed", err)
		}
	}
	return paths, nil
}

// timelineExportPhys converts a logical size to physical pixels exactly like
// imgui.Surface.BeginExport/EndExport.
func timelineExportPhys(logical, scale float32) int {
	return int(math.Round(float64(logical) * float64(scale)))
}

// timelineExportColumns distributes date cells across horizontal bands so no
// band holds more than maxColumns cells, balancing the remainder evenly.
func timelineExportColumns(cells, maxColumns int) (columns, bands int) {
	if cells <= 0 || maxColumns <= 0 {
		return 0, 0
	}
	columns = min(cells, maxColumns)
	bands = (cells + columns - 1) / columns
	columns = (cells + bands - 1) / bands
	return columns, bands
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

// exportMeasureFrame opens a tiny offscreen frame to run text measurement and
// immediately discards its pixels. The canvas is large enough to stay above
// one physical pixel at the minimum export scale.
func (v *imguiView) exportMeasureFrame(appearance ui.Appearance, measure func()) error {
	canvas := ui.Vec{X: 64, Y: 64}
	if err := v.main.surface.BeginExport(appearance, canvas); err != nil {
		return i18n.Wrap("timeline.export.failed", err)
	}
	measure()
	if _, _, _, err := v.main.surface.EndExport(canvas); err != nil {
		return i18n.Wrap("timeline.export.failed", err)
	}
	return nil
}

// timelineExportPNGPlan lays out one PNG image per horizontal date band.
type timelineExportPNGPlan struct {
	layout     timelineExportLayout
	columns    int
	bands      int
	cellWidth  float32
	namesWidth float32
	imageW     float32
	appearance ui.Appearance
}

func (v *imguiView) planTimelineExportPNG(from, to tasks.Day, appearance ui.Appearance) (timelineExportPNGPlan, error) {
	board := v.boardTimeline(from, to)
	geom := v.timelineRangeGeometry(board, from, to)
	cells := geom.cells
	if cells <= 0 {
		return timelineExportPNGPlan{}, i18n.Error("timeline.export.tooLarge")
	}
	namesWidth := timelineExportNameW
	cellWidth := timelineExportPNGCellW
	maxLogicalW := float32(timelineExportPNGMaxWPhys)/appearance.Scale - 2*timelineExportMargin
	maxColumns := int((maxLogicalW - namesWidth) / cellWidth)
	if maxColumns < 1 {
		return timelineExportPNGPlan{}, i18n.Error("timeline.export.tooLarge")
	}
	// Keep the number of PNG pages reasonable: when the readable cell width
	// would need more pages than the cap, allow more columns per page (down to
	// a minimum cell width) instead.
	minColumns := (cells + timelineExportPNGMaxPages - 1) / timelineExportPNGMaxPages
	if minColumns > maxColumns {
		maxColumns = minColumns
	}
	columns, bands := timelineExportColumns(cells, maxColumns)
	if bands > timelineExportPNGMaxPages {
		columns, bands = minColumns, timelineExportPNGMaxPages
	}
	imageW := 2*timelineExportMargin + namesWidth + float32(columns)*cellWidth
	chartW := float32(columns) * cellWidth
	plan := timelineExportPNGPlan{
		columns: columns, bands: bands, cellWidth: cellWidth, namesWidth: namesWidth, imageW: imageW,
		appearance: appearance,
	}
	// Shrink the scale only when a single page would exceed the pixel budget
	// (for example a very tall task list); cell width stays fixed so text
	// remains legible.
	for attempt := 0; ; attempt++ {
		if err := v.exportMeasureFrame(appearance, func() {
			plan.layout = v.measureTimelineExport(from, to, cellWidth, namesWidth, chartW)
		}); err != nil {
			return timelineExportPNGPlan{}, err
		}
		totalH := timelineExportMargin + timelineExportHeaderH + timelineExportGap + timelineHeaderHeight +
			max(float32(80), plan.layout.contentHeight) + timelineExportMargin
		wPhys, hPhys := timelineExportPhys(imageW, appearance.Scale), timelineExportPhys(totalH, appearance.Scale)
		if wPhys <= 0 || hPhys <= 0 || wPhys > timelineExportMaxDim {
			return timelineExportPNGPlan{}, i18n.Error("timeline.export.tooLarge")
		}
		if int64(wPhys)*int64(hPhys) <= timelineExportPNGMaxPixels {
			plan.appearance = appearance
			break
		}
		if attempt >= 5 || appearance.Scale <= timelineExportMinScale {
			return timelineExportPNGPlan{}, i18n.Error("timeline.export.tooLarge")
		}
		appearance.Scale = max(timelineExportMinScale, appearance.Scale*0.8)
	}
	// Re-measure once with the final appearance so wrapping matches what is drawn.
	if err := v.exportMeasureFrame(plan.appearance, func() {
		plan.layout = v.measureTimelineExport(from, to, cellWidth, namesWidth, chartW)
	}); err != nil {
		return timelineExportPNGPlan{}, err
	}
	return plan, nil
}

// encodeTimelineExportPNG renders one PNG image per horizontal date band, so
// long ranges keep readable cells instead of squeezing into one strip.
func (v *imguiView) encodeTimelineExportPNG(from, to tasks.Day) ([][]byte, error) {
	if v.main.surface == nil {
		return nil, i18n.Error("timeline.export.unavailable")
	}
	appearance := v.timelineExportAppearance()
	plan, err := v.planTimelineExportPNG(from, to, appearance)
	if err != nil {
		return nil, err
	}
	appearance = plan.appearance
	scale := appearance.Scale
	cells := plan.layout.cells
	board := plan.layout.board
	bodyH := max(float32(80), plan.layout.contentHeight)
	totalLogicalH := timelineExportMargin + timelineExportHeaderH + timelineExportGap + timelineHeaderHeight + bodyH + timelineExportMargin
	widthPhys, heightPhys := timelineExportPhys(plan.imageW, scale), timelineExportPhys(totalLogicalH, scale)
	if widthPhys <= 0 || heightPhys <= 0 || widthPhys > timelineExportMaxDim ||
		int64(widthPhys)*int64(heightPhys) > timelineExportPNGMaxPixels {
		return nil, i18n.Error("timeline.export.tooLarge")
	}
	// Render each band in vertical tiles when the full image height would
	// exceed the D3D11 texture limit; the tiles are stitched back together.
	tilePhys := min(timelineExportMaxDim, heightPhys)
	savedSelected := v.selected
	v.selected = tasks.Ref{}
	defer func() { v.selected = savedSelected }()
	image := make([]byte, widthPhys*heightPhys*4)
	images := make([][]byte, 0, plan.bands)
	for band := 0; band < plan.bands; band++ {
		startOffset := band * plan.columns
		chunkCells := min(plan.columns, cells-startOffset)
		chunkFrom := timelineCellAdd(plan.layout.unit, plan.layout.from, startOffset)
		chunkTo := min(plan.layout.to, timelineCellEnd(plan.layout.unit, timelineCellAdd(plan.layout.unit, chunkFrom, chunkCells-1)))
		chunkW := float32(chunkCells) * plan.cellWidth
		chunk := timelineGeometry{unit: plan.layout.unit, from: chunkFrom, to: chunkTo, rangeFrom: plan.layout.rangeFrom, cells: chunkCells, dayWidth: plan.cellWidth, hourly: plan.layout.hourly}
		major, minor := chunk.axisTicks()
		for topPhys := 0; topPhys < heightPhys; {
			tileH := min(tilePhys, heightPhys-topPhys)
			tileCanvas := ui.Vec{X: plan.imageW, Y: float32(tileH) / scale}
			if err := v.main.surface.BeginExport(appearance, tileCanvas); err != nil {
				return nil, i18n.Wrap("timeline.export.failed", err)
			}
			v.drawTimelineExportPNGPage(plan, board, chunk, chunkW, band+1, plan.bands, major, minor, float32(topPhys)/scale)
			pixels, gotW, gotH, err := v.main.surface.EndExport(tileCanvas)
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
		data, err := exportimg.EncodePNG(widthPhys, heightPhys, image)
		if err != nil {
			return nil, i18n.Wrap("timeline.export.failed", err)
		}
		images = append(images, data)
	}
	return images, nil
}

func (v *imguiView) drawTimelineExportHeader(r imguiBoardRect, from, to tasks.Day, count int, extra string) {
	imguiBoardRect{r.x, r.y, r.w, 24}.text(tr("timeline.title"), ui.Ink, epTitleSize, 0)
	summary := tr("timeline.export.summary", from, to, count, timelineDayCount(from, to))
	if extra != "" {
		summary += " · " + extra
	}
	imguiBoardRect{r.x, r.y + 24, r.w, 18}.text(summary, ui.MutedInk, epSmallFontSize, 0)
}

func (v *imguiView) drawTimelineExportNamesHead(r imguiBoardRect) {
	r.box(ui.Field, ui.NoColor, 0)
	r.inset(12, 0).text(tr("timeline.taskColumn"), ui.MutedInk, epSmallFontSize, 0)
	r.bottomRule(ui.Divider)
}

// drawTimelineExportAxis paints the date axis for an export. It draws every
// tick centered in its cell with no on-screen today badge or viewport clamping.
func (v *imguiView) drawTimelineExportAxis(r imguiBoardRect, g timelineGeometry, major, minor []timelineTick) {
	r.box(ui.Field, ui.NoColor, 0)
	for _, tick := range major {
		x, w := r.x+tick.offset*g.dayWidth, tick.span*g.dayWidth
		imguiBoardRect{x + 4, r.y + 1, max(float32(0), w-8), 23}.text(tick.label, ui.Ink, epSmallFontSize, .5)
		imguiBoardRect{x, r.y, 1, r.h}.box(ui.Divider, ui.NoColor, 0)
	}
	for _, tick := range minor {
		x, w := r.x+tick.offset*g.dayWidth, tick.span*g.dayWidth
		imguiBoardRect{x + 4, r.y + 25, max(float32(0), w-8), 23}.text(tick.label, ui.MutedInk, epSmallFontSize, .5)
	}
	r.bottomRule(ui.Divider)
}

// drawTimelineExportGrid paints the date grid for an export: the weekend wash
// in day view, hour lines in hourly view, and a divider at every tick.
func (v *imguiView) drawTimelineExportGrid(r imguiBoardRect, g timelineGeometry, cells []timelineCell, major, minor []timelineTick) {
	if !g.hourly && timelineCellUnit(g.unit) == timelineScaleDay {
		for offset := 0; offset < g.cells; offset++ {
			d := g.from.Add(offset).CalendarTime()
			if tasks.WeekdayIndex(d) >= 5 {
				imguiBoardRect{r.x + float32(offset)*g.dayWidth, r.y, g.dayWidth, r.h}.box(blendTimeline(ui.ResolvePaint(ui.Panel), ui.ResolvePaint(ui.Field), .5), ui.NoColor, 0)
			}
		}
	}
	if g.hourly {
		hourWidth := g.dayWidth / 24
		for hour := 0; hour <= 24; hour++ {
			ink := ui.LightBorder
			if hour == 0 || hour == 24 {
				ink = ui.Divider
			}
			imguiBoardRect{r.x + float32(hour)*hourWidth, r.y, 1, r.h}.box(ink, ui.NoColor, 0)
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

func (v *imguiView) drawTimelineExportPNGPage(plan timelineExportPNGPlan, board *imguiBoardTimeline, chunk timelineGeometry, chunkW float32, part, parts int, major, minor []timelineTick, offsetY float32) {
	margin, nameWidth := timelineExportMargin, plan.namesWidth
	extra := ""
	if parts > 1 {
		extra = tr("timeline.export.part", part, parts)
	}
	v.drawTimelineExportHeader(imguiBoardRect{margin, margin - offsetY, plan.imageW - 2*margin, timelineExportHeaderH},
		plan.layout.rangeFrom, plan.layout.rangeTo, len(board.rows), extra)
	contentTop := margin - offsetY + timelineExportHeaderH + timelineExportGap
	v.drawTimelineExportNamesHead(imguiBoardRect{margin, contentTop, nameWidth, timelineHeaderHeight})
	chartX := margin + nameWidth
	axis := imguiBoardRect{chartX, contentTop, chunkW, timelineHeaderHeight}
	v.drawTimelineExportAxis(axis, chunk, major, minor)
	bodyTop := contentTop + timelineHeaderHeight
	bodyH := max(float32(80), plan.layout.contentHeight)
	chartBody := imguiBoardRect{chartX, bodyTop, chunkW, bodyH}
	namesBody := imguiBoardRect{margin, bodyTop, nameWidth, bodyH}
	if len(board.lines) == 0 {
		chartBody.text(tr("timeline.empty"), ui.MutedInk, epFontSize, .5)
	} else {
		ui.PushClipRect(chartBody.start(), chartBody.end())
		v.drawTimelineExportChartBody(chartBody, plan.layout, 0, len(board.lines), chunk, major, minor)
		ui.PopClipRect()
		ui.PushClipRect(namesBody.start(), namesBody.end())
		v.drawTimelineExportNames(namesBody, plan.layout, 0, len(board.lines))
		ui.PopClipRect()
	}
	imguiBoardRect{chartX - 1, contentTop, 1, timelineHeaderHeight + bodyH}.box(ui.Divider, ui.NoColor, 0)
	imguiBoardRect{margin, bodyTop + bodyH, plan.imageW - 2*margin, 1}.box(ui.Divider, ui.NoColor, 0)
}

// drawTimelineExportChartBody paints the grid and the selected rows. Cell
// heights come from the full-range measurement; g clips bars to the current
// image or PDF date chunk.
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
	v.drawTimelineExportGrid(gridRect, g, cells, major, minor)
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
	layout     timelineExportLayout
	columns    int
	horizontal int
	cellWidth  float32
	rowChunks  [][2]int
	namesWidth float32
	pageW      float32
	bodyHeight float32
	pages      int
	appearance ui.Appearance
}

func (v *imguiView) planTimelineExportPDF(from, to tasks.Day, appearance ui.Appearance) (timelineExportPDFPlan, error) {
	board := v.boardTimeline(from, to)
	geom := v.timelineRangeGeometry(board, from, to)
	cells := geom.cells
	if cells <= 0 {
		return timelineExportPDFPlan{}, i18n.Error("timeline.export.tooLarge")
	}
	namesWidth := timelineExportNameW
	chartWidth := timelineExportChartW
	maxColumns := max(1, int(chartWidth/timelineExportPDFCellW))
	columns, horizontal := timelineExportColumns(cells, maxColumns)
	cellWidth := chartWidth / float32(columns)
	plan := timelineExportPDFPlan{
		columns: columns, horizontal: horizontal, cellWidth: cellWidth,
		namesWidth: namesWidth, pageW: timelineExportPageW, bodyHeight: timelineExportBodyH,
		appearance: appearance,
	}
	measure := func(appearance ui.Appearance) (bool, error) {
		if err := v.exportMeasureFrame(appearance, func() {
			plan.layout = v.measureTimelineExport(from, to, cellWidth, namesWidth, chartWidth)
		}); err != nil {
			return false, err
		}
		plan.rowChunks = timelineExportRowChunks(plan.layout.board.cells, len(plan.layout.board.lines), plan.bodyHeight)
		if len(plan.rowChunks) == 0 {
			plan.rowChunks = [][2]int{{0, 0}}
		}
		plan.pages = plan.horizontal * len(plan.rowChunks)
		pageWPhys := timelineExportPhys(plan.pageW, appearance.Scale)
		pageHPhys := timelineExportPhys(timelineExportPageH, appearance.Scale)
		if pageWPhys <= 0 || pageHPhys <= 0 || pageWPhys > timelineExportMaxDim || pageHPhys > timelineExportMaxDim {
			return false, nil
		}
		// Pages are streamed to the PDF one at a time, so only a single page
		// must fit the texture and pixel budget. Cap the page count to keep
		// export time reasonable.
		return plan.pages <= timelineExportPDFMaxPages && int64(pageWPhys)*int64(pageHPhys) <= timelineExportMaxPixels, nil
	}
	for attempt := 0; ; attempt++ {
		ok, err := measure(appearance)
		if err != nil {
			return timelineExportPDFPlan{}, err
		}
		if ok {
			plan.appearance = appearance
			break
		}
		if attempt >= 5 || appearance.Scale <= timelineExportMinScale {
			return timelineExportPDFPlan{}, i18n.Error("timeline.export.tooLarge")
		}
		appearance.Scale = max(timelineExportMinScale, appearance.Scale*0.8)
	}
	// Re-measure once with the final appearance so wrapping and row chunks
	// match what is rendered.
	if ok, err := measure(plan.appearance); err != nil {
		return timelineExportPDFPlan{}, err
	} else if !ok {
		return timelineExportPDFPlan{}, i18n.Error("timeline.export.tooLarge")
	}
	return plan, nil
}

func (v *imguiView) encodeTimelineExportPDF(from, to tasks.Day) ([]byte, error) {
	if v.main.surface == nil {
		return nil, i18n.Error("timeline.export.unavailable")
	}
	appearance := v.timelineExportAppearance()
	plan, err := v.planTimelineExportPDF(from, to, appearance)
	if err != nil {
		return nil, err
	}
	appearance = plan.appearance
	cells := plan.layout.cells
	board := plan.layout.board
	rows := max(1, len(plan.rowChunks))
	savedSelected := v.selected
	v.selected = tasks.Ref{}
	defer func() { v.selected = savedSelected }()
	var out bytes.Buffer
	pdf, err := exportimg.NewPDF(&out, timelineExportPDFWidthPt, timelineExportPDFHeightPt)
	if err != nil {
		return nil, i18n.Wrap("timeline.export.failed", err)
	}
	canvas := ui.Vec{X: plan.pageW, Y: timelineExportPageH}
	page := 0
	totalPages := plan.horizontal * rows
	for h := 0; h < plan.horizontal; h++ {
		startOffset := h * plan.columns
		chunkCells := min(plan.columns, cells-startOffset)
		chunkFrom := timelineCellAdd(plan.layout.unit, plan.layout.from, startOffset)
		chunkTo := min(plan.layout.to, timelineCellEnd(plan.layout.unit, timelineCellAdd(plan.layout.unit, chunkFrom, chunkCells-1)))
		chunkW := float32(chunkCells) * plan.cellWidth
		chunk := timelineGeometry{unit: plan.layout.unit, from: chunkFrom, to: chunkTo, rangeFrom: plan.layout.rangeFrom, cells: chunkCells, dayWidth: plan.cellWidth, hourly: plan.layout.hourly}
		major, minor := chunk.axisTicks()
		for _, rowChunk := range plan.rowChunks {
			page++
			if err := v.main.surface.BeginExport(appearance, canvas); err != nil {
				return nil, i18n.Wrap("timeline.export.failed", err)
			}
			v.drawTimelineExportPDFPage(plan, board, chunk, chunkW, rowChunk, page, totalPages, major, minor)
			pixels, w, hpx, err := v.main.surface.EndExport(canvas)
			if err != nil {
				return nil, i18n.Wrap("timeline.export.failed", err)
			}
			if err := pdf.AddPage(w, hpx, pixels); err != nil {
				return nil, i18n.Wrap("timeline.export.failed", err)
			}
		}
	}
	if err := pdf.Close(); err != nil {
		return nil, i18n.Wrap("timeline.export.failed", err)
	}
	return out.Bytes(), nil
}

func (v *imguiView) drawTimelineExportPDFPage(plan timelineExportPDFPlan, board *imguiBoardTimeline, chunk timelineGeometry, chunkW float32, rowChunk [2]int, page, pageCount int, major, minor []timelineTick) {
	margin := timelineExportMargin
	v.drawTimelineExportHeader(imguiBoardRect{margin, margin, plan.pageW - 2*margin, timelineExportHeaderH},
		plan.layout.rangeFrom, plan.layout.rangeTo, len(board.rows), tr("timeline.export.page", page, pageCount))
	contentTop := margin + timelineExportHeaderH + timelineExportGap
	v.drawTimelineExportNamesHead(imguiBoardRect{margin, contentTop, plan.namesWidth, timelineHeaderHeight})
	chartX := margin + plan.namesWidth + 1
	axis := imguiBoardRect{chartX, contentTop, chunkW, timelineHeaderHeight}
	v.drawTimelineExportAxis(axis, chunk, major, minor)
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
