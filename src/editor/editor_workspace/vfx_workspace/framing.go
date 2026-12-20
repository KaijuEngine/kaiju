package vfx_workspace

import (
	"slices"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Fit a single stable view across the preview, including effects that start
// with an empty frame. Never seek or restart the artist's actual playback.
func (w *Workspace) fitEffect(cam *cameras.TurntableCamera) {
	if cam == nil || w.model == nil {
		return
	}
	cam.SetYawPitchZoom(0, -14, 1)
	cam.SetLookAt(w.origin)
	projection := cam.Projection()
	const margin = 1.12
	b := previewBounds{view: cam.View(), fx: margin * matrix.Abs(projection[0]), fy: margin * matrix.Abs(projection[5])}
	w.measurePreview(&b)
	if !b.valid {
		b.include(w.origin, matrix.Vec3One())
	}
	center := b.lo.Add(b.hi).Scale(.5)
	center[0] /= b.fx
	center[1] /= b.fy
	half := b.hi.Subtract(b.lo).Scale(.5)
	zoom := max(half.X()-center.Z(), half.Y()-center.Z(), half.Z()+matrix.Float(2*cam.NearPlane()))
	b.view.Inverse()
	target := b.view.TransformPoint(center)
	if target.IsNaN() || target.IsInf(0) || !(zoom > 0 && zoom <= 1e6) {
		return
	}
	if zoom+half.Z() >= matrix.Float(cam.FarPlane()) {
		cam.SetFarPlane(float32((zoom + half.Z()) * 1.1))
	}
	cam.SetLookAt(target)
	cam.SetZoom(zoom)
}

type previewBounds struct {
	view   matrix.Mat4
	fx, fy matrix.Float
	lo, hi matrix.Vec3
	valid  bool
}

func (b *previewBounds) include(position, extent matrix.Vec3) {
	p := b.view.TransformPoint(position)
	// A point fits horizontally when cameraZ >= pointZ + fx*abs(pointX-cameraX).
	// Keep both sides of that inequality for each axis. This avoids pairing
	// the depth of a nearby spark with the width of a distant billboard.
	z := p.Z() + extent.Z()
	lo := matrix.Vec3{(p.X()-extent.X())*b.fx - z, (p.Y()-extent.Y())*b.fy - z, p.Z() - extent.Z()}
	hi := matrix.Vec3{(p.X()+extent.X())*b.fx + z, (p.Y()+extent.Y())*b.fy + z, z}
	if !b.valid {
		b.lo, b.hi, b.valid = lo, hi, true
	} else {
		b.lo, b.hi = matrix.Vec3Min(b.lo, lo), matrix.Vec3Max(b.hi, hi)
	}
}

// Sigils, shockwaves and round emitters lie in the XZ plane. Project a
// ring so their full diameter doesn't count toward the height of the effect.
func (b *previewBounds) ground(at matrix.Vec3, radius matrix.Float, extent matrix.Vec3) {
	for _, d := range [...]matrix.Vec3{
		{1, 0, 0}, {.7071, 0, .7071}, {0, 0, 1}, {-.7071, 0, .7071},
		{-1, 0, 0}, {-.7071, 0, -.7071}, {0, 0, -1}, {.7071, 0, -.7071},
	} {
		b.include(at.Add(d.Scale(radius)), extent)
	}
}

func (b *previewBounds) sprite(shape string, p vfx.Sprite) {
	switch shape {
	case "beam", "ribbon":
		// The packed velocity is the vector between strip endpoints.
		delta := p.Velocity.Scale(.5)
		r := matrix.Vec3One().Scale(p.Width * .5)
		b.include(p.Position.Subtract(delta), r)
		b.include(p.Position.Add(delta), r)
	case "sigil", "shockwave":
		b.ground(p.Position, max(p.Width, p.Height)*.5, matrix.Vec3{})
	case "mesh", "shard", "decal":
		b.include(p.Position, matrix.Vec3One().Scale(max(p.Width, p.Height)*.5))
	default:
		b.include(p.Position, matrix.Vec3{p.Width * .5, p.Height * .5, 0})
	}
}

func (w *Workspace) measurePreview(b *previewBounds) {
	t := &w.player
	plan, layers := w.model.Plan(), w.model.Effect().Layers
	solo := slices.ContainsFunc(t.filters, func(f layerFilter) bool { return f.solo })
	var visible []int
	for i := range layers {
		if !plan.Light(i) && !t.muted(i) && (!solo || t.soloed(i)) {
			visible = append(visible, i)
		}
	}
	// Bound both simulation time and scratch memory. GPU effects can reserve
	// millions of particles, and authored sequences may span hours.
	const maxSlots = 2048
	lastTick := min(int(4/vfx.Tick), t.lastFrame())
	wind := plan.Wind()
	if t.reversed {
		wind = wind.Negative()
	}
	seen := make([]bool, len(layers))
	if len(visible) > 0 && plan.RenderCapacity() <= maxSlots {
		player, _ := plan.NewPool(1).Acquire()
		defer player.Release()
		// A rejected override leaves this temporary player at authored defaults.
		_ = t.parameters.Apply(plan, player)
		player.SetWind(wind)
		if t.trigger != "" {
			player.Trigger(t.trigger)
		}
		for tick := 0; tick <= lastTick; tick++ {
			if t.sourcePose != nil {
				player.StepTransform(vfx.Tick, *t.sourcePose)
			} else {
				player.Step(vfx.Tick, vfxdoc.PreviewOrigin(w.origin, tick, t.moving))
			}
			if tick%6 != 0 && tick != t.target && tick != lastTick {
				continue
			}
			for _, i := range visible {
				for _, p := range player.RenderSprites(i) {
					if p.Width <= 0 || p.Height <= 0 || p.Color.A() <= 0 {
						continue
					}
					seen[i] = true
					b.sprite(layers[i].Appearance.Shape, p)
				}
			}
		}
	}
	// Estimate unsampled layers from their authored source, including delayed
	// bursts, trigger-only effects and very large GPU plans.
	for _, i := range visible {
		if seen[i] {
			continue
		}
		b.estimateLayer(&layers[i], w.origin, wind, t)
	}
}

func (b *previewBounds) estimateLayer(l *vfx.Layer, origin, wind matrix.Vec3, t *transport) {
	at := origin.Add(l.Offset)
	if t.sourcePose != nil && (l.Space == "local" || l.InheritTransform) {
		at = t.sourcePose.TransformPoint(l.Offset)
	}
	size := slices.Max(l.Appearance.Size) * .5
	height := size
	if l.Appearance.Aspect > 0 {
		height *= l.Appearance.Aspect
	}
	r := matrix.Vec3{size, height, 0}
	radius := l.Radius
	if t.moving {
		radius++
	}
	if l.Appearance.Shape == "sigil" || l.Appearance.Shape == "shockwave" {
		radius += max(size, height)
		r = matrix.Vec3{}
	}
	if radius > 0 && (l.Emission.Shape == "" || l.Emission.Shape == "disk" || l.Emission.Shape == "ring") {
		b.ground(at, radius, r)
	} else {
		r.AddAssign(matrix.Vec3One().Scale(radius))
		b.include(at, r)
	}
	if l.Appearance.Shape == "beam" {
		b.include(at.Add(l.Appearance.Target), r)
	}
	for _, points := range [][]matrix.Vec3{l.Emission.Path, l.Emission.Triangles} {
		for _, p := range points {
			b.include(at.Add(p), r)
		}
	}
	for _, motion := range l.Motion {
		if motion.Type == "spline" || motion.Type == "morph" {
			for _, p := range motion.Points {
				b.include(at.Add(p), r)
			}
		}
	}
	acceleration := l.Acceleration.Add(wind.Scale(l.WindResponse))
	end := min(l.Lifetime[1], 4)
	for _, age := range [...]matrix.Float{end * .5, end} {
		pos := at.Add(l.Velocity.Scale(age)).Add(acceleration.Scale(.5 * age * age))
		b.include(pos, r.Add(l.Spread.Scale(age)))
	}
}
