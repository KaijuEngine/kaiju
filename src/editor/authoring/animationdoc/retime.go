package animationdoc

import (
	"fmt"

	"kaijuengine.com/engine/systems/animation"
)

func anchored(q animation.Cue) bool { return q.Marker != "" || q.Crossing != nil }

// Drag one marker. The nearest protected instants on either side stay put.
// Warp the interior in two affine pieces, then let the compiler re-resolve
// all anchored events. Skipping locked tracks permits a fixed reference.
func (o Op) retimeMarker(c *animation.Clip, states []State) error {
	if o.Index < 0 || o.Index >= len(c.Markers) {
		return fmt.Errorf("unknown marker %d", o.Index)
	}
	m := c.Markers[o.Index]
	if m.Protected {
		return fmt.Errorf("marker %q is protected", m.Name)
	}
	pivot := m.Time
	left, right := 0.0, c.Duration
	pin := func(t float64) {
		if t <= pivot {
			left = max(left, t)
		}
		if t >= pivot {
			right = min(right, t)
		}
	}
	for _, m := range c.Markers {
		if m.Protected {
			pin(m.Time)
		}
	}
	for i, t := range c.Tracks {
		if states[i].Locked || t.Protected {
			continue
		}
		for _, k := range t.Keys {
			if k.Protected {
				pin(k.Time)
			}
		}
	}
	if !(left < pivot && pivot < right && left < o.To && o.To < right) {
		return fmt.Errorf("retime requires an interior marker and destination between protected boundaries %g and %g", left, right)
	}
	warp := func(t float64) float64 {
		switch {
		case t <= left || t >= right:
			return t
		case t == pivot:
			return o.To
		case t < pivot:
			return left + (t-left)/(pivot-left)*(o.To-left)
		default:
			return o.To + (t-pivot)/(right-pivot)*(right-o.To)
		}
	}
	for i, t := range c.Tracks {
		if states[i].Locked || t.Protected {
			continue
		}
		times := make([]float64, len(t.Keys))
		for j, k := range t.Keys {
			times[j] = warp(k.Time)
		}
		rescaleTangents(t.Keys, times)
	}
	for i, m := range c.Markers {
		c.Markers[i].Time = warp(m.Time)
	}
	for i, q := range c.Cues {
		if !anchored(q) {
			c.Cues[i].Time = warp(q.Time)
		}
	}
	return nil
}

// Hermite tangents are derivatives in seconds. Adjust each side with the
// actual length of the adjacent segment so its normalized shape survives.
func rescaleTangents(keys []animation.Key, times []float64) {
	for i := 1; i < len(keys); i++ {
		prev, k := &keys[i-1], &keys[i]
		old, span := k.Time-prev.Time, times[i]-times[i-1]
		if old == span || span <= 0 {
			continue
		}
		if !prev.Protected {
			prev.Out *= old / span
		}
		if !k.Protected {
			k.In *= old / span
		}
	}
	for i, t := range times {
		keys[i].Time = t
	}
}
