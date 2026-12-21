package visibility

import (
	"math/bits"
	"slices"

	"kaijuengine.com/engine/visibility/internal/packet"
	"kaijuengine.com/matrix"
)

// View2D describes a circular sector. FOV is its full angle in degrees
// (0,360], Range is positive, and Direction is any nonzero forward vector.
// Mask zero selects every layer.
type View2D struct {
	Origin, Direction matrix.Vec2
	FOV, Range        matrix.Float
	Mask              uint64
}

type sector2D struct {
	View2D
	half, cosine, sine matrix.Float
}

func (v View2D) prepare() (sector2D, bool) {
	l2 := matrix.Vec2Dot(v.Direction, v.Direction)
	if !(l2 > 0 && l2 <= matrix.FloatMax && v.FOV > 0 && v.FOV <= 360 && v.Range > 0 && v.Range <= matrix.FloatMax &&
		matrix.Abs(v.Origin[0]) <= matrix.FloatMax && matrix.Abs(v.Origin[1]) <= matrix.FloatMax) {
		return sector2D{}, false
	}
	v.Direction = v.Direction.Scale(1 / matrix.Sqrt(l2))
	half := matrix.Deg2Rad(v.FOV * .5)
	if v.Mask == 0 {
		v.Mask = ^uint64(0)
	}
	return sector2D{v, half, matrix.Cos(half), matrix.Sin(half)}, true
}

func (v sector2D) sees(s *Scene2D, p matrix.Vec2) bool {
	d := p.Subtract(v.Origin)
	dist2 := matrix.Vec2Dot(d, d)
	if !(dist2 <= v.Range*v.Range && dist2 <= matrix.FloatMax) {
		return false
	}
	if dist2 == 0 {
		return true
	}
	if v.FOV < 360 {
		// Compare against the wedge edge. Unlike a cosine threshold this
		// retains angular resolution for very narrow and nearly full sectors.
		x, y := matrix.Vec2Dot(d, v.Direction), matrix.Abs(cross2D(d, v.Direction))
		if x*v.sine-y*v.cosine < -2*matrix.FloatEpsilon*matrix.Sqrt(dist2) {
			return false
		}
	}
	return s.trace(v.Origin, d, 1, v.Mask, true) == 1
}

// Test2D checks a target against the sector and the original segments.
// The first surface is visible. An invalid view returns false.
func Test2D(s *Scene2D, v View2D, target matrix.Vec2) bool {
	sec, ok := v.prepare()
	return ok && sec.sees(s, target)
}

// QueryTargets2D writes visible indices in input order and returns the count.
// Returns -1 without writing on invalid views or len(dst)<len(targets).
func QueryTargets2D(s *Scene2D, v View2D, targets []matrix.Vec2, dst []int) int {
	sec, ok := v.prepare()
	if !ok || len(dst) < len(targets) {
		return -1
	}
	n := 0
	for i, p := range targets {
		if sec.sees(s, p) {
			dst[n] = i
			n++
		}
	}
	return n
}

// Directions2D writes segments+1 unit directions in Query2D order, returning
// the number written or -1 on invalid input or insufficient space.
func Directions2D(v View2D, segments int, dst []matrix.Vec2) int {
	sec, ok := v.prepare()
	if !ok || segments < 1 || segments >= len(dst) {
		return -1
	}
	step := 2 * sec.half / matrix.Float(segments)
	c, sine := matrix.Cos(step), matrix.Sin(step)
	var d matrix.Vec2
	for i := range dst[:segments+1] {
		// Restart the rotation periodically to bound accumulated error.
		if i%32 == 0 || 2*i == segments || i == segments {
			a := sec.angle(i, segments)
			d = rotate2D(sec.Direction, matrix.Cos(a), matrix.Sin(a))
		} else {
			d = rotate2D(d, c, sine)
		}
		dst[i] = d
	}
	if v.FOV == 360 {
		dst[0] = sec.Direction.Negative()
		dst[segments] = dst[0]
	}
	return segments + 1
}

// Query2D writes segments+1 sampled perimeter positions from -FOV/2 to
// +FOV/2 counterclockwise. Pass v.Origin separately as the triangle fan
// center. A 360 degree fan repeats its first sample at the end.
// Returns -1 on invalid input or insufficient space. For narrow occluders
// use QueryCorners2D. Test2D does not depend on fan resolution.
func Query2D(s *Scene2D, v View2D, segments int, dst []matrix.Vec2) int {
	n := Directions2D(v, segments, dst)
	if n < 0 {
		return -1
	}
	return v.fan(s, dst[:n], dst[:n])
}

