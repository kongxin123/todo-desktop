//go:build cgo

package imgui

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"todo-desktop/internal/theme"
)

var (
	testUser32           = syscall.NewLazyDLL("user32.dll")
	testCreateWindowExW  = testUser32.NewProc("CreateWindowExW")
	testDestroyWindow    = testUser32.NewProc("DestroyWindow")
	testDefWindowProcW   = testUser32.NewProc("DefWindowProcW")
	testRegisterClassExW = testUser32.NewProc("RegisterClassExW")
)

type testWndClassEx struct {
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
		r, _, _ := testDefWindowProcW.Call(h, m, w, l)
		return r
	})
	class := testWndClassEx{Proc: proc, ClassName: syscall.StringToUTF16Ptr("TaskCalendarExportTest")}
	class.Size = uint32(unsafe.Sizeof(class))
	atom, _, _ := testRegisterClassExW.Call(uintptr(unsafe.Pointer(&class)))
	_ = atom
	const wsOverlappedWindow = 0x00cf0000
	h, _, err := testCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(class.ClassName)), uintptr(unsafe.Pointer(class.ClassName)),
		wsOverlappedWindow, 0, 0, 640, 480, 0, 0, 0, 0)
	if h == 0 {
		t.Skipf("cannot create test window: %v", err)
	}
	return h
}

func TestSurfaceOffscreenExportReadsBackPixels(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd := newHiddenTestWindow(t)
	defer testDestroyWindow.Call(hwnd)
	s, err := New(hwnd, true)
	if err != nil {
		t.Skipf("Direct3D 11 unavailable in this environment: %v", err)
	}
	defer s.Close()
	appearance := Appearance{Theme: theme.ClassicPreset(false).Scheme, Font: SystemFont, Scale: 1}
	canvas := Vec{X: 200, Y: 120}
	if err := s.BeginExport(appearance, canvas); err != nil {
		t.Fatal(err)
	}
	// Draw a solid red block and text into the offscreen frame.
	Box(Vec{X: 20, Y: 20}, Vec{X: 120, Y: 80}, 0xff0000, NoColor, 0)
	TextAt(Vec{X: 24, Y: 90}, Vec{X: 180, Y: 110}, "Export 导出", 0x000000, 14, 0)
	pixels, width, height, err := s.EndExport(canvas)
	if err != nil {
		t.Fatal(err)
	}
	if width != 200 || height != 120 || len(pixels) != width*height*4 {
		t.Fatalf("export size = %dx%d, bytes=%d", width, height, len(pixels))
	}
	at := func(x, y int) (r, g, b, a byte) {
		i := (y*width + x) * 4
		return pixels[i], pixels[i+1], pixels[i+2], pixels[i+3]
	}
	if r, g, b, a := at(50, 50); r != 0xff || g != 0 || b != 0 || a != 0xff {
		t.Fatalf("red block pixel = %d,%d,%d,%d", r, g, b, a)
	}
	// Background outside the block is the light canvas color (not black).
	if r, g, b, a := at(180, 10); r != 0xff || g != 0xff || b != 0xff || a != 0xff {
		t.Fatalf("background pixel = %d,%d,%d,%d", r, g, b, a)
	}
	// Text must have painted some non-white pixels in its bounds.
	foundInk := false
	for y := 90; y < 110 && !foundInk; y++ {
		for x := 24; x < 180; x++ {
			if r, g, b, _ := at(x, y); r < 0x80 && g < 0x80 && b < 0x80 {
				foundInk = true
				break
			}
		}
	}
	if !foundInk {
		t.Fatal("text did not render into the offscreen export")
	}
	// A second export with a smaller output size must also work, and the
	// surface must still accept a normal frame afterwards.
	if err := s.BeginExport(appearance, canvas); err != nil {
		t.Fatal(err)
	}
	Box(Vec{X: 0, Y: 0}, Vec{X: 100, Y: 100}, 0x00ff00, NoColor, 0)
	small, sw, sh, err := s.EndExport(Vec{X: 100, Y: 100})
	if err != nil {
		t.Fatal(err)
	}
	if sw != 100 || sh != 100 || small[0] != 0 || small[1] != 0xff || small[2] != 0 {
		t.Fatalf("second export = %dx%d pixel %v", sw, sh, small[:4])
	}
}
