// Package i18n loads data-only UI translations. Catalogs are immutable after
// loading; task data, identifiers, and saved enum values never pass through them.
package i18n

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultLocale = "zh-cn"
	DirectoryName = "languages"
	packVersion   = 1
	maxPackBytes  = 512 << 10
)

//go:embed packs/en.json
var embeddedEnglish []byte

//go:embed packs/zh-cn.json
var embeddedChinese []byte

//go:embed packs/zh-tw.json
var embeddedTaiwanese []byte

var localeCode = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

// ValidLocale reports whether id is a supported language-tag spelling. An
// installed pack is not required: its ID can remain saved if the file is gone.
func ValidLocale(id string) bool {
	return len(id) <= 48 && localeCode.MatchString(id)
}

type Catalog struct {
	id, name string
	messages map[string]message
	fallback *Catalog
}

func (c *Catalog) ID() string   { return c.id }
func (c *Catalog) Name() string { return c.name }

func Default() *Catalog { return chinese }

var english, chinese, taiwanese = builtins()

func builtins() (*Catalog, *Catalog, *Catalog) {
	en, err := decodePack(embeddedEnglish, nil)
	if err != nil || en.id != "en" {
		panic(fmt.Sprintf("invalid embedded English language pack: %v", err))
	}
	zh, err := decodePack(embeddedChinese, en)
	if err != nil || zh.id != DefaultLocale || len(zh.messages) != len(en.messages) {
		panic(fmt.Sprintf("invalid or incomplete embedded Simplified Chinese language pack: %v", err))
	}
	tw, err := decodePack(embeddedTaiwanese, en)
	if err != nil || tw.id != "zh-tw" || len(tw.messages) != len(en.messages) {
		panic(fmt.Sprintf("invalid or incomplete embedded Traditional Chinese language pack: %v", err))
	}
	for key, m := range zh.messages {
		if tw.messages[key].slots != m.slots {
			panic(fmt.Sprintf("Traditional Chinese pack has mismatched placeholders for %q", key))
		}
	}
	return en, zh, tw
}

// Set lists the built-in and successfully loaded external translations.
type Set struct {
	choices []*Catalog
	byID    map[string]*Catalog
}

func (s Set) Choices() []*Catalog { return append([]*Catalog(nil), s.choices...) }

// Lookup returns nil if a saved locale is no longer present. The empty setting
// means Simplified Chinese, including databases saved before language
// selection, and uses an edited data/languages/zh-cn.json when one is loaded.
func (s Set) Lookup(id string) *Catalog {
	if id == "" {
		id = DefaultLocale
	}
	return s.byID[strings.ToLower(id)]
}

func (s Set) Resolve(id string) *Catalog {
	if c := s.Lookup(id); c != nil {
		return c
	}
	return english
}

// Load reads only regular JSON files in dir. A bad file does not affect other
// packs or startup. A file whose locale matches a built-in replaces that
// built-in for this run, so editing data/languages/zh-cn.json takes effect
// without a rebuild. Entries the file leaves out keep the built-in text of the
// same language, then English, so an older or partial copy never falls back to
// another language just because a release added messages. Other packs cannot
// replace an earlier valid pack.
func Load(dir string) (Set, []error) {
	set := Set{choices: []*Catalog{chinese, english, taiwanese}, byID: map[string]*Catalog{
		chinese.id: chinese, english.id: english, taiwanese.id: taiwanese,
	}}
	external := make(map[string]*Catalog)
	var order []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return set, nil
		}
		return set, []error{err}
	}
	var problems []error
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".json") {
			continue
		}
		pack, err := loadFile(filepath.Join(dir, name))
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if _, seen := external[pack.id]; seen {
			problems = append(problems, fmt.Errorf("%s: duplicate locale %q", name, pack.id))
			continue
		}
		external[pack.id] = pack
		order = append(order, pack.id)
	}
	for _, id := range order {
		pack := external[id]
		if set.byID[id] != nil {
			// Keep the built-in's position in the language picker so the list
			// does not reorder when a file is edited.
			for i, choice := range set.choices {
				if choice.id == id {
					set.choices[i] = pack
					break
				}
			}
		} else {
			set.choices = append(set.choices, pack)
		}
		set.byID[id] = pack
	}
	return set, problems
}

