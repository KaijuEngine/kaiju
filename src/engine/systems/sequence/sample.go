package sequence

import (
	"errors"
	"math"
	"sort"
)

// Repeated simulation steps can land a few ulps short of a key or turn.
// Use the same boundary rule for stepped properties, cues and playback so a
// frame switch and its sound never fall on different updates.
func reached(key, clock float64) bool {
	return key <= clock || key-clock <= min(1e-10, key*1e-12)
}

func cycle(t, d float64) (turn, local float64) {
	turn = math.Floor(t / d)
	if reached((turn+1)*d, t) {
		return turn + 1, 0
	}
	if reached(t, turn*d) {
		return turn, 0
	}
	return turn, math.Mod(t, d)
}

// Sample is deliberately silent. Values hold before the first key and
// after the last, so seeking is independent of earlier playback.
func (p *Program) Sample(t float64) []Sample {
	if math.IsNaN(t) {
		return nil
	}
	out := make([]Sample, 0, len(p.channels))
	for _, channel := range p.channels {
		n := sort.Search(len(channel), func(i int) bool { return !reached(channel[i].Keys[0].Time, t) })
		track := channel[max(0, n-1)]
		out = append(out, Sample{track.Target, track.Property, track.value(t)})
	}
	return out
}

func (t Track) value(time float64) any {
	i := sort.Search(len(t.Keys), func(i int) bool { return !reached(t.Keys[i].Time, time) })
	if i == 0 {
		return t.Keys[0].Value
	}
	a := t.Keys[i-1]
	if i == len(t.Keys) || a.Interpolation == "step" || reached(time, a.Time) {
		return a.Value
	}
	b := t.Keys[i]
	u := (time - a.Time) / (b.Time - a.Time)
	if a.Interpolation == "smooth" {
		u = u * u * (3 - 2*u)
	}
	switch x := a.Value.(type) {
	case float64:
		return x + (b.Value.(float64)-x)*u
	case []any:
		out := make([]any, len(x))
		for j := range x {
			v, w := x[j].(float64), b.Value.([]any)[j].(float64)
			if a.Interpolation == "bezier" {
				r := 1 - u
				out[j] = r*r*r*v + 3*r*r*u*float64(a.Out[j]) + 3*r*u*u*float64(b.In[j]) + u*u*u*w
			} else {
				out[j] = v + (w-v)*u
			}
		}
		return out
	}
	return a.Value
}

// PlaybackTime maps a speed-adjusted elapsed time to clip time.
func (p *Program) PlaybackTime(elapsed float64) float64 {
	d := p.Root.Duration
	if elapsed <= 0 {
		return 0
	}
	if p.Root.Mode == "once" {
		if reached(d, elapsed) {
			return d
		}
		return elapsed
	}
	turn, local := cycle(elapsed, d)
	if p.Root.Mode == "pingpong" && math.Mod(turn, 2) == 1 {
		return d - local
	}
	return local
}

// Events returns every cue crossed in (from,to] on the speed-adjusted
// clock. A loop emits its endpoint before the next zero. Ping-pong emits
// turns once, with reverse keys ordered by reverse traversal.
func (p *Program) Events(from, to float64) ([]Cue, error) {
	if !(from >= 0 && to >= from) || math.IsInf(to, 0) {
		return nil, errors.New("invalid event interval")
	}
	if len(p.cues) == 0 || from == to {
		return nil, nil
	}
	d := p.Root.Duration
	if p.Root.Mode == "once" {
		to = min(d, to)
		if from >= to {
			return nil, nil
		}
	}
	first, _ := cycle(from, d)
	last, _ := cycle(to, d)
	if p.Root.Mode == "once" {
		last = 0
	}
	if !(last < 1<<53 && last-first <= maxKeys) {
		return nil, errors.New("sequence crosses too many turns in one step")
	}
	var out []Cue
	for leg := first; leg <= last; leg++ {
		reverse := p.Root.Mode == "pingpong" && math.Mod(leg, 2) == 1
		for i := range p.cues {
			index := i
			if reverse {
				index = len(p.cues) - 1 - i
			}
			cue := p.cues[index]
			offset := cue.Time
			if reverse {
				offset = d - offset
			}
			if p.Root.Mode == "pingpong" && offset == 0 {
				continue
			}
			at := leg*d + offset
			if !reached(at, from) && reached(at, to) {
				if len(out) == maxKeys {
					return nil, errors.New("sequence crossed too many events in one step")
				}
				out = append(out, cue)
			}
		}
	}
	return out, nil
}

func (p *Program) InitialEvents() []Cue {
	return p.cues[:sort.Search(len(p.cues), func(i int) bool { return p.cues[i].Time > 0 })]
}
