package mesh_terrain

import (
	"errors"
	"strings"

	"kaijuengine.com/matrix"
)

// Reflect the complete stamp, including its rotated texture basis. Each side
// starts a separate connectivity walk. A vertex on the plane gets one stroke.
func mirrorPaintRegion(m *Mesh, op Operation, region []brushVertex) ([]brushVertex, *Operation, error) {
	if len(m.Positions) == 0 {
		return region, nil, nil
	}
	lo, hi := m.Positions[0], m.Positions[0]
	for _, p := range m.Positions {
		lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
	}
	axis := strings.Index("xyz", op.Brush.Symmetry)
	if op.Brush.Symmetry == "auto" {
		vertices := make(map[matrix.Vec3]bool, len(m.Positions))
		for _, p := range m.Positions {
			vertices[p] = true
		}
		for _, candidate := range []int{0, 2, 1} {
			if lo[candidate] == hi[candidate] {
				continue
			}
			ok := true
			for _, p := range m.Positions {
				p[candidate] = lo[candidate] + hi[candidate] - p[candidate]
				if !vertices[p] {
					ok = false
					break
				}
			}
			if ok {
				axis = candidate
				break
			}
		}
	}
	if axis < 0 {
		return nil, nil, errors.New("no matching vertex symmetry found, choose X, Y or Z explicitly")
	}
	frame := frameForStamp(op)
	frame.x[axis] *= -1
	frame.z[axis] *= -1
	frame.axis[axis] *= -1
	op.Center[axis] = lo[axis] + hi[axis] - op.Center[axis]
	op.Normal[axis] *= -1
	op.Brush.HitFace = 0
	mirrored := brushRegionFrame(m, op, frame)
	out := make([]brushVertex, 0, len(region)+len(mirrored))
	for len(region) > 0 && len(mirrored) > 0 {
		left, right := region[0], mirrored[0]
		if left.id <= right.id {
			if left.id == right.id {
				left.weight = max(left.weight, right.weight)
				mirrored = mirrored[1:]
			}
			out = append(out, left)
			region = region[1:]
		} else {
			out = append(out, right)
			mirrored = mirrored[1:]
		}
	}
	return append(append(out, region...), mirrored...), &op, nil
}
