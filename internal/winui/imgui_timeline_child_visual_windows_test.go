//go:build cgo && imguitest

package winui

import (
	"runtime"
	"strings"
	"testing"

	ui "todo-desktop/internal/imgui"
)

func TestTimelineChildLabelsStayInsideNestedDateBlocksAcrossScale(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 700}, Scale: scale})
		h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
			for _, title := range []string{
				"Short child", strings.Repeat("子任务完整换行说明", 30),
				strings.Repeat("A wrapped child description must stay complete. ", 20),
				"First line\nSecond line\nThird line",
			} {
				width := timelineChildTextWidth(540)
				height := max(float32(32), ui.WrappedTextHeight(title, width, epFontSize)+18)
				for _, block := range []imguiBoardRect{
					{100, 40, 700, height}, {300, 40, 32, height}, {-1300, 40, 700, height},
				} {
					content := timelineChildLabelRect(block, 130, 540)
					if content.w > 0 && (content.x < block.x || content.x+content.w > block.x+block.w || content.y != block.y || content.h != block.h) {
						t.Fatalf("scale %g: label escaped nested date block: block=%+v content=%+v", scale, block, content)
					}
					if content.w > 48 && ui.WrappedTextHeight(title, min(width, content.w), epFontSize) > content.h+.01 {
						t.Fatalf("scale %g: wrapped child text exceeds readable nested block: block=%+v content=%+v", scale, block, content)
					}
				}
			}
		})
	}
}
