package mesh_terrain

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
)

type cutWinding struct {
	faces     []cutFace
	threshold float64
	work      int
}

// The plane partition supplies convex fragments. Their vertex average
// lies inside the fragment, avoiding samples on cutter intersections.
// Classify against all original triangles in the operator bounds, never
// the progressively split subset in the current branch.
func (c *surfaceCut) keepFragments(faces []cutFace, inside, behind bool) error {
	if c.winding == nil {
		if inside == behind {
			c.faces = append(c.faces, faces...)
		}
		return nil
	}
	w := c.winding
	for _, f := range faces {
		w.work += len(w.faces)
		if w.work > 32_000_000 {
			return errors.New("Boolean winding query too complex, simplify the cutter or reduce the operator bounds")
		}
		var center matrix.Vec3T[float64]
		for _, id := range f.ring {
			center.AddAssign(c.windingPoint(id))
		}
		center = center.Shrink(float64(len(f.ring)))
		var angle float64
		for _, tri := range w.faces {
			a := c.windingPoint(tri.plane[0]).Subtract(center)
			b := c.windingPoint(tri.plane[1]).Subtract(center)
			d := c.windingPoint(tri.plane[2]).Subtract(center)
			la, lb, ld := a.Length(), b.Length(), d.Length()
			angle += matrix.Atan2(a.Dot(b.Cross(d)), la*lb*ld+a.Dot(b)*ld+b.Dot(d)*la+d.Dot(a)*lb)
		}
		// Each atan2 gives half a signed solid angle. Keep equality
		// stable near integral winding values and coplanar fragments.
		number := angle / (2 * math.Pi)
		if (number > w.threshold+1e-9) == inside {
			c.faces = append(c.faces, f)
		}
	}
	return nil
}

func (c *surfaceCut) windingPoint(id uint32) matrix.Vec3T[float64] {
	v := c.mesh.Positions[id]
	return matrix.Vec3T[float64]{float64(v[0]), float64(v[1]), float64(v[2])}
}
