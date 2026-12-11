package main

import (
	"fmt"
	"math"
	"sort"
)

type metricDelta struct {
	ID        string  `json:"id"`
	Property  string  `json:"property"`
	Reference float64 `json:"reference"`
	Engine    float64 `json:"engine"`
	Delta     float64 `json:"delta"`
}

func metricDifferences(ref, eng map[string]any) ([]metricDelta, []string) {
	var d []metricDelta
	var errors []string
	ids := make([]string, 0, len(ref))
	for id := range ref {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		r, ok := ref[id].(map[string]any)
		if !ok {
			errors = append(errors, "missing reference metrics "+id)
			continue
		}
		e, ok := eng[id].(map[string]any)
		if !ok {
			errors = append(errors, "missing engine metrics "+id)
			continue
		}
		for _, state := range []string{"checked", "disabled", "value", "open"} {
			if want, recorded := r[state]; recorded {
				got, present := e[state]
				matches := present && got == want
				if a, ok := want.(float64); ok {
					b, numeric := got.(float64)
					matches = numeric && math.Abs(a-b) <= 1e-6*math.Max(1, math.Abs(a))
				}
				if !matches {
					errors = append(errors, fmt.Sprintf("control state %s.%s: %v != %v", id, state, got, want))
				}
			}
		}
		for _, part := range []string{"before", "after"} {
			if expected, ok := r[part].(map[string]any); ok {
				got, _ := e[part].(map[string]any)
				if got["content"] != expected["content"] {
					errors = append(errors, fmt.Sprintf("generated content %s::%s: %v != %v", id, part, got["content"], expected["content"]))
				}
			}
		}
		rr, _ := r["rect"].(map[string]any)
		er, _ := e["rect"].(map[string]any)
		rs, _ := r["styles"].(map[string]any)
		es, _ := e["styles"].(map[string]any)
		props := make([]string, 0, len(rs))
		for p := range rs {
			props = append(props, p)
		}
		sort.Strings(props)
		for _, p := range props {
			if es[p] != rs[p] {
				errors = append(errors, fmt.Sprintf("computed style %s.%s: %v != %v", id, p, es[p], rs[p]))
			}
		}
		for _, p := range []string{"x", "y", "width", "height"} {
			a, ok1 := rr[p].(float64)
			b, ok2 := er[p].(float64)
			if !ok1 || !ok2 {
				errors = append(errors, "missing rect "+id+"."+p)
				continue
			}
			delta := b - a
			if delta != 0 {
				d = append(d, metricDelta{ID: id, Property: p, Reference: a, Engine: b, Delta: delta})
			}
			if math.Abs(delta) > .5 {
				errors = append(errors, fmt.Sprintf("geometry %s.%s: %g != %g", id, p, b, a))
			}
		}
	}
	return d, errors
}
