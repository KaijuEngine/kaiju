// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

type Response = materials.Response

func cloneResponses(in []Response) []Response {
	out := slices.Clone(in)
	for i := range out {
		out[i] = out[i].Clone()
	}
	return out
}

func (sd *ShaderDataCompiled) validateResponses() error {
	return materials.ValidateResponses(sd.Responses, func(id string) materials.Type {
		for _, p := range sd.Properties {
			if p.Parameter && p.ID == id {
				if p.Boolean {
					return materials.Bool
				}
				if p.Color && p.Type == "vec3" {
					return materials.Color
				}
				return materials.Type(p.Type)
			}
		}
		return ""
	})
}

// ResponseInput is owned by one object on the simulation thread. Keep the
// resolved handle for repeated Set calls. Reset restores previous overrides.
type ResponseInput struct {
	response Response
	draw     *PropertyDrawInstance
	schema   *propertySchema
	id       string
	targets  []responseTarget
}

func (h *ResponseInput) Definition() Response { return h.response.Clone() }

func (h *ResponseInput) SetBool(value bool) error {
	if h == nil || h.response.Type != "bool" {
		return fmt.Errorf("expected a boolean material input")
	}
	if value {
		return h.Set(1)
	}
	return h.Set(0)
}

func (h *ResponseInput) SetInt(value int32) error {
	if h == nil || h.response.Type != "int" {
		return fmt.Errorf("expected an integer material input")
	}
	return h.Set(matrix.Float(value))
}

type responseTarget struct {
	track            materials.ResponseTrack
	index            int
	previous, last   [4]uint32
	active, explicit bool
}

func (d *PropertyDrawInstance) Response(id string) (*ResponseInput, error) {
	if d == nil || d.IsDestroyed() {
		return nil, fmt.Errorf("missing response draw")
	}
	h := &ResponseInput{draw: d, id: id}
	if err := h.bind(d.source.current.Load()); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *ResponseInput) bind(s *propertySchema) error {
	for _, r := range s.responses {
		if r.ID != h.id {
			continue
		}
		if h.schema != nil && h.response.Type != r.Type && (h.response.Type == "bool" || h.response.Type == "int" || r.Type == "bool" || r.Type == "int") {
			return fmt.Errorf("type of gameplay input %s changed, resolve a new handle", h.id)
		}
		h.response = r
		h.schema = s
		h.targets = make([]responseTarget, len(r.Tracks))
		for i, t := range r.Tracks {
			h.targets[i] = responseTarget{track: t, index: s.byID[t.Parameter]}
		}
		return nil
	}
	return fmt.Errorf("unknown material response %q", h.id)
}

func (h *ResponseInput) Set(input matrix.Float) error {
	if h == nil || h.draw == nil || h.draw.IsDestroyed() {
		return fmt.Errorf("invalid response handle")
	}
	if !(input >= -math.MaxFloat32 && input <= math.MaxFloat32) {
		return fmt.Errorf("nonfinite material input %q", h.id)
	}
	d := h.draw
	schema := d.source.current.Load()
	if h.schema != schema {
		if err := h.Reset(); err != nil {
			return err
		}
		if err := h.bind(schema); err != nil {
			return err
		}
	}
	x, err := h.response.Normalize(input)
	if err != nil {
		return err
	}
	d.refresh(schema)
	for i := range h.targets {
		t := &h.targets[i]
		j := t.index
		words := d.words(j)
		if !t.active || !d.overridden(j) || !slices.Equal(t.last[:len(words)], words) {
			t.active = true
			t.explicit = d.overridden(j)
			copy(t.previous[:], words)
		}
		v := t.track.Sample(x)
		for k := range words {
			switch schema.fields[j].Type {
			case "int":
				t.last[k] = uint32(int32(v[k]))
			case "uint":
				t.last[k] = uint32(v[k])
			default:
				t.last[k] = math.Float32bits(float32(v[k]))
			}
		}
		d.override(j, t.last[:])
	}
	return nil
}

// Reset only restores slots still owned by this driver. A manual write after
// the final sample wins, even if the shader layout has since been reloaded.
func (h *ResponseInput) Reset() error {
	if h == nil || h.draw == nil {
		return fmt.Errorf("invalid response handle")
	}
	d := h.draw
	if d.IsDestroyed() {
		return nil
	}
	for i := range h.targets {
		t := &h.targets[i]
		if !t.active {
			continue
		}
		t.active = false
		j, ok := d.lookup(t.track.Parameter)
		if !ok || !d.overridden(j) {
			continue
		}
		p, old := d.schema.fields[j], h.schema.fields[t.index]
		if p.Type != old.Type || p.Boolean != old.Boolean || p.Color != old.Color {
			continue
		}
		words := d.words(j)
		if !slices.Equal(words, t.last[:len(words)]) {
			continue
		}
		if t.explicit {
			d.override(j, t.previous[:])
		} else if err := d.ResetProperty(p.ID); err != nil {
			return err
		}
	}
	return nil
}
