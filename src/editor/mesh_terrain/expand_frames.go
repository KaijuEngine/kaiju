package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// Local frames average the selected edge normals in the incident faces.
// For a mitered corner, project the bisector onto either normal so that
// both incident edges move the requested perpendicular distance.
func extrusionFrames(m *Mesh, edges []borderEdge, op Operation, distance matrix.Float) (map[uint32]matrix.Vec3, error) {
	type frame struct{ sum, first matrix.Vec3 }
	frames := make(map[uint32]frame)
	for _, e := range edges {
		frames[e.a] = frame{}
		frames[e.b] = frame{}
	}
	if op.NeighborFrames {
		edges = borderEdges(m)
	}
	for _, e := range edges {
		a, b, c := m.Positions[e.a], m.Positions[e.b], m.Positions[e.c]
		axis := b.Subtract(a)
		outward := axis.Cross(axis.Cross(c.Subtract(a)))
		if outward.LengthSquared() == 0 {
			continue
		}
		outward = outward.Normal()
		for _, i := range [2]uint32{e.a, e.b} {
			f, ok := frames[i]
			if !ok {
				continue
			}
			f.sum.AddAssign(outward)
			f.first = outward
			frames[i] = f
		}
	}
	offsets := make(map[uint32]matrix.Vec3, len(frames))
	for i, f := range frames {
		if f.sum.LengthSquared() < matrix.Tiny {
			return nil, fmt.Errorf("ambiguous extrusion direction at the selected border")
		}
		dir := f.sum.Normal()
		scale := distance
		if op.EvenSteps {
			scale /= max(.1, dir.Dot(f.first))
		}
		offsets[i] = dir.Scale(scale)
	}
	return offsets, nil
}

func selectLocalSpan(m *Mesh, op Operation) (map[refinementEdge]bool, error) {
	var picked []uint32
	closest := matrix.Inf(1)
	err := cornerSpans(m, op.CornerAngle, func(span []uint32) {
		if len(span)-1 < op.MinSpan {
			return
		}
		for i := 1; i < len(span); i++ {
			a, b := m.Positions[span[i-1]], m.Positions[span[i]]
			ab := b.Subtract(a)
			if ab.LengthSquared() == 0 {
				continue
			}
			t := matrix.Clamp(op.Center.Subtract(a).Dot(ab)/ab.LengthSquared(), 0, 1)
			if d := a.Add(ab.Scale(t)).SquareDistance(op.Center); d < closest {
				closest, picked = d, span
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if len(picked) == 0 {
		return nil, fmt.Errorf("no boundary span satisfies the minimum span size")
	}
	selection := make(map[refinementEdge]bool, len(picked)-1)
	for i := 1; i < len(picked); i++ {
		selection[refinementKey(picked[i-1], picked[i])] = true
	}
	return selection, nil
}
