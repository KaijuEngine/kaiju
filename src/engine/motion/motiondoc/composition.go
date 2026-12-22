package motiondoc

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/engine/motion"
)

// Version is the current .kmotion schema. Unversioned Motion drawings
// continue to use their original, less restrictive identity rules.
const Version = 1

// Composition holds a built drawing and its resolved timing information.
// Events are sorted by time, preserving authored order at a shared instant.
// Sampling and seeking the canvas never dispatch gameplay events.
type Composition struct {
	Canvas     *motion.Canvas
	FPS        float64
	Moments    map[string]float64
	Events     []Event
	Parameters map[string]any
}

type Event struct {
	ID   string
	Time float64
}

// FrameTime returns absolute seconds, without clamping or accumulating ticks.
func (c *Composition) FrameTime(frame int) float64 { return float64(frame) / c.FPS }

// Compile binds a source document without changing its defaults. The optional
// image predicate works as in BuildWithImages. No frame script is executed.
func (d Document) Compile(overrides map[string]any, accept func(string) bool) (*Composition, error) {
	var c *Composition
	var err error
	if _, versioned := d["version"]; versioned {
		d, c, err = d.resolve(overrides)
		if err != nil {
			return nil, err
		}
	} else {
		o := read(map[string]any(d))
		c = &Composition{FPS: 60, Parameters: o.parameters()}
		for name, value := range overrides {
			if _, ok := c.Parameters[name]; !ok {
				return nil, fmt.Errorf("unknown parameter %q", name)
			}
			c.Parameters[name] = o.numeric(name, value, -1e6, 1e6, false)
		}
		if o.err != nil {
			return nil, o.err
		}
		d = o.fields
	}
	if err := c.build(d, accept); err != nil {
		return nil, err
	}
	return c, nil
}

// Validate against the effective duration after lowering all timing and
// expanding links. Without an explicit hold this is the last track end.
func (c *Composition) build(d Document, accept func(string) bool) error {
	canvas, err := buildResolved(d, c.Parameters, accept)
	if err != nil {
		return err
	}
	if err := c.validateDuration(canvas.Duration()); err != nil {
		return err
	}
	c.Canvas = canvas
	return nil
}

func (c *Composition) validateDuration(end float64) error {
	for id, at := range c.Moments {
		if at > math.Nextafter(end, math.Inf(1)) {
			return fmt.Errorf("moment %q after duration %g", id, end)
		}
		c.Moments[id] = min(at, end)
	}
	for i, event := range c.Events {
		if event.Time > math.Nextafter(end, math.Inf(1)) {
			return fmt.Errorf("event %q after duration %g", event.ID, end)
		}
		c.Events[i].Time = min(event.Time, end)
	}
	return nil
}

// resolve lowers a v1 document to ordinary shapes and absolute Motion tracks.
// It returns a private tree so instance expansion can remap IDs in place.
func (d Document) resolve(overrides map[string]any) (Document, *Composition, error) {
	o := read(map[string]any(d))
	o.integer("version", Version, Version)
	if o.has("name") {
		o.str("name")
	}
	p := o.bindings(overrides)
	if o.err != nil {
		return nil, nil, o.err
	}
	raw, err := p.bind("", o.fields, 0)
	if err != nil {
		return nil, nil, err
	}
	fields, ok := raw.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("expected a motion document")
	}
	o.fields = fields
	c := &Composition{FPS: 60, Parameters: p.values, Moments: map[string]float64{}}
	if o.has("fps") {
		c.FPS = o.numeric("fps", o.take("fps"), 1, 240, false)
	}
	if err := c.timing(o); err != nil {
		return nil, nil, err
	}
	shapes := map[string]string{}
	if o.has("shapes") {
		items := o.list("shapes", maxShapes)
		if err := identifyShapes(items, shapes, 1); err != nil {
			return nil, nil, err
		}
		o.fields["shapes"] = items
	}
	if o.has("tracks") {
		list := o.list("tracks", maxTracks)
		ids := make(map[string]bool)
		for i, item := range list {
			t := read(item)
			id := t.identity()
			if ids[id] {
				t.fail("duplicate track id %q", id)
			}
			ids[id] = true
			target, _ := t.fields["target"].(string)
			if _, ok := shapes[target]; !ok {
				t.fail("unknown target %q", target)
			}
			c.anchor(t, shapes[target])
			if t.err != nil {
				return nil, nil, fmt.Errorf("tracks[%d]: %w", i+1, t.err)
			}
			list[i] = t.fields
		}
		o.fields["tracks"] = list
	}
	if o.err != nil {
		return nil, nil, o.err
	}
	return o.fields, c, nil
}

func (o *object) identity() string {
	id := o.str("id")
	if len(id) > 128 {
		o.fail("id exceeds 128 bytes")
	}
	if o.has("name") {
		o.str("name")
	}
	return id
}

