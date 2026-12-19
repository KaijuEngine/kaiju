// Package animation compiles .kanim assets into immutable, random-access
// curves and cue schedules shared by authoring tools and game playback.
// Binding a channel to a particular entity is the player's responsibility.
package animation

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	Version     = 1
	MaxDuration = 86400
	MaxKeys     = 65536 // across the whole clip
	MaxCues     = 4096
)

// Clip uses seconds throughout. FPS is the author's frame grid and never
// quantizes sampling. Duration may extend beyond the final key.
type Clip struct {
	Version  int      `json:"version"`
	Name     string   `json:"name"`
	Duration float64  `json:"duration"`
	FPS      float64  `json:"fps"`
	Tracks   []Track  `json:"tracks,omitempty"`
	Cues     []Cue    `json:"cues,omitempty"`
	Markers  []Marker `json:"markers,omitempty"`
	Checks   []Check  `json:"checks,omitempty"`
}

// Track owns one scalar channel. An empty target is the player entity.
// An empty component selects a transform property. Relative position and
// Euler rotation are offsets from the reference pose, scale is a ratio.
type Track struct {
	Target    string `json:"target,omitempty"`
	Component string `json:"component,omitempty"`
	Property  string `json:"property"`
	Axis      string `json:"axis,omitempty"`
	Mode      string `json:"mode,omitempty"`
	Keys      []Key  `json:"keys"`
	Protected bool   `json:"protected,omitempty,omitzero"`
}

// Interpolation controls the outgoing segment. In and Out are derivatives
// in units per second on either side of a cubic key.
type Key struct {
	Time          float64 `json:"time"`
	Value         float64 `json:"value"`
	Interpolation string  `json:"interpolation,omitempty"`
	In            float64 `json:"in,omitempty,omitzero"`
	Out           float64 `json:"out,omitempty,omitzero"`
	Protected     bool    `json:"protected,omitempty,omitzero"`
}

type Marker struct {
	Name      string  `json:"name"`
	Time      float64 `json:"time"`
	Protected bool    `json:"protected,omitempty,omitzero"`
}

// Cue invokes an explicitly exposed component event on forward crossings.
// Reverse opts into reverse crossings as well. Args retain their JSON types
// until the component binding validates them against the method signature.
type Cue struct {
	Time      float64           `json:"time"`
	Target    string            `json:"target,omitempty"`
	Component string            `json:"component"`
	Event     string            `json:"event"`
	Args      []json.RawMessage `json:"args,omitempty"`
	Reverse   bool              `json:"reverse,omitempty,omitzero"`
	Marker    string            `json:"marker,omitempty"`
	Crossing  *Crossing         `json:"crossing,omitempty"`
	Offset    float64           `json:"offset,omitempty,omitzero"`
}

type Plan struct {
	clip     Clip
	curves   []curve
	schedule schedule
}

// Clip returns an editable copy. Track and cue indices are stable relative
// to the submitted document even when cues are authored out of time order.
func (p *Plan) Clip() Clip { return p.clip.clone() }

func (c Clip) clone() Clip {
	c.Markers = slices.Clone(c.Markers)
	c.Checks = slices.Clone(c.Checks)
	c.Tracks = slices.Clone(c.Tracks)
	for i, t := range c.Tracks {
		c.Tracks[i].Keys = slices.Clone(t.Keys)
	}
	c.Cues = slices.Clone(c.Cues)
	for i, q := range c.Cues {
		if q.Crossing != nil {
			x := *q.Crossing
			c.Cues[i].Crossing = &x
		}
		c.Cues[i].Args = slices.Clone(q.Args)
		for j, arg := range q.Args {
			c.Cues[i].Args[j] = slices.Clone(arg)
		}
	}
	return c
}

// Explicit nulls, duplicate names and unknown fields are usually mistakes.
// Missing time/value fields must be distinguishable from authored zeroes.
var decodeOptions = jsonv2.JoinOptions(jsonv2.RejectUnknownMembers(true),
	jsonv2.WithUnmarshalers(jsonv2.JoinUnmarshalers(
		jsonv2.UnmarshalFromFunc(func(d *jsontext.Decoder, _ any) error {
			if d.PeekKind() == 'n' {
				return errors.New("null is not an animation value")
			}
			return errors.ErrUnsupported
		}),
		jsonv2.UnmarshalFromFunc(func(d *jsontext.Decoder, k *Key) error {
			type wire Key
			k.Time, k.Value = math.NaN(), math.NaN()
			return jsonv2.UnmarshalDecode(d, (*wire)(k))
		}),
		jsonv2.UnmarshalFromFunc(func(d *jsontext.Decoder, m *Marker) error {
			type wire Marker
			m.Time = math.NaN()
			return jsonv2.UnmarshalDecode(d, (*wire)(m))
		}),
		jsonv2.UnmarshalFromFunc(func(d *jsontext.Decoder, q *Cue) error {
			type wire Cue
			q.Time = math.NaN()
			return jsonv2.UnmarshalDecode(d, (*wire)(q))
		}),
		jsonv2.UnmarshalFromFunc(func(d *jsontext.Decoder, x *Crossing) error {
			type wire Crossing
			x.Value = math.NaN()
			return jsonv2.UnmarshalDecode(d, (*wire)(x))
		}),
	)))

