// Command releasezip packages a freshly built Windows executable and its release assets.
// Run from the repository root: go run ./scripts/releasezip <exe> <zip>.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"todo-desktop/internal/i18n"
	"todo-desktop/internal/theme"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: releasezip <exe> <zip>")
		os.Exit(2)
	}
	if err := packageRelease(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// releaseFiles lists the files a release ships. Language packs and theme
// presets live under data/ so the app reads one path: the same folder a user
// edits. The three built-in locales are overridable there; the classic light
// and dark themes stay in the executable.
func releaseFiles(root, exePath string) (map[string][]byte, error) {
	files := make(map[string][]byte)
	for name, path := range map[string]string{
		"TaskCalendar-ImGui.exe": exePath,
		"Dear-ImGui-LICENSE.txt": filepath.Join(root, "internal", "imgui", "upstream", "LICENSE.txt"),
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("release file is empty: %s", path)
		}
		files[name] = data
	}
	for name, contents := range i18n.BuiltInTemplates() {
		files["data/languages/"+name] = contents
	}
	for _, preset := range theme.BuiltInPresets() {
		if preset.ID == "light" || preset.ID == "dark" {
			continue // Classic themes are generated in code, not from a file.
		}
		// Export the editable Colors form the app reads from data/themes.
		contents, err := json.MarshalIndent(preset.Scheme.Colors(), "", "  ")
		if err != nil {
			return nil, err
		}
		files["data/themes/"+preset.ID+".json"] = append(contents, '\n')
	}
	return files, nil
}

func packageRelease(exePath, zipPath string) (err error) {
	files, err := releaseFiles(".", exePath)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(zipPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(zipPath))
		}
	}()
	if err := errors.Join(writeZIP(out, files), out.Close()); err != nil {
		return err
	}
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	return errors.Join(verifyZIP(&archive.Reader, files), archive.Close())
}

// Only explicit release files go in the archive; never zip an entire directory.
func writeZIP(out io.Writer, files map[string][]byte) error {
	archive := zip.NewWriter(out)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		entry, err := archive.Create(name)
		if err != nil {
			return err
		}
		if _, err := entry.Write(files[name]); err != nil {
			return err
		}
	}
	return archive.Close()
}

func verifyZIP(archive *zip.Reader, files map[string][]byte) error {
	seen := make(map[string]bool, len(files))
	for _, entry := range archive.File {
		name := entry.Name
		want, allowed := files[name]
		if !allowed || !entry.Mode().IsRegular() {
			return fmt.Errorf("unexpected release ZIP entry: %q", name)
		}
		if seen[name] {
			return fmt.Errorf("duplicate release ZIP entry: %q", name)
		}
		seen[name] = true
		reader, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open %q: %w", name, err)
		}
		got, readErr := io.ReadAll(io.LimitReader(reader, int64(len(want))+1))
		if err := errors.Join(readErr, reader.Close()); err != nil {
			return fmt.Errorf("read %q: %w", name, err)
		}
		if !bytes.Equal(got, want) {
			return fmt.Errorf("release ZIP entry differs from source: %q", name)
		}
	}
	for name := range files {
		if !seen[name] {
			return fmt.Errorf("missing release ZIP entry: %q", name)
		}
	}
	return nil
}
