package motiondoc

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"unicode/utf8"

	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
)

// Read fields from a private copy. Anything left over is a typo or a field
// unsupported by this particular shape. Preserve the first diagnostic.
type object struct {
	fields map[string]any
	err    error
}

func read(raw any) *object {
	m, ok := raw.(map[string]any)
	if !ok || len(m) > 32 {
		return &object{err: fmt.Errorf("expected an object with at most 32 fields")}
	}
	return &object{fields: maps.Clone(m)}
}

func (o *object) fail(msg string, args ...any) {
	if o.err == nil {
		o.err = fmt.Errorf(msg, args...)
	}
}

func (o *object) finish() error {
	for k := range o.fields {
		o.fail("unknown field %q", k)
	}
	return o.err
}

func (o *object) has(k string) bool {
	_, ok := o.fields[k]
	return ok
}

func (o *object) take(k string) any {
	v, ok := o.fields[k]
	delete(o.fields, k)
	if !ok {
		o.fail("missing %s", k)
	}
	return v
}

func (o *object) list(k string, maxLen int) []any {
	raw := o.take(k)
	// Empty Lua tables decode as objects.
	if m, ok := raw.(map[string]any); ok && len(m) == 0 {
		return nil
	}
	a, ok := raw.([]any)
	if !ok || len(a) > maxLen {
		o.fail("%s requires an array of up to %d items", k, maxLen)
		return nil
	}
	return a
}

func (o *object) str(k string, allowed ...string) string {
	s, ok := o.take(k).(string)
	if !ok || s == "" || len(s) > 16384 || !utf8.ValidString(s) {
		o.fail("%s requires a nonempty UTF-8 string", k)
		return ""
	}
	if len(allowed) > 0 && !slices.Contains(allowed, s) {
		o.fail("unsupported %s %q", k, s)
	}
	return s
}

func (o *object) flag(k string) bool {
	if !o.has(k) {
		return false
	}
	b, ok := o.take(k).(bool)
	if !ok {
		o.fail("%s requires a boolean", k)
	}
	return b
}

// Check the original values before conversion to the engine's precision.
func (o *object) number(k string, raw any, lo, hi float64, integer bool) matrix.Float {
	return matrix.Float(o.numeric(k, raw, lo, hi, integer))
}

func (o *object) numeric(k string, raw any, lo, hi float64, integer bool) float64 {
	var v float64
	switch n := raw.(type) {
	case float64:
		v = n
	case int64:
		v = float64(n)
	case int:
		v = float64(n)
	case float32:
		v = float64(n)
	default:
		o.fail("%s requires a number", k)
		return 0
	}
	if !(v >= lo && v <= hi) {
		o.fail("%s must be in [%g,%g]", k, lo, hi)
		return 0
	}
	if integer && matrix.Floor(v) != v {
		o.fail("%s requires an integer", k)
	}
	return v
}

func (o *object) integer(k string, lo, hi int) int {
	return int(o.number(k, o.take(k), float64(lo), float64(hi), true))
}
func (o *object) size(k string) matrix.Float {
	return o.number(k, o.take(k), .0001, 1e6, false)
}
func (o *object) coord(k string) matrix.Float {
	return o.number(k, o.take(k), -1e6, 1e6, false)
}
func (o *object) optional(k string) matrix.Float {
	if !o.has(k) {
		return 0
	}
	return o.coord(k)
}

func (o *object) tuple(k string, n int, lo, hi float64) [4]matrix.Float {
	var out [4]matrix.Float
	a := o.list(k, n)
	if len(a) != n {
		o.fail("%s requires %d numbers", k, n)
		return out
	}
	for i, v := range a {
		out[i] = o.number(k, v, lo, hi, false)
	}
	return out
}

func (o *object) pair(k string, def matrix.Vec2) matrix.Vec2 {
	if !o.has(k) {
		return def
	}
	a := o.tuple(k, 2, -1e6, 1e6)
	return matrix.Vec2{a[0], a[1]}
}

func (o *object) color(k string, v any) string {
	s, _ := v.(string)
	if (len(s) == 4 || len(s) == 7 || len(s) == 9) && s[0] == '#' {
		if _, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			return s
		}
	}
	o.fail("%s requires #RGB, #RRGGBB or #RRGGBBAA", k)
	return "#000"
}

func (o *object) paint(k string) motion.Paint {
	v := o.take(k)
	if m, ok := v.(map[string]any); ok && len(m) == 1 {
		for name, raw := range m {
			if a, ok := raw.([]any); ok && len(a) == 2 {
				left, right := o.color(k, a[0]), o.color(k, a[1])
				switch name {
				case "linear":
					return motion.Linear(left, right)
				case "radial":
					return motion.Radial(left, right)
				}
			}
		}
		o.fail("%s requires a linear or radial pair of colors", k)
	}
	color, _ := matrix.ColorFromHexString(o.color(k, v))
	return motion.Solid(color)
}
