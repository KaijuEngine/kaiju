package animationdoc

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"kaijuengine.com/engine/systems/animation"
)

// Recipes produce ordinary editable keys. Their changes travel through
// Apply, so validation and history behave just like a hand-authored patch.
func (o Op) recipe(c *animation.Clip, states []State) error {
	if o.From == 0 && o.To == 0 {
		o.To = c.Duration
	}
	if !(o.From >= 0 && o.From < o.To && o.To <= c.Duration) {
		return fmt.Errorf("recipe needs an increasing range within the clip")
	}
	switch o.Recipe {
	case "anticipation", "overshoot", "bounce", "settle":
		if o.Amount == 0 {
			o.Amount = .15
		}
		if !(o.Amount > 0 && o.Amount <= 1) {
			return fmt.Errorf("recipe amount must be a fraction in (0,1]")
		}
	case "stagger":
		if o.Amount == 0 {
			o.Amount = .05
		}
		if !(o.Amount > 0 && o.Amount <= animation.MaxDuration) {
			return fmt.Errorf("stagger needs a positive delay in seconds")
		}
	case "loop", "reverse", "mirror", "smooth", "normalize":
		if o.Amount != 0 {
			return fmt.Errorf("%s does not use amount", o.Recipe)
		}
	default:
		return fmt.Errorf("unknown motion recipe %q", o.Recipe)
	}
	tracks := o.Tracks
	if tracks == nil {
		tracks = make([]int, len(c.Tracks))
		for i := range tracks {
			tracks[i] = i
		}
	}
	seen := make(map[int]bool)
	var group [][]animation.Key
	modified := 0
	for _, i := range tracks {
		if i < 0 || i >= len(c.Tracks) || seen[i] {
			return fmt.Errorf("unknown or repeated recipe track %d", i)
		}
		seen[i] = true
		t := &c.Tracks[i]
		lo := sort.Search(len(t.Keys), func(j int) bool { return t.Keys[j].Time >= o.From })
		hi := sort.Search(len(t.Keys), func(j int) bool { return t.Keys[j].Time > o.To })
		keys := t.Keys[lo:hi]
		if len(keys) == 0 {
			if o.Tracks != nil {
				return fmt.Errorf("no selected keys on track %d", i)
			}
			continue
		}
		// A grouped pose often keys all three axes even when only one
		// moved. Leave the stationary channels alone during follow-through.
		if len(tracks) > 1 && (o.Recipe == "anticipation" || o.Recipe == "overshoot" || o.Recipe == "settle" || o.Recipe == "bounce") {
			if len(keys) < 2 {
				continue
			}
			first := len(keys) - 2
			if o.Recipe == "anticipation" {
				first = 0
			}
			if keys[first].Value == keys[first+1].Value {
				continue
			}
		}
		if t.Protected || states[i].Locked {
			return fmt.Errorf("track %d is protected or locked", i)
		}
		if o.Recipe == "normalize" {
			group = append(group, keys)
			continue
		}
		result, err := o.recipeKeys(slices.Clone(keys), modified)
		if err != nil {
			return fmt.Errorf("track %d: %w", i, err)
		}
		if err := checkKeys(animation.Track{Keys: keys}, animation.Track{Keys: result}); err != nil {
			return err
		}
		t.Keys = slices.Replace(t.Keys, lo, hi, result...)
		if o.Recipe == "stagger" {
			c.Duration = max(c.Duration, result[len(result)-1].Time)
		}
		modified++
	}
	if o.Recipe == "normalize" {
		return normalizeSpeed(group)
	}
	if modified == 0 {
		return fmt.Errorf("no applicable selected keys for %s", o.Recipe)
	}
	if o.Recipe == "stagger" && modified < 2 {
		return fmt.Errorf("stagger requires at least two tracks")
	}
	if o.Recipe == "reverse" && o.Tracks == nil {
		for i, m := range c.Markers {
			if m.Time >= o.From && m.Time <= o.To {
				if m.Protected {
					return fmt.Errorf("marker %q is protected", m.Name)
				}
				c.Markers[i].Time = o.From + (o.To - m.Time)
			}
		}
		for i, q := range c.Cues {
			if !anchored(q) && q.Time >= o.From && q.Time <= o.To {
				c.Cues[i].Time = o.From + (o.To - q.Time)
			}
		}
	}
	return nil
}

