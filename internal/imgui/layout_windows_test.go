//go:build cgo && imguitest

package imgui

import (
	"math"
	"runtime"
	"strconv"
	"testing"
)

func newLayoutHeadless(t *testing.T, config HeadlessConfig) *Headless {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	h := NewHeadlessWithConfig(config)
	t.Cleanup(h.Close)
	return h
}

func checkLayoutVec(t *testing.T, label string, got, want Vec, tolerance float32) {
	t.Helper()
	if math.Abs(float64(got.X-want.X)) > float64(tolerance) || math.Abs(float64(got.Y-want.Y)) > float64(tolerance) {
		t.Errorf("%s = %+v, want %+v (tolerance %g)", label, got, want, tolerance)
	}
}

func TestHeadlessDisplayConfigurationUsesLogicalCoordinates(t *testing.T) {
	h := newLayoutHeadless(t, HeadlessConfig{})
	cases := []struct {
		name   string
		config HeadlessConfig
		want   Vec
	}{
		{"compatible defaults", HeadlessConfig{}, Vec{X: 1000, Y: 700}},
		{"physical display", HeadlessConfig{Size: Vec{X: 1200, Y: 900}, Scale: 1.5}, Vec{X: 800, Y: 600}},
		{"logical display", HeadlessConfig{LogicalSize: Vec{X: 640, Y: 480}, Scale: 1.25}, Vec{X: 640, Y: 480}},
	}
	for _, tc := range cases {
		h.Configure(tc.config)
		var available, viewport, mouse Vec
		h.Frame(Vec{X: 80, Y: 120}, false, func() {
			available, viewport, mouse = Available(), Viewport(), MousePos()
		})
		checkLayoutVec(t, tc.name+" available", available, tc.want, .01)
		checkLayoutVec(t, tc.name+" viewport", viewport, tc.want, .01)
		checkLayoutVec(t, tc.name+" mouse", mouse, Vec{X: 80, Y: 120}, .01)
	}
}

func TestViewportUsesActualScrollbarsAndCurrentExplicitContent(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 18.0 / 14} {
		t.Run(fmtScale(scale), func(t *testing.T) {
			h := newLayoutHeadless(t, HeadlessConfig{LogicalSize: Vec{X: 1000, Y: 700}, Scale: scale})
			size := Vec{X: 320, Y: 200}
			id := "viewport"
			var before, after Vec
			var gutter float32
			draw := func(content Vec) {
				h.Frame(Vec{}, false, func() {
					Place(Vec{X: 16, Y: 16})
					SetNextContentSize(content)
					Child(id, size, ChildHorizontal)
					before, gutter = Viewport(), ScrollbarSize()
					Content(content)
					after = Viewport()
					EndChild()
				})
			}
			// ImGui suppresses automatic scrollbars on a newly created child's
			// first Begin. All transitions below use this existing child.
			draw(Vec{X: 120, Y: 80})
			cases := []struct {
				name                 string
				content              Vec
				vertical, horizontal bool
			}{
				{"fits", Vec{X: 120, Y: 80}, false, false},
				{"horizontal", Vec{X: 800, Y: 80}, false, true},
				{"both", Vec{X: 800, Y: 760}, true, true},
				{"vertical", Vec{X: 120, Y: 760}, true, false},
				{"fits again", Vec{X: 120, Y: 80}, false, false},
			}
			quantized := func(value float32) float32 {
				return float32(math.Trunc(float64(value*scale))) / scale
			}
			for _, tc := range cases {
				draw(tc.content)
				want := Vec{X: quantized(size.X), Y: quantized(size.Y)}
				if tc.vertical {
					want.X -= gutter
				}
				if tc.horizontal {
					want.Y -= gutter
				}
				checkLayoutVec(t, tc.name+" viewport", before, want, .01)
				checkLayoutVec(t, tc.name+" viewport after cursor advances", after, before, .01)
				if wantGutter := quantized(8); math.Abs(float64(gutter-wantGutter)) > .01 {
					t.Errorf("scrollbar size = %g, want actual rounded size %g", gutter, wantGutter)
				}
			}
			// A resize must use this frame's dimensions, not the preceding size.
			// Use a separate child so repeated visibility transitions above do
			// not activate ImGui's intentional scrollbar-toggle stabilization.
			id = "resize"
			draw(Vec{X: 800, Y: 760})
			draw(Vec{X: 800, Y: 760})
			size = Vec{X: 900, Y: 800}
			draw(Vec{X: 800, Y: 760})
			checkLayoutVec(t, "expanded viewport", before, Vec{X: quantized(size.X), Y: quantized(size.Y)}, .01)
		})
	}
}

