package theme_test

import (
	"testing"

	"todo-desktop/internal/theme"
)

func TestNamedPresetsHaveDistinctReadablePalettes(t *testing.T) {
	seen := make(map[theme.Palette]string)
	light, dark := 0, 0
	for _, preset := range theme.BuiltInPresets() {
		palette := preset.Scheme.Palette()
		if old, found := seen[palette]; found {
			t.Errorf("%s and %s are the same palette", old, preset.ID)
		}
		seen[palette] = preset.ID
		if preset.ID == "light" || preset.ID == "dark" {
			continue // The original themes are unchanged.
		}
		if preset.Scheme.Dark {
			dark++
		} else {
			light++
		}
		t.Run(preset.ID, func(t *testing.T) {
			if !preset.Scheme.Colors().Readable() {
				t.Error("text must stay readable on the window, dialogs, and highlighted surfaces")
			}
			for _, pair := range []struct {
				name    string
				ink, bg uint32
			}{
				{"title", palette.TitleInk, palette.TitleBar},
				{"input", palette.FieldInk, palette.Field},
				{"selected input", palette.FieldInk, palette.FieldSelection},
				{"primary button", palette.OnAccent, palette.AccentFill},
				{"danger button", palette.OnDanger, palette.DangerFill},
			} {
				if got := theme.Contrast(pair.ink, pair.bg); got < 4.5 {
					t.Errorf("%s text contrast = %.2f, want at least 4.5", pair.name, got)
				}
			}
		})
	}
	if light < 7 || dark < 3 {
		t.Errorf("named presets include %d light and %d dark themes, want at least 7 and 3", light, dark)
	}
}
