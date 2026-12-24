//go:build cgo && imguitest

package imgui

/*
#include "bridge.h"
void* tc_headless_create(void);
void tc_headless_destroy(void* context);
void tc_headless_configure(void* context, tc_vec size, float scale);
void tc_headless_begin(void* context, float x, float y, int down);
void tc_headless_end(void);
*/
import "C"

import (
	"math"
	"unsafe"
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

// Frame takes a logical mouse position, matching MousePos and widget geometry.
func (h *Headless) Frame(mouse Vec, down bool, draw func()) {
	C.tc_headless_begin(h.context, C.float(mouse.X), C.float(mouse.Y), cbool(down))
	draw()
	C.tc_headless_end()
}
