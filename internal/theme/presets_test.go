package theme_test

import (
	"encoding/json"
	"os"
	"path/filepath"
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

func TestWritePresetsRoundTripsThroughLoadPresets(t *testing.T) {
	dir := t.TempDir()
	if err := theme.WritePresets(dir); err != nil {
		t.Fatal(err)
	}
	loaded, problems := theme.LoadPresets(dir)
	if len(problems) != 0 {
		t.Fatalf("written presets have errors: %v", problems)
	}
	want := theme.BuiltInPresets()
	if len(loaded) != len(want) {
		t.Fatalf("loaded %d presets, want %d", len(loaded), len(want))
	}
	for i := range want {
		if loaded[i].ID != want[i].ID || loaded[i].Scheme.Colors() != want[i].Scheme.Colors() {
			t.Errorf("preset %q changed when written to %s and read back", want[i].ID, dir)
		}
	}
	// A second write must not overwrite the user's edits.
	edited := want[2].Scheme.Colors()
	edited.Background = 0x123456
	path := filepath.Join(dir, want[2].ID+".json")
	data, err := json.Marshal(edited)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := theme.WritePresets(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Error("WritePresets replaced an edited theme file")
	}
}

func TestLoadPresetsOverridesBundledFilesAndReportsBadOnes(t *testing.T) {
	dir := t.TempDir()
	if err := theme.WritePresets(dir); err != nil {
		t.Fatal(err)
	}
	// Override one bundled preset and add a new one with a custom name.
	preset := theme.Colors{Background: 0x101010, Panel: 0x181818, Text: 0xf0f0f0, Accent: 0x80b2ff}
	data, err := json.Marshal(map[string]any{"name": "我的主题", "background": preset.Background,
		"panel": preset.Panel, "text": preset.Text, "accent": preset.Accent})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "apricot.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mine.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{"background": 1}`), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, problems := theme.LoadPresets(dir)
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one report for broken.json", problems)
	}
	byID := make(map[string]theme.Preset, len(loaded))
	for _, p := range loaded {
		byID[p.ID] = p
	}
	if got := byID["apricot"]; got.Scheme.Colors() != preset {
		t.Error("the data folder file did not override the bundled preset")
	}
	if got, ok := byID["mine"]; !ok || got.Name != "我的主题" || got.Scheme.Colors() != preset {
		t.Errorf("custom theme = %+v, want the named file theme", got)
	}
	if _, ok := byID["broken"]; ok {
		t.Error("an invalid theme file was loaded")
	}
	if len(loaded) != len(theme.BuiltInPresets())+1 {
		t.Errorf("loaded %d presets, want bundled + 1", len(loaded))
	}
}
