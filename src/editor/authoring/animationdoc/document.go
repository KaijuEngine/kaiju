// Package animationdoc implements the Animation workspace edit protocol.
// Snapshots are immutable. The UI and automation borrow read-only views.
package animationdoc

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/engine/systems/animation"
)

// State belongs to the editing session. It never changes shipped playback.
type State struct {
	Locked bool `json:"locked"`
	Muted  bool `json:"muted"`
	Solo   bool `json:"solo"`
}

type Op struct {
	Op        string           `json:"op"`
	Track     int              `json:"track"`
	Channel   animation.Track  `json:"channel"`
	Key       animation.Key    `json:"key"`
	Marker    animation.Marker `json:"marker"`
	Cue       animation.Cue    `json:"cue"`
	Index     int              `json:"index"`
	State     State            `json:"state"`
	From      float64          `json:"from"`
	To        float64          `json:"to"`
	Offset    float64          `json:"offset"`
	Factor    float64          `json:"factor"`
	Tracks    []int            `json:"tracks"`
	KeyTimes  KeyTimes         `json:"-"` // transient selection after paste
	Name      string           `json:"name"`
	Duration  float64          `json:"duration"`
	FPS       float64          `json:"fps"`
	Recipe    string           `json:"recipe"`
	Amount    float64          `json:"amount"`
	Kind      string           `json:"kind"`
	Protected bool             `json:"protected"`
	Check     animation.Check  `json:"check"`
}

type snapshot struct {
	plan     *animation.Plan
	clip     animation.Clip
	states   []State
	solo     bool
	data     []byte
	revision string
}

type Document struct {
	Variants Variants
	history  []snapshot
	pos      int
	saved    []byte
}

// Large clips keep fewer undo steps. Every retained version also owns the
// compiled curves and two editable/sampling views of the keys.
const historyBytes = 32 << 20

