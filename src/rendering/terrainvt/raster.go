// Package terrainvt builds top-down virtual texture pages from terrain meshes.
package terrainvt

import (
	"image"

	"kaijuengine.com/matrix"
)

// Triangle contains world-space positions and straight, linear vertex colors.
// Vertex alpha is unused. The page reserves that channel for surface height.
type Triangle struct {
	P         [3]matrix.Vec3
	Color     [3]matrix.Color
	Normal    [3]matrix.Vec3
	UV        [3]matrix.Vec2
	Writer    Writer
	GPUWriter *GPUWriter
	Priority  int16
}

// Sample describes one projected surface point. Position and Normal are
// world-space, Color is linear. A Writer may change elevation via Position.Y.
type Sample struct {
	Position, Normal    matrix.Vec3
	UV                  matrix.Vec2
	Color               matrix.Color
	Roughness, Specular matrix.Float
	Mask, Displacement  matrix.Float
}

type Writer func(Sample) Sample

// Rasterize replaces dst with the highest upward-facing surface in [lo, hi]
// at each texel center. Columns run along +X and rows along +Z. RGB is linear
// UNORM. Alpha 1..255 represents the inclusive Y interval, with zero for a
// miss. At equal heights the first triangle wins.
func Rasterize(triangles []Triangle, lo, hi matrix.Vec3, dst *image.NRGBA) {
	rasterize(triangles, lo, hi, dst, nil)
}

// RasterizeIndexed is Rasterize for indexed meshes. Each triangle is consumed
// before the next call to get, so callers may reuse a single Triangle.
func RasterizeIndexed(count int, get func(int) *Triangle, lo, hi matrix.Vec3, dst *image.NRGBA) {
	rasterSamples(count, get, lo, hi, dst, nil, nil, nil)
}

// The page cache can reuse depth storage across uploads. Zero alpha in dst
// makes stale depth values irrelevant until the first hit at each sample.
func rasterize(triangles []Triangle, lo, hi matrix.Vec3, dst *image.NRGBA, depth []float64) {
	rasterSamples(len(triangles), func(i int) *Triangle { return &triangles[i] }, lo, hi, dst, nil, nil, depth)
}

