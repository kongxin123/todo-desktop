package tasks

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"todo-desktop/internal/i18n"
)

const DefaultColorID = "slate"

type Color struct {
	ID    string `json:"id"`
	Label string `json:"name"`
	RGB   uint32 `json:"rgb"` // Conventional 0xRRGGBB.
}

func (c *Color) UnmarshalJSON(data []byte) error {
	// Missing/null RGB must not be mistaken for black (zero).
	type plainColor Color
	var value struct {
		plainColor
		RGB *uint32 `json:"rgb"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value.RGB == nil {
		return i18n.Error("validation.color.rgbMissing")
	}
	*c = Color(value.plainColor)
	c.RGB = *value.RGB
	return nil
}

// Colors are the original presets. Their IDs and RGB values are part of the
// data format even when additional palettes are available.
var Colors = [...]Color{
	{DefaultColorID, "灰色", 0x64748b},
	{"red", "红色", 0xc92f48},
	{"orange", "橙色", 0xbd5709},
	{"green", "绿色", 0x16805a},
	{"blue", "蓝色", 0x275ce7},
	{"purple", "紫色", 0x7844c9},
}

type ColorGroup struct {
	Label  string
	Colors []Color
}

var presetColorGroups = [...]ColorGroup{
	{Label: "常用色", Colors: Colors[:]},
	// Theme Chalk light-3 and dark-2: info, danger, warning, success,
	// and primary. Purple uses the same mixes on the original purple.
	{Label: "柔和色", Colors: []Color{
		{"slate-light-3", "浅灰色", 0xb1b3b8},
		{"red-light-3", "浅红色", 0xf89898},
		{"orange-light-3", "浅橙色", 0xeebe77},
		{"green-light-3", "浅绿色", 0x95d475},
		{"blue-light-3", "浅蓝色", 0x79bbff},
		{"purple-light-3", "浅紫色", 0xa17cd9},
	}},
	{Label: "深色", Colors: []Color{
		{"slate-dark-2", "深灰色", 0x73767a},
		{"red-dark-2", "深红色", 0xc45656},
		{"orange-dark-2", "深橙色", 0xb88230},
		{"green-dark-2", "深绿色", 0x529b2e},
		{"blue-dark-2", "深蓝色", 0x337ecc},
		{"purple-dark-2", "深紫色", 0x6036a1},
	}},
}

func (s State) ColorGroups() []ColorGroup {
	groups := make([]ColorGroup, 0, len(presetColorGroups)+1)
	for _, group := range presetColorGroups {
		groups = append(groups, ColorGroup{Label: group.Label, Colors: slices.Clone(group.Colors)})
	}
	if len(s.CustomColors) > 0 {
		groups = append(groups, ColorGroup{Label: "自定义", Colors: slices.Clone(s.CustomColors)})
	}
	return groups
}

func presetColor(id string) (Color, bool) {
	for _, group := range presetColorGroups {
		for _, c := range group.Colors {
			if c.ID == id {
				return c, true
			}
		}
	}
	return Color{}, false
}

func (s State) customColorIndex(id string) int {
	return slices.IndexFunc(s.CustomColors, func(c Color) bool { return c.ID == id })
}

func (s State) lookupColor(id string) (Color, bool) {
	if c, ok := presetColor(id); ok {
		return c, true
	}
	if i := s.customColorIndex(id); i >= 0 {
		return s.CustomColors[i], true
	}
	return Color{}, false
}

// Color resolves a task's color for display. Unknown IDs still fail validation.
func (s State) Color(id string) Color {
	if c, ok := s.lookupColor(id); ok {
		return c
	}
	return Colors[0]
}

func ParseColorHex(value string) (uint32, error) {
	value = strings.TrimSpace(value)
	if len(value) == 7 && value[0] == '#' {
		if rgb, err := strconv.ParseUint(value[1:], 16, 24); err == nil {
			return uint32(rgb), nil
		}
	}
	return 0, i18n.Error("validation.color.hex")
}

// PutCustomColor creates a color when id is empty and updates an existing
// custom color in place otherwise. Task references are not changed by edits.
func (s *State) PutCustomColor(id, name string, rgb uint32) (string, error) {
	c := Color{ID: id, Label: strings.TrimSpace(name), RGB: rgb}
	if err := s.validateCustomColor(c); err != nil {
		return "", err
	}
	if id != "" {
		i := s.customColorIndex(id)
		if i < 0 {
			return "", i18n.Error("validation.color.notFound")
		}
		s.CustomColors[i] = c
		return id, nil
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	c.ID = "custom-" + id
	s.CustomColors = append(s.CustomColors, c)
	return c.ID, nil
}

func (s *State) DeleteCustomColor(id string) error {
	i := s.customColorIndex(id)
	if i < 0 {
		return i18n.Error("validation.color.cannotDelete")
	}
	s.CustomColors = slices.Delete(s.CustomColors, i, i+1)
	for i := range s.Tasks {
		if s.Tasks[i].ColorID == id {
			s.Tasks[i].ColorID = DefaultColorID
		}
	}
	return nil
}

func (s State) validateCustomColor(c Color) error {
	name := c.Label
	if name == "" || name != strings.TrimSpace(name) || !utf8.ValidString(name) ||
		utf8.RuneCountInString(name) > 32 || strings.ContainsFunc(name, unicode.IsControl) {
		return i18n.Error("validation.color.name")
	}
	if c.RGB > 0xffffff {
		return i18n.Error("validation.color.rgbInvalid")
	}
	for _, other := range s.CustomColors {
		if c.ID != other.ID && strings.EqualFold(name, other.Label) {
			return i18n.Error("validation.color.duplicateName")
		}
	}
	return nil
}

func (s State) validateCustomColors() error {
	ids := make(map[string]bool, len(s.CustomColors))
	for _, c := range s.CustomColors {
		id := c.ID
		if id == "" || id != strings.TrimSpace(id) || !utf8.ValidString(id) || strings.ContainsFunc(id, unicode.IsControl) || ids[id] {
			return i18n.Error("validation.color.id")
		}
		if _, ok := presetColor(id); ok {
			return i18n.Error("validation.color.presetID")
		}
		ids[id] = true
		if err := s.validateCustomColor(c); err != nil {
			return err
		}
	}
	return nil
}
