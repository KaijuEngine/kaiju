// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// Response maps a normalized gameplay input to one or more material parameters.
// Key.Mode describes the segment leading into the key. The first value is held
// before the first key and the last value is held after the last key.
type Response struct {
	ID          string           `json:"id"`
	Type        string           `json:"type,omitempty"`
	Description string           `json:"description,omitempty"`
	Default     matrix.Float     `json:"default"`
	Range       *[2]matrix.Float `json:"range,omitempty"`
	Tracks      []ResponseTrack  `json:"tracks"`
}
type ResponseTrack struct {
	Parameter string        `json:"parameter"`
	Keys      []ResponseKey `json:"keys"`
}
type ResponseKey struct {
	Position matrix.Float   `json:"position"`
	Mode     string         `json:"mode"`
	Value    []matrix.Float `json:"value"`
}

func (r Response) Clone() Response {
	if r.Range != nil {
		r.Range = new(*r.Range)
	}
	r.Tracks = slices.Clone(r.Tracks)
	for i, t := range r.Tracks {
		r.Tracks[i].Keys = slices.Clone(t.Keys)
		for j, k := range t.Keys {
			r.Tracks[i].Keys[j].Value = slices.Clone(k.Value)
		}
	}
	return r
}

func (r Response) Bounds() (matrix.Float, matrix.Float) {
	if r.Range == nil {
		return 0, 1
	}
	return r.Range[0], r.Range[1]
}

func (r Response) Normalize(x matrix.Float) (matrix.Float, error) {
	if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) || (r.Type == "bool" && x != 0 && x != 1) || (r.Type == "int" && (x < math.MinInt32 || x >= 1<<31 || x != matrix.Float(int32(x)))) {
		return 0, fmt.Errorf("invalid %s input for %s", r.Type, r.ID)
	}
	lo, hi := r.Bounds()
	return matrix.Float(min(1, max(0, (float64(x)-float64(lo))/(float64(hi)-float64(lo))))), nil
}

// ValidateResponses rejects multiple drivers for a property. This keeps
// simultaneous inputs order independent during simulation and preview.
func ValidateResponses(rs []Response, target func(string) Type) error {
	ids, targets := map[string]bool{}, map[string]bool{}
	for _, r := range rs {
		if !idPattern.MatchString(r.ID) || ids[r.ID] || len(r.Tracks) == 0 {
			return fmt.Errorf("invalid or duplicate response %q", r.ID)
		}
		ids[r.ID] = true
		lo, hi := r.Bounds()
		if _, err := r.Normalize(r.Default); err != nil || !(r.Default >= lo && r.Default <= hi) {
			return fmt.Errorf("invalid default for response %s", r.ID)
		}
		if !(lo >= -math.MaxFloat32 && hi <= math.MaxFloat32 && hi > lo) ||
			!(r.Type == "" || r.Type == "float" || r.Type == "int" || r.Type == "bool") ||
			(r.Type == "bool" && (lo != 0 || hi != 1)) ||
			(r.Type == "int" && (lo < math.MinInt32 || hi >= 1<<31 || lo != matrix.Float(int32(lo)) || hi != matrix.Float(int32(hi)))) {
			return fmt.Errorf("invalid response type or input range for %q", r.ID)
		}
		for _, t := range r.Tracks {
			typ := target(t.Parameter)
			width := 0
			switch typ {
			case Float, Int, Bool:
				width = 1
			case Vec2:
				width = 2
			case Vec3, Color:
				width = 3
			case Vec4:
				width = 4
			}
			if width == 0 || targets[t.Parameter] || len(t.Keys) < 2 {
				return fmt.Errorf("%s: expected a unique numeric, color or boolean parameter and at least two keys for %q", r.ID, t.Parameter)
			}
			targets[t.Parameter] = true
			last := matrix.Float(-1)
			for i, k := range t.Keys {
				if !(k.Position >= 0 && k.Position <= 1 && k.Position > last) || len(k.Value) != width ||
					(k.Mode != "step" && k.Mode != "smooth" && k.Mode != "linear" && !(i == 0 && k.Mode == "")) ||
					(i > 0 && (typ == Int || typ == Bool) && k.Mode != "step") {
					return fmt.Errorf("%s: %s key %d needs an increasing position in [0,1], a valid mode (step for discrete types) and %d values", r.ID, t.Parameter, i+1, width)
				}
				last = k.Position
				for _, v := range k.Value {
					if !(v >= -math.MaxFloat32 && v <= math.MaxFloat32) || (typ == Bool && v != 0 && v != 1) || (typ == Int && (v < math.MinInt32 || v >= 1<<31 || matrix.Float(int32(v)) != v)) {
						return fmt.Errorf("%s: invalid %s key %d value", r.ID, t.Parameter, i+1)
					}
				}
			}
		}
	}
	return nil
}

// Sample evaluates a validated track without allocating or mutating the source.
func (t ResponseTrack) Sample(input matrix.Float) (out matrix.Vec4) {
	if len(t.Keys) == 0 {
		return
	}
	i, _ := slices.BinarySearchFunc(t.Keys, input, func(k ResponseKey, x matrix.Float) int {
		if k.Position < x {
			return -1
		}
		if k.Position > x {
			return 1
		}
		return 0
	})
	if i == len(t.Keys) || i == 0 || input == t.Keys[i].Position {
		copy(out[:], t.Keys[min(i, len(t.Keys)-1)].Value)
		return
	}
	a, b := t.Keys[i-1], t.Keys[i]
	u := (input - a.Position) / (b.Position - a.Position)
	switch b.Mode {
	case "step":
		u = 0
	case "smooth":
		u = u * u * (3 - 2*u)
	}
	for j := range min(len(a.Value), len(b.Value), 4) {
		out[j] = matrix.Float(float64(a.Value[j])*(1-float64(u)) + float64(b.Value[j])*float64(u))
	}
	return
}
