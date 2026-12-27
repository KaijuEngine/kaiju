package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// Compare the projected raster to linear interpolation before displacement.
// Probe the clipped footprint so even a small stamp on one coarse face can
// contribute a sample. Shared edges use a single split across both faces.
func refineTexturePatch(m *Mesh, op Operation) error {
	if op.Iterations > 8 {
		return fmt.Errorf("texture supports up to 8 refinement passes")
	}
	inv := matrix.QuaternionFromEuler(op.Rotation)
	inv.Conjugate()
	tolerance := op.DetailError
	if tolerance == 0 {
		tolerance = .01
	}
	hi := matrix.Vec3{op.extent(0), matrix.FloatMax, op.extent(2)}
	lo := hi.Negative()
	if op.ReachUp > 0 {
		hi[1] = op.ReachUp
	}
	if op.ReachDown > 0 {
		lo[1] = -op.ReachDown
	}
	local := func(p matrix.Vec3) matrix.Vec3 {
		return snapModifierBoundary(inv.Rotate(p.Subtract(op.Center)), &op)
	}
	sample := func(p matrix.Vec3) matrix.Float {
		weight := op.rectangularWeight(p)
		if weight == 0 || !op.inReach(p.Y()) {
			return 0
		}
		u, v := .5+.5*p.X()/hi.X(), .5+.5*p.Z()/hi.Z()
		h := op.SampleTexture(u, v)
		if op.SelfMask > 0 && matrix.Abs(h-op.Value) <= op.SelfMask {
			return 0
		}
		h -= op.Value
		if op.Strength != 0 {
			switch op.Mode {
			case "replace":
				h -= p.Y() / op.Strength
			case "min", "max":
				h = heightDelta(h*op.Strength-p.Y(), op.Mode, op.BlendSoftness) / op.Strength
			}
		}
		return h * weight * op.TextureCoverage(u, v)
	}
	region := refinementRegion{
		overlaps: func(a, b, c matrix.Vec3) bool {
			return touchesBounds(local(a), local(b), local(c), lo, hi)
		},
	}
	region.edge = func(a, b matrix.Vec3) (matrix.Float, bool) {
		x, y := local(a), local(b)
		t, ok := clippedEdgeFraction(x, y, lo, hi)
		if !ok {
			return 0, false
		}
		u, v := sample(x), sample(y)
		// If a sharp stamp ends between a displaced vertex and a distant
		// neighbor, samples strictly inside the stamp can all have the same
		// height. Place the next vertex just outside the stamp to stop that
		// height from interpolating across the rest of the coarse face.
		if u != 0 && v == 0 && t < .5 || v != 0 && u == 0 && t > .5 {
			crossing := 2 * t
			if t > .5 {
				crossing--
			}
			gap := min((1-crossing)*.5, crossing*.5, min(hi.X(), hi.Z())*.05/x.Distance(y))
			if t > .5 {
				gap = -gap
			}
			f := crossing + gap
			if matrix.Abs(sample(matrix.Vec3Lerp(x, y, f))-matrix.Lerp(u, v, f)) > tolerance {
				return f, true
			}
		}
		mid := matrix.Vec3Lerp(x, y, t)
		if op.MaxEdge > 0 && x.Distance(y) > op.MaxEdge && op.rectangularWeight(mid) > 0 {
			return t, true
		}
		if matrix.Abs(sample(mid)-matrix.Lerp(u, v, t)) > tolerance {
			return t, true
		}
		// Check both halves of the clipped interval for detail hidden at
		// the center, for example two crests on either side of a valley.
		for _, end := range []matrix.Float{0, 1} {
			edge := matrix.Vec3Lerp(x, y, end)
			s, ok := clippedEdgeFraction(mid, edge, lo, hi)
			if !ok {
				continue
			}
			f := matrix.Lerp(t, end, s)
			if matrix.Abs(sample(matrix.Vec3Lerp(x, y, f))-matrix.Lerp(u, v, f)) > tolerance {
				return f, true
			}
		}
		return 0, false
	}
	region.face = func(a, b, c matrix.Vec3) (matrix.Vec3, bool) {
		x, y, z := local(a), local(b), local(c)
		w, ok := clippedFaceSeed(x, y, z, lo, hi)
		if !ok {
			return w, false
		}
		p := x.Scale(w[0]).Add(y.Scale(w[1])).Add(z.Scale(w[2]))
		if op.MaxEdge > 0 && max(x.Distance(y), y.Distance(z), z.Distance(x)) > op.MaxEdge && op.rectangularWeight(p) > 0 {
			return w, true
		}
		linear := w[0]*sample(x) + w[1]*sample(y) + w[2]*sample(z)
		return w, matrix.Abs(sample(p)-linear) > tolerance
	}
	for range op.Iterations {
		count := len(m.Positions)
		if err := refineRegion(m, op, nil, &region); err != nil {
			return err
		}
		if count == len(m.Positions) {
			break
		}
	}
	return nil
}
