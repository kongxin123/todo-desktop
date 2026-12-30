//go:build cgo && imguitest

package winui

import (
	"bytes"
	"compress/zlib"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"unsafe"

	"todo-desktop/internal/exportimg"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

var (
	exportTestUser32           = syscall.NewLazyDLL("user32.dll")
	exportTestCreateWindowExW  = exportTestUser32.NewProc("CreateWindowExW")
	exportTestDestroyWindow    = exportTestUser32.NewProc("DestroyWindow")
	exportTestDefWindowProcW   = exportTestUser32.NewProc("DefWindowProcW")
	exportTestRegisterClassExW = exportTestUser32.NewProc("RegisterClassExW")
)

type exportTestWndClassEx struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	SmallIcon                          uintptr
}

func newHiddenTestWindow(t *testing.T) uintptr {
	t.Helper()
	proc := syscall.NewCallback(func(h, m, w, l uintptr) uintptr {
		r, _, _ := exportTestDefWindowProcW.Call(h, m, w, l)
		return r
	})
	name := syscall.StringToUTF16Ptr("TaskCalendarExportWinUITest")
	class := exportTestWndClassEx{Proc: proc, ClassName: name}
	class.Size = uint32(unsafe.Sizeof(class))
	exportTestRegisterClassExW.Call(uintptr(unsafe.Pointer(&class)))
	const wsOverlappedWindow = 0x00cf0000
	h, _, err := exportTestCreateWindowExW.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)),
		wsOverlappedWindow, 0, 0, 640, 480, 0, 0, 0, 0)
	if h == 0 {
		t.Skipf("cannot create test window: %v", err)
	}
	return h
}

func TestTimelineExportPDFColumnsBalancePages(t *testing.T) {
	for _, tc := range []struct {
		days             int
		chartWidth, base float32
		wantCol          int
	}{
		{days: 31, chartWidth: 860, base: 56, wantCol: 11}, // 15 fit; balanced over 3 pages => 11 columns
		{days: 7, chartWidth: 860, base: 56, wantCol: 7},
		{days: 365, chartWidth: 860, base: 56, wantCol: 15},
		{days: 400, chartWidth: 860, base: 56, wantCol: 15},
		{days: 1, chartWidth: 10, base: 56, wantCol: 1},
	} {
		cols, width := timelineExportPDFColumns(tc.days, tc.chartWidth, tc.base)
		if cols != tc.wantCol {
			t.Errorf("days=%d cols=%d want %d", tc.days, cols, tc.wantCol)
		}
		if width <= 0 {
			t.Errorf("days=%d day width %g", tc.days, width)
		}
		pages := (tc.days + cols - 1) / cols
		if pages < 1 || cols*pages < tc.days {
			t.Errorf("days=%d cols=%d does not cover range in %d pages", tc.days, cols, pages)
		}
	}
}

func TestTimelineExportRowChunksSplitByMeasuredHeight(t *testing.T) {
	cells := []timelineCell{{height: 38}, {height: 120}, {height: 38}, {height: 38}}
	chunks := timelineExportRowChunks(cells, 4, 160)
	if len(chunks) != 2 || chunks[0] != [2]int{0, 2} || chunks[1] != [2]int{2, 4} {
		t.Fatalf("chunks = %v", chunks)
	}
	// A single row taller than the page still gets its own page instead of
	// being dropped.
	chunks = timelineExportRowChunks([]timelineCell{{height: 38}, {height: 400}, {height: 38}}, 3, 160)
	if len(chunks) != 3 || chunks[1] != [2]int{1, 2} {
		t.Fatalf("oversized row chunks = %v", chunks)
	}
}

func TestTimelineExportButtonSitsInTitleRowAndFitsLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		for _, width := range []float32{180, 364, 620, 860, 1084, 1824} {
			r := imguiBoardRect{48, 100, width, 608}
			l := layoutTimeline(r)
			if l.title.h == 0 {
				continue
			}
			b := timelineExportButtonRect(l)
			if b.w <= 0 || b.h <= 0 || b.x < l.title.x || b.x+b.w > l.title.x+l.title.w+.01 ||
				b.y < l.title.y || b.y+b.h > l.title.y+l.title.h+.01 {
				t.Fatalf("width %g: export button %+v escapes title %+v", width, b, l.title)
			}
		}
	})
}