func loadFile(path string) (*Catalog, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPackBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPackBytes {
		return nil, fmt.Errorf("file exceeds %d KiB", maxPackBytes>>10)
	}
	return decodePack(data, packFallback(data))
}

// packFallback picks the catalog a file's missing entries resolve to. A file
// that overrides a built-in language falls back to that built-in, so a pack
// installed by an older release keeps its language for messages added since;
// only other locales use English.
func packFallback(data []byte) *Catalog {
	var header struct {
		Locale string `json:"locale"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &header); err != nil {
		return english
	}
	switch strings.ToLower(header.Locale) {
	case chinese.id:
		return chinese
	case taiwanese.id:
		return taiwanese
	}
	return english
}

func decodePack(data []byte, fallback *Catalog) (*Catalog, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // optional UTF-8 BOM
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("expected UTF-8 JSON")
	}
	var file struct {
		Version  int               `json:"version"`
		Locale   string            `json:"locale"`
		Name     string            `json:"name"`
		Messages map[string]string `json:"messages"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	if file.Version != packVersion || !ValidLocale(file.Locale) || file.Messages == nil {
		return nil, fmt.Errorf("expected version %d, a locale tag, and a messages object", packVersion)
	}
	if !validText(file.Name, 80) || strings.ContainsAny(file.Name, "\n\t") {
		return nil, fmt.Errorf("invalid language name")
	}
	c := &Catalog{id: strings.ToLower(file.Locale), name: file.Name,
		messages: make(map[string]message, len(file.Messages)), fallback: fallback}
	for key, text := range file.Messages {
		base, known := message{}, false
		if fallback != nil {
			base, known = fallback.messages[key]
			if !known { // A pack may target a newer release than this app.
				continue
			}
		}
		if !validText(text, 4096) {
			return nil, fmt.Errorf("invalid text for %q", key)
		}
		m, err := compile(text)
		if err != nil {
			return nil, fmt.Errorf("invalid placeholders for %q", key)
		}
		if known && m.slots != base.slots {
			// An older installed pack may still use the previous placeholder
			// set for a message whose wording gained slots in this release.
			// Keep the built-in text for that message instead of rejecting the
			// whole pack, so the rest of the translations remain available.
			continue
		}
		c.messages[key] = m
	}
	return c, nil
}

func validText(s string, maxRunes int) bool {
	if strings.TrimSpace(s) == "" || strings.Contains(s, "##") || utf8.RuneCountInString(s) > maxRunes {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	return true
}

type part struct {
	prefix string
	slot   int // {1}, {2}, ... map to variadic arguments
}

type message struct {
	parts []part
	tail  string
	slots uint32
}

// A translation can reorder positional slots but cannot introduce formatting
// directives, truncate arguments, or expand a field to a translator-set width.
func compile(text string) (message, error) {
	var m message
	for {
		i := strings.IndexAny(text, "{}")
		if i < 0 {
			m.tail = text
			return m, nil
		}
		j := strings.IndexByte(text[i:], '}') + i
		if text[i] != '{' || j <= i+1 || j > i+3 {
			return m, fmt.Errorf("expected a positional placeholder")
		}
		id, err := strconv.Atoi(text[i+1 : j])
		if err != nil || id < 1 || id > 31 || strconv.Itoa(id) != text[i+1:j] {
			return m, fmt.Errorf("invalid placeholder index")
		}
		m.parts = append(m.parts, part{text[:i], id - 1})
		m.slots |= 1 << (id - 1)
		text = text[j+1:]
	}
}

func (c *Catalog) Text(key string, args ...any) string {
	for p := c; p != nil; p = p.fallback {
		if m, ok := p.messages[key]; ok {
			if len(m.parts) == 0 {
				return m.tail
			}
			var out strings.Builder
			for _, part := range m.parts {
				out.WriteString(part.prefix)
				if part.slot < len(args) {
					fmt.Fprint(&out, args[part.slot])
				}
			}
			out.WriteString(m.tail)
			return out.String()
		}
	}
	return key
}
