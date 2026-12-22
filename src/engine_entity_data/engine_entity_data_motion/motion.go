// Package engine_entity_data_motion binds screen-space Motion assets to Stage entities.
package engine_entity_data_motion

import (
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine_entity_data/content_id"
)

// MotionEntityData is the saved configuration. Each attachment has its own
// canvas and player, even when several entities use the same asset.
type MotionEntityData struct {
	Id        content_id.Motion `tip:"Motion composition to draw over the game screen."`
	Autoplay  bool              `default:"true" tip:"Advance when active. Otherwise hold the starting pose."`
	Speed     float64           `default:"1" tip:"Playback rate. Use a negative speed for reverse playback from a later start time."`
	Mode      string            `default:"inherit" options:"inherit,once,loop,pingpong" tip:"Use the asset settings or override how playback repeats."`
	StartTime float64           `tip:"Starting position in seconds, clamped to the composition duration."`
}

func init()              { engine.RegisterEntityData(MotionEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(MotionEntityData{}) }

func (d MotionEntityData) Validate() error {
	if d.Id == "" {
		return errors.New("choose a Motion asset")
	}
	if !(d.Speed >= -1000 && d.Speed <= 1000) || d.Speed == 0 {
		return errors.New("motion speed must be nonzero and between -1000 and 1000")
	}
	if !(d.StartTime >= 0 && d.StartTime <= 86400) {
		return errors.New("motion start time must be between 0 and 86400 seconds")
	}
	switch d.Mode {
	case "inherit", "once", "loop", "pingpong":
		return nil
	}
	return fmt.Errorf("unknown motion playback mode %q", d.Mode)
}

// PlayerFor returns the first screen playhead attached to e, if any.
// Control it on the host thread. The Stage advances it automatically.
func PlayerFor(e *engine.Entity) *motion.Player {
	if e != nil {
		for _, v := range e.NamedData(BindingKey()) {
			if p, ok := v.(*motion.Player); ok {
				return p
			}
		}
	}
	return nil
}

func (d MotionEntityData) Init(e *engine.Entity, h *engine.Host) {
	if err := d.Validate(); err != nil {
		slog.Error("invalid Motion component", "entity", e.Name(), "error", err)
		return
	}
	composition, err := motiondoc.Load(h.AssetDatabase(), string(d.Id), nil)
	if err != nil {
		slog.Error("loading Motion asset", "id", d.Id, "error", err)
		return
	}
	c := composition.Canvas
	p := c.Player()
	if d.Mode != "inherit" {
		p.Loop = d.Mode != "once"
		p.PingPong = d.Mode == "pingpong"
	}
	p.Speed = d.Speed
	p.Seek(d.StartTime)
	if d.Autoplay {
		p.Play()
	}
	e.AddNamedData(BindingKey(), &p)
	// Sample after gameplay so paused players also respond to an explicit
	// seek. Avoid compiling unchanged frames unless the viewport resized.
	last, width, height := -1.0, 0, 0
	tick := func(dt float64) {
		if !e.IsActive() || e.IsDestroyed() {
			if last >= 0 {
				c.Hide()
				last = -1
			}
			return
		}
		p.Advance(dt)
		if !h.HasRenderer() {
			return
		}
		t, w, ht := p.Time(), h.Window.Width(), h.Window.Height()
		if w <= 0 || ht <= 0 || (t == last && w == width && ht == height) {
			return
		}
		last, width, height = t, w, ht
		if err := c.DrawAt(h, t); err != nil {
			p.Pause()
			c.Hide()
			slog.Error("drawing Motion asset", "id", d.Id, "time", t, "error", err)
		}
	}
	cancel := h.AddPoseFollower(tick)
	e.OnDestroy.Add(func() {
		cancel()
		c.Close()
	})
	tick(0)
}
