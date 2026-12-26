//go:build cgo

package winui

import (
	"math"
	"testing"
)

func checkTimelineWheelLogicFloat(t *testing.T, label string, got, want float32) {
	t.Helper()
	if math.IsNaN(float64(got)) || math.IsInf(float64(got), 0) || math.Abs(float64(got-want)) > .001 {
		t.Errorf("%s = %g, want %g", label, got, want)
	}
}

func TestTimelineWheelRoutingHonorsModifiersAndRawAxes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		x, y   float32
		ctrl   bool
		shift  bool
		region timelineWheelRegion
		want   timelineWheelMotion
	}{
		{"ordinary body", 0, -1, false, false, timelineWheelBody, timelineWheelMotion{vertical: -1, consumedY: true}},
		{"ordinary axis is not vertical navigation", 0, -1, false, false, timelineWheelAxis, timelineWheelMotion{}},
		{"shift body", 0, -1, false, true, timelineWheelBody, timelineWheelMotion{horizontal: -1, consumedY: true}},
		{"shift axis", 0, 1, false, true, timelineWheelAxis, timelineWheelMotion{horizontal: 1, consumedY: true}},
		{"ctrl body", 0, 1, true, false, timelineWheelBody, timelineWheelMotion{zoom: 1, consumedY: true}},
		{"ctrl axis", 0, -1, true, false, timelineWheelAxis, timelineWheelMotion{zoom: -1, consumedY: true}},
		{"ctrl takes priority over shift", 0, 1, true, true, timelineWheelBody, timelineWheelMotion{zoom: 1, consumedY: true}},
		{"physical x", -1, 0, false, false, timelineWheelBody, timelineWheelMotion{horizontal: -1, consumedX: true}},
		{"shift preserves physical x", -1, 0, false, true, timelineWheelAxis, timelineWheelMotion{horizontal: -1, consumedX: true}},
		{"ctrl preserves physical x", 1, 0, true, false, timelineWheelBody, timelineWheelMotion{horizontal: 1, consumedX: true}},
		{"ctrl shift preserves physical x", -1, 0, true, true, timelineWheelAxis, timelineWheelMotion{horizontal: -1, consumedX: true}},
		{"ordinary diagonal", -.25, -.5, false, false, timelineWheelBody, timelineWheelMotion{horizontal: -.25, vertical: -.5, consumedX: true, consumedY: true}},
		{"shift adds raw axes", -.25, -.5, false, true, timelineWheelBody, timelineWheelMotion{horizontal: -.75, consumedX: true, consumedY: true}},
		{"opposing axes still consumed", 1, -1, false, true, timelineWheelBody, timelineWheelMotion{consumedX: true, consumedY: true}},
		{"ctrl diagonal zooms and pans", -.25, .5, true, false, timelineWheelBody, timelineWheelMotion{horizontal: -.25, zoom: .5, consumedX: true, consumedY: true}},
		{"axis ignores only ordinary y", -.25, -.5, false, false, timelineWheelAxis, timelineWheelMotion{horizontal: -.25, consumedX: true}},
		{"outside does not consume", -1, 1, true, true, timelineWheelOutside, timelineWheelMotion{}},
		{"no input does not consume", 0, 0, true, true, timelineWheelBody, timelineWheelMotion{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := routeTimelineWheel(tc.x, tc.y, tc.ctrl, tc.shift, tc.region); got != tc.want {
				t.Errorf("wheel route = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestTimelineWheelRegionUsesHalfOpenVisibleDateViewport(t *testing.T) {
	// The width/height are the actual date viewport, not its allocation including
	// scrollbars. The name column ends at x=100; the axis/body split is y=92.
	for _, tc := range []struct {
		name string
		x, y float32
		want timelineWheelRegion
	}{
		{"axis top left", 100, 40, timelineWheelAxis},
		{"axis last visible point", 499.75, 91.75, timelineWheelAxis},
		{"body top left", 100, 92, timelineWheelBody},
		{"body last visible point", 499.75, 291.75, timelineWheelBody},
		{"name column", 99.75, 150, timelineWheelOutside},
		{"task heading", 99.75, 60, timelineWheelOutside},
		{"toolbar", 200, 39.75, timelineWheelOutside},
		{"right scrollbar boundary", 500, 150, timelineWheelOutside},
		{"axis right boundary", 500, 60, timelineWheelOutside},
		{"bottom scrollbar boundary", 200, 292, timelineWheelOutside},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := timelineWheelRegionAt(tc.x, tc.y, 100, 40, 92, 400, 200); got != tc.want {
				t.Errorf("region = %d, want %d", got, tc.want)
			}
		})
	}
	for _, size := range [][2]float32{{0, 200}, {400, 0}, {-1, 200}, {400, -1}} {
		if got := timelineWheelRegionAt(100, 92, 100, 40, 92, size[0], size[1]); got != timelineWheelOutside {
			t.Errorf("empty viewport %v accepted wheel in region %d", size, got)
		}
	}
}

func TestTimelineDayWidthKeepsAutomaticFitAndBoundsManualZoom(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		preferred, fit, want float32
	}{
		{"default long range", 0, 2, 32},
		{"default short range", 0, 100, 100},
		{"manual minimum", 1, 2, 12},
		{"manual exact minimum", 12, 2, 12},
		{"manual fractional width", 37.25, 2, 37.25},
		{"manual maximum", 10000, 2, 512},
		{"manual exact maximum", 512, 2, 512},
		{"short range cannot leave blank dates", 12, 80, 80},
		{"one day still allows fourfold fit", 9000, 800, 3200},
		{"wide automatic fit remains intact", 0, 800, 800},
		{"resize clamps earlier manual width to fit", 40, 100, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTimelineWheelLogicFloat(t, "day width", timelineDayWidthForView(tc.preferred, tc.fit), tc.want)
		})
	}
}

