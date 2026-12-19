package animation

import (
	"fmt"
	"math"
)

// Crossing selects the first time the authored scalar reaches a threshold
// in forward clip order. The destination cue may belong to another target.
type Crossing struct {
	Target    string  `json:"target,omitempty"`
	Component string  `json:"component,omitempty"`
	Property  string  `json:"property"`
	Axis      string  `json:"axis,omitempty"`
	Value     float64 `json:"value"`
	Direction string  `json:"direction,omitempty"`
}

// Resolve once at compile time. Runtime traversal, looping and startup cues
// use the normal schedule, including on reverse playback and large time steps.
func (p *Plan) resolveCues(c *Clip, markers map[string]float64, channels map[[4]string]int) error {
	cache := make(map[Crossing]float64)
	budget := 4 << 20 // cap total unique channel/threshold work per compile
	for i := range c.Cues {
		q := &c.Cues[i]
		switch {
		case q.Marker != "" && q.Crossing != nil:
			return fmt.Errorf("cues[%d] choose either a marker or a crossing", i)
		case q.Marker != "":
			t, ok := markers[q.Marker]
			if !ok {
				return fmt.Errorf("cues[%d] missing marker %q", i, q.Marker)
			}
			q.Time = t + q.Offset
		case q.Crossing != nil:
			x := q.Crossing
			x.Target = NormalizeTarget(x.Target)
			if x.Direction == "" {
				x.Direction = "either"
			}
			if x.Direction != "either" && x.Direction != "rising" && x.Direction != "falling" || !(math.Abs(x.Value) <= math.MaxFloat64) {
				return fmt.Errorf("cues[%d] invalid crossing value or direction", i)
			}
			t, ok := cache[*x]
			if !ok {
				j, found := channels[[4]string{x.Target, x.Component, x.Property, x.Axis}]
				if !found {
					return fmt.Errorf("cues[%d] missing crossing channel", i)
				}
				keys := c.Tracks[j].Keys
				budget -= len(keys)
				if budget < 0 {
					return fmt.Errorf("too many distinct crossing queries for this clip")
				}
				t, found = p.curves[j].firstCrossing(keys, *x)
				if !found {
					return fmt.Errorf("cues[%d] channel never crosses %g (%s)", i, x.Value, x.Direction)
				}
				cache[*x] = t
			}
			q.Time = t + q.Offset
		case q.Offset != 0:
			return fmt.Errorf("cues[%d] offset requires a marker or crossing", i)
		}
		// Decimal offsets such as 0.1 + 0.2 can land one representable
		// value beyond a 0.3 second clip even though the cue is on its end.
		if q.Offset != 0 && q.Time == math.Nextafter(c.Duration, math.Inf(1)) {
			q.Time = c.Duration
		}
	}
	return nil
}

func (c *curve) firstCrossing(keys []Key, x Crossing) (float64, bool) {
	for i, p := range c.segments {
		l, r := keys[i], keys[i+1]
		// An unrestricted Hermite segment can cross three times. Split at
		// its true extrema, then bisect monotone pieces without FPS sampling.
		cuts := [4]float64{0}
		n := 1
		if l.Interpolation == "cubic" {
			p.turns(func(u float64) {
				if u > 0 && u < 1 {
					cuts[n] = u
					n++
				}
			})
			if n == 3 && cuts[1] > cuts[2] {
				cuts[1], cuts[2] = cuts[2], cuts[1]
			}
		}
		cuts[n] = 1
		prev := l.Value
		for j := 1; j <= n; j++ {
			lo, hi := cuts[j-1], cuts[j]
			next := r.Value
			if j < n {
				next = p.eval(l.Value, hi)
			}
			up := prev < x.Value && next >= x.Value
			down := prev > x.Value && next <= x.Value
			prev = next
			if !(up && x.Direction != "falling" || down && x.Direction != "rising") {
				continue
			}
			if l.Interpolation == "step" || next == x.Value && hi == 1 {
				return r.Time, true
			}
			if next == x.Value {
				return l.Time + hi*(r.Time-l.Time), true
			}
			for range 54 {
				u := (lo + hi) / 2
				v := p.eval(l.Value, u)
				if v == x.Value {
					hi = u
					break
				}
				if up && v >= x.Value || down && v <= x.Value {
					hi = u
				} else {
					lo = u
				}
			}
			if l.Interpolation == "inout" {
				if hi < 0.5 {
					hi = math.Sqrt(hi / 2)
				} else {
					hi = 1 - math.Sqrt((1-hi)/2)
				}
			}
			return l.Time + hi*(r.Time-l.Time), true
		}
	}
	return 0, false
}