func TestTimelineExportDefaultNameAndExtension(t *testing.T) {
	if got := timelineExportDefaultName(timelineExportPNG, "2026-12-01", "2026-12-31"); got != "timeline_2026-12-01_2026-12-31.png" {
		t.Errorf("png default name = %q", got)
	}
	if got := timelineExportDefaultName(timelineExportPDF, "2026-12-01", "2026-12-31"); got != "timeline_2026-12-01_2026-12-31.pdf" {
		t.Errorf("pdf default name = %q", got)
	}
	for _, tc := range []struct {
		path string
		fmt  timelineExportFormat
		want string
	}{
		{"C:/out/timeline", timelineExportPNG, "C:/out/timeline.png"},
		{"C:/out/timeline.PDF", timelineExportPDF, "C:/out/timeline.PDF"},
		{"C:/out/timeline.pdf", timelineExportPNG, "C:/out/timeline.pdf.png"},
	} {
		if got := ensureTimelineExportExtension(tc.path, tc.fmt); got != tc.want {
			t.Errorf("extension %q %v = %q, want %q", tc.path, tc.fmt, got, tc.want)
		}
	}
}

func exportTestState() tasks.State {
	s := tasks.DefaultState()
	s.Settings.Language = "zh-cn"
	s.Tasks = []tasks.Task{
		{ID: "t1", Title: "Parent 任务一", Start: "2026-12-01", Deadline: "2026-12-10", Status: tasks.Pending,
			Subtasks: []tasks.Subtask{{ID: "c1", Title: "子任务一", Start: "2026-12-02", Deadline: "2026-12-05"}}},
		{ID: "t2", Title: "Second task", Start: "2026-12-20", Deadline: "2026-12-31", Status: tasks.Done},
	}
	return s
}

func exportTestView(s tasks.State) *imguiView {
	a := &app{state: s, today: "2026-12-15", presets: []theme.Preset{theme.ClassicPreset(false), theme.ClassicPreset(true)}}
	return &imguiView{a: a, mode: imguiTimeline, timelineStart: "2026-12-01", timelineEnd: "2026-12-31", timelinePeriod: timelineMonth, timelineAxisScale: timelineScaleDay}
}

func TestTimelineExportPaintersSubmitGeometry(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	h.SetTheme(theme.ClassicPreset(false).Scheme)
	v := exportTestView(exportTestState())
	defer v.cancelClick()
	var layout timelineExportLayout
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
			layout = v.measureTimelineExport("2026-12-01", "2026-12-31", 56, timelineExportNameW, 31*56)
		})
	}
	if layout.cells != 31 || len(layout.board.rows) != 2 || layout.contentHeight <= 0 {
		t.Fatalf("export layout = %+v", layout)
	}
	height := timelineExportMargin + timelineExportHeaderH + timelineExportGap + timelineHeaderHeight + layout.contentHeight + timelineExportMargin
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		v.drawTimelineExportPNGTile(layout, 0, height)
	})
	if h.VertexCount() == 0 {
		t.Fatal("PNG export painting submitted no geometry")
	}
	// The full-width export draws the weekday wash even for compressed columns.
	if v.timelineExportPainting {
		t.Fatal("export paint flag was not reset after painting")
	}

	// Empty range still paints the header, axis, and empty-state text.
	empty := exportTestView(func() tasks.State {
		s := tasks.DefaultState()
		s.Settings.Language = "zh-cn"
		return s
	}())
	defer empty.cancelClick()
	var emptyLayout timelineExportLayout
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		emptyLayout = empty.measureTimelineExport("2026-12-01", "2026-12-31", 56, timelineExportNameW, 31*56)
	})
	emptyHeight := timelineExportMargin + timelineExportHeaderH + timelineExportGap + timelineHeaderHeight + max(float32(80), emptyLayout.contentHeight) + timelineExportMargin
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { empty.drawTimelineExportPNGTile(emptyLayout, 0, emptyHeight) })
	if h.VertexCount() == 0 {
		t.Fatal("empty-range export painted nothing")
	}
}

