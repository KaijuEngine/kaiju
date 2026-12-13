package component_schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Migration upgrades an authored binding from From to From+1. Each step
// renames keys simultaneously, converts scalar values and fills missing keys.
// Empty steps explicitly acknowledge compatible layout changes.
type Migration struct {
	From     int                        `json:"from"`
	Rename   map[string]string          `json:"rename,omitempty"`
	Convert  map[string]Kind            `json:"convert,omitempty"`
	Defaults map[string]json.RawMessage `json:"defaults,omitempty"`
}

// SavedField identifies a historical key without changing the saved map.
// Reference scans edit the original key until the whole binding can migrate.
func (c Component) SavedField(version int, key string) (Field, bool) {
	if version == 0 {
		version = 1
	}
	if version < 1 || version > c.Version || len(c.Migrations) != c.Version-1 {
		return Field{}, false
	}
	for _, step := range c.Migrations[version-1:] {
		if next, ok := step.Rename[key]; ok {
			key = next
		}
	}
	for _, f := range c.Fields {
		if f.Name == key || slices.Contains(f.Formerly, key) {
			return f, true
		}
	}
	return Field{}, false
}

func (c Component) validateMigrations() error {
	if len(c.Migrations)+1 != c.Version {
		return fmt.Errorf("component %q requires one migration per version from 1 to %d", c.ID, c.Version)
	}
	aliases := map[string]string{}
	for _, f := range c.Fields {
		for _, old := range f.Formerly {
			if _, used := c.Field(old); used || strings.TrimSpace(old) == "" || aliases[old] != "" {
				return fmt.Errorf("component %q has invalid or ambiguous former field %q", c.ID, old)
			}
			aliases[old] = f.Name
		}
	}
	for i, step := range c.Migrations {
		if step.From != i+1 {
			return fmt.Errorf("component %q expected migration from %d, got %d", c.ID, i+1, step.From)
		}
		// Catch misspelled destinations even when no existing stage uses
		// the field. Intermediate keys may be renamed by subsequent steps.
		resolve := func(key string) (Field, bool, bool) {
			reconverted := false
			for _, next := range c.Migrations[i+1:] {
				if name, ok := next.Rename[key]; ok {
					key = name
				}
				if _, ok := next.Convert[key]; ok {
					reconverted = true
				}
			}
			if current, ok := aliases[key]; ok {
				key = current
			}
			field, ok := c.Field(key)
			return field, reconverted, ok
		}
		targets := map[string]bool{}
		for old, key := range step.Rename {
			if _, _, ok := resolve(key); !ok || targets[key] || strings.TrimSpace(old) == "" || strings.TrimSpace(key) == "" {
				return fmt.Errorf("component %q migration %d: invalid or duplicate rename %q to %q", c.ID, step.From, old, key)
			}
			targets[key] = true
		}
		for key, kind := range step.Convert {
			field, reconverted, ok := resolve(key)
			if !ok || !(kind.IsNumber() || kind == String || kind == Bool) || (!reconverted && field.Kind != kind) {
				return fmt.Errorf("component %q migration %d: invalid conversion of %q to %q", c.ID, step.From, key, kind)
			}
		}
		for key, raw := range step.Defaults {
			field, reconverted, ok := resolve(key)
			if !ok || !json.Valid(raw) || (!reconverted && !field.Kind.accepts(raw)) {
				return fmt.Errorf("component %q migration %d: invalid default for %q", c.ID, step.From, key)
			}
		}
	}
	return nil
}

// Migrate returns the fields to apply to a current component. The input is
// never modified, including on failure. Callers must treat the result as
// read-only because unchanged bindings may reuse their original map.
func (c Component) Migrate(version int, fields map[string]any) (map[string]any, error) {
	if version == 0 { // stages predating schema versions
		version = 1
	}
	if version < 1 || version > c.Version {
		return nil, fmt.Errorf("component %q cannot load version %d with schema version %d", c.ID, version, c.Version)
	}
	if err := c.validateMigrations(); err != nil {
		return nil, err
	}
	var err error
	for _, step := range c.Migrations[version-1:] {
		fields, err = step.apply(fields)
		if err != nil {
			return nil, fmt.Errorf("component %q migration %d: %w", c.ID, step.From, err)
		}
	}
	cloned := false
	for _, f := range c.Fields {
		for _, old := range f.Formerly {
			if v, ok := fields[old]; ok {
				if _, exists := fields[f.Name]; exists {
					return nil, fmt.Errorf("component %q contains conflicting fields %q and %q", c.ID, old, f.Name)
				}
				if !cloned {
					fields = maps.Clone(fields)
					cloned = true
				}
				fields[f.Name] = v
				delete(fields, old)
			}
		}
	}
	return fields, nil
}

func (m Migration) apply(fields map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(fields)+len(m.Defaults))
	for key, value := range fields {
		if name, ok := m.Rename[key]; ok {
			key = name
		}
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("rename would overwrite field %q", key)
		}
		out[key] = value
	}
	for key, kind := range m.Convert {
		if v, ok := out[key]; ok {
			converted, err := convertScalar(v, kind)
			if err != nil {
				return nil, fmt.Errorf("convert field %q to %s: %w", key, kind, err)
			}
			out[key] = converted
		}
	}
	for key, raw := range m.Defaults {
		if _, exists := out[key]; !exists {
			var v any
			d := json.NewDecoder(bytes.NewReader(raw))
			d.UseNumber()
			if err := d.Decode(&v); err != nil {
				return nil, fmt.Errorf("default for field %q: %w", key, err)
			}
			out[key] = v
		}
	}
	return out, nil
}

// Use decimal text so integer conversions never pass through float64 and
// fractional or overflowing integers fail instead of truncating silently.
func convertScalar(value any, kind Kind) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	text := string(raw)
	switch raw[0] {
	case '"':
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil, err
		}
	case '[', '{', 'n':
		return nil, fmt.Errorf("expected non-null scalar")
	}
	switch kind {
	case String:
		return text, nil
	case Int:
		return strconv.ParseInt(text, 10, 64)
	case Uint:
		return strconv.ParseUint(text, 10, 64)
	case Float:
		var n float64
		if decode([]byte(text), &n) {
			return n, nil
		}
	case Bool:
		return strconv.ParseBool(text)
	}
	return nil, fmt.Errorf("invalid %s value %q", kind, text)
}
