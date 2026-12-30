// Package component_schema describes the editable data of a component.
// A schema contains only portable JSON values. Go layout, lifecycle methods,
// and the live state of a component belong to its language adapter.
package component_schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type Kind string

const (
	Int     Kind = "int"
	Uint    Kind = "uint"
	Float   Kind = "float"
	Bool    Kind = "bool"
	String  Kind = "string"
	Vec2    Kind = "vec2"
	Vec3    Kind = "vec3"
	Vec4    Kind = "vec4"
	Color   Kind = "color"
	Entity  Kind = "entity"
	Content Kind = "content"
	Struct  Kind = "struct"
	List    Kind = "list"
	Array   Kind = "array"
	// Opaque fields stay in the binding but have no portable editor control.
	Opaque Kind = "opaque"
)

func (k Kind) IsNumber() bool {
	return k == Int || k == Uint || k == Float
}

type Component struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Version    int         `json:"version"`
	Language   string      `json:"language"`
	Fields     []Field     `json:"fields"`
	Cues       []Cue       `json:"cues,omitempty"`
	Migrations []Migration `json:"migrations,omitempty"`
}

// Field names are the keys in saved stage bindings. An absent default means
// the language's zero value. Raw JSON preserves explicit false, zero, empty
// strings and integer values that cannot round-trip through float64.
type Field struct {
	Fields  []Field `json:"fields,omitempty"`
	Element *Field  `json:"element,omitempty"`
	Length  int     `json:"length,omitempty"`

	Name          string                     `json:"name"`
	Formerly      []string                   `json:"formerly,omitempty"`
	Kind          Kind                       `json:"type"`
	Animate       bool                       `json:"animate,omitempty"`
	Bits          int                        `json:"bits,omitempty"` // numeric animation storage, per axis for vectors
	ContentType   string                     `json:"contentType,omitempty"`
	Default       json.RawMessage            `json:"default,omitempty"`
	Min           json.RawMessage            `json:"min,omitempty"`
	Max           json.RawMessage            `json:"max,omitempty"`
	Hidden        bool                       `json:"hidden,omitempty"`
	Tip           string                     `json:"tip,omitempty"`
	Options       []string                   `json:"options,omitempty"`
	OptionsSource string                     `json:"optionsSource,omitempty"`
	Enum          map[string]json.RawMessage `json:"enum,omitempty"`
}

func (c Component) Field(name string) (Field, bool) {
	for _, field := range c.Fields {
		if field.Name == name {
			return field, true
		}
	}
	return Field{}, false
}

func (c Component) Validate() error {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Name) == "" ||
		strings.TrimSpace(c.Language) == "" || c.Version < 1 {
		return errors.New("component requires an ID, name, language and positive version")
	}
	seen := make(map[string]bool, len(c.Fields))
	for _, field := range c.Fields {
		if seen[field.Name] {
			return fmt.Errorf("component %q has duplicate field %q", c.ID, field.Name)
		}
		seen[field.Name] = true
		if err := field.Validate(); err != nil {
			return fmt.Errorf("component %q field %q: %w", c.ID, field.Name, err)
		}
	}
	if err := c.validateCues(); err != nil {
		return err
	}
	return c.validateMigrations()
}

// Validate checks metadata, without clamping or rewriting any authored value.
func (f Field) Validate() error {
	if strings.TrimSpace(f.Name) == "" {
		return errors.New("missing field name")
	}
	if f.Animate && !f.animationKind() {
		return fmt.Errorf("cannot animate %s", f.Kind)
	}
	if (f.Kind == Content) != (strings.TrimSpace(f.ContentType) != "") {
		return errors.New("contentType is required only for content references")
	}
	if len(f.Options) > 0 && f.OptionsSource != "" {
		return errors.New("cannot combine static and dynamic options")
	}
	if f.Min != nil || f.Max != nil {
		switch f.Kind {
		case Int:
			if !validRange[int64](f.Min, f.Max) {
				return errors.New("invalid integer bounds")
			}
		case Uint:
			if !validRange[uint64](f.Min, f.Max) {
				return errors.New("invalid unsigned bounds")
			}
		case Float:
			if !validRange[float64](f.Min, f.Max) {
				return errors.New("invalid float bounds")
			}
		default:
			return errors.New("only numeric fields support bounds")
		}
	}
	if f.Kind != Struct && len(f.Fields) > 0 || f.Kind != Array && f.Length != 0 ||
		(f.Kind == List || f.Kind == Array) != (f.Element != nil) {
		return fmt.Errorf("incompatible child metadata for %s", f.Kind)
	}
	switch f.Kind {
	case Struct:
		if err := (Component{ID: f.Name, Name: f.Name, Language: "nested", Version: 1, Fields: f.Fields}).Validate(); err != nil {
			return err
		}
	case List, Array:
		if f.Length < 0 {
			return fmt.Errorf("negative array length")
		}
		child := *f.Element
		if child.Name == "" {
			child.Name = "item"
		}
		if err := child.Validate(); err != nil {
			return fmt.Errorf("element: %w", err)
		}
	case Int, Uint, Float, String, Bool, Entity, Content, Vec2, Vec3, Vec4, Color, Opaque:
	default:
		return fmt.Errorf("unknown field type %q", f.Kind)
	}
	if f.Default != nil && !f.Composite() && !f.Kind.accepts(f.Default) {
		return fmt.Errorf("invalid %s default %s", f.Kind, f.Default)
	}
	for name, value := range f.Enum {
		if strings.TrimSpace(name) == "" || !f.Kind.accepts(value) {
			return fmt.Errorf("invalid %s enum entry %q", f.Kind, name)
		}
	}
	return nil
}

func validRange[T int64 | uint64 | float64](min, max json.RawMessage) bool {
	var lo, hi T
	return (min == nil || decode(min, &lo)) && (max == nil || decode(max, &hi)) &&
		(min == nil || max == nil || lo <= hi)
}

func decode(raw json.RawMessage, dst any) bool {
	return !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) && json.Unmarshal(raw, dst) == nil
}

func (k Kind) accepts(raw json.RawMessage) bool {
	switch k {
	case Int:
		return decode(raw, new(int64))
	case Uint:
		return decode(raw, new(uint64))
	case Float:
		return decode(raw, new(float64))
	case String, Entity, Content:
		return decode(raw, new(string))
	case Bool:
		return decode(raw, new(bool))
	case Vec2, Vec3, Vec4, Color:
		n := 4
		if k == Vec2 {
			n = 2
		} else if k == Vec3 {
			n = 3
		}
		var values []*float64
		if !decode(raw, &values) || len(values) != n {
			return false
		}
		for _, v := range values {
			if v == nil {
				return false
			}
		}
		return true
	}
	return false
}