// Remember text as authored after parameter binding. Non-text targets have
// an empty value and will still be checked by Shape.Animate.
func identifyShapes(items []any, shapes map[string]string, depth int) error {
	if len(items)+len(shapes) > maxShapes || depth > maxDepth && len(items) > 0 {
		return fmt.Errorf("exceeds %d shapes or %d nesting levels", maxShapes, maxDepth)
	}
	for i, item := range items {
		s := read(item)
		id := s.identity()
		if _, ok := shapes[id]; ok {
			s.fail("duplicate shape id %q", id)
		}
		if s.err != nil {
			return fmt.Errorf("shapes[%d]: %w", i+1, s.err)
		}
		shapes[id], _ = s.fields["text"].(string)
		delete(item.(map[string]any), "name")
		if children, ok := s.fields["children"].([]any); ok {
			if err := identifyShapes(children, shapes, depth+1); err != nil {
				return fmt.Errorf("group %q: %w", id, err)
			}
		}
	}
	return nil
}

func (c *Composition) timing(o *object) error {
	limit := float64(maxSeconds)
	if o.has("moments") {
		for i, raw := range o.list("moments", maxTracks) {
			m := read(raw)
			id := m.identity()
			if _, ok := c.Moments[id]; ok {
				m.fail("duplicate moment id %q", id)
			}
			c.Moments[id] = m.numeric("time", m.take("time"), 0, limit, false)
			if err := m.finish(); err != nil {
				return fmt.Errorf("moments[%d]: %w", i+1, err)
			}
		}
	}
	if o.has("events") {
		ids := make(map[string]bool)
		for i, raw := range o.list("events", maxTracks) {
			e := read(raw)
			id := e.identity()
			if ids[id] {
				e.fail("duplicate event id %q", id)
			}
			ids[id] = true
			var at float64
			if e.has("at") {
				at = c.moment(e, "at")
				if at < 0 || at > limit {
					e.fail("event time outside [0,%g]", limit)
				}
			} else {
				at = e.numeric("time", e.take("time"), 0, limit, false)
			}
			if err := e.finish(); err != nil {
				return fmt.Errorf("events[%d]: %w", i+1, err)
			}
			c.Events = append(c.Events, Event{id, at})
		}
		slices.SortStableFunc(c.Events, func(a, b Event) int { return cmp.Compare(a.Time, b.Time) })
	}
	// A fixed duration also applies during reference discovery, before
	// linked tracks are available to infer a duration.
	if value, ok := o.fields["duration"]; ok {
		if end := o.numeric("duration", value, 0, maxSeconds, false); end > 0 {
			if err := c.validateDuration(end); err != nil {
				return err
			}
		}
	}
	return o.err
}

func (c *Composition) moment(o *object, key string) float64 {
	id := o.str(key)
	at, ok := c.Moments[id]
	if !ok {
		o.fail("unknown moment %q", id)
	}
	if o.has("offset") {
		at += o.numeric("offset", o.take("offset"), -maxSeconds, maxSeconds, false)
	}
	return at
}

// A spread spans the first to last unit's start. Its end anchor includes
// the final unit's duration. A single unit has no stagger.
func textGaps(text string, unit any) float64 {
	// Same unit convention as motion.Shape.lastUnit.
	units := 0
	switch unit {
	case "glyph":
		for _, r := range text {
			if r != ' ' && r != '\t' && r != '\r' && r != '\n' {
				units++
			}
		}
	case "word":
		for range strings.FieldsSeq(text) {
			units++
		}
	}
	return float64(max(0, units-1))
}

func (c *Composition) anchor(t *object, text string) {
	if !t.has("startAt") && !t.has("endAt") && !t.has("spread") {
		return
	}
	gaps := textGaps(text, t.fields["unit"])
	if t.has("spread") {
		if !t.has("unit") || t.has("stagger") {
			t.fail("spread requires a text unit and cannot be combined with stagger")
			return
		}
		spread := t.seconds("spread")
		if gaps > 0 {
			t.fields["stagger"] = spread / gaps
		}
	}
	if !t.has("startAt") && !t.has("endAt") {
		return
	}
	if t.has("start") || t.has("startAt") && t.has("endAt") {
		t.fail("choose only one of start, startAt or endAt")
		return
	}
	if t.has("startAt") {
		t.fields["start"] = c.moment(t, "startAt")
		return
	}
	var duration float64
	if keys, ok := t.fields["keyframes"].([]any); ok && len(keys) > 0 {
		last, _ := keys[len(keys)-1].(map[string]any)
		duration = t.numeric("time", last["time"], 0, maxSeconds, false)
	} else {
		duration = t.numeric("duration", t.fields["duration"], 0, maxSeconds, false)
	}
	if v, ok := t.fields["stagger"]; ok {
		duration += gaps * t.numeric("stagger", v, 0, maxSeconds, false)
	}
	start := c.moment(t, "endAt") - duration
	// Decimal sums such as 0.1 + 0.2 may exceed 0.3 by one ULP.
	if start < 0 && start >= math.Nextafter(duration, 0)-duration {
		start = 0
	}
	t.fields["start"] = start
}