func TestTimelineExportPDFPlanAndPagePainting(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	h.SetTheme(theme.ClassicPreset(false).Scheme)
	v := exportTestView(exportTestState())
	defer v.cancelClick()
	v.timelineStart, v.timelineEnd = "2026-12-01", "2027-01-29"
	appearance := v.timelineExportAppearance()
	appearance.Scale = 1
	var plan timelineExportPDFPlan
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		// Headless has no D3D surface, so build the plan from its public
		// pieces with the same geometry the encoder uses.
		namesWidth := timelineExportNameW
		chartX := timelineExportMargin + namesWidth + 1
		chartWidth := timelineExportPageW - timelineExportMargin - chartX
		days := timelineDayCount(v.timelineStart, v.timelineEnd)
		columns, dayWidth := timelineExportPDFColumns(days, chartWidth, timelineExportPDFBaseDayWidth)
		bodyTop := timelineExportMargin + timelineExportHeaderH + timelineExportGap + timelineHeaderHeight
		bodyHeight := timelineExportPageH - timelineExportMargin - bodyTop
		layout := v.measureTimelineExport(v.timelineStart, v.timelineEnd, dayWidth, namesWidth, chartWidth)
		chunks := timelineExportRowChunks(layout.board.cells, len(layout.board.lines), bodyHeight)
		plan = timelineExportPDFPlan{
			layout: layout, dayWidth: dayWidth, columns: columns, horizontal: (days + columns - 1) / columns,
			rowChunks: chunks, namesWidth: namesWidth, chartWidth: chartWidth,
			pageW: timelineExportPageW, pageH: timelineExportPageH, bodyHeight: bodyHeight,
			pages: max(1, (days+columns-1)/columns) * max(1, len(chunks)), appearance: appearance,
		}
	})
	if plan.pages < 2 || plan.horizontal < 2 || plan.columns <= 0 || len(plan.rowChunks) == 0 {
		t.Fatalf("pdf plan = %+v", plan)
	}
	chunkDays := min(plan.columns, plan.layout.cells)
	chunk := timelineGeometry{unit: plan.layout.unit, from: plan.layout.from, to: plan.layout.from.Add(chunkDays - 1), cells: chunkDays, dayWidth: plan.dayWidth, hourly: plan.layout.hourly}
	major, minor := timelineTicks("2026-12-01", chunkDays, plan.dayWidth)
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		v.drawTimelineExportPDFPage(plan, plan.layout.board, chunk,
			float32(chunkDays)*plan.dayWidth, plan.rowChunks[0], 1, plan.pages, major, minor)
	})
	if h.VertexCount() == 0 {
		t.Fatal("PDF page painting submitted no geometry")
	}
	if v.timelineExportPainting {
		t.Fatal("PDF paint flag was not reset")
	}
}

var (
	pdfMediaBox = regexp.MustCompile(`/MediaBox \[0 0 ([0-9.]+) ([0-9.]+)\]`)
	pdfImageObj = regexp.MustCompile(`/Type /XObject /Subtype /Image /Width (\d+) /Height (\d+) /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length (\d+)`)
)

func checkExportPDFDocument(t *testing.T, doc []byte, wantPages, width, height int) {
	t.Helper()
	if !bytes.HasPrefix(doc, []byte("%PDF-1.4\n")) || !bytes.HasSuffix(doc, []byte("%%EOF\n")) {
		t.Fatal("PDF header or trailer missing")
	}
	if got := len(pdfMediaBox.FindAllSubmatch(doc, -1)); got != wantPages {
		t.Fatalf("PDF media boxes = %d, want %d", got, wantPages)
	}
	images := pdfImageObj.FindAllSubmatchIndex(doc, -1)
	if len(images) != wantPages {
		t.Fatalf("PDF image objects = %d, want %d", len(images), wantPages)
	}
	for _, m := range images {
		w, _ := strconv.Atoi(string(doc[m[2]:m[3]]))
		h, _ := strconv.Atoi(string(doc[m[4]:m[5]]))
		length, _ := strconv.Atoi(string(doc[m[6]:m[7]]))
		if w != width || h != height {
			t.Fatalf("image %dx%d want %dx%d", w, h, width, height)
		}
		rel := bytes.Index(doc[m[1]:], []byte("stream\n"))
		if rel < 0 {
			t.Fatal("image stream missing")
		}
		streamStart := m[1] + rel + len("stream\n")
		zr, err := zlib.NewReader(bytes.NewReader(doc[streamStart : streamStart+length]))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(zr)
		zr.Close()
		if err != nil || len(raw) != width*height*3 {
			t.Fatalf("decoded image bytes %d err %v", len(raw), err)
		}
		if raw[0] != 200 || raw[1] != 100 || raw[2] != 50 {
			t.Fatalf("image pixel = %v", raw[:3])
		}
	}
}

