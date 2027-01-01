// Copyright (c) 2015-present Brent Farris. MIT license.

package localization

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"kaijuengine.com/engine/systems/events"
)

type Locale struct {
	Tag  string `json:"tag"`
	Name string `json:"name"`
	File string `json:"file"`
}

type Manifest struct {
	Version   int               `json:"version"`
	Default   string            `json:"default"`
	Languages []Locale          `json:"languages"`
	Defaults  map[string]string `json:"defaults"`
}

type Catalog struct {
	Version  int                        `json:"version"`
	Locale   string                     `json:"locale"`
	Messages map[string]json.RawMessage `json:"messages"`
}

type Args map[string]any

type part struct{ text, arg string }
type message struct {
	forms  map[string][]part
	names  []string
	plural bool
}
type bundle struct {
	tag     language.Tag
	entries map[string]message
}
type selection struct {
	locale string
	chain  []*bundle
}

// Messages belongs to one application. Load the catalogs once, then switch on
// the UI thread. Lookups are safe while a new selection is published.
type Messages struct {
	manifest Manifest
	bundles  map[string]*bundle
	active   atomic.Pointer[selection]
	missing  sync.Map
	Changed  events.Event
}

// Decode rejects duplicate keys, including in nested plural maps. Standard
// JSON decoding otherwise silently discards a contributor's earlier entry.
func Decode(data []byte, dst any) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	var value func() error
	value = func() error {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		if tok != json.Delim('{') && tok != json.Delim('[') {
			return nil
		}
		seen := map[any]bool{}
		for d.More() {
			if tok == json.Delim('{') {
				key, err := d.Token()
				if err != nil {
					return err
				}
				if seen[key] {
					return fmt.Errorf("duplicate JSON key %q", key)
				}
				seen[key] = true
			}
			if err := value(); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	}
	if err := value(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

var fieldPattern = regexp.MustCompile(`\{\{|\}\}|\{([A-Za-z_][A-Za-z0-9_]*)\}|[{}]`)
var forms = []string{"other", "zero", "one", "two", "few", "many"}

func compile(raw json.RawMessage) (message, error) {
	var m message
	var variants map[string]string
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return m, err
		}
		variants = map[string]string{"other": s}
	} else {
		if err := json.Unmarshal(raw, &variants); err != nil {
			return m, err
		}
		m.plural = true
	}
	if variants["other"] == "" {
		return m, fmt.Errorf("missing other form or empty text")
	}
	m.forms = make(map[string][]part)
	for form, s := range variants {
		if !slices.Contains(forms, form) || strings.TrimSpace(s) == "" {
			return m, fmt.Errorf("invalid or empty form %q", form)
		}
		var parts []part
		var names []string
		start := 0
		for _, idx := range fieldPattern.FindAllStringSubmatchIndex(s, -1) {
			if idx[0] > start {
				parts = append(parts, part{text: s[start:idx[0]]})
			}
			start = idx[1]
			if idx[2] < 0 {
				if idx[1]-idx[0] != 2 {
					return m, fmt.Errorf("unmatched brace in %q", s)
				}
				parts = append(parts, part{text: s[idx[0] : idx[0]+1]})
			} else {
				name := s[idx[2]:idx[3]]
				parts = append(parts, part{arg: name})
				if name != "count" || !m.plural {
					names = append(names, name)
				}
			}
		}
		if start < len(s) {
			parts = append(parts, part{text: s[start:]})
		}
		slices.Sort(names)
		names = slices.Compact(names)
		if len(m.forms) > 0 && !slices.Equal(names, m.names) {
			return m, fmt.Errorf("plural arguments differ")
		}
		m.forms[form] = parts
		m.names = names
	}
	return m, nil
}

func readBundle(data []byte, tag string, base *bundle) (*bundle, error) {
	var c Catalog
	if err := Decode(data, &c); err != nil {
		return nil, err
	}
	if c.Version != 1 || c.Locale != tag || c.Messages == nil {
		return nil, fmt.Errorf("expected v1 %s catalog", tag)
	}
	b := &bundle{tag: language.MustParse(tag), entries: make(map[string]message)}
	for key, raw := range c.Messages {
		if strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("empty key")
		}
		m, err := compile(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if base != nil {
			source, ok := base.entries[key]
			if !ok {
				return nil, fmt.Errorf("unknown key %s", key)
			}
			if m.plural != source.plural || !slices.Equal(m.names, source.names) {
				return nil, fmt.Errorf("%s: argument mismatch", key)
			}
		}
		b.entries[key] = m
	}
	return b, nil
}

