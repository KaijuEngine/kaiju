package animationdoc

import (
	"fmt"
	"slices"

	"kaijuengine.com/engine/systems/animation"
)

func (o Op) protect(c *animation.Clip, states []State) error {
	switch o.Kind {
	case "marker":
		if o.Index < 0 || o.Index >= len(c.Markers) {
			return fmt.Errorf("unknown marker %d", o.Index)
		}
		c.Markers[o.Index].Protected = o.Protected
	case "track", "key":
		if o.Track < 0 || o.Track >= len(c.Tracks) {
			return fmt.Errorf("unknown track %d", o.Track)
		}
		if states[o.Track].Locked {
			return fmt.Errorf("track %d is locked", o.Track)
		}
		t := &c.Tracks[o.Track]
		if o.Kind == "track" {
			t.Protected = o.Protected
			return nil
		}
		if t.Protected {
			return fmt.Errorf("track %d is protected", o.Track)
		}
		if o.Index < 0 || o.Index >= len(t.Keys) {
			return fmt.Errorf("unknown key %d", o.Index)
		}
		t.Keys[o.Index].Protected = o.Protected
	default:
		return fmt.Errorf("protect requires kind track, key or marker")
	}
	return nil
}

func channelID(t animation.Track) [4]string {
	return [4]string{animation.NormalizeTarget(t.Target), t.Component, t.Property, t.Axis}
}

// Whole-track replacement must preserve protected keys including their
// interpolation, tangents and reference mode. Indexes can change on insert.
func checkKeys(before, after animation.Track) error {
	j := 0
	for _, k := range before.Keys {
		if !k.Protected {
			continue
		}
		for j < len(after.Keys) && after.Keys[j].Time < k.Time {
			j++
		}
		if j >= len(after.Keys) || after.Keys[j] != k || channelID(before) != channelID(after) || before.Mode != after.Mode {
			return fmt.Errorf("key at %g is protected", k.Time)
		}
	}
	return nil
}

// A variation can have a different track order. Check protections by
// channel and name when accepting the merged result.
func (d *Document) checkProtected(next animation.Clip) error {
	tracks := make(map[[4]string]animation.Track, len(next.Tracks))
	for _, t := range next.Tracks {
		tracks[channelID(t)] = t
	}
	for i, t := range d.Clip().Tracks {
		after := tracks[channelID(t)]
		if t.Protected || d.State(i).Locked {
			if t.Protected != after.Protected || t.Mode != after.Mode || !slices.Equal(t.Keys, after.Keys) {
				return fmt.Errorf("track %d is protected or locked", i)
			}
		} else if err := checkKeys(t, after); err != nil {
			return err
		}
	}
	markers := map[string]animation.Marker{}
	for _, m := range next.Markers {
		markers[m.Name] = m
	}
	for _, m := range d.Clip().Markers {
		if m.Protected && markers[m.Name] != m {
			return fmt.Errorf("marker %q is protected", m.Name)
		}
	}
	return nil
}
