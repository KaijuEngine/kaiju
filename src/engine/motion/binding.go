package motion

import (
	"errors"

	"kaijuengine.com/matrix"
)

// ValueBinding addresses one authored property or compiled key. Prepare all
// affected values before committing a batch. Discard bindings with the shape.
type ValueBinding struct {
	shape    *Shape
	property string
	key      *trackKey
	value    matrix.Vec4
}

// BindProperty accepts channels which can change without rebuilding geometry
// or timing. BindKey also supports channels such as path trim and follow.
func (s *Shape) BindProperty(property string) (ValueBinding, bool) {
	switch property {
	case "x", "y", "width", "height", "radius", "rotation", "opacity", "strokeWidth", "size", "tracking", "fill", "stroke":
		if s.accepts(Track{Property: property}) {
			return ValueBinding{shape: s, property: property}, true
		}
	}
	return ValueBinding{}, false
}

// BindKey addresses a zero-based clip and key in one property/unit channel.
// A from/to pair has key indices 0 and 1.
func (s *Shape) BindKey(property, unit string, clip, key int) (ValueBinding, bool) {
	for _, ch := range s.tracks {
		if ch.property == property && ch.unit == unit && clip >= 0 && clip < len(ch.clips) {
			keys := ch.clips[clip].keys
			if key >= 0 && key < len(keys) {
				return ValueBinding{shape: s, property: property, key: &keys[key]}, true
			}
		}
	}
	return ValueBinding{}, false
}

func (b *ValueBinding) Prepare(raw any) error {
	if b.shape == nil {
		return errors.New("motion: unbound property")
	}
	v, err := trackValue(b.property, raw)
	if err == nil {
		b.value = v
	}
	return err
}

func (b *ValueBinding) Commit() {
	if b.key != nil {
		b.key.value = b.value
	} else {
		b.shape.applyValue(b.property, b.value)
	}
}
