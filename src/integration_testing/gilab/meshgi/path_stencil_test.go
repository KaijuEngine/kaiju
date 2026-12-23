package meshgi

import (
	"kaijuengine.com/matrix"
	"math"
)

// Independent CPU prediction at the exact ray matched by the shifted raster.
func screenBlend(f *pathSolver, h Hit, j int) vec {
	x, _ := blendStencil(f.hits, f.values, f.slots[:], pathWidth, pathHeight, h, j, nil)
	return x
}

func blendStencil(hits []Hit, values []pathValue, slots []int, width, height int, h Hit, j int, verify *Scene) (vec, bool) {
	return stencilAt(hits, values, slots, width, height, h, (scalar(j%32)+.5)/32, (scalar(j/32)+.5)/18, verify)
}
func stencilAt(hits []Hit, values []pathValue, slots []int, width, height int, h Hit, u, v scalar, verify *Scene) (vec, bool) {
	x, y := u*scalar(width)-.5, v*scalar(height)-.5
	ix, iy := int(math.Floor(float64(x))), int(math.Floor(float64(y)))
	var den scalar
	var sum vec
	for i := range 4 {
		dx, dy := i%2, i/2
		id := slots[min(width-1, max(0, ix+dx))+width*min(height-1, max(0, iy+dy))]
		if id < 0 {
			continue
		}
		b := &hits[id]
		dot := h.Normal.Dot(b.Normal)
		if dot < .68 || h.Instance != b.Instance {
			continue
		}
		if verify != nil {
			a := h.Position.Add(h.Normal.Scale(offset))
			bpos := b.Position.Add(b.Normal.Scale(offset))
			ray := bpos.Subtract(a)
			if ray.LengthSquared() > offset*offset && verify.Occluded(a, ray, .99999) {
				continue
			}
		}
		d := h.Position.Subtract(b.Position)
		weight := (1 - matrix.Abs(x-scalar(ix+dx))) * (1 - matrix.Abs(y-scalar(iy+dy))) / (.015 + max(0, d.LengthSquared()+4*matrix.Abs(d.Dot(h.Normal))+.5*(1-dot)))
		sum.AddAssign(values[id].first.Add(values[id].tail).Scale(weight))
		den += weight
	}
	if den == 0 {
		return vec{}, false
	}
	return h.Albedo.Multiply(sum.Scale(1 / den)), true
}