func freeze(p *animation.Plan, states []State) snapshot {
	c := p.Clip()
	if states == nil {
		states = make([]State, len(c.Tracks))
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	data = append(data, '\n')
	flags, _ := json.Marshal(states)
	hash := sha256.New()
	hash.Write(data)
	hash.Write(flags)
	return snapshot{p, c, states, slices.ContainsFunc(states, func(s State) bool { return s.Solo }), data, fmt.Sprintf("%x", hash.Sum(nil))}
}

func New(data []byte) (*Document, error) {
	p, err := animation.Decode(data)
	if err != nil {
		return nil, err
	}
	s := freeze(p, nil)
	return &Document{history: []snapshot{s}, saved: s.data}, nil
}
func NewDraft(c animation.Clip) (*Document, error) {
	p, err := animation.Compile(c)
	if err != nil {
		return nil, err
	}
	return &Document{history: []snapshot{freeze(p, nil)}}, nil
}
func (d *Document) Clone() *Document      { v := *d; v.history = slices.Clone(d.history); return &v }
func (d *Document) Clip() animation.Clip  { return d.history[d.pos].clip }
func (d *Document) Plan() *animation.Plan { return d.history[d.pos].plan }
func (d *Document) Revision() string      { return d.history[d.pos].revision }
func (d *Document) Data() []byte          { return d.history[d.pos].data }
func (d *Document) Dirty() bool           { return !bytes.Equal(d.saved, d.Data()) }
func (d *Document) MarkSaved()            { d.saved = d.Data() }
func (d *Document) CanUndo() bool         { return d.pos > 0 }
func (d *Document) CanRedo() bool         { return d.pos+1 < len(d.history) }
func (d *Document) Undo() bool {
	if !d.CanUndo() {
		return false
	}
	d.pos--
	return true
}
func (d *Document) Redo() bool {
	if !d.CanRedo() {
		return false
	}
	d.pos++
	return true
}
func (d *Document) State(i int) State { return d.history[d.pos].states[i] }
func (d *Document) Enabled(i int) bool {
	s := d.State(i)
	return !s.Muted && (!d.history[d.pos].solo || s.Solo)
}

func (d *Document) Apply(ops ...Op) error {
	p, states, err := d.prepare(ops)
	if err != nil {
		return err
	}
	return d.commit(freeze(p, states))
}

// Preview validates exactly the same edits as Apply without encoding a snapshot
// or changing document state while the pointer moves.
func (d *Document) Preview(ops ...Op) (*animation.Plan, error) {
	p, _, err := d.prepare(ops)
	return p, err
}

func (d *Document) prepare(ops []Op) (*animation.Plan, []State, error) {
	c := d.Plan().Clip()
	states := slices.Clone(d.history[d.pos].states)
	for i, o := range ops {
		if err := o.apply(&c, &states); err != nil {
			return nil, nil, fmt.Errorf("edit %d (%s): %w", i+1, o.Op, err)
		}
		// Duplication can multiply the draft repeatedly within a single
		// transaction. Enforce runtime limits before expanding it again.
		if o.Op == "duplicate" || o.Op == "recipe" {
			count := 0
			for _, track := range c.Tracks {
				count += len(track.Keys)
			}
			if count > animation.MaxKeys || len(c.Cues) > animation.MaxCues || len(c.Markers) > 4096 {
				return nil, nil, fmt.Errorf("edit %d: %s exceeds clip limits", i+1, o.Op)
			}
		}
	}
	p, err := animation.Compile(c)
	return p, states, err
}

func (d *Document) commit(s snapshot) error {
	if s.revision == d.Revision() {
		return nil
	}
	clear(d.history[d.pos+1:])
	d.history = append(d.history[:d.pos+1], s)
	total := len(s.data)
	first := len(d.history) - 1
	for first > 0 && len(d.history)-first < 64 {
		total += len(d.history[first-1].data)
		if total > historyBytes && first < len(d.history)-1 {
			break
		}
		first--
	}
	d.history = slices.Delete(d.history, 0, first)
	d.pos = len(d.history) - 1
	return nil
}

func same(a, b float64) bool       { return math.Abs(a-b) < 1e-9 }
func order(a, b animation.Key) int { return cmp.Compare(a.Time, b.Time) }

func (o Op) apply(c *animation.Clip, states *[]State) error {
	switch o.Op {
	case "recipe":
		return o.recipe(c, *states)
	case "retime":
		return o.retimeMarker(c, *states)
	case "protect":
		return o.protect(c, *states)
	case "check", "removeCheck":
		if o.Op == "check" && o.Index == -1 {
			c.Checks = append(c.Checks, o.Check)
			return nil
		}
		if o.Index < 0 || o.Index >= len(c.Checks) {
			return fmt.Errorf("unknown check %d", o.Index)
		}
		if o.Op == "check" {
			c.Checks[o.Index] = o.Check
		} else {
			c.Checks = slices.Delete(c.Checks, o.Index, o.Index+1)
		}
		return nil
	case "settings":
		if o.Name != "" {
			c.Name = o.Name
		}
		if o.Duration != 0 {
			c.Duration = o.Duration
		}
		if o.FPS != 0 {
			c.FPS = o.FPS
		}
		return nil
	case "marker", "removeMarker":
		if o.Op == "marker" && o.Index == -1 {
			c.Markers = append(c.Markers, o.Marker)
			return nil
		}
		if o.Index < 0 || o.Index >= len(c.Markers) {
			return fmt.Errorf("unknown marker %d", o.Index)
		}
		old := c.Markers[o.Index]
		if old.Protected {
			return fmt.Errorf("marker %q is protected", old.Name)
		}
		if o.Op == "marker" {
			if old.Name != o.Marker.Name {
				for i := range c.Cues {
					if c.Cues[i].Marker == old.Name {
						c.Cues[i].Marker = o.Marker.Name
					}
				}
				for i := range c.Checks {
					if c.Checks[i].Marker == old.Name {
						c.Checks[i].Marker = o.Marker.Name
					}
				}
			}
			c.Markers[o.Index] = o.Marker
		} else {
			c.Markers = slices.Delete(c.Markers, o.Index, o.Index+1)
		}
		return nil
	case "cue", "removeCue":
		if o.Op == "cue" && o.Index == -1 {
			c.Cues = append(c.Cues, o.Cue)
			return nil
		}
		if o.Index < 0 || o.Index >= len(c.Cues) {
			return fmt.Errorf("unknown cue %d", o.Index)
		}
		if o.Op == "cue" {
			c.Cues[o.Index] = o.Cue
		} else {
			c.Cues = slices.Delete(c.Cues, o.Index, o.Index+1)
		}
		return nil
	case "move", "duplicate", "delete", "stretch", "ripple":
		return o.retime(c, states)
	}
	i := o.Track
	if i == -1 && o.Op == "key" {
		ch := o.Channel
		ch.Target = animation.NormalizeTarget(ch.Target)
		i = slices.IndexFunc(c.Tracks, func(t animation.Track) bool {
			return ch.Target == t.Target && ch.Component == t.Component && ch.Property == t.Property && ch.Axis == t.Axis
		})
		if i < 0 {
			ch.Keys = []animation.Key{o.Key}
			c.Tracks = append(c.Tracks, ch)
			*states = append(*states, State{})
			return nil
		}
	}
	if i < 0 || i >= len(c.Tracks) {
		return fmt.Errorf("unknown track %d", i)
	}
	if o.Op == "state" {
		(*states)[i] = o.State
		return nil
	}
	if (*states)[i].Locked {
		return fmt.Errorf("track %d is locked", i)
	}
	t := &c.Tracks[i]
	if t.Protected {
		return fmt.Errorf("track %d is protected", i)
	}
	switch o.Op {
	case "track":
		if err := checkKeys(*t, o.Channel); err != nil {
			return err
		}
		*t = o.Channel
		t.Keys = slices.Clone(t.Keys)
	case "key":
		j := slices.IndexFunc(t.Keys, func(k animation.Key) bool { return same(k.Time, o.Key.Time) })
		if j >= 0 {
			if t.Keys[j].Protected {
				return fmt.Errorf("key %d is protected", j)
			}
			t.Keys[j] = o.Key
		} else {
			t.Keys = append(t.Keys, o.Key)
			slices.SortFunc(t.Keys, order)
		}
	case "removeKey":
		j := slices.IndexFunc(t.Keys, func(k animation.Key) bool { return same(k.Time, o.From) })
		if j < 0 {
			return fmt.Errorf("no key at %g", o.From)
		}
		if t.Keys[j].Protected {
			return fmt.Errorf("key %d is protected", j)
		}
		t.Keys = slices.Delete(t.Keys, j, j+1)
		if len(t.Keys) > 0 {
			return nil
		}
		fallthrough
	case "removeTrack":
		if err := checkKeys(*t, animation.Track{}); err != nil {
			return err
		}
		c.Tracks = slices.Delete(c.Tracks, i, i+1)
		*states = slices.Delete(*states, i, i+1)
	default:
		return fmt.Errorf("unknown animation operation %q", o.Op)
	}
	return nil
}

func (o Op) retime(c *animation.Clip, states *[]State) error {
	if !(o.From >= 0 && o.From <= c.Duration) || o.Op != "ripple" && !(o.To >= o.From && o.To <= c.Duration) || o.Op == "stretch" && !(o.Factor > 0) {
		return fmt.Errorf("invalid time range or stretch factor")
	}
	for _, i := range o.Tracks {
		if i < 0 || i >= len(c.Tracks) {
			return fmt.Errorf("unknown track %d", i)
		}
	}
	includes := func(x float64) bool { return x >= o.From-1e-9 && (o.Op == "ripple" || x <= o.To+1e-9) }
	shift := func(x float64) float64 {
		if o.Op == "stretch" {
			x = o.From + (x-o.From)*o.Factor
		}
		x += o.Offset
		if same(x, 0) {
			return 0
		}
		if same(x, c.Duration) {
			return c.Duration
		}
		return x
	}
	for i := len(c.Tracks) - 1; i >= 0; i-- {
		if o.Tracks != nil && !slices.Contains(o.Tracks, i) {
			continue
		}
		t := &c.Tracks[i]
		keys := make([]animation.Key, 0, len(t.Keys))
		for _, k := range t.Keys {
			if !includes(k.Time) || !o.KeyTimes.Contains(i, k.Time-o.From) {
				keys = append(keys, k)
				continue
			}
			if (*states)[i].Locked {
				return fmt.Errorf("track %d is locked", i)
			}
			if t.Protected || k.Protected {
				return fmt.Errorf("track %d or its key at %g is protected", i, k.Time)
			}
			switch o.Op {
			case "duplicate":
				keys = append(keys, k)
			case "delete":
				continue
			case "stretch":
				k.In /= o.Factor
				k.Out /= o.Factor
			}
			k.Time = shift(k.Time)
			keys = append(keys, k)
		}
		slices.SortFunc(keys, order)
		// Treat frame arithmetic (e.g. 0.1 + 0.2) like direct key
		// edits. Two keys at the same instant cannot be picked separately.
		for j := 1; j < len(keys); j++ {
			if same(keys[j-1].Time, keys[j].Time) {
				return fmt.Errorf("track %d already has a key at %.9g seconds", i, keys[j].Time)
			}
		}
		if len(keys) == 0 {
			c.Tracks = slices.Delete(c.Tracks, i, i+1)
			*states = slices.Delete(*states, i, i+1)
		} else {
			t.Keys = keys
		}
	}
	if o.Tracks == nil {
		markers := map[string]bool{}
		for _, m := range c.Markers {
			if includes(m.Time) {
				if m.Protected {
					return fmt.Errorf("marker %q is protected", m.Name)
				}
				markers[m.Name] = true
			}
		}
		if o.Op == "delete" {
			c.Cues = slices.DeleteFunc(c.Cues, func(q animation.Cue) bool { return markers[q.Marker] || !anchored(q) && includes(q.Time) })
			c.Markers = slices.DeleteFunc(c.Markers, func(m animation.Marker) bool { return includes(m.Time) })
		} else {
			for i, q := range c.Cues {
				if anchored(q) {
					if o.Op == "duplicate" && markers[q.Marker] {
						q.Marker += " copy"
						c.Cues = append(c.Cues, q)
					}
					continue
				}
				if includes(q.Time) {
					q.Time = shift(q.Time)
					if o.Op == "duplicate" {
						c.Cues = append(c.Cues, q)
					} else {
						c.Cues[i] = q
					}
				}
			}
			for i, m := range c.Markers {
				if includes(m.Time) {
					m.Time = shift(m.Time)
					if o.Op == "duplicate" {
						m.Name += " copy"
						c.Markers = append(c.Markers, m)
					} else {
						c.Markers[i] = m
					}
				}
			}
		}
	}
	return nil
}
