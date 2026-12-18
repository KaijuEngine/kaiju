// Package sequence samples authored property tracks independently of the
// renderer. Times are seconds on the root clip's clock.
package sequence

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/matrix"
)

const BindingKey = "engine_entity_data_sequence.SequenceEntityData"

type Document struct {
	Root     string `json:"root"`
	Autoplay bool   `json:"autoplay"`
	Clips    []Clip `json:"clips"`
}

type Clip struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Mode     string  `json:"mode"`
	Speed    float64 `json:"speed"`
	Duration float64 `json:"duration"`
	Tracks   []Track `json:"tracks,omitempty"`
	Children []Child `json:"children,omitempty"`
}

// Child inserts one pass. Its optional target replaces the local target of
// the referenced clip without rewriting explicit entity references.
type Child struct {
	Clip   string  `json:"clip"`
	Target string  `json:"target,omitempty"`
	Start  float64 `json:"start"`
	Speed  float64 `json:"speed"`
}

type Track struct {
	Target   string `json:"target,omitempty"`
	Property string `json:"property"`
	Keys     []Key  `json:"keys"`
}

type Key struct {
	Time          float64      `json:"time"`
	Value         any          `json:"value"`
	Interpolation string       `json:"interpolation,omitempty"`
	In            *matrix.Vec3 `json:"in,omitempty"`
	Out           *matrix.Vec3 `json:"out,omitempty"`
}

// Decode control points as slices first. Encoding/json would otherwise
// silently pad or truncate input when decoding into fixed-size vectors.
func (k *Key) UnmarshalJSON(data []byte) error {
	type wireKey Key
	var key wireKey
	wire := struct {
		*wireKey
		In  []*matrix.Float `json:"in"`
		Out []*matrix.Float `json:"out"`
	}{wireKey: &key}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return err
	}
	for i, values := range [][]*matrix.Float{wire.In, wire.Out} {
		if values == nil {
			continue
		}
		if len(values) != 3 || slices.Contains(values, nil) {
			return errors.New("expected three numeric coordinates in a bezier control point")
		}
		point := matrix.Vec3{*values[0], *values[1], *values[2]}
		if i == 0 {
			key.In = &point
		} else {
			key.Out = &point
		}
	}
	*k = Key(key)
	return nil
}

type Sample struct {
	Target   string `json:"target"`
	Property string `json:"property"`
	Value    any    `json:"value"`
}

type Cue struct {
	Time float64 `json:"time"`
	Sample
}

type Program struct {
	Root     Clip
	Tracks   []Track
	channels [][]Track
	cues     []Cue
}

func Decode(raw string) (Document, error) {
	var d Document
	if len(raw) > 8<<20 || !utf8.ValidString(raw) || !json.Valid([]byte(raw)) {
		return d, errors.New("expected a UTF-8 sequence document up to 8 MiB")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, err
	}
	return d, d.Validate()
}

func (d Document) Validate() error { _, err := d.Compile(); return err }

// Tracks returns a snapshot of the flattened tracks, including event keys.
func (d Document) Tracks() []Track {
	p, err := d.Compile()
	if err != nil {
		return nil
	}
	return p.Tracks
}

func (d Document) Sample(t float64) []Sample {
	p, err := d.Compile()
	if err != nil {
		return nil
	}
	return p.Sample(t)
}

const (
	maxKeys  = 65536
	maxClips = 256
)

func validID(id string) bool {
	return len(id) > 0 && len(id) <= 512 && strings.TrimSpace(id) == id && !strings.ContainsAny(id, "\r\n\x00")
}

func validSpeed(v float64) bool { return v > 0 && v <= 1000 }

