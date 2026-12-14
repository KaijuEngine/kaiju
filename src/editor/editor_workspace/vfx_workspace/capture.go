package vfx_workspace

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/engine/effects"
	"kaijuengine.com/vfx"
)

// PreviewCapture borrows the visible viewport, not the artist's simulation.
// Replaying a separate transport keeps even a partially completed scrub intact
// on cancellation. The editor thread owns this and all playback operations.
type PreviewCapture struct {
	w      *Workspace
	player transport
}

func (w *Workspace) BeginCapture(times []float64, solo []string, variation []byte) (*PreviewCapture, error) {
	if w.model == nil || w.editing() || w.capture != nil || w.original.preview != nil {
		return nil, errors.New("finish editing or comparing and return to the VFX preview before capturing")
	}
	effect, plan := w.model.Effect(), w.model.Plan()
	if variation != nil {
		e, p, err := vfx.DecodePlan(variation)
		if err != nil {
			return nil, err
		}
		effect, plan = &e, p
	}
	for _, t := range times {
		if err := (PreviewOptions{Time: &t, Solo: solo}).check(effect); err != nil {
			return nil, err
		}
	}
	next, err := effects.NewBudgeted(w.Host, plan, w.player.budget)
	if err != nil {
		return nil, err
	}
	c := w.beginCapture(next, plan, previewDuration(effect), solo)
	if variation == nil && len(w.player.parameters) != 0 {
		if err := c.SetParameters(w.player.parameters); err != nil {
			c.Close()
			return nil, err
		}
	}
	return c, nil
}

func (w *Workspace) beginCapture(next previewPlayback, plan *vfx.Plan, duration float64, solo []string) *PreviewCapture {
	c := &PreviewCapture{w: w}
	c.player.budget = w.player.budget
	c.player.install(next, plan, true)
	c.player.moving = w.player.moving
	if plan == w.model.Plan() {
		c.player.trigger = w.player.trigger
	}
	c.player.setDuration(duration)
	c.player.seek(w.player.seconds())
	if plan == w.model.Plan() && w.player.reversed {
		c.player.reverseWind()
	}
	if plan == w.model.Plan() && solo == nil {
		copy(c.player.filters, w.player.filters)
	} else {
		for i := range c.player.filters {
			c.player.filters[i].solo = slices.Contains(solo, c.player.plan.LayerName(i))
		}
	}
	c.player.applyVisibility()
	w.player.setVisible(false)
	w.capture = c
	return c
}

// SetMoving overrides the source path for this capture only.
func (c *PreviewCapture) SetMoving(moving bool) {
	c.player.setMoving(moving)
}

// SetTrigger overrides the preview's tick-zero event for this capture only.
func (c *PreviewCapture) SetTrigger(name string) error {
	if c.w.capture != c {
		return errors.New("VFX capture closed")
	}
	if name != "" && !c.player.plan.HasTrigger(name) {
		return fmt.Errorf("unknown VFX trigger %q", name)
	}
	c.player.setTrigger(name)
	return nil
}

// SetParameters replaces all overrides on the private capture playback.
func (c *PreviewCapture) SetParameters(values vfx.ParameterValues) error {
	if c.w.capture != c {
		return errors.New("VFX capture closed")
	}
	return c.player.setParameters(values)
}

// Sample requests a seek and reports progress without blocking the UI thread.
// An empty result means the next workspace update must advance the simulation.
func (c *PreviewCapture) Sample(at *float64) (map[string]any, error) {
	if c.w.capture != c || c.w.editing() {
		return nil, errors.New("VFX preview changed during capture")
	}
	p := &c.player
	if at != nil {
		p.seek(*at)
	}
	if p.seeking() {
		return nil, nil
	}
	var visible int
	solo := slices.ContainsFunc(p.filters, func(f layerFilter) bool { return f.solo })
	for i, f := range p.filters {
		if !f.mute && (!solo || f.solo) {
			n, _ := p.stats(i)
			visible += n
		}
	}
	return map[string]any{
		"name": p.plan.Name(), "time": p.seconds(), "tick": p.frame, "visible": visible,
		"moving": p.moving, "trigger": p.trigger, "overrides": p.parameters.Clone(),
		"resolution": previewResolutions[p.budget.Resolution], "overdraw": p.budget.Overdraw,
		"qualityPercent": p.qualityPercent(),
	}, nil
}

func (c *PreviewCapture) Close() {
	if c == nil || c.w.capture != c {
		return
	}
	c.w.capture = nil
	c.player.close()
	c.w.player.setVisible(true)
}
