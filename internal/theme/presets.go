package theme

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Preset is an immutable choice in the appearance settings. Its ID is used in
// saved settings; Name is set only for themes loaded from a data folder file.
type Preset struct {
	ID     string
	Name   string
	Scheme Scheme
}

//go:embed presets/*.json
var presetFiles embed.FS

// The ten Maye-inspired palettes ship inside the executable as the offline
// fallback. A release also writes the same files to data/themes; the app reads
// that directory when it exists, so a user edit takes effect without a rebuild.
var bundled = loadPresets()

// DirectoryName is the data-directory folder that holds theme JSON files.
const DirectoryName = "themes"

var presetID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ValidPresetID reports whether id has the same spelling a theme file name
// must have. Settings may save a preset that is no longer installed; the app
// then falls back to the built-in classic.
func ValidPresetID(id string) bool { return presetID.MatchString(id) }

func ClassicPreset(dark bool) Preset {
	if dark {
		return Preset{ID: "dark", Scheme: BuiltIn(true)}
	}
	return Preset{ID: "light", Scheme: BuiltIn(false)}
}

// BuiltInPresets returns the light/dark classics plus the embedded presets.
func BuiltInPresets() []Preset {
	out := []Preset{ClassicPreset(false), ClassicPreset(true)}
	return append(out, bundled...)
}

// LoadPresets resolves the presets for a data directory. A missing themes
// folder falls back to the embedded copies, so an older install still works.
// A file overrides the embedded preset of the same name; an invalid file is
// reported and skipped without hiding the rest.
func LoadPresets(dir string) ([]Preset, []error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return BuiltInPresets(), nil
		}
		return BuiltInPresets(), []error{err}
	}
	byID := make(map[string]Preset, len(bundled))
	order := make([]string, 0, len(bundled))
	for _, preset := range bundled {
		byID[preset.ID] = preset
		order = append(order, preset.ID)
	}
	var problems []error
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".json") {
			continue
		}
		id := strings.TrimSuffix(name, filepath.Ext(name))
		if !presetID.MatchString(id) {
			problems = append(problems, fmt.Errorf("%s: invalid theme file name", name))
			continue
		}
		preset, err := loadPresetFile(filepath.Join(dir, name), id)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if _, known := byID[id]; !known {
			order = append(order, id)
		}
		byID[id] = preset
	}
	out := []Preset{ClassicPreset(false), ClassicPreset(true)}
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out, problems
}

func loadPresetFile(path, id string) (Preset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Preset{}, err
	}
	var file struct {
		Name string `json:"name"`
		Colors
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return Preset{}, err
	}
	if !file.Colors.Valid() {
		return Preset{}, fmt.Errorf("invalid color value")
	}
	if !file.Colors.Readable() {
		return Preset{}, fmt.Errorf("text contrast is too low")
	}
	name := strings.TrimSpace(file.Name)
	if len([]rune(name)) > 32 || strings.ContainsAny(name, "\n\r\t") {
		name = ""
	}
	return Preset{ID: id, Name: name, Scheme: Custom(file.Colors)}, nil
}

// WritePresets exports the embedded presets into dir without replacing files
// the user already edited.
func WritePresets(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, preset := range bundled {
		contents, err := json.MarshalIndent(preset.Scheme.Colors(), "", "  ")
		if err != nil {
			return err
		}
		if err := writeMissing(filepath.Join(dir, preset.ID+".json"), append(contents, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func writeMissing(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := closeFile(file, writeErr); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func closeFile(file *os.File, writeErr error) error {
	if err := file.Close(); err != nil {
		return err
	}
	return writeErr
}

func loadPresets() []Preset {
	entries, err := fs.ReadDir(presetFiles, "presets")
	if err != nil {
		panic(err)
	}
	var out []Preset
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
	slices.SortFunc(out, func(a, b Preset) int { return strings.Compare(a.ID, b.ID) })
	return out
}