// Compile resolves nesting once, rejecting ambiguity rather than letting
// iteration order decide which clip owns a property.
func (d Document) Compile() (*Program, error) {
	if len(d.Clips) == 0 || len(d.Clips) > maxClips {
		return nil, fmt.Errorf("expected 1 to %d clips", maxClips)
	}
	clips := map[string]Clip{}
	for _, c := range d.Clips {
		if !validID(c.ID) || clips[c.ID].ID != "" || !validID(c.Name) {
			return nil, fmt.Errorf("invalid or duplicate clip %q", c.ID)
		}
		if c.Mode != "once" && c.Mode != "loop" && c.Mode != "pingpong" || !validSpeed(c.Speed) || !(c.Duration > 0 && c.Duration <= 86400) {
			return nil, fmt.Errorf("clip %q needs mode once, loop or pingpong, speed in (0,1000] and duration in (0,86400]", c.ID)
		}
		if len(c.Children)+len(c.Tracks) == 0 {
			return nil, fmt.Errorf("clip %q is empty", c.ID)
		}
		clips[c.ID] = c
		for i, t := range c.Tracks {
			if err := validateTrack(t, c.Duration); err != nil {
				return nil, fmt.Errorf("clip %s track %d (%s): %w", c.ID, i+1, t.Property, err)
			}
		}
	}
	root, ok := clips[d.Root]
	if !ok {
		return nil, fmt.Errorf("missing root clip %q", d.Root)
	}
	// Count the expanded graph with memoization, including unused clips.
	// This prevents a small acyclic fan-out from allocating unbounded keys.
	state := map[string]int{}
	var visit func(Clip) (int, error)
	visit = func(c Clip) (int, error) {
		if n, ok := state[c.ID]; ok {
			if n < 0 {
				return 0, fmt.Errorf("cycle at clip %q", c.ID)
			}
			return n, nil
		}
		state[c.ID] = -1
		count := 1
		for _, t := range c.Tracks {
			count += len(t.Keys)
		}
		for _, ch := range c.Children {
			child, ok := clips[ch.Clip]
			if !ok {
				return 0, fmt.Errorf("missing nested clip %q", ch.Clip)
			}
			n, err := visit(child)
			if err != nil {
				return 0, err
			}
			if ch.Target != "" && !validID(ch.Target) || !validSpeed(ch.Speed) || !(ch.Start >= 0 && ch.Start+child.Duration/(ch.Speed*child.Speed) <= c.Duration+1e-9) {
				return 0, fmt.Errorf("invalid target, start or speed for %q inside %q", ch.Clip, c.ID)
			}
			count += n
		}
		if count > maxKeys {
			return 0, errors.New("expanded sequence exceeds the clip and key limit")
		}
		state[c.ID] = count
		return count, nil
	}
	for _, c := range d.Clips {
		if _, err := visit(c); err != nil {
			return nil, err
		}
	}
	p := &Program{Root: root}
	index := map[[2]string]int{}
	var expand func(Clip, string, float64, float64) error
	expand = func(c Clip, self string, offset, speed float64) error {
		if !(speed > 0) || math.IsInf(speed, 0) {
			return errors.New("combined playback speed outside range")
		}
		for _, t := range c.Tracks {
			if t.Target == "" {
				t.Target = self
			}
			t.Keys = slices.Clone(t.Keys)
			for i := range t.Keys {
				k := &t.Keys[i]
				k.Time = min(root.Duration, offset+k.Time/speed)
				if i > 0 && k.Time <= t.Keys[i-1].Time {
					return errors.New("nested key times lost precision")
				}
				k.Value, _ = normalize(k.Value)
				if IsEvent(t.Property) {
					p.cues = append(p.cues, Cue{k.Time, Sample{t.Target, t.Property, k.Value}})
				}
			}
			p.Tracks = append(p.Tracks, t)
			if IsEvent(t.Property) {
				continue
			}
			id := [2]string{t.Target, t.Property}
			i, exists := index[id]
			if !exists {
				i = len(p.channels)
				index[id] = i
				p.channels = append(p.channels, nil)
			}
			p.channels[i] = append(p.channels[i], t)
		}
		for _, ch := range c.Children {
			child := clips[ch.Clip]
			if err := expand(child, cmp.Or(ch.Target, self), offset+ch.Start/speed, speed*ch.Speed*child.Speed); err != nil {
				return err
			}
		}
		return nil
	}
	if err := expand(root, "", 0, 1); err != nil {
		return nil, err
	}
	for _, channel := range p.channels {
		slices.SortStableFunc(channel, func(a, b Track) int { return cmp.Compare(a.Keys[0].Time, b.Keys[0].Time) })
		for i := 1; i < len(channel); i++ {
			prev, cur := channel[i-1].Keys, channel[i].Keys
			if prev[len(prev)-1].Time > cur[0].Time || prev[0].Time == cur[0].Time {
				return nil, fmt.Errorf("overlapping tracks for %q property %q", channel[i].Target, channel[i].Property)
			}
		}
	}
	slices.SortStableFunc(p.cues, func(a, b Cue) int { return cmp.Compare(a.Time, b.Time) })
	return p, nil
}
