package tasks

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"todo-desktop/internal/i18n"
	"todo-desktop/internal/theme"
)

type Theme struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Colors theme.Colors `json:"colors"`
}

func (s Settings) themeIndex(id string) int {
	return slices.IndexFunc(s.CustomThemes, func(t Theme) bool { return t.ID == id })
}

func (s Settings) SelectedTheme() (Theme, bool) {
	if s.ThemeID != "" {
		if i := s.themeIndex(s.ThemeID); i >= 0 {
			return s.CustomThemes[i], true
		}
	}
	return Theme{}, false
}

// SelectedPreset resolves a preset ID against the presets available to the
// running app, falling back to the classic light or dark choice for older
// settings or a preset whose theme file was removed.
func (s Settings) SelectedPreset(presets []theme.Preset) theme.Preset {
	if p, ok := findPreset(presets, s.ThemePreset); ok {
		return p
	}
	return theme.ClassicPreset(s.DarkMode)
}

// EffectiveTheme resolves the manual selection. Following the Windows app
// mode goes through EffectiveThemeFor, which takes the mode as an argument.
func (s Settings) EffectiveTheme(presets []theme.Preset) theme.Scheme {
	if s.EffectiveThemeMode() == ThemeModeSystem {
		// Callers without a Windows mode keep the classic light/dark choice
		// rather than an arbitrary one of the two saved themes.
		return s.EffectiveThemeFor(presets, s.DarkMode)
	}
	if t, ok := s.SelectedTheme(); ok {
		return theme.Custom(t.Colors)
	}
	return s.SelectedPreset(presets).Scheme
}

func (s *Settings) UseBuiltInTheme(dark bool) {
	s.ThemeID, s.ThemePreset, s.DarkMode = "", "", dark
	s.ThemeMode = ThemeModeManual
}

func (s *Settings) UsePreset(presets []theme.Preset, id string) {
	p, ok := findPreset(presets, id)
	if !ok {
		return
	}
	s.UseBuiltInTheme(p.Scheme.Dark)
	if p.ID != theme.ClassicPreset(p.Scheme.Dark).ID {
		s.ThemePreset = p.ID
	}
}

func findPreset(presets []theme.Preset, id string) (theme.Preset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return theme.Preset{}, false
}

// PutTheme creates a theme when ID is empty, or edits the named record in
// place. Copy-on-write keeps Settings drafts separate from the live snapshot.
func (s *Settings) PutTheme(t Theme) (string, error) {
	t.Name = strings.TrimSpace(t.Name)
	if err := s.validateTheme(t); err != nil {
		return "", err
	}
	if t.ID == "" {
		id, err := newID()
		if err != nil {
			return "", err
		}
		t.ID = id
		s.CustomThemes = append(slices.Clone(s.CustomThemes), t)
	} else {
		i := s.themeIndex(t.ID)
		if i < 0 {
			return "", i18n.Error("validation.theme.notFound")
		}
		s.CustomThemes = slices.Clone(s.CustomThemes)
		s.CustomThemes[i] = t
	}
	return t.ID, nil
}

func (s *Settings) DeleteTheme(id string) error {
	i := s.themeIndex(id)
	if id == "" || i < 0 {
		return i18n.Error("validation.theme.notFound")
	}
	if id == s.ThemeID {
		s.UseBuiltInTheme(theme.Custom(s.CustomThemes[i].Colors).Dark)
	}
	// A removed theme cannot stay selected for a system mode; that mode
	// returns to its built-in classic.
	if s.SystemLight.ID == id {
		s.SystemLight = ThemeChoice{}
	}
	if s.SystemDark.ID == id {
		s.SystemDark = ThemeChoice{}
	}
	s.CustomThemes = slices.Delete(slices.Clone(s.CustomThemes), i, i+1)
	return nil
}

func (s Settings) validateTheme(t Theme) error {
	if t.Name == "" || t.Name != strings.TrimSpace(t.Name) || !utf8.ValidString(t.Name) ||
		utf8.RuneCountInString(t.Name) > 32 || strings.ContainsFunc(t.Name, unicode.IsControl) {
		return i18n.Error("validation.theme.name")
	}
	if !t.Colors.Valid() {
		return i18n.Error("validation.theme.rgb")
	}
	if !t.Colors.Readable() {
		return i18n.Error("validation.theme.contrast")
	}
	for _, other := range s.CustomThemes {
		if other.ID != t.ID && strings.EqualFold(other.Name, t.Name) {
			return i18n.Error("validation.theme.duplicateName")
		}
	}
	return nil
}

func (s Settings) validateThemes() error {
	if err := s.validateThemeModes(); err != nil {
		return err
	}
	ids := make(map[string]bool, len(s.CustomThemes))
	for _, t := range s.CustomThemes {
		id := t.ID
		if id == "" || id != strings.TrimSpace(id) || !utf8.ValidString(id) || strings.ContainsFunc(id, unicode.IsControl) || ids[id] {
			return i18n.Error("validation.theme.id")
		}
		ids[id] = true
		if err := s.validateTheme(t); err != nil {
			return err
		}
	}
	if s.ThemeID != "" && !ids[s.ThemeID] {
		return i18n.Error("validation.theme.notFound")
	}
	return nil
}

// The old renderer treated both -1 and 0 as built-in. Carry only a real
// override forward; unlike the old setting, a saved theme can use pure black.
func (s *Settings) importThemeAccent(accent int) error {
	if accent < -1 || accent > 0xffffff {
		return i18n.Error("validation.theme.rgb")
	}
	if accent <= 0 || len(s.CustomThemes) != 0 || s.ThemeID != "" || s.ThemePreset != "" {
		return nil
	}
	colors := theme.BuiltIn(s.DarkMode).Colors()
	colors.Accent = uint32(accent)
	s.ThemeID = "legacy-accent"
	s.CustomThemes = []Theme{{ID: s.ThemeID, Name: "原强调色 · Previous accent", Colors: colors}}
	return nil
}
