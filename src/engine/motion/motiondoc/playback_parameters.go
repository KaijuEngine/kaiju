package motiondoc

import (
	"fmt"
	"maps"
	"strings"

	"kaijuengine.com/engine/motion"
)

// Retain direct bindings only if every use of the input can be updated in
// place. Text layout (including spread), timing, linked overrides, geometry
// generation and frame scripts go through the full compiler.
type parameterBinding struct {
	slots    []motion.ValueBinding
	color    bool
	min, max float64
	pending  any
}

func paramName(v any, field string) string {
	switch x := v.(type) {
	case map[string]any:
		name, _ := x["param"].(string)
		return name
	case string:
		if (field == "from" || field == "to" || field == "value") && strings.HasPrefix(x, "$") {
			return x[1:]
		}
	}
	return ""
}

func parameterBindings(d Document, c *motion.Canvas) map[string]*parameterBinding {
	specs, _ := d["parameters"].(map[string]any)
	if len(specs) == 0 || d["script"] != nil {
		return nil
	}
	inputs := make(map[string]*parameterBinding, len(specs))
	for name, raw := range specs {
		spec, _ := raw.(map[string]any)
		if spec["type"] == "text" {
			continue
		}
		b := &parameterBinding{min: -1e6, max: 1e6, color: spec["type"] == "color"}
		if n, ok := spec["min"].(float64); ok {
			b.min = n
		}
		if n, ok := spec["max"].(float64); ok {
			b.max = n
		}
		inputs[name] = b
	}
	// Count first so an uncommon nested use (for example one gradient
	// endpoint or one element of a pair) also forces atomic recompilation.
	uses := make(map[string]int)
	var count func(string, any)
	count = func(field string, v any) {
		if name := paramName(v, field); name != "" && field != "overrides" {
			uses[name]++
			return
		}
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				count(field, e)
			}
		case map[string]any:
			for k, e := range x {
				count(k, e)
			}
		}
	}
	for k, v := range d {
		if k != "parameters" {
			count(k, v)
		}
	}
	var shapes func(any)
	shapes = func(raw any) {
		list, _ := raw.([]any)
		for _, item := range list {
			obj := item.(map[string]any)
			shapes(obj["children"])
			for k, v := range obj {
				b := inputs[paramName(v, k)]
				if b == nil {
					continue
				}
				if obj["type"] == "line" && (k == "x" || k == "y") {
					continue
				}
				shape := c.Find(obj["id"].(string))
				if slot, ok := shape.BindProperty(k); ok {
					if k == "width" || k == "height" || k == "size" || k == "radius" && obj["type"] == "circle" {
						b.min = max(b.min, .0001)
					}
					b.slots = append(b.slots, slot)
				}
			}
		}
	}
	shapes(d["shapes"])
	indices := make(map[[3]string]int)
	tracks, _ := d["tracks"].([]any)
	for _, item := range tracks {
		t := item.(map[string]any)
		unit, _ := t["unit"].(string)
		key := [3]string{t["target"].(string), t["property"].(string), unit}
		bind := func(name string, i int) {
			if b := inputs[name]; b != nil {
				if slot, ok := c.Find(key[0]).BindKey(key[1], unit, indices[key], i); ok {
					b.slots = append(b.slots, slot)
				}
			}
		}
		bind(paramName(t["from"], "from"), 0)
		bind(paramName(t["to"], "to"), 1)
		keys, _ := t["keyframes"].([]any)
		for i, k := range keys {
			bind(paramName(k.(map[string]any)["value"], "value"), i)
		}
		indices[key]++
	}
	for name, b := range inputs {
		if len(b.slots) != uses[name] {
			delete(inputs, name)
		}
	}
	return inputs
}

// Set patches exposed parameters atomically, retaining the current playback
// state. Frequently changing shape and key values are validated in place.
// Inputs affecting structure recompile from cached asset source.
func (p *Playback) Set(values map[string]any) error {
	if p.cancel == nil {
		return errClosed
	}
	if len(values) == 0 {
		return nil
	}
	for name, raw := range values {
		b := p.bindings[name]
		if b == nil {
			next := maps.Clone(p.composition.Parameters)
			maps.Copy(next, values)
			return p.compile(nil, next)
		}
		var check object
		// Keep the caller's interface box on the common float64 and color
		// paths. The effective parameters map stores normalized values.
		b.pending = raw
		if b.color {
			check.color(name, raw)
		} else {
			n := check.numeric(name, raw, b.min, b.max, false)
			if _, ok := raw.(float64); !ok {
				b.pending = n
			}
		}
		if check.err != nil {
			return check.err
		}
		for i := range b.slots {
			if err := b.slots[i].Prepare(b.pending); err != nil {
				return fmt.Errorf("motion parameter %q: %w", name, err)
			}
		}
	}
	for name := range values {
		b := p.bindings[name]
		for i := range b.slots {
			b.slots[i].Commit()
		}
		p.composition.Parameters[name] = b.pending
	}
	p.dirty = true
	return nil
}
