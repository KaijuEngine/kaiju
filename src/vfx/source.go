package vfx

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Source-only fields never reach the player. Keep layer overrides as JSON
// until their base is known, even when recipes follow layers in the file.
type source struct {
	Effect
	Schema  string            `json:"$schema"`
	Recipes map[string]recipe `json:"recipes"`
	Layers  []jsontext.Value  `json:"layers"`
}

type recipe struct {
	Layer
	Name *string `json:"name"` // reserved for the instance
}

// Go's JSON v2 decoder enforces exact field names, unique keys and array
// lengths. Reject null rather than silently turning typos into zero values.
var sourceOptions = json.JoinOptions(json.RejectUnknownMembers(true),
	json.WithUnmarshalers(json.JoinUnmarshalers(
		json.UnmarshalFromFunc(func(d *jsontext.Decoder, _ any) error {
			if d.PeekKind() == 'n' {
				return errors.New("null is not a VFX value")
			}
			return errors.ErrUnsupported
		}),
		json.UnmarshalFunc(func(data []byte, f *Flipbook) error {
			// A sheet layout is atomic. Never inherit one dimension.
			var layout Flipbook
			if err := json.Unmarshal(data, &layout, json.RejectUnknownMembers(true)); err != nil {
				return err
			}
			if layout.Columns < 1 || layout.Rows < 1 {
				return errors.New("flipbook needs positive columns and rows")
			}
			*f = layout
			return nil
		}),
	)))

// Parse validates a .vfx source and bakes it into an immutable playback plan.
func Parse(data []byte) (*Plan, error) {
	_, p, err := compileSource(data)
	return p, err
}

// Decode returns an editable, validated effect. Recipes are expanded into
// independent layers. Marker references remain editable. Encode writes the
// expanded form, omitting source-only metadata and unused recipes.
func Decode(data []byte) (Effect, error) {
	e, _, err := DecodePlan(data)
	return e, err
}

// DecodePlan returns both the editable effect and its immutable playback
// plan in one pass. Editing the returned effect does not change the plan.
func DecodePlan(data []byte) (Effect, *Plan, error) {
	src, plan, err := compileSource(data)
	if err != nil {
		return Effect{}, nil, err
	}
	return src.Effect, plan, nil
}

func compileSource(data []byte) (*source, *Plan, error) {
	var s source
	if err := json.Unmarshal(data, &s, sourceOptions); err != nil {
		return nil, nil, fmt.Errorf("vfx: %w", err)
	}
	if len(s.Recipes) > maxLayers || len(s.Layers) > maxLayers {
		return nil, nil, fmt.Errorf("vfx: at most %d recipes and %d layers", maxLayers, maxLayers)
	}
	if len(s.Recipes) != 0 {
		if err := validateMarkers(s.Markers); err != nil {
			return nil, nil, fmt.Errorf("vfx: %w", err)
		}
	}
	// Even unused templates must be valid before they can be shared. Validate
	// before cloning, so a bad recipe cannot multiply an oversized curve.
	for _, id := range slices.Sorted(maps.Keys(s.Recipes)) {
		r := s.Recipes[id]
		if strings.TrimSpace(id) == "" || strings.HasPrefix(id, "builtin/") {
			return nil, nil, fmt.Errorf("vfx: invalid or reserved recipe name %q", id)
		}
		if r.Name != nil {
			return nil, nil, fmt.Errorf("vfx: recipes[%q]: name belongs on the layer", id)
		}
		var check layerPlan
		if err := check.compile(r.Layer, s.Seed, s.Markers); err != nil {
			return nil, nil, fmt.Errorf("vfx: recipes[%q]: %w", id, err)
		}
	}
	s.Effect.Layers = make([]Layer, len(s.Layers))
	for i, raw := range s.Layers {
		l, err := s.layer(raw)
		if err != nil {
			return nil, nil, fmt.Errorf("vfx: layers[%d]: %w", i, err)
		}
		s.Effect.Layers[i] = l
	}
	p, err := Compile(s.Effect)
	if err != nil {
		return nil, nil, err
	}
	return &s, p, nil
}

func (s *source) layer(raw jsontext.Value) (Layer, error) {
	var ref struct {
		Recipe *string `json:"recipe"`
	}
	if err := json.Unmarshal(raw, &ref); err != nil {
		return Layer{}, err
	}
	var instance struct {
		Layer
		Recipe string `json:"recipe"`
	}
	if ref.Recipe != nil {
		id := *ref.Recipe
		if base, ok := s.Recipes[id]; ok {
			instance.Layer = base.Layer.Clone("")
		} else if builtin, ok := builtinRecipe(id); ok {
			instance.Layer = builtin
		} else {
			return Layer{}, fmt.Errorf("unknown recipe %q", id)
		}
	}
	// Decode onto a private copy. Objects merge by field, arrays replace,
	// and explicit false and zero override the defaults.
	err := json.Unmarshal(raw, &instance, sourceOptions)
	return instance.Layer, err
}
