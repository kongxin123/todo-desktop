package theme

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// Preset is an immutable built-in choice. Its ID is used in saved settings,
// translated labels, and the corresponding release ZIP filename.
type Preset struct {
	ID     string
	Scheme Scheme
}

//go:embed presets/*.json
var presetFiles embed.FS

var presets = loadPresets()

func ClassicPreset(dark bool) Preset {
	if dark {
		return Preset{ID: "dark", Scheme: BuiltIn(true)}
	}
	return Preset{ID: "light", Scheme: BuiltIn(false)}
}

func BuiltInPresets() []Preset { return slices.Clone(presets) }

func FindPreset(id string) (Preset, bool) {
	for _, preset := range presets {
		if preset.ID == id {
			return preset, true
		}
	}
	return Preset{}, false
}

func loadPresets() []Preset {
	entries, err := fs.ReadDir(presetFiles, "presets")
	if err != nil {
		panic(err)
	}
	out := []Preset{ClassicPreset(false), ClassicPreset(true)}
	for _, entry := range entries {
		name := entry.Name()
		id := strings.TrimSuffix(name, ".json")
		if id == "" || id == "light" || id == "dark" {
			panic("invalid built-in theme ID: " + id)
		}
		data, err := presetFiles.ReadFile("presets/" + name)
		if err != nil {
			panic(err)
		}
		var colors Colors
		if err := json.Unmarshal(data, &colors); err != nil {
			panic(fmt.Errorf("decode built-in theme %s: %w", id, err))
		}
		if !colors.Valid() || !colors.Readable() {
			panic("invalid or unreadable built-in theme: " + id)
		}
		out = append(out, Preset{ID: id, Scheme: Custom(colors)})
	}
	return out
}
