package motiondoc

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/engine/systems/animation"
)

// Playback is an independent, host-driven instance of a Motion asset.
// Control it on the host thread and Close it before shutting down the host.
// Its embedded player is advanced automatically, including on a headless host.
type Playback struct {
	motion.Player
	host                 *engine.Host
	cancel               func()
	documents            map[string]cachedSource
	composition          *Composition
	bindings             map[string]*parameterBinding
	schedule             *animation.EventSchedule
	callbacks            map[string]func()
	output               *motion.Output
	active, dirty, fresh bool
	last                 float64
	width, height        int
	err                  error
}

var errClosed = errors.New("motion: playback closed")

// NewPlayback loads a .kmotion by Content ID. The first pose is drawn on the
// next simulation step. Play to advance, or Seek to drive it interactively.
func NewPlayback(h *engine.Host, id string, overrides map[string]any) (*Playback, error) {
	if h == nil || h.AssetDatabase() == nil || !assetID(id) {
		return nil, errors.New("motion: expected a host with a database and Content ID")
	}
	data, err := h.AssetDatabase().Read(id)
	if err != nil {
		return nil, err
	}
	p := &Playback{host: h, documents: make(map[string]cachedSource), active: true, fresh: true}
	if err := p.compile(data, overrides); err != nil {
		return nil, err
	}
	p.Player = p.composition.Canvas.Player()
	p.cancel = h.AddPoseFollower(p.tick)
	return p, nil
}

func (p *Playback) compile(data []byte, values map[string]any) error {
	l := assetLoader{db: p.host.AssetDatabase(), documents: p.documents}
	c, err := l.compile(data, values)
	if err != nil {
		return err
	}
	d := c.Canvas.Duration()
	var clock *animation.EventSchedule
	if len(c.Events) > 0 && d > 0 {
		times := make([]float64, len(c.Events))
		for i, e := range c.Events {
			times[i] = e.Time
		}
		clock, err = animation.NewEventSchedule(d, times)
		if err != nil {
			c.Canvas.Close()
			return err
		}
	}
	if old := p.composition; old != nil {
		c.Canvas.ReuseRenderer(old.Canvas)
		old.Canvas.Close()
		if p.Player.Duration != d {
			t := p.Time()
			p.Player.Duration = d
			p.Player.Seek(t)
			if d == 0 {
				p.Pause()
			}
		}
	}
	p.composition, p.schedule = c, clock
	p.bindings = parameterBindings(p.documents[""].doc, c.Canvas)
	p.dirty = true
	return nil
}

// Parameters returns a copy of all effective values, including defaults.
func (p *Playback) Parameters() map[string]any {
	if p.composition == nil {
		return nil
	}
	return maps.Clone(p.composition.Parameters)
}

func (p *Playback) Duration() float64 { return p.Player.Duration }
func (p *Playback) SeekFrame(n int) {
	if p.composition != nil {
		p.Seek(p.composition.FrameTime(n))
	}
}

// Restart plays from the first frame, or the end for a negative Speed.
func (p *Playback) Restart() {
	if p.Speed < 0 {
		p.Seek(p.Duration())
	} else {
		p.Seek(0)
	}
	p.fresh = true
	p.Play()
}

func (p *Playback) SetSpeed(speed float64) error {
	if !(speed >= -1000 && speed <= 1000) || speed == 0 {
		return errors.New("motion: expected a nonzero speed between -1000 and 1000")
	}
	p.Speed = speed
	return nil
}

func (p *Playback) SetLoop(loop bool) { p.Loop = loop }
func (p *Playback) SetPingPong(pingPong bool) {
	if !pingPong && p.PingPong {
		p.Seek(p.Time())
	}
	p.PingPong = pingPong
}

// OnEvent sets one callback per declared event. Pass nil to unsubscribe.
// Seek and SeekFrame are silent. Fresh forward playback includes events at
// zero, reverse includes events at the end. Each step dispatches its crossed
// events in travel order after advancing the player, before drawing.
func (p *Playback) OnEvent(id string, fn func()) error {
	if p.cancel == nil {
		return errClosed
	}
	for _, e := range p.composition.Events {
		if e.ID != id {
			continue
		}
		if fn == nil {
			delete(p.callbacks, id)
			return nil
		}
		if p.callbacks == nil {
			p.callbacks = make(map[string]func())
		}
		p.callbacks[id] = fn
		return nil
	}
	return fmt.Errorf("motion: unknown event %q", id)
}

