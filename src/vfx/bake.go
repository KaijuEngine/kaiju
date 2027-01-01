package vfx

import (
	"bytes"
	"encoding/json"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// BakePlatform derives an editable .vfx variant from a master source. Always
// start from the master, since applying another bake scales the current rates.
// The desktop profile keeps full detail. The other presets trim scheduled
// births while leaving small authored accents and event routing intact.
func BakePlatform(data []byte, platform string) ([]byte, error) {
	e, plan, err := DecodePlan(data)
	if err != nil {
		return nil, err
	}
	var density matrix.Float
	switch platform {
	case "desktop":
		return bytes.Clone(data), nil
	case "handheld":
		density = .75
	case "mobile":
		density = .5
	default:
		return nil, localization.Errorf("vfx: choose desktop, handheld or mobile")
	}
	// Work on the raw objects to retain recipe references, unused definitions,
	// explicit overrides, schema links and exact uint64 seeds.
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	layers := obj["layers"].([]any)

	// Critical and locked layers may rely on events from a cheaper producer.
	protected := make(map[string]bool)
	var protect func(*Layer)
	protect = func(l *Layer) {
		if protected[l.Name] {
			return
		}
		protected[l.Name] = true
		for _, ev := range l.Events {
			if src, ok := e.Layer(ev.Source); ok {
				protect(src)
			}
		}
	}
	for i, l := range e.Layers {
		if l.Locked || l.QualityPriority == "critical" || l.Appearance.Shape == "light" {
			protect(&e.Layers[i])
		}
	}
	for i, l := range e.Layers {
		if protected[l.Name] {
			continue
		}
		factor := density
		switch l.QualityPriority {
		case "background":
			factor -= .25
		case "high":
			factor = (factor + 1) / 2
		}
		raw := layers[i].(map[string]any)
		changed := false
		// Do not remove a short, sparse emitter by rounding away its last birth.
		rate := l.Rate * factor
		if rate > 0 && l.Capacity >= 4 && (l.Emission.Duration == 0 || float64(rate)*float64(plan.layers[i].emission.duration) >= tickRate) {
			l.Rate = rate
			raw["rate"] = rate
			changed = true
		}
		bursts := l.Emission.Bursts
		resized := false
		for j, b := range bursts {
			if b.Count >= 4 {
				bursts[j].Count = int(matrix.Ceil(matrix.Float(b.Count) * factor))
				resized = true
			}
		}
		if resized {
			emission, ok := raw["emission"].(map[string]any)
			if !ok {
				emission = make(map[string]any)
				raw["emission"] = emission
			}
			emission["bursts"] = bursts
			changed = true
		}
		// A fixed budget is also a gameplay contract for event receivers and
		// distance births. Keep their reservation. Preserve GPU eligibility at
		// the default single-layer threshold, including expanded strips.
		if changed && len(l.Events) == 0 && l.RatePerUnit == 0 {
			var baked layerPlan
			if err := baked.compile(l, e.Seed, e.Markers); err != nil {
				return nil, err
			}
			if err := baked.compileBindings(l, plan); err != nil {
				return nil, err
			}
			capacity := max(int(matrix.Ceil(matrix.Float(l.Capacity)*factor)), int(min(uint64(l.Capacity), baked.peak())))
			segments := max(1, baked.strip.segments)
			if l.Capacity*segments >= 16384 {
				capacity = max(capacity, (16384+segments-1)/segments)
			}
			if capacity < l.Capacity {
				raw["capacity"] = capacity
			}
		}
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	if _, err = Parse(out); err != nil {
		return nil, err
	}
	return out, nil
}
