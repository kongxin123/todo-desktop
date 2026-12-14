package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"todo-desktop/internal/theme"
)

func TestPackageContainsCompleteReleaseFiles(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	dir := t.TempDir()
	exe := filepath.Join(dir, "built.exe")
	exeContents := []byte("fresh build")
	if err := os.WriteFile(exe, exeContents, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "release.zip")
	if err := packageRelease(exe, path); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()

	packs, err := filepath.Glob(filepath.Join("internal", "i18n", "packs", "*.json"))
	if err != nil || len(packs) < 3 {
		t.Fatalf("expected at least the three built-in packs, got %v: %v", packs, err)
	}
	var presets []theme.Preset
	for _, preset := range theme.BuiltInPresets() {
		if preset.ID != "light" && preset.ID != "dark" {
			presets = append(presets, preset)
		}
	}
	if len(presets) < 10 {
		t.Fatalf("expected at least ten named presets, got %d", len(presets))
	}
	if got, want := len(archive.File), 2+len(packs)+len(presets); got != want {
		t.Errorf("ZIP contains %d entries, want %d", got, want)
	}
	if got := readZIPEntry(t, archive, "TaskCalendar-ImGui.exe"); !bytes.Equal(got, exeContents) {
		t.Error("wrong executable in ZIP")
	}
	if len(readZIPEntry(t, archive, "Dear-ImGui-LICENSE.txt")) == 0 {
		t.Error("missing license contents")
	}
	for _, pack := range packs {
		want, err := os.ReadFile(pack)
		if err != nil {
			t.Fatal(err)
		}
		if got := readZIPEntry(t, archive, "data/languages/"+filepath.Base(pack)); !bytes.Equal(got, want) {
			t.Errorf("ZIP does not contain the complete source pack %s", pack)
		}
	}
	themeDir := t.TempDir()
	for _, preset := range presets {
		data := readZIPEntry(t, archive, "data/themes/"+preset.ID+".json")
		var got theme.Colors
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("%s: %v", preset.ID, err)
		}
		if got != preset.Scheme.Colors() {
			t.Errorf("%s theme differs from the built-in palette", preset.ID)
		}
		if err := os.WriteFile(filepath.Join(themeDir, preset.ID+".json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// The app must read the exported folder as the same set of presets.
	loaded, problems := theme.LoadPresets(themeDir)
	if len(problems) != 0 {
		t.Fatalf("exported themes have errors: %v", problems)
	}
	if got, want := len(loaded), len(theme.BuiltInPresets()); got != want {
		t.Errorf("loaded %d themes, want %d", got, want)
	}
	for i, preset := range loaded {
		if preset.Scheme.Colors() != theme.BuiltInPresets()[i].Scheme.Colors() {
			t.Errorf("theme %d (%s) changed when read back from data/themes", i, preset.ID)
		}
	}
}

func readZIPEntry(t *testing.T, archive *zip.ReadCloser, name string) []byte {
	t.Helper()
	file, err := archive.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestVerifyZIPRejectsIncompleteOrUnexpectedContents(t *testing.T) {
	const language, palette, database = "data/languages/zh-tw.json", "data/themes/dark.json", "data/tasks.sqlite3"
	want := map[string][]byte{language: []byte("language"), palette: []byte("palette")}
	for _, tt := range []struct {
		name      string
		entries   []string
		changed   string
		wantError string
	}{
		{name: "missing language", entries: []string{palette}, wantError: "missing release ZIP entry: \"" + language + "\""},
		{name: "missing theme", entries: []string{language}, wantError: "missing release ZIP entry: \"" + palette + "\""},
		{name: "different contents", entries: []string{language, palette}, changed: language, wantError: "differs from source"},
		{name: "unexpected local data", entries: []string{language, palette, database}, wantError: "unexpected release ZIP entry"},
		{name: "duplicate entry", entries: []string{language, palette, palette}, wantError: "duplicate release ZIP entry"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buffer bytes.Buffer
			writer := zip.NewWriter(&buffer)
			for _, name := range tt.entries {
				entry, err := writer.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				data := want[name]
				if name == tt.changed {
					data = []byte("not from this build")
				}
				if _, err := entry.Write(data); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			archive, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
			if err != nil {
				t.Fatal(err)
			}
			if err := verifyZIP(archive, want); err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("verifyZIP() = %v, want error containing %q", err, tt.wantError)
			}
		})
	}
}
