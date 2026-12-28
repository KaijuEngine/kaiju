package mesh_terrain_workspace

import (
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// The boundary belongs to the displayed mesh. Reuse it across gizmo
// movements until the mesh or the span threshold changes.
func (p *terrainPicker) snapGuides(l *previewLines, op mt.Operation, scale matrix.Float) {
	if !op.SnapBoundary || !op.ShowSnapTargets {
		return
	}
	if p.snapLines == nil || p.snapAngle != op.CornerAngle {
		p.snapLines, _ = mt.SnapTargetLines(&mt.Mesh{Positions: p.points, Indices: p.indices}, op.CornerAngle)
		if p.snapLines == nil {
			p.snapLines = [][2]matrix.Vec3{}
		}
		p.snapAngle = op.CornerAngle
	}
	corners := mt.RectangleOutline(op)
	for i, a := range corners {
		l.line(a, corners[(i+1)%len(corners)])
	}
	for _, line := range p.snapLines {
		l.line(line[0], line[1])
		l.marker(line[0], scale)
	}
}

type pathFrame struct{ forward, up matrix.Vec3 }

func (f *pathFrame) add(l *previewLines, p *terrainPicker, op mt.Operation, a, b, lift matrix.Vec3) {
	forward := b.Subtract(a)
	if forward.IsZero() {
		return
	}
	forward = forward.Normal()
	up := matrix.Vec3Up()
	switch {
	case op.FrameUp == "world":
	case op.FrameUp == "previous" && !f.forward.IsZero():
		// Rotate the previous frame by the minimum turn between the tangents.
		up = matrix.QuatAngleBetween(f.forward, forward).MultiplyVec3(f.up)
	case op.PathTarget == "plane" && !op.FitSurface:
		up = op.Normal
	case op.PathTarget != "ground" || op.FitSurface:
		limit := matrix.Float(matrix.FloatMax)
		for _, direction := range [2]matrix.Vec3{matrix.Vec3Down(), matrix.Vec3Up()} {
			hit, ok := p.pickSurface(geometry.Ray{Origin: b, Direction: direction}, limit, true)
			if ok {
				up = hit.normal
				limit = hit.point.Distance(b)
			}
		}
	}
	side := forward.Cross(up)
	if side.IsZero() {
		side = forward.Orthogonal()
	}
	side = side.Normal()
	f.forward = forward
	f.up = side.Cross(forward).Normal()
	side = side.Scale(op.FrameWidth * .5)
	center := b.Add(lift)
	l.line(center.Subtract(side), center.Add(side))
	l.line(center, center.Add(f.up.Scale(op.FrameWidth*.25)))
}
