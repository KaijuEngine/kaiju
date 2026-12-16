package visibility

import "kaijuengine.com/matrix"

// TestBounds3D samples an axis-aligned target's nearest point, center, face
// centers and corners. The target's Mask is ignored. A true result witnesses
// a visible point. A narrow visible sliver between samples can be missed.
// For custom sample locations use QueryTargets3D.
func TestBounds3D(s *Scene3D, v View3D, target Box3D) bool {
	f, ok := v.prepare()
	if !ok {
		return false
	}
	var nearest matrix.Vec3
	for i, lo := range target.Min {
		hi := target.Max[i]
		if !(lo <= hi && lo >= -matrix.FloatMax && hi <= matrix.FloatMax) {
			return false
		}
		nearest[i] = min(hi, max(lo, v.Origin[i]))
	}
	if nearest.Subtract(v.Origin).LengthSquared() > v.Range*v.Range {
		return false
	}
	sec := f.sector()
	center := target.Min.Scale(.5).Add(target.Max.Scale(.5))
	if sec.sees(s, nearest) || sec.sees(s, center) {
		return true
	}
	for axis := range 3 {
		p := center
		p[axis] = target.Min[axis]
		if sec.sees(s, p) {
			return true
		}
		p[axis] = target.Max[axis]
		if sec.sees(s, p) {
			return true
		}
	}
	for i := range 8 {
		p := target.Min
		for j := range 3 {
			if i&(1<<j) != 0 {
				p[j] = target.Max[j]
			}
		}
		if sec.sees(s, p) {
			return true
		}
	}
	return false
}

// SliceXZ intersects world-space obstacle surfaces with a horizontal plane.
// The output is suitable for Scene2D.Build, with (x,z) mapped to (x,y).
// This is a geometric section, not a top-down projection. Coplanar triangles
// (e.g. floors), isolated points and zero-length edges are skipped. Collinear
// segments are not merged. Boxes yield outlines, so avoid placing observers
// inside them. Masks are preserved.
//
// Allow len(triangles)+4*len(boxes) segments. Returns the number written, or
// -1 on insufficient storage (discard partial output). Coordinates must be
// finite. Static slices can be cached across any number of planar queries.
func SliceXZ(y matrix.Float, triangles []Triangle, boxes []Box3D, dst []Segment) int {
	n := 0
	for i := range triangles {
		t := &triangles[i]
		if t.A[1] == y && t.B[1] == y && t.C[1] == y {
			continue
		}
		var ends [2]matrix.Vec2
		count := 0
		prev := t.C
		for _, p := range [3]matrix.Vec3{t.A, t.B, t.C} {
			if p[1] == y {
				ends[count] = p.XZ()
				count++
			} else if (p[1] < y && prev[1] > y) || (p[1] > y && prev[1] < y) {
				// Always interpolate from the lower end so adjacent triangles
				// crossing a shared edge yield identical endpoints.
				a, b := prev, p
				if a[1] > b[1] {
					a, b = b, a
				}
				ends[count] = a.XZ().Add(b.XZ().Subtract(a.XZ()).Scale((y - a[1]) / (b[1] - a[1])))
				count++
			}
			prev = p
		}
		if count == 2 && ends[0] != ends[1] {
			if n == len(dst) {
				return -1
			}
			dst[n] = Segment{ends[0], ends[1], t.Mask}
			n++
		}
	}
	for i := range boxes {
		b := &boxes[i]
		if y < b.Min[1] || y > b.Max[1] {
			continue
		}
		a, c := b.Min.XZ(), b.Max.XZ()
		if a == c {
			continue
		}
		if a[0] == c[0] || a[1] == c[1] {
			if n == len(dst) {
				return -1
			}
			dst[n] = Segment{a, c, b.Mask}
			n++
			continue
		}
		if len(dst)-n < 4 {
			return -1
		}
		p, q := matrix.Vec2{c[0], a[1]}, matrix.Vec2{a[0], c[1]}
		dst[n] = Segment{a, p, b.Mask}
		dst[n+1] = Segment{p, c, b.Mask}
		dst[n+2] = Segment{c, q, b.Mask}
		dst[n+3] = Segment{q, a, b.Mask}
		n += 4
	}
	return n
}

// ClosedVolumeIndices3D connects the edges of a sampled grid to the observer
// to form an inward-facing shell. Append the observer position at vertex
// columns*rows. For 360-degree views use wrap=true to omit the two coincident
// side walls. The first and last grid columns must then match. At 180 degrees
// vertical FOV the two poles give degenerate cap triangles.
//
// Returns the index count or -1 without writing on invalid sizes. The surface
// needs 6*(columns-1)*(rows-1) indices. The walls need 6*(columns-1) more,
// plus 6*(rows-1) when wrap is false.
func ClosedVolumeIndices3D(columns, rows int, wrap bool, dst []uint32) int {
	if columns < 2 || rows < 2 || uint64(columns) > ((1<<32)-1)/uint64(rows) {
		return -1
	}
	side := uint64(columns - 1)
	if !wrap {
		side += uint64(rows - 1)
	}
	total := 6 * (uint64(columns-1)*uint64(rows-1) + side)
	if total > uint64(len(dst)) {
		return -1
	}
	n := VolumeIndices3D(columns, rows, dst)
	eye := uint32(columns * rows)
	for i := 0; i < columns-1; i++ {
		a, b := uint32(i), uint32((rows-1)*columns+i)
		dst[n], dst[n+1], dst[n+2] = eye, a+1, a
		dst[n+3], dst[n+4], dst[n+5] = eye, b, b+1
		n += 6
	}
	if !wrap {
		step := uint32(columns)
		for i := 0; i < rows-1; i++ {
			a := uint32(i * columns)
			b := a + step - 1
			dst[n], dst[n+1], dst[n+2] = eye, a, a+step
			dst[n+3], dst[n+4], dst[n+5] = eye, b+step, b
			n += 6
		}
	}
	return n
}
