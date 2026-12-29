//go:build cgo

package imgui

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"
)

// maxExportDimension is the Direct3D 11 texture limit (D3D11_REQ_TEXTURE2D_U_OR_V_DIMENSION).
const maxExportDimension = 16384

func exportDimension(logical float32, scale float32) (int, bool) {
	if !(logical > 0) || math.IsNaN(float64(logical)) || math.IsInf(float64(logical), 0) {
		return 0, false
	}
	if !(scale > 0) || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return 0, false
	}
	physical := float64(logical) * float64(scale)
	if physical < 1 || physical > maxExportDimension {
		return 0, false
	}
	rounded := int(math.Round(physical))
	if rounded <= 0 || rounded > maxExportDimension {
		return 0, false
	}
	return rounded, true
}

// BeginExport starts an offscreen frame on the surface using appearance (theme, font, scale).
// canvas is the logical maximum drawing area; the frame's display/root window covers it.
// Callers draw with normal ui.* functions (do not call Root/EndRoot), then call EndExport.
// Regular rendering state is restored so the next normal frame continues normally.
func (s *Surface) BeginExport(appearance Appearance, canvas Vec) error {
	if s == nil || s.native == nil {
		return errors.New("开始导出: 界面表面不可用")
	}
	if s.exporting {
		return errors.New("开始导出: 导出已在进行中")
	}
	width, okWidth := exportDimension(canvas.X, appearance.Scale)
	height, okHeight := exportDimension(canvas.Y, appearance.Scale)
	if !okWidth || !okHeight {
		return errors.New("开始导出: 画布尺寸无效或超出 16384 像素上限")
	}
	if !s.styled || s.scheme != appearance.Theme {
		s.scheme, s.styled = appearance.Theme, true
		s.colors = nativePalette(s.scheme.Palette())
	}
	status := C.tc_export_begin(s.native, cbool(s.scheme.Dark), C.int(appearance.Font), C.float(appearance.Scale),
		&s.colors, C.int(width), C.int(height))
	if status < 0 {
		return dxError("开始导出", status)
	}
	s.exporting = true
	s.exportScale = appearance.Scale
	return nil
}

// EndExport finishes the export frame, renders it into an offscreen texture of the given
// logical output size, reads back tightly packed top-down RGBA pixels and returns them
// together with the physical pixel width and height. The returned slice is a Go copy.
func (s *Surface) EndExport(size Vec) (pixels []byte, width, height int, err error) {
	if s == nil || s.native == nil {
		return nil, 0, 0, errors.New("完成导出: 界面表面不可用")
	}
	if !s.exporting {
		return nil, 0, 0, errors.New("完成导出: 没有进行中的导出")
	}
	width, okWidth := exportDimension(size.X, s.exportScale)
	height, okHeight := exportDimension(size.Y, s.exportScale)
	if !okWidth || !okHeight {
		// The native frame is still open; close it with an invalid size so the
		// surface returns to normal rendering.
		var discard *C.uchar
		C.tc_export_end(s.native, -1, -1, &discard)
		s.exporting = false
		s.exportScale = 0
		return nil, 0, 0, errors.New("完成导出: 输出尺寸无效或超出画布范围")
	}
	var buffer *C.uchar
	status := C.tc_export_end(s.native, C.int(width), C.int(height), &buffer)
	s.exporting = false
	s.exportScale = 0
	if status < 0 {
		if buffer != nil {
			C.free(unsafe.Pointer(buffer))
		}
		return nil, 0, 0, dxError("完成导出", status)
	}
	if buffer == nil {
		return nil, 0, 0, dxError("完成导出", C.int32_t(-1))
	}
	defer C.free(unsafe.Pointer(buffer))
	count := width * height * 4
	copied := C.GoBytes(unsafe.Pointer(buffer), C.int(count))
	return copied, width, height, nil
}
