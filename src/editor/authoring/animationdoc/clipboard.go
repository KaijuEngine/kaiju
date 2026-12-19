package animationdoc

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/engine/systems/animation"
)

// Clipboard stores independent channels with times relative to the earliest
// copied key. Track indices, bindings to Stage entities and session state are
// intentionally absent so the same data can be pasted into a different clip.
type Clipboard struct {
	Tracks []animation.Track `json:"tracks"`
}

// KeyTimes restricts an interval to sorted offsets on each track. Pasting
// around existing keys must not select those intervening keys for deletion.
type KeyTimes map[int][]float64

func (times KeyTimes) Contains(track int, offset float64) bool {
	if times == nil {
		return true
	}
	seq := times[track]
	i, found := slices.BinarySearch(seq, offset)
	return found || i < len(seq) && same(seq[i], offset) || i > 0 && same(seq[i-1], offset)
}

func (b Clipboard) Count() int {
	n := 0
	for _, t := range b.Tracks {
		n += len(t.Keys)
	}
	return n
}

func (b Clipboard) Span() float64 {
	var span float64
	for _, t := range b.Tracks {
		if n := len(t.Keys); n > 0 {
			span = max(span, t.Keys[n-1].Time)
		}
	}
	return span
}

// CopyKeys selects keys only, even across all channels (nil tracks).
func (d *Document) CopyKeys(tracks []int, from, to float64) (Clipboard, error) {
	return d.CollectKeys(Op{Tracks: tracks, From: from, To: to}, false)
}

func (d *Document) CutKeys(tracks []int, from, to float64) (Clipboard, error) {
	return d.CollectKeys(Op{Tracks: tracks, From: from, To: to}, true)
}

func (d *Document) CollectKeys(selection Op, cut bool) (Clipboard, error) {
	tracks, from, to := selection.Tracks, selection.From, selection.To
	c := d.Clip()
	if !(from >= 0 && from <= to && to <= c.Duration) {
		return Clipboard{}, errors.New("invalid key selection interval")
	}
	selected := make([]bool, len(c.Tracks))
	for _, i := range tracks {
		if i < 0 || i >= len(selected) {
			return Clipboard{}, fmt.Errorf("unknown track %d", i)
		}
		selected[i] = true
	}
	var b Clipboard
	origin := c.Duration
	for i, t := range c.Tracks {
		if tracks != nil && !selected[i] {
			continue
		}
		var keys []animation.Key
		for _, k := range t.Keys {
			if k.Time >= from-1e-9 && k.Time <= to+1e-9 && selection.KeyTimes.Contains(i, k.Time-from) {
				keys = append(keys, k)
				origin = min(origin, k.Time)
			}
		}
		if len(keys) > 0 {
			t.Keys = keys
			// A protected source channel must not lock a destination track.
			t.Protected = false
			b.Tracks = append(b.Tracks, t)
		}
	}
	if len(b.Tracks) == 0 {
		return Clipboard{}, errors.New("select one or more keys to copy or cut")
	}
	for _, t := range b.Tracks {
		for i := range t.Keys {
			t.Keys[i].Time -= origin
		}
	}
	if !cut {
		return b, nil
	}
	if tracks == nil {
		// A nil selector in a delete operation would also remove cues and markers.
		tracks = make([]int, len(d.Clip().Tracks))
		for i := range tracks {
			tracks[i] = i
		}
	}
	if err := d.Apply(Op{Op: "delete", Tracks: tracks, From: from, To: to, KeyTimes: selection.KeyTimes}); err != nil {
		return Clipboard{}, err
	}
	return b, nil
}

// PasteKeys merges sorted channels in a single history step. Returns the
// destination track indices for selection in the timeline.
func (d *Document) PasteKeys(b Clipboard, at float64) ([]int, error) {
	c := d.Plan().Clip()
	if len(b.Tracks) == 0 || b.Count() > animation.MaxKeys {
		return nil, errors.New("empty or oversized key clipboard")
	}
	if !(at >= 0 && at <= c.Duration && at+b.Span() <= animation.MaxDuration) {
		return nil, errors.New("paste outside animation time limits")
	}
	index := make(map[[4]string]int, len(c.Tracks))
	for i, t := range c.Tracks {
		index[channelID(t)] = i
	}
	states := slices.Clone(d.history[d.pos].states)
	dest := make([]int, 0, len(b.Tracks))
	startsAtZero := false
	for _, src := range b.Tracks {
		if len(src.Keys) == 0 || src.Keys[0].Time < 0 {
			return nil, errors.New("invalid clipboard keys")
		}
		startsAtZero = startsAtZero || src.Keys[0].Time == 0
		id := channelID(src)
		i, exists := index[id]
		if !exists {
			i = len(c.Tracks)
			t := src
			t.Keys, t.Protected = nil, false
			c.Tracks = append(c.Tracks, t)
			states = append(states, State{})
		} else if i < 0 {
			return nil, errors.New("duplicate clipboard channel")
		}
		index[id] = -1
		dst := &c.Tracks[i]
		if dst.Protected || states[i].Locked {
			return nil, fmt.Errorf("track %d is protected or locked", i)
		}
		if dst.Mode != src.Mode {
			return nil, fmt.Errorf("track %d uses %s values, cannot paste %s keys", i, dst.Mode, src.Mode)
		}
		remaining := dst.Keys
		keys := make([]animation.Key, 0, len(remaining)+len(src.Keys))
		for _, k := range src.Keys {
			k.Time += at
			for len(remaining) > 0 && !same(remaining[0].Time, k.Time) && remaining[0].Time < k.Time {
				keys = append(keys, remaining[0])
				remaining = remaining[1:]
			}
			if len(remaining) > 0 && same(remaining[0].Time, k.Time) {
				if remaining[0].Protected {
					return nil, fmt.Errorf("track %d key at %g is protected", i, k.Time)
				}
				remaining = remaining[1:]
			}
			keys = append(keys, k)
		}
		dst.Keys = append(keys, remaining...)
		dest = append(dest, i)
	}
	if !startsAtZero {
		return nil, errors.New("clipboard key times must start at zero")
	}
	c.Duration = max(c.Duration, at+b.Span())
	p, err := animation.Compile(c)
	if err != nil {
		return nil, err
	}
	return dest, d.commit(freeze(p, states))
}
