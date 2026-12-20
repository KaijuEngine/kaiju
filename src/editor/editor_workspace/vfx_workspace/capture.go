package vfx_workspace

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// PreviewCapture borrows the visible viewport, not the artist's simulation.
// Replaying a separate transport keeps even a partially completed scrub intact
// on cancellation. The editor thread owns this and all playback operations.
type PreviewCapture struct {
	w       *Workspace
	player  transport
	restore func()
}

func (w *Workspace) AutomationPreviewStatus() (ready, dirty bool) {
	return w.model != nil && !w.editing() && w.capture == nil && w.original.preview == nil, w.model != nil && w.model.Dirty()
}

func (w *Workspace) BeginCapture(times []float64, solo []string, variation []byte, options PreviewOptions) (*PreviewCapture, error) {
	if ready, _ := w.AutomationPreviewStatus(); !ready {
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
	trigger := w.player.trigger
	if options.Trigger != nil {
		trigger = *options.Trigger
	}
	if trigger != "" && !plan.HasTrigger(trigger) {
		return nil, fmt.Errorf("unknown VFX trigger %q for %s", trigger, plan.Name())
	}
	for _, t := range times {
		if err := (PreviewOptions{Time: &t, Solo: solo}).check(effect); err != nil {
			return nil, err
		}
	}
	budget, err := options.renderBudget(w.player.budget)
	if err != nil {
		return nil, err
	}
	next, err := effects.NewBudgeted(w.Host, plan, budget)
	if err != nil {
		return nil, err
	}
	c := w.beginCapture(next, plan, previewDuration(effect), solo)
	c.player.budget = budget
	c.player.trigger = trigger
	if options.Moving != nil {
		c.SetMoving(*options.Moving)
	}
	if variation == nil && len(w.player.parameters) != 0 {
		if err := c.SetParameters(w.player.parameters); err != nil {
			c.Close()
			return nil, err
		}
	}
	return c, nil
}

// SetView borrows the VFX camera only for the current capture. Span is
// the diameter of a bounding sphere. The tighter half FOV sets the distance.
func (c *PreviewCapture) SetView(yaw, pitch, span *matrix.Float, center *matrix.Vec3, studio string, exposure *matrix.Float, aspect matrix.Float) error {
	if c.w.capture != c || c.restore != nil {
		return errors.New("VFX capture closed or already framed")
	}
	w := c.w
	cam := w.PreviewCamera()
	if cam == nil {
		return errors.New("VFX capture requires an open preview")
	}
	// A script can open and capture an effect before the next workspace update.
	// Apply its framing first so partial shot overrides inherit the new pose.
	if w.framePending && w.syncViewport() {
		w.applyPendingFrame()
	}
	oldYaw, oldPitch, oldZoom, oldTarget := matrix.Rad2Deg(cam.Yaw()), matrix.Rad2Deg(cam.Pitch()), cam.Zoom(), cam.LookAt()
	oldStudio, oldExposure, oldEnvironment := w.studio, w.exposure, w.environment
	grid := w.viewport.grid
	c.restore = func() {
		cam.SetYawPitchZoom(oldYaw, oldPitch, oldZoom)
		cam.SetLookAt(oldTarget)
		w.studio, w.exposure, w.environment = oldStudio, oldExposure, oldEnvironment
		w.viewport.grid = grid
	}
	y, p, z, target := oldYaw, oldPitch, oldZoom, oldTarget
	if yaw != nil {
		y = *yaw
	}
	if pitch != nil {
		p = *pitch
	}
	if center != nil {
		target = *center
		if !w.gallery.open && w.scene.entity != "" {
			target = target.Add(w.origin)
		}
	}
	if span != nil {
		m := cam.Projection()
		// Center-cropping to the cell preserves the shorter viewport axis.
		focal := max(matrix.Abs(m[0])*max(1, aspect), matrix.Abs(m[5])*max(1, 1/aspect))
		z = max(*span*.5*matrix.Sqrt(1+focal*focal), *span*.5+matrix.Float(cam.NearPlane()))
	}
	cam.SetYawPitchZoom(y, p, z)
	cam.SetLookAt(target)
	if studio != "" {
		w.studio = slices.Index([]string{"night", "studio", "day", "black"}, studio)
		if w.studio < 0 {
			w.studio = oldStudio
			return fmt.Errorf("unknown VFX studio %q", studio)
		}
		if studio == "black" {
			w.environment = environmentEmpty
		}
		w.viewport.grid = false
	}
	if exposure != nil {
		w.exposure = *exposure
	}
	return nil
}

// The preset browser is independent of the current effect. A variation,
// including a recompiled copy of the draft, uses the working replay inputs.
func (w *Workspace) capturePlayback() automation.GalleryPlayback {
	if w.gallery.open && !w.gallery.variations {
		return automation.GalleryPlayback{}
	}
	return automation.GalleryPlayback{Trigger: w.player.trigger, Moving: w.player.moving}
}

func (w *Workspace) beginCapture(next previewPlayback, plan *vfx.Plan, duration float64, solo []string) *PreviewCapture {
	c := &PreviewCapture{w: w}
	c.player.budget = w.player.budget
	c.player.install(next, plan, true)
	if !w.gallery.open {
		c.player.sourcePose = w.player.sourcePose
	}
	playback := w.capturePlayback()
	c.player.moving = playback.Moving
	if plan.HasTrigger(playback.Trigger) {
		c.player.trigger = playback.Trigger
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
	if moving {
		c.player.sourcePose = nil
	}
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
	if c.restore != nil {
		c.restore()
	}
	c.player.close()
	c.w.player.setVisible(true)
}
