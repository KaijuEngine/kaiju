package engine_entity_data_sprite

import (
	"errors"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type spritePose struct {
	draws []rendering.Drawing
	parts []sprite.Part
}

// Playback keeps runtime changes separate from the Stage binding. Methods
// and event callbacks run on the simulation thread.
type Playback struct {
	OnEvent         events.EventWithArg[visual2d.ClipFrame]
	settings        SpriteRendererEntityData
	applied         SpriteRendererEntityData
	entity          *engine.Entity
	host            *engine.Host
	document        visual2d.SpriteDocument
	sequence        *visual2d.FrameSequence
	rig             *rigPlayback
	active          string
	poses           map[string]spritePose
	elapsed         float64
	index           int
	started, paused bool
	cancel          func()
}

func PlaybackFor(e *engine.Entity) *Playback {
	for _, v := range e.NamedData(BindingKey()) {
		if p, ok := v.(*Playback); ok {
			return p
		}
	}
	return nil
}

func RuntimeFor(e *engine.Entity) *SpriteRendererEntityData {
	if p := PlaybackFor(e); p != nil {
		return &p.settings
	}
	return nil
}

func (p *Playback) release(keepClock bool) {
	if !keepClock && p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	for _, pose := range p.poses {
		for _, draw := range pose.draws {
			p.entity.RemoveNamedData("ShaderData", draw.ShaderData)
			sprite.ReleaseDrawing(p.host, draw)
		}
	}
	p.poses = nil
}

func (p *Playback) attach(region string, pose spritePose) {
	for _, draw := range pose.draws {
		p.entity.StoreShaderData(draw.ShaderData)
	}
	p.host.Drawings.AddDrawings(pose.draws)
	p.poses[region] = pose
}

// A color track updates the existing vertices. Keep the same mesh, material
// instance, draw order and simulation callback throughout the fade.
func (p *Playback) retint(d SpriteRendererEntityData, region string) error {
	if err := d.validateColor(); err != nil {
		return err
	}
	var layers []visual2d.SpriteLayer
	if region == "" && len(p.document.Layers) > 0 {
		var err error
		layers, err = p.document.ResolveLayers(d.Variation, d.Layer)
		if err != nil {
			return err
		}
	}
	pose := p.poses[region]
	for i, draw := range pose.draws {
		tint := d.Tint
		tint[3] *= d.Opacity
		if len(layers) > 0 {
			for j, v := range layers[i].Tint {
				tint[j] *= v
			}
			tint[3] *= layers[i].Opacity
		}
		if pose.parts[i].Tint == tint {
			continue
		}
		pose.parts[i].Tint = tint
		verts, _ := sprite.Geometry(pose.parts[i : i+1])
		p.host.MeshCache().UpdateMeshVertices(draw.Mesh.Key(), verts)
	}
	return nil
}

// Refresh rebuilds the current pose after a binding edit. Keep the clock and
// event subscriptions across changes to tint, material, opacity or speed.
func (d *SpriteRendererEntityData) Refresh(e *engine.Entity, h *engine.Host) (refreshErr error) {
	p := PlaybackFor(e)
	if p == nil {
		p = &Playback{entity: e, host: h}
	} else {
		// RuntimeFor exposes the stored binding itself. A failed edit must
		// leave even that caller on the last successfully displayed pose.
		if d == &p.settings {
			defer func() {
				if refreshErr != nil {
					p.settings = p.applied
				}
			}()
		}
		prev := p.applied
		prev.Tint, prev.Opacity = d.Tint, d.Opacity
		if prev == *d {
			if err := p.retint(*d, p.Current().Region); err != nil {
				return err
			}
			p.applied, p.settings = *d, *d
			return nil
		}
	}
	doc := p.document
	if d.Texture != "" || d.Sprite == "" || doc.ContentID != string(d.Sprite) {
		var err error
		doc, err = d.Source(h.AssetDatabase().Read)
		if err != nil {
			return err
		}
	}
	var sequence *visual2d.FrameSequence
	var err error
	var elapsed float64
	var started, paused bool
	var index int
	pose := *d
	var rig *rigPlayback
	var sample visual2d.RigSample
	opts, err := d.rigRequest(doc)
	if err != nil {
		return err
	}
	if d.Clip != "" {
		if err := d.validateClip(); err != nil {
			return err
		}
		sequence, err = doc.Sequence(d.Clip)
		if err != nil {
			return err
		}
		if p.sequence != nil && p.active == d.Clip && p.document.ContentID == doc.ContentID {
			elapsed, started, paused = p.elapsed, p.started, p.paused
		}
		index, _ = sequence.Sample(elapsed)
		pose.Region, pose.Clip = sequence.Frame(index).Region, ""
		if doc.Rig != nil {
			sample, err = doc.Rig.Sample(opts)
			if err != nil {
				return err
			}
		}
	} else if doc.Rig != nil {
		rig, paused, err = p.prepareRig(*d, doc, opts)
		if err != nil {
			return err
		}
		elapsed, sample = rig.options.Time, rig.sample
		if p.rig != nil && d.sameRigSurface(p.applied) {
			if err := p.deform(sample); err != nil {
				return err
			}
			p.settings, p.applied, p.rig, p.elapsed, p.paused = *d, *d, rig, elapsed, paused
			p.syncRigClock()
			return nil
		}
	}
	draws, parts, err := pose.drawSample(e, h, string(e.Id()), doc, sample)
	if err != nil {
		return err
	}
	if p.poses == nil {
		e.AddNamedData(BindingKey(), p)
		e.OnDestroy.Add(func() { p.release(false); p.entity = nil; p.OnEvent.Clear() })
	} else {
		// Re-registering while another player is evaluating can starve this
		// callback when a track writes a new value on every simulation step.
		p.release(sequence != nil || rig != nil && rig.clip.ID != "")
	}
	p.rig = rig
	p.settings, p.document, p.sequence, p.active = *d, doc, sequence, d.Clip
	p.applied = *d
	p.poses = map[string]spritePose{}
	p.elapsed, p.index, p.started, p.paused = elapsed, index, started, paused
	p.attach(pose.Region, spritePose{draws, parts})
	p.syncRigClock()
	return nil
}

func (p *Playback) Current() visual2d.ClipFrame {
	if p.sequence == nil {
		return visual2d.ClipFrame{Region: p.settings.Region}
	}
	return p.sequence.Frame(p.index)
}

// Attachment resolves an authored point into world space, accounting for
// pixel density, flip, resizing, pivot overrides and parent transforms.
func (p *Playback) Attachment(name string) (matrix.Vec3, bool) {
	if p.rig != nil && p.entity != nil {
		v, ok := p.rig.sample.Attachments[name]
		if !ok {
			return matrix.Vec3{}, false
		}
		return p.rigAttachment(v)
	}
	if p.entity != nil && p.sequence != nil {
		f := p.Current()
		for _, a := range f.Attachments {
			if a.Name == name {
				part := p.poses[f.Region].parts[0]
				delta := a.Position.Subtract(part.Pivot)
				local := matrix.Vec3{delta[0] / part.PixelsPerUnit[0], delta[1] / part.PixelsPerUnit[1], 0}
				return p.entity.Transform.WorldMatrix().TransformPoint(local), true
			}
		}
	}
	return matrix.Vec3{}, false
}

func (p *Playback) display(index int) error {
	previous := p.Current().Region
	next := p.sequence.Frame(index).Region
	if previous != next {
		pose, ok := p.poses[next]
		if !ok {
			settings := p.settings
			settings.Region, settings.Clip = next, ""
			draws, parts, err := settings.drawDocument(p.entity, p.host, string(p.entity.Id()), p.document)
			if err != nil {
				return err
			}
			pose = spritePose{draws, parts}
			p.attach(next, pose)
		} else if err := p.retint(p.applied, next); err != nil {
			// A previously cached frame may predate the current tint.
			return err
		}
		for _, draw := range p.poses[previous].draws {
			draw.ShaderData.Deactivate()
		}
		for _, draw := range pose.draws {
			draw.ShaderData.Activate()
		}
	}
	p.index = index
	return nil
}

func (p *Playback) Pause() { p.paused = true }
func (p *Playback) Play() {
	if p.rig != nil && p.entity != nil && p.rig.clip.ID != "" {
		if p.rig.finished(p.elapsed) {
			if err := p.Seek(0); err != nil {
				return
			}
		}
		p.paused = false
		return
	}
	if p.sequence == nil || p.entity == nil {
		return
	}
	if _, done := p.sequence.Sample(p.elapsed); done {
		if err := p.Seek(0); err != nil {
			return
		}
		p.started = false
	}
	p.paused = false
}
func (p *Playback) Playing() bool {
	if p.rig != nil {
		return p.entity != nil && p.rig.clip.ID != "" && !p.paused && p.applied.RigSpeed > 0
	}
	return p.entity != nil && p.sequence != nil && !p.paused && p.settings.ClipSpeed > 0
}
func (p *Playback) Name() string {
	if p.rig != nil {
		if p.rig.clip.Name != "" {
			return p.rig.clip.Name
		}
		return p.rig.clip.ID
	}
	clip, _ := p.document.Clip(p.active)
	return clip.Name
}
func (p *Playback) Mode() string {
	if p.rig != nil {
		if p.rig.clip.Loop {
			return "loop"
		}
		return "once"
	}
	clip, _ := p.document.Clip(p.active)
	if clip.PingPong {
		return "pingpong"
	}
	if clip.Loop {
		return "loop"
	}
	return "once"
}
func (p *Playback) Speed() float64 {
	if p.rig != nil {
		return float64(p.applied.RigSpeed)
	}
	return float64(p.settings.ClipSpeed)
}
func (p *Playback) Duration() float64 {
	if p.rig != nil {
		return p.rig.clip.Duration
	}
	if p.sequence == nil {
		return 0
	}
	return p.sequence.Duration()
}
func (p *Playback) Time() float64 { return p.elapsed }

// Seek pauses on a sample without emitting events.
func (p *Playback) Seek(seconds float64) error {
	if p.entity != nil && p.rig != nil && p.rig.clip.ID != "" {
		if err := p.displayRig(seconds); err != nil {
			return err
		}
		p.paused = true
		return nil
	}
	if p.entity == nil || p.sequence == nil || !(seconds >= 0) || matrix.IsInf(seconds, 0) {
		return errors.New("expected an active sprite clip and non-negative time")
	}
	i, _ := p.sequence.Sample(seconds)
	if err := p.display(i); err != nil {
		return err
	}
	p.elapsed, p.started, p.paused = seconds, true, true
	return nil
}

func (p *Playback) update(dt float64) {
	if p.rig != nil {
		if p.Playing() && p.entity.IsActive() && dt > 0 {
			if err := p.displayRig(p.elapsed + dt*p.Speed()); err != nil {
				slog.Error("sprite rig playback", "error", err)
				p.paused = true
			} else if p.rig.finished(p.elapsed) {
				p.paused = true
			}
		}
		return
	}
	if p.paused || !p.entity.IsActive() || p.settings.ClipSpeed <= 0 || dt <= 0 {
		return
	}
	before := p.elapsed
	if !p.started {
		before = -1
	}
	p.started = true
	p.elapsed += dt * float64(p.settings.ClipSpeed)
	seq := p.sequence
	if !p.OnEvent.IsEmpty() {
		err := seq.Events(before, p.elapsed, func(index int, frame visual2d.ClipFrame) {
			if p.sequence != seq || p.entity == nil || p.paused {
				return
			}
			if err := p.display(index); err != nil {
				slog.Error("sprite event frame", "error", err)
				return
			}
			p.OnEvent.Execute(frame)
		})
		if err != nil {
			slog.Warn("sprite animation", "error", err)
		}
		if p.sequence != seq || p.entity == nil || p.paused {
			return
		}
	}
	index, finished := seq.Sample(p.elapsed)
	if err := p.display(index); err != nil {
		slog.Error("sprite playback", "error", err)
		p.paused = true
	}
	if finished {
		p.paused = true
	}
}