func Decode(data []byte) (*Plan, error) {
	var c Clip
	if err := jsonv2.Unmarshal(data, &c, decodeOptions); err != nil {
		return nil, fmt.Errorf("animation: %w", err)
	}
	return compile(c)
}

// NormalizeTarget reserves self for the entity that owns the player.
func NormalizeTarget(name string) string {
	if strings.EqualFold(name, "self") {
		return ""
	}
	return name
}

func validName(s string) bool {
	return len(s) > 0 && len(s) <= 256 && utf8.ValidString(s) && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "\x00\r\n\t")
}

// Compile validates and snapshots an editable clip. It never modifies source.
func Compile(c Clip) (*Plan, error) {
	return compile(c.clone())
}

func compile(c Clip) (*Plan, error) {
	if c.Version == 0 {
		c.Version = Version
	}
	if c.Version != Version {
		return nil, fmt.Errorf("unsupported animation version %d", c.Version)
	}
	if !validName(c.Name) {
		return nil, errors.New("animation needs a name of 1 to 256 bytes without surrounding whitespace")
	}
	if !(c.Duration > 0 && c.Duration <= MaxDuration) {
		return nil, fmt.Errorf("animation duration must be positive and at most %d seconds", MaxDuration)
	}
	if c.FPS == 0 {
		c.FPS = 60
	}
	if !(c.FPS > 0 && c.FPS <= 1000) {
		return nil, errors.New("animation fps must be positive and at most 1000")
	}
	if len(c.Tracks) > 4096 || len(c.Cues) > MaxCues || len(c.Markers) > 4096 {
		return nil, errors.New("animation supports at most 4096 tracks, 4096 cues and 4096 markers")
	}
	p := &Plan{curves: make([]curve, len(c.Tracks))}
	seen := make(map[[4]string]int)
	total := 0
	for i := range c.Tracks {
		t := &c.Tracks[i]
		total += len(t.Keys)
		if total > MaxKeys {
			return nil, fmt.Errorf("animation supports at most %d keys", MaxKeys)
		}
		if err := t.normalize(); err != nil {
			return nil, fmt.Errorf("tracks[%d]: %w", i, err)
		}
		id := [4]string{t.Target, t.Component, t.Property, t.Axis}
		if j, ok := seen[id]; ok {
			return nil, fmt.Errorf("tracks[%d] and tracks[%d] address the same channel", j, i)
		}
		seen[id] = i
		if err := p.curves[i].compile(t, c.Duration); err != nil {
			return nil, fmt.Errorf("tracks[%d]: %w", i, err)
		}
	}
	names := make(map[string]float64)
	for i, m := range c.Markers {
		_, used := names[m.Name]
		if !validName(m.Name) || used || !(m.Time >= 0 && m.Time <= c.Duration) {
			return nil, fmt.Errorf("markers[%d] requires a unique name and time within the clip", i)
		}
		names[m.Name] = m.Time
	}
	if err := validateChecks(&c); err != nil {
		return nil, err
	}
	if err := p.resolveCues(&c, names, seen); err != nil {
		return nil, err
	}
	for i := range c.Cues {
		q := &c.Cues[i]
		q.Target = NormalizeTarget(q.Target)
		if !(q.Time >= 0 && q.Time <= c.Duration) || q.Target != "" && !validName(q.Target) || !validName(q.Component) || !validName(q.Event) {
			return nil, fmt.Errorf("cues[%d] requires a valid target, component, event and time within the clip", i)
		}
		for j, arg := range q.Args {
			if !jsontext.Value(arg).IsValid() || jsontext.Value(arg).Kind() == 'n' {
				return nil, fmt.Errorf("cues[%d].args[%d] requires a non-null JSON value", i, j)
			}
		}
	}
	p.clip = c
	p.schedule.compile(c)
	return p, nil
}

func (t *Track) normalize() error {
	t.Target = NormalizeTarget(t.Target)
	if t.Target != "" && !validName(t.Target) {
		return errors.New("invalid target")
	}
	if t.Component == "" {
		if t.Property != "position" && t.Property != "rotation" && t.Property != "scale" {
			return errors.New("transform property must be position, rotation or scale")
		}
		if len(t.Axis) != 1 || !strings.Contains("xyz", t.Axis) {
			return errors.New("transform axis must be x, y or z")
		}
		if t.Mode == "" {
			t.Mode = "relative"
		}
		if t.Mode != "relative" && t.Mode != "absolute" {
			return errors.New("transform mode must be relative or absolute")
		}
	} else {
		if !validName(t.Component) || !validName(t.Property) {
			return errors.New("invalid component or property")
		}
		if t.Axis != "" && (len(t.Axis) != 1 || !strings.Contains("xyzwrgba", t.Axis)) {
			return errors.New("component axis must be empty or one of xyzw or rgba")
		}
		if t.Mode != "" && t.Mode != "absolute" {
			return errors.New("component properties require absolute mode")
		}
		t.Mode = "absolute"
	}
	return nil
}
