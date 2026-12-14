package tasks_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

func TestSavedThemesSurviveRestartAndSwitchingBuiltIns(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	reopen := func() {
		t.Helper()
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openDB(t, path, "")
	}
	save := func(draft tasks.Settings) {
		t.Helper()
		if err := store.Update(func(s *tasks.State) error { s.Settings = draft; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	put := func(draft *tasks.Settings, entry tasks.Theme) string {
		t.Helper()
		id, err := draft.PutTheme(entry)
		if err != nil || id == "" {
			t.Fatalf("save theme %q: id=%q, err=%v", entry.Name, id, err)
		}
		return id
	}

	linen := tasks.Theme{Name: "Linen", Colors: theme.Colors{
		Background: 0xf5e9d8, Panel: 0xfff7e9, Text: 0x30271d, Accent: 0x000000,
	}}
	navy := tasks.Theme{Name: "深海", Colors: theme.Colors{
		Background: 0x081924, Panel: 0x0f2634, Text: 0xe9f4f9, Accent: 0xffbf6b,
	}}
	draft := store.Snapshot().Settings
	linen.ID, navy.ID = put(&draft, linen), put(&draft, navy)
	draft.ThemeID = linen.ID
	save(draft)
	reopen()
	assertLibrary := func(want ...tasks.Theme) tasks.Settings {
		t.Helper()
		cfg := store.Snapshot().Settings
		if !slices.Equal(cfg.CustomThemes, want) {
			t.Fatalf("saved theme library = %+v, want %+v", cfg.CustomThemes, want)
		}
		return cfg
	}
	cfg := assertLibrary(linen, navy)
	if got, ok := cfg.SelectedTheme(); !ok || got != linen {
		t.Fatalf("selected theme after restart = %+v, want %+v", got, linen)
	}
	if p := cfg.EffectiveTheme(theme.BuiltInPresets()).Palette(); p.AccentFill != 0 || p.OnAccent != 0xffffff {
		t.Fatalf("literal black accent and contrasting label = #%06X, #%06X", p.AccentFill, p.OnAccent)
	}

	presets := theme.BuiltInPresets()
	for _, tt := range []struct {
		id    string
		panel uint32
		dark  bool
	}{{"lavender", 0xfcfbff, false}, {"midnight", 0x22334a, true}} {
		cfg.UsePreset(presets, tt.id)
		save(cfg)
		reopen()
		cfg = assertLibrary(linen, navy)
		if _, custom := cfg.SelectedTheme(); custom || cfg.SelectedPreset(presets).ID != tt.id {
			t.Fatalf("did not restore the %s preset after switching from a custom theme", tt.id)
		}
		scheme := cfg.EffectiveTheme(presets)
		if scheme.Palette().Panel != tt.panel || scheme.Dark != tt.dark {
			t.Errorf("restored the wrong palette for %s", tt.id)
		}
	}

	for _, dark := range []bool{false, true} {
		cfg.UseBuiltInTheme(dark)
		save(cfg)
		reopen()
		cfg = assertLibrary(linen, navy)
		if _, custom := cfg.SelectedTheme(); custom || cfg.EffectiveTheme(presets) != theme.BuiltIn(dark) {
			t.Fatalf("built-in selection not restored (dark=%t)", dark)
		}
	}

	navy.Name, navy.Colors.Accent = "深海 · 金色", 0xffda70
	if id := put(&cfg, navy); id != navy.ID {
		t.Fatal("editing or renaming changed the theme's identity")
	}
	cfg.ThemeID = navy.ID
	save(cfg)
	reopen()
	cfg = assertLibrary(linen, navy)
	if got, ok := cfg.SelectedTheme(); !ok || got != navy || cfg.EffectiveTheme(presets).Colors() != navy.Colors {
		t.Fatalf("renamed theme did not retain its new colors or selection: %+v", got)
	}
	if err := cfg.DeleteTheme(navy.ID); err != nil {
		t.Fatal(err)
	}
	save(cfg)
	reopen()
	cfg = assertLibrary(linen)
	if cfg.ThemeID != "" || cfg.EffectiveTheme(presets) != theme.BuiltIn(true) {
		t.Fatal("deleting the selected dark theme did not return to built-in dark")
	}
}

func TestThemeDraftDoesNotChangeLiveSettingsOnCancel(t *testing.T) {
	live := tasks.DefaultState().Settings
	entry := tasks.Theme{Name: "Paper", Colors: theme.BuiltIn(false).Colors()}
	var err error
	entry.ID, err = live.PutTheme(entry)
	if err != nil {
		t.Fatal(err)
	}
	live.ThemeID = entry.ID
	draft := live
	changed := entry
	changed.Name, changed.Colors.Accent = "Updated", 0xc23f76
	if _, err := draft.PutTheme(changed); err != nil {
		t.Fatal(err)
	}
	if err := draft.DeleteTheme(entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := draft.PutTheme(tasks.Theme{Name: "Another", Colors: theme.BuiltIn(true).Colors()}); err != nil {
		t.Fatal(err)
	}
	draft.UsePreset(theme.BuiltInPresets(), "lavender")
	if got, ok := live.SelectedTheme(); !ok || got != entry || !slices.Equal(live.CustomThemes, []tasks.Theme{entry}) {
		t.Fatalf("unsaved draft altered live selection or library: %+v", live)
	}
}

func TestThemeEditsRejectInvalidNamesColorsAndSelections(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	colors := theme.BuiltIn(false).Colors()
	if err := store.Update(func(s *tasks.State) error {
		_, err := s.Settings.PutTheme(tasks.Theme{Name: " Paper ", Colors: colors})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	want := store.Snapshot().Settings.CustomThemes
	if len(want) != 1 || want[0].Name != "Paper" {
		t.Fatalf("theme name whitespace was not trimmed: %+v", want)
	}
	for _, name := range []string{"   ", " pApEr ", "line\nbreak", strings.Repeat("字", 33)} {
		err := store.Update(func(s *tasks.State) error {
			_, err := s.Settings.PutTheme(tasks.Theme{Name: name, Colors: colors})
			return err
		})
		if err == nil {
			t.Fatalf("accepted invalid theme name %q", name)
		}
	}
	for _, change := range []func(*theme.Colors){
		func(c *theme.Colors) { c.Accent = 0x1000000 },
		func(c *theme.Colors) { c.Panel = c.Text },
		func(c *theme.Colors) { c.Background = c.Text },
	} {
		if err := store.Update(func(s *tasks.State) error {
			// Store-level validation also protects callers that replace Settings
			// or import a snapshot without going through the editor.
			change(&s.Settings.CustomThemes[0].Colors)
			return nil
		}); err == nil {
			t.Fatal("accepted an invalid or unreadable palette")
		}
	}
	if err := store.Update(func(s *tasks.State) error { s.Settings.ThemeID = "missing"; return nil }); err == nil {
		t.Fatal("accepted a theme selection not in the library")
	}
	got := store.Snapshot().Settings
	if got.ThemeID != "" || !slices.Equal(got.CustomThemes, want) {
		t.Fatal("a rejected edit changed saved settings")
	}
}

func TestSystemThemeModeUsesTheThemeForEachWindowsMode(t *testing.T) {
	presets := theme.BuiltInPresets()
	cfg := tasks.DefaultState().Settings
	// Before any choice, following Windows uses the built-in classic of each mode.
	cfg.UseThemeMode(tasks.ThemeModeSystem)
	if got := cfg.EffectiveThemeFor(presets, false); got != theme.BuiltIn(false) {
		t.Fatal("system light mode did not start from the built-in light theme")
	}
	if got := cfg.EffectiveThemeFor(presets, true); got != theme.BuiltIn(true) {
		t.Fatal("system dark mode did not start from the built-in dark theme")
	}

	// A preset pair: sage while Windows is light, midnight while it is dark.
	cfg.SetSystemTheme(false, tasks.ThemeChoice{Preset: "sage"})
	cfg.SetSystemTheme(true, tasks.ThemeChoice{Preset: "midnight"})
	if got := cfg.EffectiveThemeFor(presets, false); got != findPreset(t, presets, "sage").Scheme {
		t.Fatal("system light mode did not resolve the sage preset")
	}
	if got := cfg.EffectiveThemeFor(presets, true); got != findPreset(t, presets, "midnight").Scheme {
		t.Fatal("system dark mode did not resolve the midnight preset")
	}

	// The manual selection stays untouched, so switching back restores it.
	cfg.UseBuiltInTheme(true)
	if cfg.EffectiveThemeMode() != tasks.ThemeModeManual {
		t.Fatal("choosing a manual theme did not leave the follow-system mode")
	}
	cfg.UseThemeMode(tasks.ThemeModeSystem)
	if cfg.SystemLight.Preset != "sage" || cfg.SystemDark.Preset != "midnight" {
		t.Fatalf("system choices were lost: %+v", cfg)
	}
}

func TestSystemThemeModeFallsBackWhenTheSavedThemeIsGone(t *testing.T) {
	presets := theme.BuiltInPresets()
	cfg := tasks.DefaultState().Settings
	entry := tasks.Theme{Name: "Paper", Colors: theme.BuiltIn(false).Colors()}
	id, err := cfg.PutTheme(entry)
	if err != nil {
		t.Fatal(err)
	}
	cfg.UseThemeMode(tasks.ThemeModeSystem)
	cfg.SetSystemTheme(true, tasks.ThemeChoice{ID: id})
	if got := cfg.EffectiveThemeFor(presets, true); got.Colors() != entry.Colors {
		t.Fatal("system dark mode did not use the saved custom theme")
	}
	if err := cfg.DeleteTheme(id); err != nil {
		t.Fatal(err)
	}
	if cfg.SystemDark != (tasks.ThemeChoice{}) {
		t.Fatal("deleting a theme left it selected for a system mode")
	}
	if got := cfg.EffectiveThemeFor(presets, true); got != theme.BuiltIn(true) {
		t.Fatal("system dark mode did not fall back to the built-in dark theme")
	}
	// A preset that is not installed also falls back instead of failing to save.
	cfg.SetSystemTheme(false, tasks.ThemeChoice{Preset: "removed-preset"})
	if got := cfg.EffectiveThemeFor(presets, false); got != theme.BuiltIn(false) {
		t.Fatal("a removed preset did not fall back to the built-in light theme")
	}
}

func TestSystemThemeModeSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	cfg := store.Snapshot().Settings
	cfg.UseThemeMode(tasks.ThemeModeSystem)
	cfg.SetSystemTheme(false, tasks.ThemeChoice{Preset: "lavender"})
	cfg.SetSystemTheme(true, tasks.ThemeChoice{Preset: "graphite"})
	if err := store.Update(func(s *tasks.State) error { s.Settings = cfg; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	got := openDB(t, path, "").Snapshot().Settings
	if got.EffectiveThemeMode() != tasks.ThemeModeSystem || got.SystemLight.Preset != "lavender" || got.SystemDark.Preset != "graphite" {
		t.Fatalf("system theme settings were not restored: %+v", got)
	}
}

func findPreset(t *testing.T, presets []theme.Preset, id string) theme.Preset {
	t.Helper()
	for _, p := range presets {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("preset %q is missing", id)
	return theme.Preset{}
}
