package mesh_terrain_workspace

import (
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// The live picker continues to track every geometry update. A frozen copy
// is used only for authoring new stamps, never for mesh inspection.
type frozenBrush struct {
	session *terrain.Session
	tool    string
	picker  terrainPicker
}

func (v *terrainViewport) pickBrush(ray geometry.Ray, op terrain.Operation) (terrainHit, bool) {
	picker := &v.picker
	if op.Brush.FreezeTarget && v.w.preview == nil {
		if v.frozen == nil {
			target := &frozenBrush{session: v.w.session, tool: op.Tool}
			if err := target.picker.sync(&v.w.session.Mesh); err != nil {
				v.w.status(v.w.terrainDiagnostic(err))
				return terrainHit{}, false
			}
			v.frozen = target
		}
		picker = &v.frozen.picker
	} else {
		v.frozen = nil
	}
	limit := matrix.Float(v.camera.Camera().FarPlane())
	hit, ok := picker.pickSurface(ray, limit, op.Brush.HitBackfaces)
	if ok || v.activeRegion() != nil || len(picker.indices) == 0 || !terrain.IsHeightBrush(op.Tool) || !op.Brush.Column || op.Brush.Connected || op.Brush.Filter == "component" || op.Brush.Filter == "section" {
		return hit, ok
	}
	// Keep an unrestricted column usable along an open edge. Continue
	// on the work plane, or the tangent plane of the first radial hit.
	origin := matrix.Vec3{}
	if p := op.Brush.PlaneOrigin; p != nil {
		origin = *p
	}
	if op.Brush.SphereCenter != nil {
		if v.drag == nil {
			return terrainHit{}, false
		}
		origin = v.drag.start.point
	}
	_, normal := op.HeightReference(origin)
	if !op.Brush.HitBackfaces && normal.Dot(ray.Direction) > 0 {
		return terrainHit{}, false
	}
	point, ok := ray.PlaneHit(origin, normal)
	return terrainHit{point: point, normal: normal, face: -1}, ok && point.Distance(ray.Origin) <= limit
}

func (d *brushDrag) lazyRay(ray geometry.Ray, lazy matrix.Float) geometry.Ray {
	if d.filtered.Direction == (matrix.Vec3{}) {
		d.filtered = d.ray
	}
	t := 1 - lazy*.95
	d.filtered.Origin = matrix.Vec3Lerp(d.filtered.Origin, ray.Origin, t)
	direction := matrix.Vec3Lerp(d.filtered.Direction, ray.Direction, t)
	if direction.LengthSquared() > 0 {
		d.filtered.Direction = direction.Normal()
	}
	return d.filtered
}

func (d *brushDrag) nextStamp(b terrain.BrushOptions, moved bool, dt float64) bool {
	if b.Stroke == "dots" {
		return true
	}
	if b.Stroke == "airbrush" {
		if b.Flow <= 0 {
			return false
		}
		d.elapsed += dt
		interval := 1 - float64(b.Flow)
		if d.elapsed < interval {
			return false
		}
		d.elapsed = min(interval, d.elapsed-interval)
		return true
	}
	return moved
}

func (v *terrainViewport) penPressure() matrix.Float {
	s := &v.w.Host.Window.Stylus
	if s.Pressed() || s.Held() {
		return matrix.Clamp(matrix.Float(s.Pressure), .001, 1)
	}
	return 1
}

func (v *terrainViewport) brushRadius(op terrain.Operation) matrix.Float {
	if op.Brush.AdaptiveSize > 0 {
		if r := v.activeRegion(); r != nil && r.source != nil && len(r.source.Mesh.Positions) > 0 {
			return op.BrushRadius(r.sourceSpan())
		}
		if b, ok := v.picker.tree.Bounds(); ok {
			return op.BrushRadius(b.Max.Subtract(b.Min))
		}
	}
	return op.Radius
}

func (v *terrainViewport) stampDistance(op terrain.Operation) matrix.Float {
	if op.Tool == "split" {
		return max(.0001, op.Radius*.24)
	}
	if op.Brush.Stroke == "airbrush" || op.Brush.Stroke == "dots" {
		return 0
	}
	return 2 * v.brushRadius(op) * op.Brush.Spacing
}

func (w *Workspace) setHeightReference(hit terrainHit, align, view bool) {
	if w.op.Brush.SphereCenter != nil {
		w.op.Brush.SphereCenter = &hit.point
	} else {
		w.op.Brush.PlaneOrigin = &hit.point
		if align {
			w.op.Normal = hit.normal
			if view {
				w.op.Normal = cameras.ViewForward(w.view.camera.Camera()).Negative()
			}
		}
	}
	w.op.Brush.ShowReference = true
	w.showTool()
	w.view.showPath()
	w.status(w.messages().Label("editor.terrain.heightReferencePlaced", "Height reference placed."))
}

func (l *previewLines) heightGuide(op terrain.Operation, size matrix.Float) {
	if center := op.Brush.SphereCenter; center != nil {
		radius := op.Center.Distance(*center)
		if op.Tool == "heightFlatten" && !op.Brush.StrokeStart {
			radius = op.Value
		}
		l.marker(*center, size*.08)
		if radius <= 0 {
			return
		}
		for axis := range 3 {
			var prior matrix.Vec3
			for i := 0; i <= 64; i++ {
				angle := matrix.Deg2Rad(360 * matrix.Float(i) / 64)
				p := *center
				p[(axis+1)%3] += radius * matrix.Cos(angle)
				p[(axis+2)%3] += radius * matrix.Sin(angle)
				if i != 0 {
					l.line(prior, p)
				}
				prior = p
			}
		}
		return
	}
	origin := matrix.Vec3{}
	if op.Brush.PlaneOrigin != nil {
		origin = *op.Brush.PlaneOrigin
	}
	_, axis := op.HeightReference(origin)
	if op.Tool == "heightFlatten" && !op.Brush.StrokeStart {
		height := op.Value
		if snap := op.Brush.Snap; snap > 0 {
			height = matrix.Round(height/snap) * snap
		}
		origin.AddAssign(axis.Scale(height))
	}
	x := axis.Orthogonal().Normal().Scale(size)
	z := axis.Cross(x)
	for i := -4; i <= 4; i++ {
		a, b := origin.Add(x.Scale(matrix.Float(i)/4)), origin.Add(z.Scale(matrix.Float(i)/4))
		l.line(a.Subtract(z), a.Add(z))
		l.line(b.Subtract(x), b.Add(x))
	}
	l.line(origin, origin.Add(axis.Scale(size*.5)))
}
