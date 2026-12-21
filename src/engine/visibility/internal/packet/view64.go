//go:build F64

package packet

// ViewRays matches matrix.Float precision for visibility.Scene3D.
type ViewRays struct {
	X, Y, Z, Limit, Near [8]float64
}

func (p *ViewRays) Mask(minX, minY, minZ, maxX, maxY, maxZ float64) uint8 {
	return mask64(p, minX, minY, minZ, maxX, maxY, maxZ)
}

func scalar64(p *ViewRays, minX, minY, minZ, maxX, maxY, maxZ float64) uint8 {
	var mask uint8
	for i := range p.Limit {
		near, far := slab(p.X[i], minX, maxX, 0, p.Limit[i])
		if near > far {
			continue
		}
		near, far = slab(p.Y[i], minY, maxY, near, far)
		if near > far {
			continue
		}
		near, far = slab(p.Z[i], minZ, maxZ, near, far)
		if near <= far {
			p.Near[i] = near
			mask |= 1 << i
		}
	}
	return mask
}
