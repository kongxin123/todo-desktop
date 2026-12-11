package theme_test

import (
	"testing"

	"todo-desktop/internal/theme"
)

func TestCustomPaletteKeepsColorsAndReadableButtonLabels(t *testing.T) {
	for _, tc := range []struct {
		name     string
		colors   theme.Colors
		onAccent uint32
	}{
		{"light with black accent", theme.Colors{Background: 0xf5e9d8, Panel: 0xfff7e9, Text: 0x30271d, Accent: 0}, 0xffffff},
		{"dark with bright accent", theme.Colors{Background: 0x081924, Panel: 0x0f2634, Text: 0xe9f4f9, Accent: 0xffbf6b}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := theme.Custom(tc.colors).Palette()
			if p.Background != tc.colors.Background || p.Panel != tc.colors.Panel || p.Ink != tc.colors.Text || p.AccentFill != tc.colors.Accent {
				t.Fatal("the renderer palette did not keep the four chosen colors")
			}
			if p.OnAccent != tc.onAccent {
				t.Fatalf("button text = #%06X, want #%06X", p.OnAccent, tc.onAccent)
			}
			for _, fill := range []uint32{p.AccentFill, p.AccentHover, p.AccentPressed} {
				if ratio := theme.Contrast(p.OnAccent, fill); ratio < 4.5 {
					t.Fatalf("button contrast on #%06X = %.2f, want at least 4.5", fill, ratio)
				}
			}
			for _, bg := range []uint32{p.Background, p.Panel, p.Hover, p.AccentSoft, p.Pressed} {
				if ratio := theme.Contrast(p.Text, bg); ratio < 4.5 {
					t.Fatalf("text contrast on #%06X = %.2f, want at least 4.5", bg, ratio)
				}
			}
		})
	}
}