// Load accepts an embedded filesystem, a directory or a memory filesystem.
func Load(files fs.FS, manifestPath string) (*Messages, error) {
	data, err := fs.ReadFile(files, manifestPath)
	if err != nil {
		return nil, err
	}
	m := &Messages{bundles: map[string]*bundle{}}
	if err = Decode(data, &m.manifest); err != nil {
		return nil, err
	}
	if m.manifest.Version != 1 {
		return nil, fmt.Errorf("unsupported manifest version")
	}
	paths := map[string]string{}
	for _, l := range m.manifest.Languages {
		tag, err := language.Parse(l.Tag)
		if err != nil || tag.String() != l.Tag || paths[l.Tag] != "" || l.Name == "" || !fs.ValidPath(l.File) {
			return nil, fmt.Errorf("invalid or duplicate locale %q", l.Tag)
		}
		paths[l.Tag] = path.Join(path.Dir(manifestPath), l.File)
	}
	def := m.manifest.Default
	if paths[def] == "" {
		return nil, fmt.Errorf("unknown default %q", def)
	}
	for parent, tag := range m.manifest.Defaults {
		if paths[tag] == "" || !strings.HasPrefix(tag, parent+"-") {
			return nil, fmt.Errorf("invalid regional default %s -> %s", parent, tag)
		}
	}
	load := func(tag string) error {
		data, err := fs.ReadFile(files, paths[tag])
		if err != nil {
			return err
		}
		b, err := readBundle(data, tag, m.bundles[def])
		if err != nil {
			return fmt.Errorf("%s: %w", paths[tag], err)
		}
		m.bundles[tag] = b
		return nil
	}
	if err := load(def); err != nil {
		return nil, err
	}
	for _, l := range m.manifest.Languages {
		if l.Tag != def {
			if err := load(l.Tag); err != nil {
				return nil, err
			}
		}
	}
	return m, m.SetLocale(def)
}

// Override validates a partial catalog in full before applying it at startup.
// Call before publishing Messages to readers.
func (m *Messages) Override(tag string, data []byte) error {
	b := m.bundles[tag]
	if b == nil {
		return fmt.Errorf("unsupported locale %s", tag)
	}
	patch, err := readBundle(data, tag, m.bundles[m.manifest.Default])
	if err != nil {
		return err
	}
	for k, v := range patch.entries {
		b.entries[k] = v
	}
	return nil
}

func (m *Messages) Languages() []Locale {
	if m == nil {
		return nil
	}
	return slices.Clone(m.manifest.Languages)
}
func (m *Messages) Locale() string {
	if m != nil {
		if s := m.active.Load(); s != nil {
			return s.locale
		}
	}
	return ""
}

func (m *Messages) SetLocale(request string) error {
	tag, err := language.Parse(request)
	if err != nil {
		return err
	}
	s := &selection{locale: tag.String()}
	if m.Locale() == s.locale {
		return nil
	}
	add := func(name string) {
		if b := m.bundles[name]; b != nil && !slices.Contains(s.chain, b) {
			s.chain = append(s.chain, b)
		}
	}
	add(s.locale)
	base, script, _ := tag.Raw()
	parent := base.String()
	if script.String() != "Zzzz" {
		parent += "-" + script.String()
	}
	add(parent)
	add(m.manifest.Defaults[parent])
	add(m.manifest.Default)
	if len(s.chain) == 0 {
		return fmt.Errorf("no catalogs installed")
	}
	m.active.Store(s)
	m.Changed.Execute()
	return nil
}

func (m *Messages) Text(key string) string              { return m.Format(key, nil) }
func (m *Messages) Format(key string, args Args) string { return m.render(key, args, 0, false) }
func (m *Messages) Plural(key string, count int, args Args) string {
	return m.render(key, args, count, true)
}

// Label preserves the English UI for standalone tools without a catalog.
func (m *Messages) Label(key, english string) string {
	if m == nil || m.active.Load() == nil {
		return english
	}
	return m.Text(key)
}

// FormatLabel uses the catalog when installed and formats a named-field
// fallback in standalone tools. Values are inserted once, so braces and
// percent signs in user input are always literal.
func (m *Messages) FormatLabel(key, english string, args Args) string {
	if m.Locale() != "" {
		return m.Format(key, args)
	}
	return fieldPattern.ReplaceAllStringFunc(english, func(token string) string {
		if token == "{{" || token == "}}" {
			return token[:1]
		}
		if len(token) < 3 {
			return token
		}
		name := token[1 : len(token)-1]
		if v, ok := args[name]; ok {
			return fmt.Sprint(v)
		}
		return "[" + key + "." + name + "]"
	})
}

func (m *Messages) render(key string, args Args, count int, numbered bool) string {
	if m != nil {
		if s := m.active.Load(); s != nil {
			for _, b := range s.chain {
				entry, ok := b.entries[key]
				if !ok {
					continue
				}
				if entry.plural != numbered {
					break
				}
				parts := entry.forms["other"]
				if numbered {
					n := count
					if n < 0 {
						// Cardinal rules use the absolute value. For MinInt keep
						// the significant trailing digits without overflowing.
						if n == math.MinInt {
							n = 10000000 - n%10000000
						} else {
							n = -n
						}
					}
					form := forms[plural.Cardinal.MatchPlural(b.tag, n, 0, 0, 0, 0)]
					if alt := entry.forms[form]; alt != nil {
						parts = alt
					}
				}
				if len(parts) == 1 && parts[0].arg == "" {
					return parts[0].text
				}
				var text strings.Builder
				for _, p := range parts {
					if p.arg == "" {
						text.WriteString(p.text)
						continue
					}
					if numbered && p.arg == "count" {
						fmt.Fprint(&text, count)
						continue
					}
					if v, ok := args[p.arg]; ok {
						fmt.Fprint(&text, v)
					} else {
						return "[" + key + "." + p.arg + "]"
					}
				}
				return text.String()
			}
			if _, seen := m.missing.LoadOrStore(s.locale+"\x00"+key, true); !seen {
				slog.Warn("missing or invalid message", "locale", s.locale, "key", key)
			}
		}
	}
	return "[" + key + "]"
}
