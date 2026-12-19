package component_schema

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Cue exposes a stable event ID and ordered arguments. Method names and Go
// types stay in the code generator and never enter animation assets.
type Cue struct {
	Name string  `json:"name"`
	Args []Field `json:"args,omitempty"`
}

func (k Kind) AnimationAxes() string {
	switch k {
	case Vec2:
		return "xy"
	case Vec3:
		return "xyz"
	case Vec4:
		return "xyzw"
	case Color:
		return "rgba"
	}
	return ""
}

func (f Field) animationKind() bool {
	return f.Kind.IsNumber() || f.Kind == Bool || f.Kind.AnimationAxes() != ""
}

func (f Field) Stepped() bool {
	return f.Kind == Bool || f.Kind == Int || f.Kind == Uint || len(f.Enum) != 0
}

// AnimationAxis returns the index for an authored axis. Scalar channels use
// an empty axis. Selecting a vector group expands to individual channels.
func (f Field) AnimationAxis(axis string) (int, error) {
	if !f.Animate || !f.animationKind() {
		return 0, fmt.Errorf("field %q is not animatable", f.Name)
	}
	axes := f.Kind.AnimationAxes()
	if axes == "" && axis == "" {
		return 0, nil
	}
	if len(axis) == 1 {
		if i := strings.IndexByte(axes, axis[0]); i >= 0 {
			return i, nil
		}
	}
	return 0, fmt.Errorf("invalid axis %q for %s field %q", axis, f.Kind, f.Name)
}

func (c Component) AnimationField(property, axis string) (Field, error) {
	f, ok := c.Field(property)
	if !ok {
		return Field{}, fmt.Errorf("component %q has no field %q", c.ID, property)
	}
	_, err := f.AnimationAxis(axis)
	return f, err
}

// AnimationValidator compiles bounds and enum literals once when binding a
// player. Scalar curves store float64, so integer keys must be exact.
func (f Field) AnimationValidator() func(float64) bool {
	lo, hi := -math.MaxFloat64, math.MaxFloat64
	switch f.Kind {
	case Int, Uint:
		const safe = 1<<53 - 1
		lo, hi = -safe, safe
		if f.Kind == Uint {
			lo = 0
			if f.Bits > 0 && f.Bits < 53 {
				hi = math.Ldexp(1, f.Bits) - 1
			}
		} else if f.Bits > 0 && f.Bits <= 53 {
			lo = -math.Ldexp(1, f.Bits-1)
			hi = -lo - 1
		}
	case Bool:
		lo, hi = 0, 1
	default:
		if f.Bits == 32 {
			lo, hi = -math.MaxFloat32, math.MaxFloat32
		}
	}
	if f.Min != nil {
		v, _ := strconv.ParseFloat(string(f.Min), 64)
		lo = max(lo, v)
	}
	if f.Max != nil {
		v, _ := strconv.ParseFloat(string(f.Max), 64)
		hi = min(hi, v)
	}
	allowed := make([]float64, 0, len(f.Enum))
	for _, raw := range f.Enum {
		v, err := strconv.ParseFloat(string(raw), 64)
		if f.Kind == Bool {
			v, err = 0, nil
			if string(raw) == "true" {
				v = 1
			}
		}
		if err == nil {
			allowed = append(allowed, v)
		}
	}
	integral := f.Kind == Int || f.Kind == Uint || f.Kind == Bool
	return func(v float64) bool {
		return v >= lo && v <= hi && (!integral || math.Trunc(v) == v) &&
			(len(f.Enum) == 0 || slices.Contains(allowed, v))
	}
}

func (f Field) ValidateAnimationValue(value float64) error {
	if !f.Animate || !f.animationKind() || !f.AnimationValidator()(value) {
		return fmt.Errorf("invalid animation value %g for %s field %q", value, f.Kind, f.Name)
	}
	return nil
}

func (c Component) validateCues() error {
	seen := make(map[string]bool)
	for _, cue := range c.Cues {
		if strings.TrimSpace(cue.Name) == "" || seen[cue.Name] {
			return fmt.Errorf("component %q has invalid or duplicate cue %q", c.ID, cue.Name)
		}
		seen[cue.Name] = true
		names := make(map[string]bool)
		for _, arg := range cue.Args {
			if names[arg.Name] || (!arg.animationKind() && arg.Kind != String) {
				return fmt.Errorf("cue %q has invalid or duplicate argument %q", cue.Name, arg.Name)
			}
			if err := arg.Validate(); err != nil {
				return fmt.Errorf("cue %q argument %q: %w", cue.Name, arg.Name, err)
			}
			names[arg.Name] = true
		}
	}
	return nil
}

func (c Component) ValidateCue(event string, args []json.RawMessage) error {
	for _, cue := range c.Cues {
		if cue.Name == event {
			return cue.ValidateArgs(args)
		}
	}
	return fmt.Errorf("component %q has no cue %q", c.ID, event)
}

func (cue Cue) ValidateArgs(args []json.RawMessage) error {
	if len(args) != len(cue.Args) {
		return fmt.Errorf("cue %q expects %d arguments, got %d", cue.Name, len(cue.Args), len(args))
	}
	for i, f := range cue.Args {
		if !f.acceptsCueArgument(args[i]) {
			return fmt.Errorf("cue %q requires %s argument %q", cue.Name, f.Kind, f.Name)
		}
	}
	return nil
}

func (f Field) acceptsCueArgument(raw json.RawMessage) bool {
	if !f.Kind.accepts(raw) {
		return false
	}
	// Preserve 64-bit integers in event payloads. Unlike curve values,
	// cue arguments never need to pass through a float64.
	var value any
	switch f.Kind {
	case Int:
		v, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, f.Bits)
		if err != nil {
			return false
		}
		value = v
	case Uint:
		v, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, f.Bits)
		if err != nil {
			return false
		}
		value = v
	case Float:
		v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), f.Bits)
		if err != nil {
			return false
		}
		if f.Bits == 32 {
			value = float32(v)
		} else {
			value = v
		}
	case Vec2, Vec3, Vec4, Color:
		return f.Bits != 32 || decode(raw, new([]float32))
	default:
		if !decode(raw, &value) {
			return false
		}
	}
	if len(f.Enum) == 0 {
		return true
	}
	canonical, _ := json.Marshal(value)
	for _, choice := range f.Enum {
		if string(choice) == string(canonical) {
			return true
		}
	}
	return false
}