func (o Op) recipeKeys(keys []animation.Key, order int) ([]animation.Key, error) {
	n := len(keys)
	if n < 2 && o.Recipe != "reverse" && o.Recipe != "stagger" {
		return nil, fmt.Errorf("%s needs at least two selected keys", o.Recipe)
	}
	switch o.Recipe {
	case "stagger":
		for j := range keys {
			keys[j].Time += float64(order) * o.Amount
		}
	case "smooth":
		for j := 0; j < n-1; j++ {
			keys[j].Interpolation = "auto"
		}
	case "mirror":
		origin := keys[0].Value
		for j, k := range keys {
			keys[j].Value = origin - (k.Value - origin)
			keys[j].In, keys[j].Out = -k.In, -k.Out
		}
	case "reverse":
		// Interpolation belongs to the outgoing segment, not the pose.
		last := keys[n-1].Interpolation
		slices.Reverse(keys)
		for j, k := range keys {
			keys[j].Time = o.From + (o.To - k.Time)
			keys[j].In, keys[j].Out = -k.Out, -k.In
			if j == n-1 {
				keys[j].Interpolation = last
				continue
			}
			kind := keys[j+1].Interpolation
			switch kind {
			case "in":
				kind = "out"
			case "out":
				kind = "in"
			}
			keys[j].Interpolation = kind
		}
	case "loop":
		// Give a two-pose move a return leg instead of flattening it.
		if n == 2 && keys[1].Time == o.To && keys[0].Value != keys[1].Value {
			keys[1].Time = keys[0].Time + (o.To-keys[0].Time)*.5
		}
		if keys[0].Time > o.From {
			keys = slices.Insert(keys, 0, animation.Key{Time: o.From, Value: keys[0].Value})
		}
		last := len(keys) - 1
		if keys[last].Time < o.To {
			keys = append(keys, animation.Key{Time: o.To, Value: keys[0].Value})
		} else {
			keys[last].Value = keys[0].Value
		}
		keys[0].Interpolation = "smooth"
		keys[len(keys)-2].Interpolation = "smooth"
	case "anticipation", "overshoot", "settle", "bounce":
		j := n - 2
		if o.Recipe == "anticipation" {
			j = 0
		}
		l, r := keys[j], keys[j+1]
		delta, span := r.Value-l.Value, r.Time-l.Time
		if delta == 0 {
			return nil, fmt.Errorf("choose a segment with different endpoint values")
		}
		// Each fraction is local to one segment, preserving surrounding keys
		// and the exact final pose even at very low preview frame rates.
		add := func(u, progress float64, interpolation string) {
			k := animation.Key{Time: l.Time + u*span, Value: l.Value + delta*progress, Interpolation: interpolation}
			j++
			keys = slices.Insert(keys, j, k)
		}
		keys[j].Interpolation = "smooth"
		switch o.Recipe {
		case "anticipation":
			add(.24, -o.Amount, "smooth")
		case "overshoot":
			add(.76, 1+o.Amount, "smooth")
		case "settle":
			add(.61, 1+o.Amount, "smooth")
			add(.83, 1-.3*o.Amount, "smooth")
		case "bounce":
			keys[j].Interpolation = "in"
			add(.54, 1, "out")
			add(.68, 1-o.Amount, "in")
			add(.82, 1, "out")
			add(.91, 1-.25*o.Amount, "in")
		}
	}
	return keys, nil
}

// Equalize speed in the selected coordinate space. Require synchronized
// keys so the operation cannot quietly invent positions on unkeyed axes.
func normalizeSpeed(group [][]animation.Key) error {
	if len(group) == 0 || len(group[0]) < 2 {
		return fmt.Errorf("normalize requires at least two poses")
	}
	ref := group[0]
	distance := make([]float64, len(ref))
	for _, keys := range group {
		if len(keys) != len(ref) {
			return fmt.Errorf("normalize requires matching key times")
		}
		for i, k := range keys {
			if k.Time != ref[i].Time {
				return fmt.Errorf("normalize requires matching key times")
			}
			if i > 0 {
				distance[i] = math.Hypot(distance[i], k.Value-keys[i-1].Value)
			}
		}
	}
	for i := 1; i < len(distance); i++ {
		if !(distance[i] > 0) {
			return fmt.Errorf("normalize cannot preserve a stationary segment")
		}
		distance[i] += distance[i-1]
	}
	last := len(ref) - 1
	start, end := ref[0].Time, ref[last].Time
	if math.IsInf(distance[last], 0) {
		return fmt.Errorf("normalize distance exceeds numeric range")
	}
	for _, keys := range group {
		for i := 0; i < last; i++ {
			t := start + (end-start)*(distance[i]/distance[last])
			if keys[i].Protected && (keys[i].Time != t || keys[i].Interpolation != "linear") {
				return fmt.Errorf("key %d is protected", i)
			}
			keys[i].Time = t
			keys[i].Interpolation = "linear"
		}
	}
	return nil
}
