package animation

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"kaijuengine.com/matrix"
)

type curve struct {
	segments  []polynomial
	low, high float64
}

// Normalized segment coefficients in descending order. The left key
// supplies the constant term. There is no curve state between samples.
type polynomial struct{ a, b, c float64 }

func (p polynomial) eval(left, u float64) float64 {
	return ((p.a*u+p.b)*u+p.c)*u + left
}

// Sample evaluates an authored channel in clip seconds. Before the first
// and after the last key, the channel holds the nearest value. Playback
// speed and looping apply to the clock, never to an individual channel.
func (p *Plan) Sample(track int, time float64) float64 {
	keys := p.clip.Tracks[track].Keys
	if !(time > keys[0].Time) {
		return keys[0].Value
	}
	i := sort.Search(len(keys), func(i int) bool { return keys[i].Time >= time })
	if i == len(keys) {
		return keys[i-1].Value
	}
	if keys[i].Time == time {
		return keys[i].Value
	}
	l, r := keys[i-1], keys[i]
	u := (time - l.Time) / (r.Time - l.Time)
	if l.Interpolation == "inout" {
		if u < 0.5 {
			u = 2 * u * u
		} else {
			u = 1 - 2*(1-u)*(1-u)
		}
	}
	// Keep endpoint roundoff inside the interval accepted at bind time.
	// A single out-of-range sample can otherwise stop a bounded property.
	c := &p.curves[track]
	value := c.segments[i-1].eval(l.Value, u)
	return max(c.low, min(value, c.high))
}

// Range includes exact key values and any interior cubic extrema. Unlike
// frame sampling it also catches overshoot between adjacent frames.
func (p *Plan) Range(track int) (low, high float64) {
	c := &p.curves[track]
	return c.low, c.high
}

func (c *curve) compile(track *Track, duration float64) error {
	keys := track.Keys
	if len(keys) == 0 {
		return errors.New("a track needs at least one key")
	}
	// Go properties have their own precision, checked at binding time.
	// A float64 property can exceed the engine's transform precision.
	limit := math.MaxFloat64
	if track.Component == "" {
		limit = float64(matrix.FloatMax)
	}
	c.low, c.high = keys[0].Value, keys[0].Value
	for i, k := range keys {
		if !(k.Time >= 0 && k.Time <= duration) || i > 0 && k.Time <= keys[i-1].Time {
			return fmt.Errorf("keys[%d] needs a unique, increasing time within the clip", i)
		}
		if !(math.Abs(k.Value) <= limit && math.Abs(k.In) <= math.MaxFloat64 && math.Abs(k.Out) <= math.MaxFloat64) {
			return fmt.Errorf("keys[%d] needs a finite value in range and finite tangents", i)
		}
		switch k.Interpolation {
		case "":
			keys[i].Interpolation = "linear"
		case "step", "linear", "smooth", "in", "out", "inout", "cubic", "auto":
		default:
			return fmt.Errorf("keys[%d] has unknown interpolation %q", i, k.Interpolation)
		}
		c.low, c.high = min(c.low, k.Value), max(c.high, k.Value)
	}
	c.segments = make([]polynomial, len(keys)-1)
	for i := range c.segments {
		l, r := keys[i], keys[i+1]
		delta, dt := r.Value-l.Value, r.Time-l.Time
		var poly polynomial
		switch l.Interpolation {
		case "step":
		case "linear", "inout":
			poly.c = delta
		case "in":
			poly.b = delta
		case "out":
			poly.b, poly.c = -delta, 2*delta
		case "smooth", "auto", "cubic":
			var out, in float64
			if l.Interpolation == "cubic" {
				out, in = dt*l.Out, dt*r.In
			} else if l.Interpolation == "auto" {
				out = autoTangent(keys, i, dt, delta)
				in = autoTangent(keys, i+1, dt, delta)
			}
			poly = polynomial{out + in - 2*delta, 3*delta - 2*out - in, out}
		}
		if !(math.Abs(poly.a)+math.Abs(poly.b)+math.Abs(poly.c)+math.Abs(l.Value) <= math.MaxFloat64) {
			return fmt.Errorf("keys[%d] produces an overflowing segment", i)
		}
		if l.Interpolation == "cubic" {
			c.includeExtrema(l.Value, poly)
			if math.Abs(c.low) > limit || math.Abs(c.high) > limit {
				return fmt.Errorf("keys[%d] produces values outside engine range", i)
			}
		}
		c.segments[i] = poly
	}
	return nil
}

// Use a shared centered derivative at interior keys, limited to twice
// each adjoining secant. This flattens local extrema and keeps monotone
// inputs monotone even with uneven key spacing. Return units per segment.
func autoTangent(keys []Key, i int, dt, delta float64) float64 {
	if i == 0 || i == len(keys)-1 {
		return delta
	}
	a, b, c := keys[i-1], keys[i], keys[i+1]
	left, right := b.Value-a.Value, c.Value-b.Value
	if left == 0 || right == 0 || math.Signbit(left) != math.Signbit(right) {
		return 0
	}
	center := math.Abs(c.Value-a.Value) * (dt / (c.Time - a.Time))
	limit := min(math.Abs(left)*(dt/(b.Time-a.Time)), math.Abs(right)*(dt/(c.Time-b.Time)))
	return math.Copysign(min(center, 2*limit), delta)
}

func (c *curve) includeExtrema(left float64, p polynomial) {
	include := func(u float64) {
		if u > 0 && u < 1 {
			v := p.eval(left, u)
			c.low, c.high = min(c.low, v), max(c.high, v)
		}
	}
	p.turns(include)
}

// turns visits the roots of the derivative. The caller filters to [0,1].
func (p polynomial) turns(include func(float64)) {
	// Solve the derivative in normalized coordinates. Rescaling avoids
	// overflow, and using the product of the roots avoids cancellation.
	scale := max(math.Abs(p.a), math.Abs(p.b), math.Abs(p.c))
	if scale == 0 {
		return
	}
	a, b, d := 3*(p.a/scale), 2*(p.b/scale), p.c/scale
	if a == 0 {
		if b != 0 {
			include(-d / b)
		}
		return
	}
	discriminant := b*b - 4*a*d
	if discriminant <= 0 {
		return
	}
	q := -0.5 * (b + math.Copysign(math.Sqrt(discriminant), b))
	include(q / a)
	include(d / q)
}