func (p *Playback) advance(dt float64) error {
	if !p.Playing || !(dt > 0) {
		return nil
	}
	before := p.Player
	from, to := p.AdvanceRange(dt)
	fresh := p.fresh
	p.fresh = false
	if p.schedule == nil || len(p.callbacks) == 0 {
		return nil
	}
	// A callback may rebind the composition, deactivate or close playback.
	// Keep this interval's schedule and event indices together.
	events, clock := p.composition.Events, p.schedule
	notify := func(i int) {
		if fn := p.callbacks[events[i].ID]; fn != nil && p.active {
			fn()
		}
	}
	start := fresh && (from == 0 && before.Speed > 0 || from == before.Duration && before.Speed < 0)
	notifyStart := func() {
		start = false
		for i, e := range events {
			if e.Time == from {
				notify(i)
			}
		}
	}
	mode := "once"
	if before.PingPong {
		mode = "pingpong"
	} else if before.Loop {
		mode = "loop"
	}
	// The clock checks its crossing budget before visiting any events.
	// Defer the fresh-start notification until that check succeeds too.
	err := clock.Crossings(from, to, mode, func(i int) {
		if start {
			notifyStart()
		}
		notify(i)
	})
	if err != nil {
		p.Player, p.fresh = before, fresh
		return err
	}
	if start {
		notifyStart()
	}
	return nil
}

// SetActive suspends rendering and advancement without changing the play state.
func (p *Playback) SetActive(active bool) {
	if p.cancel == nil || p.active == active {
		return
	}
	p.active, p.dirty = active, true
	if !active {
		p.hide()
	}
}

func (p *Playback) hide() {
	if p.output != nil {
		p.output.Hide()
	} else {
		p.composition.Canvas.Hide()
	}
}

// RenderToTexture redirects subsequent frames to an isolated GPU texture.
// Playback owns the output. Calling again resizes it. RenderToScreen or Close
// releases it, so consumers must release their bindings as well.
func (p *Playback) RenderToTexture(width, height int) (*motion.Output, error) {
	if p.cancel == nil {
		return nil, errClosed
	}
	if p.output != nil {
		if err := p.output.Resize(width, height); err != nil {
			return nil, err
		}
	} else {
		o, err := motion.NewOutput(p.host, width, height)
		if err != nil {
			return nil, err
		}
		p.composition.Canvas.Hide()
		p.output = o
	}
	p.dirty = true
	return p.output, nil
}

func (p *Playback) RenderToScreen() {
	if o := p.output; o != nil {
		p.output = nil
		p.dirty = true
		o.Close()
	}
}

// Err reports the last asynchronous playback error. A failed frame pauses
// playback. Successful drawing clears the error.
func (p *Playback) Err() error { return p.err }

func (p *Playback) tick(dt float64) {
	if !p.active {
		return
	}
	// A failing procedural frame can exhaust its whole evaluation budget.
	// Wait for a new pose, edit, or explicit resume before retrying it.
	if p.err != nil && !p.Playing && !p.dirty && p.last == p.Time() {
		return
	}
	err := p.advance(dt)
	if err == nil && p.active && p.host.HasRenderer() {
		err = p.draw()
	}
	if err != nil && p.active {
		p.Pause()
		p.hide()
		if p.err == nil {
			slog.Error("playing Motion asset", "error", err)
		}
		p.err = err
		p.last, p.dirty = p.Time(), false
	}
}

func (p *Playback) draw() error {
	o := p.output
	if o != nil {
		changed, err := o.Refresh()
		if err != nil {
			return err
		}
		if !p.active || p.output != o {
			return nil
		}
		p.dirty = p.dirty || changed
	} else {
		w, h := p.host.Window.Width(), p.host.Window.Height()
		if w <= 0 || h <= 0 {
			return nil
		}
		p.dirty = p.dirty || w != p.width || h != p.height
		p.width, p.height = w, h
	}
	t := p.Time()
	if !p.dirty && p.last == t {
		return nil
	}
	p.last, p.dirty = t, false
	var err error
	if o != nil {
		err = o.DrawAt(p.composition.Canvas, t)
	} else {
		err = p.composition.Canvas.DrawAt(p.host, t)
	}
	if err == nil {
		p.err = nil
	}
	return err
}

func (p *Playback) Close() {
	if p.cancel == nil {
		return
	}
	p.cancel()
	p.cancel = nil
	p.active = false
	p.Pause()
	p.RenderToScreen()
	p.composition.Canvas.Close()
	p.host, p.composition, p.schedule = nil, nil, nil
	p.documents, p.bindings, p.callbacks = nil, nil, nil
}
