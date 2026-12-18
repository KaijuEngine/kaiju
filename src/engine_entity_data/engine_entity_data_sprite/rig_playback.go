package engine_entity_data_sprite

import (
	"errors"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

type rigPlayback struct {
	options  visual2d.RigOptions
	sample   visual2d.RigSample
	clip     visual2d.RigClip
	evaluate func(visual2d.RigOptions) (visual2d.RigSample, error)
}

func (d SpriteRendererEntityData) sameRigSurface(prev SpriteRendererEntityData) bool {
	prev.RigPose, prev.RigClip, prev.RigSpeed, prev.RigTime = d.RigPose, d.RigClip, d.RigSpeed, d.RigTime
	prev.RigBlendClip, prev.RigBlend = d.RigBlendClip, d.RigBlend
	prev.RigAdditiveClip, prev.RigAdditive, prev.RigParameters = d.RigAdditiveClip, d.RigAdditive, d.RigParameters
	return prev == d
}

func (r *rigPlayback) finished(seconds float64) bool {
	return !r.clip.Loop && seconds >= r.clip.Duration
}

// Keep one prepared evaluator per active sprite. Rebinding a clip or pose
// changes the sample, without replacing material instances or mesh buffers.
func (p *Playback) prepareRig(d SpriteRendererEntityData, doc visual2d.SpriteDocument, opts visual2d.RigOptions) (*rigPlayback, bool, error) {
	r := &rigPlayback{options: opts}
	r.clip, _ = doc.Rig.Clip(opts.Clip)
	paused := false
	if p.rig != nil && doc.Rig == p.document.Rig {
		r.evaluate = p.rig.evaluate
		if p.applied.RigClip == d.RigClip && p.applied.RigTime == d.RigTime {
			r.options.Time, paused = p.elapsed, p.paused
		}
	} else {
		evaluator, err := doc.Rig.Prepare()
		if err != nil {
			return nil, false, err
		}
		r.evaluate = evaluator.Sample
	}
	sample, err := r.evaluate(r.options)
	r.sample = sample
	return r, paused, err
}

func (p *Playback) syncRigClock() {
	running := p.sequence != nil || p.rig != nil && p.rig.clip.ID != ""
	if running && p.cancel == nil {
		p.cancel = p.host.AddAnimationUpdate(p.update)
	}
	if !running && p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (p *Playback) displayRig(seconds float64) error {
	if !(seconds >= 0) || matrix.IsInf(seconds, 0) {
		return errors.New("expected nonnegative finite rig time")
	}
	opts := p.rig.options
	opts.Time = seconds
	sample, err := p.rig.evaluate(opts)
	if err != nil {
		return err
	}
	if err = p.deform(sample); err != nil {
		return err
	}
	p.rig.options, p.rig.sample, p.elapsed = opts, sample, seconds
	return nil
}

func (p *Playback) deform(sample visual2d.RigSample) error {
	pose := p.poses[p.applied.Region]
	// Validate every binding first. A stale layer must not partially advance
	// the visible pose, attachments or animation clock.
	for i := range pose.parts {
		part := &pose.parts[i]
		if id := part.MeshID(); id != "" {
			if err := part.CheckPose(sample.Meshes[id]); err != nil {
				return err
			}
		}
	}
	for i := range pose.parts {
		part := &pose.parts[i]
		if id := part.MeshID(); id != "" {
			verts := part.Deform(sample.Meshes[id])
			p.host.MeshCache().UpdateMeshVertices(pose.draws[i].Mesh.Key(), verts)
		}
	}
	return nil
}

// Bounds returns the current visible surface's world-space bounds. Calculate
// from transformed vertices so rotated sparse triangles stay tightly fitted.
func (p *Playback) Bounds() (geometry.AABB, bool) {
	if p.entity == nil {
		return geometry.AABB{}, false
	}
	parts := p.poses[p.Current().Region].parts
	return sprite.WorldBounds(parts, p.entity.Transform.WorldMatrix())
}

func (p *Playback) rigAttachment(v matrix.Vec2) (matrix.Vec3, bool) {
	// Use the logical canvas even when an empty variation hides every
	// layer. Single region bones live in trimmed image coordinates.
	d := p.applied
	l := spriteLayout{region: p.document.Regions[0]}
	if d.Region != "" {
		l.region, _ = p.document.Region(d.Region)
	}
	if d.OverridePivot {
		l.region.Pivot = d.Pivot
	}
	if err := l.setScale(d, p.document.PixelsPerUnit); err != nil {
		return matrix.Vec3{}, false
	}
	ppu := l.signedPPU(d, p.document.PixelsPerUnit)
	if d.Region != "" || len(p.document.Layers) == 0 {
		for i := range 2 {
			v[i] += matrix.Float(l.region.Trim[i])
		}
	}
	var local matrix.Vec3
	for i := range 2 {
		local[i] = (v[i] - l.region.Pivot[i]) / ppu[i]
	}
	return p.entity.Transform.WorldMatrix().TransformPoint(local), true
}

func (p *Playback) Rigged() bool { return p.rig != nil && p.entity != nil }

// RigAttachments resolves the same stable IDs used in the rig document.
func (p *Playback) RigAttachments() map[string]matrix.Vec3 {
	if !p.Rigged() {
		return nil
	}
	result := make(map[string]matrix.Vec3, len(p.rig.sample.Attachments))
	for id, v := range p.rig.sample.Attachments {
		if at, ok := p.rigAttachment(v); ok {
			result[id] = at
		}
	}
	return result
}
