//go:build cgo

package winui

import "math"

const (
	timelineMinDayWidth     = float32(12)
	timelineMaxDayWidth     = float32(512)
	timelineWheelZoomFactor = 1.15
)

type timelineWheelRegion uint8

const (
	timelineWheelOutside timelineWheelRegion = iota
	timelineWheelAxis
	timelineWheelBody
)

type timelineWheelMotion struct {
	zoom, horizontal, vertical float32
	consumedX, consumedY       bool
}

// The caller passes the actual date viewport, excluding both scrollbars. Names,
// toolbars and action buttons are deliberately not date-navigation targets.
func timelineWheelRegionAt(x, y, left, axisTop, bodyTop, width, height float32) timelineWheelRegion {
	if width <= 0 || height <= 0 || x < left || x >= left+width || y < axisTop || y >= bodyTop+height {
		return timelineWheelOutside
	}
	if y < bodyTop {
		return timelineWheelAxis
	}
	return timelineWheelBody
}

func routeTimelineWheel(wheelX, wheelY float32, ctrl, shift bool, region timelineWheelRegion) timelineWheelMotion {
	if region == timelineWheelOutside {
		return timelineWheelMotion{}
	}
	motion := timelineWheelMotion{horizontal: wheelX, consumedX: wheelX != 0}
	// Physical horizontal wheels remain independent of the vertical gesture:
	// Shift must not overwrite X, and Ctrl+X is still horizontal navigation.
	switch {
	case ctrl:
		motion.zoom, motion.consumedY = wheelY, wheelY != 0
	case shift:
		motion.horizontal += wheelY
		motion.consumedY = wheelY != 0
	case region == timelineWheelBody:
		motion.vertical, motion.consumedY = wheelY, wheelY != 0
	}
	return motion
}

func timelineDayWidthLimits(fit float32) (float32, float32) {
	// Short ranges continue to fill the date pane. A wide one-day pane still
	// has room to zoom in, while long ranges have a bounded logical day width.
	fit = max(float32(0), fit)
	return max(timelineMinDayWidth, fit), max(timelineMaxDayWidth, fit*4)
}

func timelineDayWidthForView(preferred, fit float32) float32 {
	if preferred <= 0 {
		return max(float32(32), fit) // Preserve the initial automatic layout.
	}
	minimum, maximum := timelineDayWidthLimits(fit)
	return min(maximum, max(minimum, preferred))
}

func timelineZoomWidth(width, fit, wheel float32) float32 {
	minimum, maximum := timelineDayWidthLimits(fit)
	// Clamp the exponent as well as the result so unusually large wheel events
	// cannot overflow. Fractional high-resolution deltas remain proportional.
	delta := min(float64(64), max(float64(-64), float64(wheel)))
	return min(maximum, max(minimum, width*float32(math.Pow(timelineWheelZoomFactor, delta))))
}

func timelineClampScroll(scroll, content, viewport float32) float32 {
	return min(max(float32(0), content-viewport), max(float32(0), scroll))
}

// pointerX is relative to the date pane's left edge. Preserve its fractional
// date coordinate, except when a content boundary makes that impossible.
func timelineZoomScrollX(scrollX, pointerX, oldWidth, newWidth, contentWidth, viewportWidth float32) float32 {
	if oldWidth <= 0 || newWidth <= 0 {
		return timelineClampScroll(scrollX, contentWidth, viewportWidth)
	}
	pointerX = min(max(float32(0), viewportWidth), max(float32(0), pointerX))
	anchored := (scrollX+pointerX)/oldWidth*newWidth - pointerX
	return timelineClampScroll(anchored, contentWidth, viewportWidth)
}
