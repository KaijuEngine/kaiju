package sprite

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Overrides belong to one renderer, never to the cached material. An optional
// $parts table addresses stable Sprite Studio layer or tile IDs.
type Overrides struct {
	base  inputs
	parts map[string]*inputs
}

type inputs struct {
	parameters, responses map[string]any
}

func ParseOverrides(material, parameters, responses string, known func(string) bool) (Overrides, error) {
	var o Overrides
	for i, raw := range []string{parameters, responses} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var values map[string]any
		if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
			return o, fmt.Errorf("%s must be a JSON object", []string{"MaterialParameters", "MaterialResponses"}[i])
		}
		if len(values) > 0 && material == "" {
			return o, errors.New("material overrides require a Material")
		}
		set := func(dest *inputs, fields map[string]any) {
			if i == 0 {
				dest.parameters = fields
			} else {
				dest.responses = fields
			}
		}
		if table, ok := values["$parts"]; ok {
			delete(values, "$parts")
			parts, ok := table.(map[string]any)
			if !ok {
				return o, errors.New("$parts must be an object keyed by layer or tile ID")
			}
			if o.parts == nil {
				o.parts = make(map[string]*inputs)
			}
			for _, id := range slices.Sorted(maps.Keys(parts)) {
				if id == "" || known == nil || !known(id) {
					return o, fmt.Errorf("unknown material part %q", id)
				}
				fields, ok := parts[id].(map[string]any)
				if !ok {
					return o, fmt.Errorf("material part %q must be an object", id)
				}
				if o.parts[id] == nil {
					o.parts[id] = new(inputs)
				}
				set(o.parts[id], fields)
			}
		}
		set(&o.base, values)
	}
	return o, nil
}

func (o Overrides) HasParts() bool { return len(o.parts) > 0 }

// Key returns the common empty key for all parts without local overrides,
// allowing contiguous tiles to share a batch even when their IDs differ.
func (o Overrides) Key(id string) string {
	if o.parts[id] != nil {
		return id
	}
	return ""
}

// Apply resolves parameters first. Responses can drive any exposed parameter.
// Within each group the more specific layer or tile value wins.
func (o Overrides) Apply(instance rendering.DrawInstance, id string) error {
	part := o.parts[id]
	if part == nil && len(o.base.parameters) == 0 && len(o.base.responses) == 0 {
		return nil
	}
	draw, ok := instance.(*rendering.PropertyDrawInstance)
	if !ok {
		return errors.New("overrides require a Material Studio material")
	}
	for _, in := range []*inputs{&o.base, part} {
		if in == nil {
			continue
		}
		for _, key := range slices.Sorted(maps.Keys(in.parameters)) {
			if key == "spriteLayer" {
				return errors.New("spriteLayer follows the sorting layer")
			}
			if err := draw.SetProperty(key, in.parameters[key]); err != nil {
				return err
			}
		}
	}
	for _, in := range []*inputs{&o.base, part} {
		if in == nil {
			continue
		}
		for _, key := range slices.Sorted(maps.Keys(in.responses)) {
			input, err := draw.Response(key)
			if err != nil {
				return err
			}
			switch value := in.responses[key].(type) {
			case float64:
				err = input.Set(matrix.Float(value))
			case bool:
				err = input.SetBool(value)
			default:
				err = fmt.Errorf("material response %q requires a number or boolean", key)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateMaterial uses a disposable instance so hidden layers and cold tiles are
// checked against exactly the same reflected shader layout as visible ones.
func (o Overrides) ValidateMaterial(m *rendering.MaterialData) error {
	if len(m.Textures) == 0 {
		return errors.New("sprite material requires a texture slot")
	}
	var instance rendering.DrawInstance
	if m.Program != nil {
		if err := m.ValidateProgram(); err != nil {
			return err
		}
		draw, err := rendering.NewPropertyDrawInstance(m.Program.Surface.Shader.Compile())
		if err != nil {
			return err
		}
		defer draw.Destroy()
		instance = draw
	}
	if err := o.Apply(instance, ""); err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(o.parts)) {
		if err := o.Apply(instance, id); err != nil {
			return fmt.Errorf("material part %q: %w", id, err)
		}
	}
	return nil
}