func TestTimelineExportEncodingAndUnavailableSurface(t *testing.T) {
	// Encoding helpers produce valid documents from RGBA rasters.
	pngBytes, err := exportimg.EncodePNG(4, 2, bytes.Repeat([]byte{10, 20, 30, 255}, 8))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil || img.Bounds().Dx() != 4 || img.Bounds().Dy() != 2 {
		t.Fatalf("decoded PNG = %v, %v", img, err)
	}
	pagePixels := make([]byte, 8*4*4)
	for i := 0; i < len(pagePixels); i += 4 {
		pagePixels[i], pagePixels[i+1], pagePixels[i+2], pagePixels[i+3] = 200, 100, 50, 255
	}
	doc, err := exportimg.EncodePDF([]exportimg.Page{
		{Width: 8, Height: 4, Pixels: pagePixels, WidthPt: timelineExportPDFWidthPt, HeightPt: timelineExportPDFHeightPt},
		{Width: 8, Height: 4, Pixels: pagePixels, WidthPt: timelineExportPDFWidthPt, HeightPt: timelineExportPDFHeightPt},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkExportPDFDocument(t, doc, 2, 8, 4)

	// Without a real export surface the encoder reports unavailable instead of
	// writing a corrupt file, and no partial destination is left behind.
	v := exportTestView(exportTestState())
	path := filepath.Join(t.TempDir(), "timeline.png")
	if err := v.writeTimelineExport(path, timelineExportPNG, "2026-12-01", "2026-12-31"); err == nil {
		t.Fatal("expected unavailable surface error")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("failed export created a file: %v", statErr)
	}
	if err := v.writeTimelineExport(filepath.Join(t.TempDir(), "timeline.pdf"), timelineExportPDF, "2026-12-01", "2026-12-31"); err == nil {
		t.Fatal("expected unavailable surface error for PDF")
	}
}

func TestTimelineExportDialogOpensFromButton(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	h.SetTheme(theme.ClassicPreset(false).Scheme)
	v := exportTestView(exportTestState())
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	idle := ui.Vec{X: -100, Y: -100}
	for frame := 0; frame < 3; frame++ {
		h.Frame(idle, false, draw)
	}
	l := layoutTimeline(viewport)
	b := timelineExportButtonRect(l)
	point := ui.Vec{X: b.x + b.w/2, Y: b.y + b.h/2}
	h.Frame(point, false, draw)
	h.Frame(point, true, draw)
	h.Frame(point, false, draw)
	if len(v.modals) != 1 {
		t.Fatalf("export button did not open the export dialog: modals=%d", len(v.modals))
	}
	// The modal draws without panicking and exposes its format tabs.
	modalDraw := func() { v.drawModal() }
	for frame := 0; frame < 3; frame++ {
		h.Frame(idle, false, modalDraw)
	}
}

// TestTimelineExportRealSurfaceWritesPNGAndPDF exercises the full export path
// with a real Direct3D 11 offscreen surface: layout measurement, painting,
// pixel readback, and PNG/PDF encoding.
func TestTimelineExportRealSurfaceWritesPNGAndPDF(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd := newHiddenTestWindow(t)
	defer exportTestDestroyWindow.Call(hwnd)
	surface, err := ui.New(hwnd, true)
	if err != nil {
		t.Skipf("Direct3D 11 unavailable in this environment: %v", err)
	}
	defer surface.Close()
	s := exportTestState()
	s.Settings.Language = "zh-cn"
	a := &app{state: s, today: "2026-12-15", dpi: 96, presets: []theme.Preset{theme.ClassicPreset(false), theme.ClassicPreset(true)}}
	v := &imguiView{a: a, mode: imguiTimeline, timelineStart: "2026-12-01", timelineEnd: "2026-12-31", timelinePeriod: timelineMonth, timelineAxisScale: timelineScaleDay}
	v.main.surface = surface
	defer v.cancelClick()

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "timeline.png")
	if err := v.writeTimelineExport(pngPath, timelineExportPNG, "2026-12-01", "2026-12-31"); err != nil {
		t.Fatalf("PNG export failed: %v", err)
	}
	pngBytes, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("exported PNG does not decode: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() < 1000 || bounds.Dy() < 200 {
		t.Fatalf("exported PNG is too small: %dx%d", bounds.Dx(), bounds.Dy())
	}
	// The header text and task bars must have painted non-background pixels.
	nonBackground := 0
	for y := 0; y < bounds.Dy(); y += 4 {
		for x := 0; x < bounds.Dx(); x += 4 {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 != 0xff || g>>8 != 0xff || b>>8 != 0xff {
				nonBackground++
			}
		}
	}
	if nonBackground < 50 {
		t.Fatalf("exported PNG looks blank: %d non-white samples", nonBackground)
	}

	pdfPath := filepath.Join(dir, "timeline.pdf")
	if err := v.writeTimelineExport(pdfPath, timelineExportPDF, "2026-12-01", "2026-12-31"); err != nil {
		t.Fatalf("PDF export failed: %v", err)
	}
	pdfBytes, err := os.ReadFile(pdfPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-1.4\n")) || !bytes.HasSuffix(pdfBytes, []byte("%%EOF\n")) {
		t.Fatalf("exported PDF is malformed: %d bytes", len(pdfBytes))
	}
	boxes := pdfMediaBox.FindAllSubmatch(pdfBytes, -1)
	if len(boxes) < 1 {
		t.Fatal("exported PDF has no pages")
	}
	for _, box := range boxes {
		if string(box[1]) != "841.89" || string(box[2]) != "595.28" {
			t.Fatalf("PDF page size = %s x %s, want A4 landscape", box[1], box[2])
		}
	}
	images := pdfImageObj.FindAllSubmatch(pdfBytes, -1)
	if len(images) != len(boxes) {
		t.Fatalf("PDF images = %d pages = %d", len(images), len(boxes))
	}
}