func TestTimelineZoomWidthHandlesFractionalInputAndSaturates(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		width, fit, wheel, want float32
	}{
		{"one notch in", 32, 2, 1, 36.8},
		{"one notch out", 36.8, 2, -1, 32},
		{"zero delta", 37.25, 2, 0, 37.25},
		{"minimum", 12, 2, -1, 12},
		{"maximum", 512, 2, 1, 512},
		{"large positive delta", 32, 2, 1000000, 512},
		{"large negative delta", 32, 2, -1000000, 12},
		{"short range minimum", 80, 80, -100, 80},
		{"wide one day maximum", 800, 800, 100, 3200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTimelineWheelLogicFloat(t, "zoom width", timelineZoomWidth(tc.width, tc.fit, tc.wheel), tc.want)
		})
	}
	half := timelineZoomWidth(32, 2, .5)
	if half <= 32 || half >= 36.8 {
		t.Fatalf("fractional wheel must not be rounded to a full notch: %g", half)
	}
	checkTimelineWheelLogicFloat(t, "two half notches equal one notch", timelineZoomWidth(half, 2, .5), 36.8)
	checkTimelineWheelLogicFloat(t, "fractional reverse restores width", timelineZoomWidth(half, 2, -.5), 32)
}

func TestTimelineScrollClampStopsAtBothContentEdges(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		scroll, content, viewport, want float32
	}{
		{"negative", -50, 1000, 320, 0},
		{"left edge", 0, 1000, 320, 0},
		{"inside", 123.5, 1000, 320, 123.5},
		{"right edge", 680, 1000, 320, 680},
		{"past right edge", 1000000, 1000, 320, 680},
		{"content fits", 50, 320, 320, 0},
		{"content smaller", 50, 100, 320, 0},
		{"empty content", 50, 0, 320, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTimelineWheelLogicFloat(t, "clamped scroll", timelineClampScroll(tc.scroll, tc.content, tc.viewport), tc.want)
		})
	}
}

func TestTimelineZoomKeepsPointerDateUnlessContentEdgeClamps(t *testing.T) {
	for _, tc := range []struct {
		name                                                         string
		scroll, pointer, oldWidth, newWidth, content, viewport, want float32
	}{
		{"zoom in", 160, 80, 32, 64, 2048, 320, 400},
		{"zoom out", 400, 80, 64, 32, 1024, 320, 160},
		{"left edge anchor", 0, 0, 32, 64, 2048, 320, 0},
		{"fractional date anchor", 15.5, 20.25, 12, 24, 2048, 320, 51.25},
		{"right boundary clamp", 1800, 240, 64, 32, 1000, 320, 680},
		{"left boundary clamp", 0, 200, 64, 12, 1000, 320, 0},
		{"content fits after zoom out", 400, 80, 64, 12, 200, 320, 0},
		{"pointer before pane is left edge", 100, -20, 32, 64, 2000, 320, 200},
		{"pointer past pane is right edge", 100, 500, 32, 64, 2000, 320, 520},
		{"invalid old width keeps bounded scroll", 900, 80, 0, 32, 1000, 320, 680},
		{"invalid new width keeps bounded scroll", 900, 80, 32, 0, 1000, 320, 680},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := timelineZoomScrollX(tc.scroll, tc.pointer, tc.oldWidth, tc.newWidth, tc.content, tc.viewport)
			checkTimelineWheelLogicFloat(t, "anchored scroll", got, tc.want)
		})
	}
}
