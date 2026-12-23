//go:build cgo && imguitest

package imgui

/*
#include "bridge.h"
void* tc_headless_create(void);
void tc_headless_destroy(void* context);
void tc_headless_begin(void* context, float x, float y, int down);
void tc_headless_end(void);
*/
import "C"

import "unsafe"

// Headless drives real ImGui widgets without an HWND, graphics device, system
// cursor or keyboard. It is only compiled with the imguitest build tag.
// Like Surface, it must be used on one locked OS thread.
type Headless struct{ context unsafe.Pointer }

func NewHeadless() *Headless { return &Headless{C.tc_headless_create()} }
func (h *Headless) Close()   { C.tc_headless_destroy(h.context) }

func (h *Headless) Frame(mouse Vec, down bool, draw func()) {
	C.tc_headless_begin(h.context, C.float(mouse.X), C.float(mouse.Y), cbool(down))
	draw()
	C.tc_headless_end()
}