func TestNextScrollSynchronizesThreePanesInTheSameFrame(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 18.0 / 14} {
		t.Run(fmtScale(scale), func(t *testing.T) {
			h := newLayoutHeadless(t, HeadlessConfig{LogicalSize: Vec{X: 1900, Y: 1200}, Scale: scale})
			content := Vec{X: 1200, Y: 760}
			cases := []struct {
				name         string
				size, scroll Vec
			}{
				{"first frame", Vec{X: 560, Y: 300}, Vec{X: 120, Y: 76}},
				{"smaller", Vec{X: 400, Y: 180}, Vec{X: 240, Y: 152}},
				{"larger", Vec{X: 900, Y: 600}, Vec{X: 600, Y: 380}},
				{"clamp at end", Vec{X: 320, Y: 150}, Vec{X: 10000, Y: 10000}},
				{"maximize and reset", Vec{X: 1300, Y: 800}, Vec{}},
			}
			for _, tc := range cases {
				var barsScroll, axisScroll, namesScroll, viewport Vec
				var barsStart, axisStart, namesStart Vec
				h.Frame(Vec{}, false, func() {
					Place(Vec{X: 180, Y: 100})
					SetNextContentSize(content)
					SetNextScroll(tc.scroll)
					Child("bars", tc.size, ChildHorizontal)
					barsScroll, viewport, barsStart = Scroll(), Viewport(), Cursor()
					Content(content)
					EndChild()

					Place(Vec{X: 180, Y: 40})
					SetNextContentSize(Vec{X: content.X, Y: 44})
					SetNextScroll(Vec{X: barsScroll.X})
					Child("axis", Vec{X: viewport.X, Y: 44}, ChildNoScroll)
					axisScroll, axisStart = Scroll(), Cursor()
					Content(Vec{X: content.X, Y: 44})
					EndChild()

					Place(Vec{X: 20, Y: 100})
					SetNextContentSize(Vec{X: 128, Y: content.Y})
					SetNextScroll(Vec{Y: barsScroll.Y})
					Child("names", Vec{X: 128, Y: viewport.Y}, ChildNoScroll)
					namesScroll, namesStart = Scroll(), Cursor()
					Content(Vec{X: 128, Y: content.Y})
					EndChild()
				})
				// All panes must expose the same actual offset and drawing origin
				// immediately; no extra settling frame is allowed for followers.
				checkLayoutVec(t, tc.name+" scroll", Vec{X: axisScroll.X, Y: namesScroll.Y}, barsScroll, .01)
				checkLayoutVec(t, tc.name+" origins", Vec{X: axisStart.X, Y: namesStart.Y}, barsStart, .01)
				wantScroll := Vec{
					X: min(tc.scroll.X, max(float32(0), content.X-viewport.X)),
					Y: min(tc.scroll.Y, max(float32(0), content.Y-viewport.Y)),
				}
				checkLayoutVec(t, tc.name+" requested scroll", barsScroll, wantScroll, 1/scale+.01)
			}
		})
	}
}

func TestNextScrollPreservesNegativeAxesAndResetsImmediately(t *testing.T) {
	h := newLayoutHeadless(t, HeadlessConfig{})
	cases := []struct{ target, want Vec }{
		{Vec{X: 64, Y: 38}, Vec{X: 64, Y: 38}},
		{Vec{X: -1, Y: 114}, Vec{X: 64, Y: 114}},
		{Vec{X: 160, Y: -1}, Vec{X: 160, Y: 114}},
		{Vec{}, Vec{}},
	}
	for _, tc := range cases {
		var got Vec
		h.Frame(Vec{}, false, func() {
			Place(Vec{X: 16, Y: 16})
			SetNextContentSize(Vec{X: 800, Y: 760})
			SetNextScroll(tc.target)
			Child("scroll", Vec{X: 320, Y: 200}, ChildHorizontal)
			got = Scroll()
			EndChild()
		})
		checkLayoutVec(t, "scroll at Begin", got, tc.want, .01)
	}
}

func TestHeadlessCloseClearsOnlyItsOwnPointerCancellation(t *testing.T) {
	h := newLayoutHeadless(t, HeadlessConfig{})
	h.Frame(Vec{}, false, MarkPointerCanceled)
	other := NewHeadless()
	t.Cleanup(other.Close)
	other.Frame(Vec{}, false, MarkPointerCanceled)
	h.Close()
	h.Close() // Closing an already closed context is harmless.
	var canceled bool
	other.Frame(Vec{}, false, func() { canceled = PointerCanceled() })
	if !canceled {
		t.Error("closing one context cleared another context's cancellation")
	}
	fresh := NewHeadless()
	t.Cleanup(fresh.Close)
	fresh.Frame(Vec{}, false, func() { canceled = PointerCanceled() })
	if canceled {
		t.Error("a fresh context inherited pointer cancellation from a destroyed context")
	}
}

func fmtScale(scale float32) string {
	// Stable test names without adding formatting to the test frame callbacks.
	return "scale-" + strconv.FormatFloat(float64(scale), 'f', 3, 32)
}