func rasterSamples(count int, get func(int) *Triangle, lo, hi matrix.Vec3, dst, surface, extended *image.NRGBA, depth []float64) {
	if dst == nil || dst.Rect.Empty() {
		return
	}
	width, height := dst.Rect.Dx(), dst.Rect.Dy()
	// A page may be a subimage of a larger atlas. Don't clear row padding.
	for row := range height {
		start := row * dst.Stride
		clear(dst.Pix[start : start+4*width])
		if surface != nil {
			clear(surface.Pix[start : start+4*width])
		}
		if extended != nil {
			clear(extended.Pix[start : start+4*width])
		}
	}
	if count == 0 || lo.IsNaN() || hi.IsNaN() || lo.IsInf(0) || hi.IsInf(0) {
		return
	}
	for axis := range lo {
		if lo[axis] >= hi[axis] {
			return
		}
	}
	x0, y0, z0 := float64(lo.X()), float64(lo.Y()), float64(lo.Z())
	dx := (float64(hi.X()) - x0) / float64(width)
	dz := (float64(hi.Z()) - z0) / float64(height)
	y1 := float64(hi.Y())
	if dx <= 0 || dz <= 0 || matrix.IsInf(dx, 0) || matrix.IsInf(dz, 0) || matrix.IsInf(y1-y0, 0) {
		return
	}
	// Test depth before quantization. Thin overhangs can share a byte of
	// encoded height with the surface underneath.
	for i := range count {
		tri := get(i)
		a, b, c := tri.P[0], tri.P[1], tri.P[2]
		if a.IsNaN() || b.IsNaN() || c.IsNaN() || a.IsInf(0) || b.IsInf(0) || c.IsInf(0) {
			continue
		}
		left, right := min(a.X(), b.X(), c.X()), max(a.X(), b.X(), c.X())
		near, far := min(a.Z(), b.Z(), c.Z()), max(a.Z(), b.Z(), c.Z())
		if right < lo.X() || left > hi.X() || far < lo.Z() || near > hi.Z() ||
			tri.Writer == nil && (max(a.Y(), b.Y(), c.Y()) < lo.Y() || min(a.Y(), b.Y(), c.Y()) > hi.Y()) {
			continue
		}
		ax, ay, az := float64(a.X()), float64(a.Y()), float64(a.Z())
		bx, by, bz := float64(b.X()), float64(b.Y()), float64(b.Z())
		cx, cy, cz := float64(c.X()), float64(c.Y()), float64(c.Z())
		// Y component of (B-A) cross (C-A). Keep narrow, steep faces
		// when they cover a center, but reject vertical walls and ceilings.
		area := (bz-az)*(cx-ax) - (bx-ax)*(cz-az)
		if area <= 0 || matrix.IsInf(area, 0) || matrix.IsNaN(area) {
			continue
		}
		// Clip the candidate rectangle before converting to pixel indices.
		xMin := int((float64(max(left, lo.X())) - x0) / dx)
		xMax := min(width-1, int((float64(min(right, hi.X()))-x0)/dx))
		zMin := int((float64(max(near, lo.Z())) - z0) / dz)
		zMax := min(height-1, int((float64(min(far, hi.Z()))-z0)/dz))
		if len(depth) < width*height {
			depth = make([]float64, width*height)
		}
		for row := zMin; row <= zMax; row++ {
			z := z0 + (float64(row)+.5)*dz
			for col := xMin; col <= xMax; col++ {
				x := x0 + (float64(col)+.5)*dx
				// Evaluate both orientations of shared edges from the
				// same sample origin. Adjacent pages need no guard pixels.
				wa := (bz-z)*(cx-x) - (bx-x)*(cz-z)
				wb := (cz-z)*(ax-x) - (cx-x)*(az-z)
				wc := (az-z)*(bx-x) - (ax-x)*(bz-z)
				if min(wa, wb, wc) < 0 {
					continue
				}
				inv := 1 / (wa + wb + wc)
				y := ay + ((by-ay)*wb+(cy-ay)*wc)*inv
				index := row*width + col
				offset := row*dst.Stride + col*4
				pix := dst.Pix[offset : offset+4]
				var s Sample
				shaded := surface != nil || tri.Writer != nil
				if shaded {
					s = tri.sample(matrix.Vec3{matrix.Float(x), matrix.Float(y), matrix.Float(z)}, matrix.Float(wa*inv), matrix.Float(wb*inv), matrix.Float(wc*inv))
					if tri.Writer != nil {
						y = float64(s.Position.Y())
					}
				}
				height := (y - y0) / (y1 - y0)
				// Priorities occupy disjoint ranges. Within one priority the
				// uppermost projected surface still wins before quantization.
				order := y + float64(tri.Priority)*2*(y1-y0)
				if !(y >= y0 && y <= y1) || pix[3] != 0 && order <= depth[index] {
					continue
				}
				if shaded {
					for k := range 3 {
						pix[k] = pack(matrix.Float(s.Color[k]))
					}
					if surface != nil {
						n := octNormal(s.Normal)
						out := surface.Pix[offset : offset+4]
						out[0], out[1], out[2], out[3] = pack(n[0]), pack(n[1]), pack(s.Roughness), pack(s.Specular)
					}
				} else {
					for k := range 3 {
						value := (float64(tri.Color[0][k])*wa + float64(tri.Color[1][k])*wb + float64(tri.Color[2][k])*wc) * inv
						pix[k] = byte(matrix.Round(matrix.Clamp(value, 0, 1) * 255))
					}
				}
				if extended != nil {
					pix[3] = 255
					code := uint16(matrix.Round(65535 * height))
					out := extended.Pix[offset : offset+4]
					out[0], out[1], out[2], out[3] = byte(code>>8), byte(code), pack(s.Mask), pack(s.Displacement)
				} else {
					pix[3] = 1 + byte(matrix.Round(254*height))
				}
				depth[index] = order
			}
		}
	}
}

func (t *Triangle) sample(position matrix.Vec3, a, b, c matrix.Float) Sample {
	n := t.Normal[0].Scale(a).Add(t.Normal[1].Scale(b)).Add(t.Normal[2].Scale(c))
	if !(n.LengthSquared() > 0) {
		n = t.P[1].Subtract(t.P[0]).Cross(t.P[2].Subtract(t.P[0]))
	}
	s := Sample{Position: position, Normal: n.Normal(), Roughness: .5, Specular: .5, Mask: 1, UV: t.UV[0].Scale(a).Add(t.UV[1].Scale(b)).Add(t.UV[2].Scale(c))}
	color := matrix.Vec4FromArray(t.Color[0]).Scale(a)
	color.AddAssign(matrix.Vec4FromArray(t.Color[1]).Scale(b))
	color.AddAssign(matrix.Vec4FromArray(t.Color[2]).Scale(c))
	s.Color = matrix.ColorFromVec4(color)
	if t.Writer != nil {
		return t.Writer(s)
	}
	return s
}

func pack(v matrix.Float) byte { return byte(matrix.Round(matrix.Clamp(v, 0, 1) * 255)) }

// Octahedral encoding uses XZ tangent axes and world Y as the pole.
func octNormal(n matrix.Vec3) matrix.Vec2 {
	sum := matrix.Abs(n[0]) + matrix.Abs(n[1]) + matrix.Abs(n[2])
	if !(sum > 0) || matrix.IsInf(sum, 0) {
		return matrix.Vec2{.5, .5}
	}
	x, z := n[0]/sum, n[2]/sum
	if n[1] < 0 {
		u, v := 1-matrix.Abs(z), 1-matrix.Abs(x)
		if x < 0 {
			u = -u
		}
		if z < 0 {
			v = -v
		}
		x, z = u, v
	}
	return matrix.Vec2{x*.5 + .5, z*.5 + .5}
}