// QueryCorners2D augments the regular fan with samples at and just to
// either side of every in-range segment endpoint. It returns the number
// of points written, or -1 on invalid input or insufficient working space.
// Both dst and angles can be sized to segments+1+6*len(sceneSegments).
// The fan approximates the boundary; gaps smaller than the angular offset
// (0.00001 radians) may be missed.
func QueryCorners2D(s *Scene2D, v View2D, segments int, dst []matrix.Vec2, angles []matrix.Float) int {
	sec, ok := v.prepare()
	if !ok || segments < 1 || segments >= len(dst) || segments >= len(angles) {
		return -1
	}
	angles = angles[: segments+1 : len(angles)]
	for i := range angles {
		angles[i] = sec.angle(i, segments)
	}
	for i := 0; s != nil && i < len(s.nodes); {
		n := &s.nodes[i]
		if n.mask&sec.Mask == 0 || n.lo[0] > v.Origin[0]+v.Range || n.lo[1] > v.Origin[1]+v.Range ||
			n.hi[0] < v.Origin[0]-v.Range || n.hi[1] < v.Origin[1]-v.Range {
			i = int(n.skip)
			continue
		}
		i++
		for j := n.first; j < n.first+n.count; j++ {
			e := &s.edges[j]
			if e.segment.Mask&sec.Mask == 0 {
				continue
			}
			for _, p := range [2]matrix.Vec2{e.segment.A, e.segment.B} {
				d := p.Subtract(v.Origin)
				if matrix.Vec2Dot(d, d) > v.Range*v.Range || d == (matrix.Vec2{}) {
					continue
				}
				a := matrix.Atan2(cross2D(sec.Direction, d), matrix.Vec2Dot(sec.Direction, d))
				for _, offset := range [3]matrix.Float{-1e-5, 0, 1e-5} {
					angle := a + offset
					if v.FOV == 360 {
						if angle > sec.half {
							angle -= 2 * sec.half
						}
						if angle < -sec.half {
							angle += 2 * sec.half
						}
					}
					if angle > sec.half || angle < -sec.half {
						continue
					}
					if len(angles) == cap(angles) {
						return -1
					}
					angles = append(angles, angle)
				}
			}
		}
	}
	slices.Sort(angles)
	angles = slices.Compact(angles)
	if len(dst) < len(angles) {
		return -1
	}
	for i, a := range angles {
		dst[i] = rotate2D(sec.Direction, matrix.Cos(a), matrix.Sin(a))
	}
	if v.FOV == 360 {
		dst[0] = sec.Direction.Negative()
		dst[len(angles)-1] = dst[0]
	}
	return v.fan(s, dst[:len(angles)], dst[:len(angles)])
}

func (v sector2D) angle(i, segments int) matrix.Float {
	return v.half * (2*matrix.Float(i)/matrix.Float(segments) - 1)
}

func rotate2D(d matrix.Vec2, c, s matrix.Float) matrix.Vec2 {
	return matrix.Vec2{d[0]*c - d[1]*s, d[0]*s + d[1]*c}
}

// CastDirections2D clips precomputed unit directions, for example the result
// of Directions2D. It writes the first-hit positions to dst. Use the same
// slice or disjoint slices. Returns len(directions), or -1 without writing
// if the origin or limit is invalid or the output slice is too short.
func CastDirections2D(s *Scene2D, origin matrix.Vec2, limit matrix.Float, mask uint64, directions, dst []matrix.Vec2) int {
	if len(dst) < len(directions) || !(limit > 0 && limit <= matrix.FloatMax &&
		matrix.Abs(origin[0]) <= matrix.FloatMax && matrix.Abs(origin[1]) <= matrix.FloatMax) {
		return -1
	}
	v := View2D{Origin: origin, Range: limit, Mask: mask}
	return v.fan(s, directions, dst[:len(directions)])
}

func (v View2D) fan(s *Scene2D, directions, dst []matrix.Vec2) int {
	if v.Mask == 0 {
		v.Mask = ^uint64(0)
	}
	if s == nil || len(s.nodes) == 0 || s.nodes[0].mask&v.Mask == 0 {
		for i, d := range directions {
			dst[i] = v.Origin.Add(d.Scale(v.Range))
		}
		return len(dst)
	}
	// The packet kernels work on 32-bit floats. Preserve the full precision
	// of the configured matrix type when building with F64.
	if matrix.FloatEpsilon < 1e-10 {
		for i, d := range directions {
			dst[i] = v.Origin.Add(d.Scale(s.Cast(v.Origin, d, v.Range, v.Mask)))
		}
		return len(dst)
	}
	var rays packet.Rays2
	for base := 0; base < len(dst); base += 8 {
		dirs := directions[base:min(base+8, len(dst))]
		for lane, d := range dirs {
			rays.X[lane] = float32(inverse2D(d[0]))
			rays.Y[lane] = float32(inverse2D(d[1]))
			rays.Limit[lane] = float32(v.Range)
		}
		v.castPacket(s, &rays, dirs)
		for lane, d := range dirs {
			dst[base+lane] = v.Origin.Add(d.Scale(matrix.Float(rays.Limit[lane])))
		}
	}
	return len(dst)
}

func (v View2D) castPacket(s *Scene2D, rays *packet.Rays2, dirs []matrix.Vec2) {
	lanes := uint8(1<<len(dirs) - 1)
	for i := 0; i < len(s.nodes); {
		n := &s.nodes[i]
		var active uint8
		if n.mask&v.Mask != 0 {
			lo, hi := n.lo.Subtract(v.Origin), n.hi.Subtract(v.Origin)
			active = lanes & packet.Mask2(rays, float32(lo[0]), float32(lo[1]), float32(hi[0]), float32(hi[1]))
		}
		if active == 0 {
			i = int(n.skip)
			continue
		}
		i++
		for j := n.first; j < n.first+n.count; j++ {
			e := &s.edges[j]
			if e.segment.Mask&v.Mask == 0 {
				continue
			}
			a, edge := e.segment.A.Subtract(v.Origin), e.segment.B.Subtract(e.segment.A)
			area := cross2D(a, edge)
			for mask := active; mask != 0; mask &= mask - 1 {
				k := bits.TrailingZeros8(mask)
				d := dirs[k]
				rays.Limit[k] = float32(clip2D(cross2D(a, d), cross2D(d, edge), area, matrix.Float(rays.Limit[k])))
			}
		}
	}
}
