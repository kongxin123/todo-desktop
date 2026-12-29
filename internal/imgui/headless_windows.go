//go:build cgo && imguitest

package imgui

/*
#include "bridge.h"
void* tc_headless_create(void);
void tc_headless_destroy(void* context);
void tc_headless_configure(void* context, tc_vec size, float scale);
void tc_headless_begin(void* context, float x, float y, int down);
void tc_headless_wheel(void* context, float x, float y);
void tc_headless_shift(void* context, int down);
void tc_headless_ctrl(void* context, int down);
void tc_headless_end(void);
int tc_headless_vertex_count(void* context);
int tc_headless_solid_paints_at(void* context, tc_vec point, uint32_t* colors, int capacity);
int tc_headless_glyph_bounds(void* context, tc_vec min, tc_vec max, tc_vec* out_min, tc_vec* out_max);
void tc_headless_theme(void* context, int dark, const tc_palette* palette);
*/
import "C"

import (
	"math"
	"unsafe"

	"todo-desktop/internal/theme"
)

// Headless drives real ImGui widgets without an HWND, graphics device, system
// cursor or keyboard. It is only compiled with the imguitest build tag.
// Like Surface, it must be used on one locked OS thread.
type Headless struct{ context unsafe.Pointer }

// HeadlessConfig describes a test display. Size is its physical client size;
// LogicalSize is an alternative logical size, multiplied by Scale. Set at most
// one of them. Zero values select a 1000x700 physical display at scale 1.
type HeadlessConfig struct {
	Size        Vec
	LogicalSize Vec
	Scale       float32
}

func (c HeadlessConfig) normalized() (Vec, float32) {
	if c.Scale == 0 {
		c.Scale = 1
	}
	positive := func(value float32) bool {
		return value > 0 && !math.IsInf(float64(value), 0)
	}
	if !positive(c.Scale) {
		panic("imgui: headless scale must be finite and positive")
	}
	if c.Size != (Vec{}) && c.LogicalSize != (Vec{}) {
		panic("imgui: set either headless Size or LogicalSize, not both")
	}
	size := c.Size
	if c.LogicalSize != (Vec{}) {
		size = Vec{X: c.LogicalSize.X * c.Scale, Y: c.LogicalSize.Y * c.Scale}
	} else if size == (Vec{}) {
		size = Vec{X: 1000, Y: 700}
	}
	if !positive(size.X) || !positive(size.Y) {
		panic("imgui: headless size must be finite and positive")
	}
	return size, c.Scale
}

func NewHeadless() *Headless { return NewHeadlessWithConfig(HeadlessConfig{}) }

func NewHeadlessWithConfig(config HeadlessConfig) *Headless {
	size, scale := config.normalized()
	h := &Headless{C.tc_headless_create()}
	C.tc_headless_configure(h.context, size.native(), C.float(scale))
	return h
}

func (h *Headless) Close() {
	if h != nil && h.context != nil {
		C.tc_headless_destroy(h.context)
		h.context = nil
	}
}

// Configure changes the display size and UI scale before the next Frame without
// replacing the context, allowing resize and DPI/font-scale regression tests.
func (h *Headless) Configure(config HeadlessConfig) {
	size, scale := config.normalized()
	C.tc_headless_configure(h.context, size.native(), C.float(scale))
}

// VertexCount reports the geometry submitted by the last completed Frame.
func (h *Headless) VertexCount() int {
	return int(C.tc_headless_vertex_count(h.context))
}

// SetTheme gives headless rendering the same resolved paints as a real surface.
func (h *Headless) SetTheme(scheme theme.Scheme) {
	palette := nativePalette(scheme.Palette())
	C.tc_headless_theme(h.context, cbool(scheme.Dark), &palette)
}

// SolidPaintsAt observes opaque, untextured fills at a logical point in the last
// completed frame, in submission order and after draw-command clipping. This is
// a test seam for layering and geometry, not a font or anti-aliasing rasterizer.
func (h *Headless) SolidPaintsAt(point Vec) []uint32 {
	count := C.tc_headless_solid_paints_at(h.context, point.native(), nil, 0)
	if count == 0 {
		return nil
	}
	colors := make([]C.uint32_t, int(count))
	C.tc_headless_solid_paints_at(h.context, point.native(), &colors[0], count)
	result := make([]uint32, len(colors))
	for i, color := range colors {
		result[i] = uint32(color)
	}
	return result
}

// GlyphBounds reports the logical bounds of visible font-atlas geometry inside
// a region in the last completed Frame. It excludes solid fills and applies both
// draw-command clipping and the supplied region; it does not rasterize glyph ink.
func (h *Headless) GlyphBounds(from, to Vec) (min, max Vec, ok bool) {
	var lo, hi C.tc_vec
	if C.tc_headless_glyph_bounds(h.context, from.native(), to.native(), &lo, &hi) == 0 {
		return Vec{}, Vec{}, false
	}
	return Vec{X: float32(lo.x), Y: float32(lo.y)}, Vec{X: float32(hi.x), Y: float32(hi.y)}, true
}

// Wheel queues a mouse-wheel delta for the next Frame. Positive X scrolls left;
// positive Y scrolls up, matching ImGui's input convention.
func (h *Headless) Wheel(x, y float32) {
	C.tc_headless_wheel(h.context, C.float(x), C.float(y))
}

// Shift sets the Shift modifier state for the next Frame.
func (h *Headless) Shift(down bool) {
	C.tc_headless_shift(h.context, cbool(down))
}

// Ctrl sets the Ctrl modifier state for the next Frame without sending input to
// the desktop or requiring an application window.
func (h *Headless) Ctrl(down bool) {
	C.tc_headless_ctrl(h.context, cbool(down))
}

// Frame takes a logical mouse position, matching MousePos and widget geometry.
func (h *Headless) Frame(mouse Vec, down bool, draw func()) {
	C.tc_headless_begin(h.context, C.float(mouse.X), C.float(mouse.Y), cbool(down))
	draw()
	C.tc_headless_end()
}
