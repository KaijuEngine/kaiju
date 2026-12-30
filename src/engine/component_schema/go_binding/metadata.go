package go_binding

import (
	"encoding/json"
	"fmt"
	"reflect"

	"kaijuengine.com/engine/component_schema"
)

// Metadata holds declarations that are unavailable through Go reflection.
// Only the generated registry writes these, during package initialization.
type Metadata struct {
	Name string `json:"name,omitempty"`
	// Lua declarations supply the inspector metadata. Verify that each
	// editable key has matching storage in the generated Go wrapper.
	LuaFields  []component_schema.Field     `json:"luaFields"`
	Cues       []component_schema.Cue       `json:"cues,omitempty"`
	Version    int                          `json:"version,omitempty"`
	Migrations []component_schema.Migration `json:"migrations,omitempty"`
}

// ApplyMetadata returns caller-owned metadata even for maps and raw values.
func ApplyMetadata(c *component_schema.Component, raw string) error {
	if raw == "" {
		return nil
	}
	var m Metadata
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return err
	}
	if m.LuaFields != nil {
		if len(m.LuaFields) != len(c.Fields) {
			return fmt.Errorf("%s: Lua field count mismatch", c.ID)
		}
		for i, f := range m.LuaFields {
			s := c.Fields[i]
			if f.Name != s.Name || !sameStorage(f, s) {
				return fmt.Errorf("%s: incompatible storage for Lua field %q", c.ID, f.Name)
			}
		}
		c.Name, c.Language, c.Fields = m.Name, "lua", m.LuaFields
	}
	c.Version, c.Migrations, c.Cues = m.Version, m.Migrations, m.Cues
	return nil
}

var registeredMetadata = map[string]string{}

func RegisterMetadata(id, raw string) {
	registeredMetadata[id] = raw
}

func RegisteredSchema(id string, t reflect.Type) (component_schema.Component, error) {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	c, err := Describe(id, t.Name(), reflect.VisibleFields(t), nil)
	if err == nil {
		err = ApplyMetadata(&c, registeredMetadata[id])
	}
	if err == nil {
		err = c.Validate()
	}
	return c, err
}

func sameStorage(a, b component_schema.Field) bool {
	if a.Kind != b.Kind || a.ContentType != b.ContentType || a.Length != b.Length || len(a.Fields) != len(b.Fields) || (a.Element == nil) != (b.Element == nil) {
		return false
	}
	if a.Element != nil && !sameStorage(*a.Element, *b.Element) {
		return false
	}
	for i, f := range a.Fields {
		if f.Name != b.Fields[i].Name || !sameStorage(f, b.Fields[i]) {
			return false
		}
	}
	return true
}
