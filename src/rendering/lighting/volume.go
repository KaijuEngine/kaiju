package lighting

import (
	"encoding/binary"
	"math"

	"kaijuengine.com/matrix"
)

// Volume is a reusable world-space opacity field. X changes fastest. Independent
// of the camera frustum and depth buffer, so a roof behind the eye still counts.
type Volume struct {
	Grid
	Density []uint32
}

func (v *Volume) Reset(g Grid) {
	v.Grid = g
	n := g.N * g.N * g.N
	if cap(v.Density) < n {
		v.Density = make([]uint32, n)
	} else {
		v.Density = v.Density[:n]
		clear(v.Density)
	}
}
func (v *Volume) Inside(lo, hi matrix.Vec3) bool {
	end := v.End()
	for i := range 3 {
		if hi[i] < v.Origin[i] || lo[i] >= end[i] {
			return false
		}
	}
	return true
}
func (v *Volume) Box(lo, hi matrix.Vec3, opacity uint32) {
	if !v.Inside(lo, hi) || opacity == 0 {
		return
	}
	a, b := [3]int{}, [3]int{}
	for i := range 3 {
		a[i] = max(0, int((lo[i]-v.Origin[i])/matrix.Float(v.Cell)))
		b[i] = min(v.N-1, int((hi[i]-v.Origin[i])/matrix.Float(v.Cell)))
	}
	for z := a[2]; z <= b[2]; z++ {
		for y := a[1]; y <= b[1]; y++ {
			off := v.N * (y + z*v.N)
			for x := a[0]; x <= b[0]; x++ {
				v.Density[off+x] = max(v.Density[off+x], opacity)
			}
		}
	}
}

// Project to the dominant plane. Interpolate depth along the third axis
// so open meshes and doorways don't become solid bounding boxes.
func (v *Volume) Triangle(a, b, c matrix.Vec3, opacity uint32) {
	if !v.Inside(matrix.Vec3Min(a, b, c), matrix.Vec3Max(a, b, c)) || opacity == 0 {
		return
	}
	inv := 1 / matrix.Float(v.Cell)
	u, w := b.Subtract(a).Scale(inv), c.Subtract(a).Scale(inv)
	a = a.Subtract(v.Origin).Scale(inv)
	norm := u.Cross(w).Abs()
	k := 0
	if norm[1] > norm[k] {
		k = 1
	}
	if norm[2] > norm[k] {
		k = 2
	}
	if norm[k] < 1e-8 {
		return
	}
	i, j := (k+1)%3, (k+2)%3
	det := 1 / (u[i]*w[j] - u[j]*w[i])
	x0 := max(0, int(a[i]+min(0, u[i], w[i])))
	y0 := max(0, int(a[j]+min(0, u[j], w[j])))
	x1 := min(v.N-1, int(a[i]+max(0, u[i], w[i])))
	y1 := min(v.N-1, int(a[j]+max(0, u[j], w[j])))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx, dy := matrix.Float(x)+.5-a[i], matrix.Float(y)+.5-a[j]
			s, t := (dx*w[j]-dy*w[i])*det, (dy*u[i]-dx*u[j])*det
			if s < -.0001 || t < -.0001 || s+t > 1.0001 {
				continue
			}
			h := a[k] + s*u[k] + t*w[k]
			if h < 0 || h >= matrix.Float(v.N) {
				continue
			}
			var p [3]int
			p[i], p[j], p[k] = x, y, int(h)
			at := p[0] + v.N*(p[1]+p[2]*v.N)
			v.Density[at] = max(v.Density[at], opacity)
		}
	}
}
func Opacity(s Skylight, thin bool) uint32 {
	if thin {
		return uint32((1-s.Transmission)*255 + .5)
	}
	return 255
}

// Trace follows the nine upward lattice directions used by sky_visibility.comp.
// The first moment points towards open sky. A covered cell attenuates a ray
// once on entry, independent of how many voxels the same crown spans.
func (v *Volume) Trace(x, y, z, steps int) uint32 {
	var moment matrix.Vec3
	var total matrix.Float
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			tr := matrix.Float(1)
			var prev uint32
			for i := 1; i <= steps; i++ {
				a, b, c := x+i*dx, y+i, z+i*dz
				if a < 0 || a >= v.N || b >= v.N || c < 0 || c >= v.N {
					break
				}
				d := v.Density[a+v.N*(b+v.N*c)]
				if d > prev {
					tr *= matrix.Float(255-d) / matrix.Float(255-prev)
				}
				if tr < .003 {
					break
				}
				prev = d
			}
			dir := matrix.Vec3{matrix.Float(dx), 1, matrix.Float(dz)}.Normal()
			moment = moment.Add(dir.Scale(tr))
			total += tr
		}
	}
	if total < .001 {
		moment = matrix.Vec3Up()
	} else {
		moment = moment.Normal()
	}
	pack := func(x matrix.Float) uint32 { return uint32(math.Round(float64(max(0, min(1, x)) * 255))) }
	return pack(moment[0]*.5+.5) | pack(moment[1]*.5+.5)<<8 | pack(moment[2]*.5+.5)<<16 | pack(total/9)<<24
}

func BakeVisibility(s Skylight, center matrix.Vec3, raster func(*Volume)) *Bake {
	b := &Bake{Center: center, Distance: s.Distance, Resolution: s.Resolution, Transmission: s.Transmission, Probes: make([]byte, s.Cells()*4)}
	var v Volume
	at := 0
	for level := range 2 {
		v.Reset(s.Grid(center, level))
		raster(&v)
		steps := v.N
		if level == 1 {
			steps /= 4
		}
		for z := range v.N {
			for y := range v.N {
				for x := range v.N {
					binary.LittleEndian.PutUint32(b.Probes[at:], v.Trace(x, y, z, steps))
					at += 4
				}
			}
		}
	}
	return b
}
