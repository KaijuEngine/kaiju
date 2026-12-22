package motiondoc

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Parameter values are resolved once, before layout and timing. Keep the
// declared types while binding: a text value that happens to read "#fff"
// must not be accepted in a paint slot (or vice versa).
type bindings struct {
	values map[string]any
	kinds  map[string]string
}

func (o *object) bindings(overrides map[string]any) bindings {
	p := bindings{values: make(map[string]any), kinds: make(map[string]string)}
	if o.has("parameters") {
		params := read(o.take("parameters"))
		if params.err != nil {
			o.fail("parameters: %w", params.err)
		}
		for name, raw := range params.fields {
			if name == "" || len(name) > 128 || !utf8.ValidString(name) {
				o.fail("invalid parameter name")
				break
			}
			// Numeric shorthand is also the unversioned document syntax.
			kind, lo, hi := "number", -1e6, 1e6
			var spec object
			if _, ok := raw.(map[string]any); ok {
				spec = *read(raw)
				kind = spec.str("type", "number", "text", "color")
				if kind == "number" {
					if spec.has("min") {
						lo = spec.numeric("min", spec.take("min"), lo, hi, false)
					}
					if spec.has("max") {
						hi = spec.numeric("max", spec.take("max"), lo, hi, false)
					}
				}
				raw = spec.take("default")
			}
			check := func(v any) any {
				switch kind {
				case "text":
					s, ok := v.(string)
					if !ok || s == "" || len(s) > maxText || !utf8.ValidString(s) {
						spec.fail("expected nonempty UTF-8 text up to %d bytes", maxText)
					}
					return s
				case "color":
					return spec.color("color", v)
				default:
					return spec.numeric("number", v, lo, hi, false)
				}
			}
			p.kinds[name], p.values[name] = kind, check(raw)
			if value, ok := overrides[name]; ok {
				p.values[name] = check(value)
			}
			if err := spec.finish(); err != nil {
				o.fail("parameters.%s: %w", name, err)
				break
			}
		}
	}
	for name := range overrides {
		if _, known := p.kinds[name]; !known {
			o.fail("unknown parameter %q", name)
		}
	}
	return p
}

// Resolve into independent objects. The ordinary Motion builder still
// validates the value ranges, shapes, track types and resource limits.
func (p bindings) bind(field string, raw any, depth int) (any, error) {
	if depth > 2*maxDepth+8 {
		return nil, fmt.Errorf("excessive nesting")
	}
	switch v := raw.(type) {
	case map[string]any:
		if name, ok := v["param"]; ok && field != "overrides" {
			key, isString := name.(string)
			if !isString || len(v) != 1 || p.kinds[key] == "" {
				return nil, fmt.Errorf("invalid or unknown parameter %q", key)
			}
			kind := p.kinds[key]
			switch field {
			case "text":
				if kind != "text" {
					return nil, fmt.Errorf("%q must be a text parameter", key)
				}
			case "fill", "stroke", "background", "color", "linear", "radial":
				if kind != "color" {
					return nil, fmt.Errorf("%q must be a color parameter", key)
				}
			case "from", "to", "value":
				if kind == "text" {
					return nil, fmt.Errorf("%q cannot animate a track", key)
				}
			case "override":
				// The referenced composition checks its declared inputs.
			default:
				if kind != "number" {
					return nil, fmt.Errorf("%q must be a number parameter", key)
				}
			}
			return p.values[key], nil
		}
		if len(v) > 32 {
			return nil, fmt.Errorf("expected at most 32 fields")
		}
		out := make(map[string]any, len(v))
		for k, value := range v {
			f := k
			if field == "overrides" {
				f = "override"
			}
			next, err := p.bind(f, value, depth+1)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			out[k] = next
		}
		return out, nil
	case []any:
		if len(v) > maxPoints {
			return nil, fmt.Errorf("array exceeds %d entries", maxPoints)
		}
		out := make([]any, len(v))
		for i, value := range v {
			next, err := p.bind(field, value, depth+1)
			if err != nil {
				return nil, fmt.Errorf("[%d]: %w", i+1, err)
			}
			out[i] = next
		}
		return out, nil
	case string:
		// Keep literal text (including dollar amounts) unchanged.
		if (field == "from" || field == "to" || field == "value") && strings.HasPrefix(v, "$") {
			if p.kinds[v[1:]] != "number" {
				return nil, fmt.Errorf("unknown numeric parameter %q", v)
			}
			return p.values[v[1:]], nil
		}
	}
	return raw, nil
}
