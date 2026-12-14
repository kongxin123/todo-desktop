package tasks

import (
	"strings"

	"todo-desktop/internal/i18n"
	"todo-desktop/internal/theme"
)

// ThemeMode decides how the saved theme is resolved. The zero value keeps the
// original behavior: the single selection saved in ThemePreset, ThemeID or
// DarkMode applies regardless of the Windows app mode.
type ThemeMode string

const (
	ThemeModeManual ThemeMode = ""       // Original single selection; the zero value of saved data.
	ThemeModeSystem ThemeMode = "system" // Follow the Windows app mode.
)

// ThemeChoice names a preset or a saved custom theme. An empty choice means
// the built-in classic theme for that mode, so older data needs no migration.
type ThemeChoice struct {
	Preset string `json:"preset,omitempty"`
	ID     string `json:"id,omitempty"`
}

func (c ThemeChoice) Empty() bool { return c.Preset == "" && c.ID == "" }

// themeChoice resolves a choice against the presets and the custom library.
// The bool is false when the choice names a custom theme that no longer
// exists, so the caller can fall back to the built-in theme.
func (s Settings) themeChoice(c ThemeChoice, presets []theme.Preset) (theme.Scheme, bool) {
	if c.ID != "" {
		if i := s.themeIndex(c.ID); i >= 0 {
			return theme.Custom(s.CustomThemes[i].Colors), true
		}
		return theme.Scheme{}, false
	}
	if p, ok := findPreset(presets, c.Preset); ok {
		return p.Scheme, true
	}
	return theme.Scheme{}, false
}

// EffectiveThemeMode resolves the saved mode; unknown values behave as the
// original manual selection.
func (s Settings) EffectiveThemeMode() ThemeMode {
	if s.ThemeMode == ThemeModeSystem {
		return ThemeModeSystem
	}
	return ThemeModeManual
}

// EffectiveThemeFor resolves the theme for an explicit Windows app mode. The
// manual selection ignores dark and keeps using the original fields, so
// existing installs look and behave exactly as before.
func (s Settings) EffectiveThemeFor(presets []theme.Preset, dark bool) theme.Scheme {
	if s.EffectiveThemeMode() != ThemeModeSystem {
		return s.EffectiveTheme(presets)
	}
	choice, classic := s.SystemDark, theme.BuiltIn(true)
	if !dark {
		choice, classic = s.SystemLight, theme.BuiltIn(false)
	}
	if scheme, ok := s.themeChoice(choice, presets); ok {
		return scheme
	}
	return classic
}

// UseThemeMode switches between the manual selection and following Windows.
func (s *Settings) UseThemeMode(mode ThemeMode) {
	if mode == ThemeModeSystem {
		s.ThemeMode = ThemeModeSystem
		return
	}
	s.ThemeMode = ThemeModeManual
}

// SetSystemTheme records the theme to use for one Windows app mode. Passing
// an empty choice restores the built-in classic for that mode.
func (s *Settings) SetSystemTheme(dark bool, choice ThemeChoice) {
	choice.Preset = strings.TrimSpace(choice.Preset)
	choice.ID = strings.TrimSpace(choice.ID)
	if dark {
		s.SystemDark = choice
	} else {
		s.SystemLight = choice
	}
}

// ManualThemeChoice returns the original selection as a choice, so the
// settings dialog can prefill a mode with what the user already uses.
func (s Settings) ManualThemeChoice() ThemeChoice {
	if s.ThemeID != "" {
		return ThemeChoice{ID: s.ThemeID}
	}
	return ThemeChoice{Preset: s.ThemePreset}
}

func (s Settings) validateThemeModes() error {
	switch s.ThemeMode {
	case ThemeModeManual, ThemeModeSystem:
	default:
		return i18n.Error("validation.theme.mode")
	}
	for _, choice := range [...]ThemeChoice{s.SystemLight, s.SystemDark} {
		if choice.Preset != "" && choice.ID != "" {
			return i18n.Error("validation.theme.choice")
		}
		if choice.Preset != "" && !theme.ValidPresetID(choice.Preset) {
			return i18n.Error("validation.theme.choice")
		}
		if choice.ID != "" && s.themeIndex(choice.ID) < 0 {
			return i18n.Error("validation.theme.notFound")
		}
	}
	return nil
}
