//go:build cgo && imguitest

package winui

import (
	"fmt"
	"reflect"
	"runtime"
	"testing"

	"todo-desktop/internal/i18n"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineAdaptiveSettingsControlTogglesDraft(t *testing.T) {
	languages, problems := i18n.Load(t.TempDir())
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	previousLanguage := selectedLanguage.Load()
	defer selectedLanguage.Store(previousLanguage)
	for _, locale := range []string{"zh-cn", "zh-tw", "en"} {
		for _, scale := range []float32{1, 1.5} {
			t.Run(fmt.Sprintf("%s/scale%.1f", locale, scale), func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				selectedLanguage.Store(languages.Resolve(locale))
				h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 640, Y: 360}, Scale: scale})
				defer h.Close()

				saved := tasks.DefaultState().Settings
				saved.ScheduleDays = 17
				draft := saved
				draw := func() {
					ui.Place(ui.Vec{X: 20, Y: 20})
					drawTimelineSettings(&draft)
				}
				// The 18px section title plus 8px spacing places the 24px
				// checkbox at y=46. Inputs stay inside ImGui's test context;
				// this creates no HWND and sends no desktop input.
				click := ui.Vec{X: 27, Y: 58}
				for frame := 0; frame < 2; frame++ {
					h.Frame(click, false, draw)
				}
				if draft.TimelineAdaptive {
					t.Fatal("rendering the control changed its default-off value")
				}
				for _, enabled := range []bool{true, false} {
					h.Frame(click, true, draw)
					h.Frame(click, false, draw)
					want := saved
					want.TimelineAdaptive = enabled
					if !reflect.DeepEqual(draft, want) {
						t.Fatalf("click did not set only adaptive display to %t: %+v", enabled, draft)
					}
					if saved.TimelineAdaptive {
						t.Fatal("editing the draft changed saved settings before Save")
					}
					next, _, err := prepareSettings(draft, holidayYearInputs{})
					if err != nil || next.TimelineAdaptive != enabled {
						t.Fatalf("Save preparation lost adaptive display = %t (error %v)", enabled, err)
					}
				}
			})
		}
	}
}
