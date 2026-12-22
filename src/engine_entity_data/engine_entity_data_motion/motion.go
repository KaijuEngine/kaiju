// Package engine_entity_data_motion binds Motion assets to Stage entities.
package engine_entity_data_motion

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
)

// MotionEntityData is the saved configuration. Each attachment has its own
// canvas and player, even when several entities use the same asset.
type MotionEntityData struct {
	Id         content_id.Motion `tip:"Motion composition to play on this entity."`
	Autoplay   bool              `default:"true" tip:"Advance when active. Otherwise hold the starting pose."`
	Speed      float64           `default:"1" tip:"Playback rate. Use a negative speed for reverse playback from a later start time."`
	Mode       string            `default:"inherit" options:"inherit,once,loop,pingpong" tip:"Use the asset settings or override how playback repeats."`
	StartTime  float64           `tip:"Starting position in seconds, clamped to the composition duration."`
	Output     string            `default:"screen" options:"screen,texture" tip:"Draw over the screen or into a texture slot on this entity's material."`
	Width      int               `default:"1024" tip:"Texture width in pixels."`
	Height     int               `default:"512" tip:"Texture height in pixels."`
	Slot       int               `tip:"Texture slot on this entity's material, starting at 0."`
	Parameters string            `visible:"false"`
}

func init()              { engine.RegisterEntityData(MotionEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(MotionEntityData{}) }

func (d MotionEntityData) UsesDynamicTextures() bool { return d.Output == "texture" }

// Overrides decodes the sparse per-entity parameter object.
func Overrides(raw string) (map[string]any, error) {
	if raw == "" {
		return nil, nil
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		return nil, errors.New("motion parameters must be a JSON object")
	}
	return values, nil
}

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
	default:
		return fmt.Errorf("unknown motion playback mode %q", d.Mode)
	}
	switch d.Output {
	case "", "screen":
	case "texture":
		if d.Slot < 0 {
			return errors.New("motion texture slot cannot be negative")
		}
		if err := motion.ValidateOutputSize(d.Width, d.Height); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown motion output %q", d.Output)
	}
	return nil
}

// PlayerFor returns the first playhead attached to e, if any.
// Control it on the host thread. The Stage advances it automatically.
func PlayerFor(e *engine.Entity) *motion.Player {
	if p := PlaybackFor(e); p != nil {
		return &p.Player
	}
	return nil
}

// PlaybackFor exposes runtime parameters and event callbacks on the Stage player.
func PlaybackFor(e *engine.Entity) *motiondoc.Playback {
	if e != nil {
		for _, v := range e.NamedData(BindingKey()) {
			if p, ok := v.(*motiondoc.Playback); ok {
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
	values, err := Overrides(d.Parameters)
	if err != nil {
		slog.Error("invalid Motion parameters", "entity", e.Name(), "error", err)
		return
	}
	p, err := motiondoc.NewPlayback(h, string(d.Id), values)
	if err != nil {
		slog.Error("loading Motion asset", "id", d.Id, "error", err)
		return
	}
	if d.UsesDynamicTextures() {
		out, err := p.RenderToTexture(d.Width, d.Height)
		if err == nil {
			bind, bindErr := stages.BindTextureSlot(e, h, d.Slot)
			err = bindErr
			if err == nil {
				out.OnTextureChanged(bind)
			}
		}
		if err != nil {
			p.Close()
			slog.Error("binding Motion output", "entity", e.Name(), "error", err)
			return
		}
	}
	d.Configure(p)
	e.AddNamedData(BindingKey(), p)
	p.SetActive(e.IsActive())
	e.OnActivate.Add(func() { p.SetActive(true) })
	e.OnDeactivate.Add(func() { p.SetActive(false) })
	e.OnDestroy.Add(p.Close)
}

// Configure applies authored timing to a newly loaded playback.
func (d MotionEntityData) Configure(p *motiondoc.Playback) {
	if d.Mode != "inherit" {
		p.Loop = d.Mode != "once"
		p.PingPong = d.Mode == "pingpong"
	}
	p.Speed = d.Speed
	p.Seek(d.StartTime)
	if d.Autoplay {
		p.Play()
	} else {
		p.Pause()
	}
}
