package i18n

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var builtInTemplates = map[string][]byte{
	"en.json":    embeddedEnglish,
	"zh-cn.json": embeddedChinese,
	"zh-tw.json": embeddedTaiwanese,
}

// BuiltInTemplates returns independent copies of the complete built-in JSON packs.
func BuiltInTemplates() map[string][]byte {
	files := make(map[string][]byte, len(builtInTemplates))
	for name, data := range builtInTemplates {
		files[name] = bytes.Clone(data)
	}
	return files
}

// ExportTemplates writes the built-in packs directly into languageDir. A
// missing file is created. A file that is an untouched copy of an earlier
// release's built-in pack is replaced with this release's complete pack, so an
// upgraded install can read and edit every message. A file with any edited
// text is kept as it is: exports never overwrite a translation in progress,
// and the loader fills its missing entries from the same built-in language.
func ExportTemplates(languageDir string) error {
	if err := os.MkdirAll(languageDir, 0700); err != nil {
		return err
	}
	for name, data := range builtInTemplates {
		path := filepath.Join(languageDir, name)
		existing, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			if err := writeTemplate(path, data); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !outdatedBuiltIn(existing, data) {
			continue
		}
		if err := replaceTemplate(path, data); err != nil {
			return err
		}
	}
	return nil
}

// outdatedBuiltIn reports whether existing is an unchanged copy of an earlier
// release's built-in pack. Every message in the file must still match this
// release's text and the file must be missing at least one message; anything
// else could be a translation in progress and is left untouched.
func outdatedBuiltIn(existing, current []byte) bool {
	var old, want struct {
		Version  int               `json:"version"`
		Locale   string            `json:"locale"`
		Name     string            `json:"name"`
		Messages map[string]string `json:"messages"`
	}
	if json.Unmarshal(bytes.TrimPrefix(existing, []byte("\xef\xbb\xbf")), &old) != nil ||
		json.Unmarshal(current, &want) != nil {
		return false
	}
	if old.Version != want.Version || !strings.EqualFold(old.Locale, want.Locale) ||
		old.Name != want.Name || len(old.Messages) >= len(want.Messages) {
		return false
	}
	for key, text := range old.Messages {
		if want.Messages[key] != text {
			return false
		}
	}
	return true
}

func writeTemplate(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// replaceTemplate swaps a stale pack in one step, so an interrupted start
// leaves either the old file or the new one, never a truncated pack.
func replaceTemplate(path string, data []byte) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	name := temp.Name()
	_, writeErr := temp.Write(data)
	err = errors.Join(writeErr, temp.Close())
	if err == nil {
		err = os.Chmod(name, 0600)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(name))
	}
	return nil
}
