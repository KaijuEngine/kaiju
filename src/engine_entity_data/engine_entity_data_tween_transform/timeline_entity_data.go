package engine_entity_data_tween_transform

import (
	"encoding/json"
	"errors"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/tweening"
)

// TimelineEntityData uses a JSON string so variable-length tracks round-trip
// through the editor's scalar entity bindings and the binary stage packer.
type TimelineEntityData struct {
	Clip string `tip:"Define the transform timeline in JSON, including its keyframes, playback mode, speed and autoplay setting."`
}

func init() {
	engine.RegisterEntityData(TimelineEntityData{})
}

var timelineBindingKey = pod.QualifiedNameForLayout(TimelineEntityData{})

func TimelineBindingKey() string { return timelineBindingKey }

// TimelinePlayer is owned by the entity and advances on simulation updates.
// Control it from the host's main thread.
type TimelinePlayer struct {
	entity  *engine.Entity
	clip    tweening.TransformClip
	sampler tweening.TransformSampler
	elapsed float64
	current float64
	playing bool
}

func TimelineFor(e *engine.Entity) *TimelinePlayer {
	for _, v := range e.NamedData(TimelineBindingKey()) {
		if p, ok := v.(*TimelinePlayer); ok {
			return p
		}
	}
	return nil
}

func (d TimelineEntityData) Init(e *engine.Entity, h *engine.Host) {
	var clip tweening.TransformClip
	if err := json.Unmarshal([]byte(d.Clip), &clip); err != nil {
		slog.Error("Cannot decode timeline", "entity", e.Name(), "error", err)
		return
	}
	sampler, err := clip.Compile()
	if err != nil {
		slog.Error("Invalid timeline", "entity", e.Name(), "error", err)
		return
	}
	p := &TimelinePlayer{entity: e, clip: clip, sampler: sampler}
	if clip.Autoplay {
		p.Play()
	}
	e.AddNamedData(TimelineBindingKey(), p)
	cancel := h.AddAnimationUpdate(p.update)
	e.OnDestroy.Add(func() {
		cancel()
		p.playing = false
		p.entity = nil
	})
}

func (p *TimelinePlayer) Name() string      { return p.clip.Name }
func (p *TimelinePlayer) Mode() string      { return p.clip.Mode }
func (p *TimelinePlayer) Speed() float64    { return p.clip.Speed }
func (p *TimelinePlayer) Duration() float64 { return p.clip.Duration() }
func (p *TimelinePlayer) Playing() bool     { return p.playing }
func (p *TimelinePlayer) Time() float64     { return p.current }
func (p *TimelinePlayer) Pause()            { p.playing = false }

// Seek pauses on an exact clip time, including the endpoint of looping clips.
// A subsequent Play starts on the forward leg of a pingpong clip.
func (p *TimelinePlayer) Seek(t float64) error {
	if p.entity == nil {
		return errors.New("timeline entity destroyed")
	}
	if !(t >= 0 && t <= p.Duration()) {
		return errors.New("seek time must be in the clip duration")
	}
	p.playing = false
	p.elapsed, p.current = t, t
	p.apply()
	return nil
}

func (p *TimelinePlayer) Play() {
	if p.entity == nil {
		return
	}
	if p.clip.Mode == "once" && p.Time() >= p.clip.Duration() {
		p.elapsed, p.current = 0, 0
	}
	p.playing = p.clip.Duration() > 0
	p.apply()
}
func (p *TimelinePlayer) update(dt float64) {
	if !p.playing || !p.entity.IsActive() || dt <= 0 {
		return
	}
	p.elapsed += dt * p.clip.Speed
	p.current = p.clip.PlaybackTime(p.elapsed)
	p.apply()
	if p.clip.Mode == "once" && p.Time() >= p.clip.Duration() {
		p.playing = false
	}
}
func (p *TimelinePlayer) apply() {
	pose := p.sampler.Sample(p.Time())
	p.entity.Transform.SetPosition(pose.Position)
	p.entity.Transform.SetRotation(pose.Rotation)
	p.entity.Transform.SetScale(pose.Scale)
}
