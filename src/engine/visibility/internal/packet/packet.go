// Package packet intersects eight rays sharing an origin with one axis-aligned
// box. Bounds are relative to that origin. All inputs must be finite. Direction
// fields hold reciprocals, with either signed zero marking a parallel ray.
// Bit i of the returned mask reports overlap on [0, Limit[i]], including both
// endpoints. A negative limit disables a lane.
package packet

type Rays2 struct {
	X, Y, Limit [8]float32
}

type Rays3 struct {
	X, Y, Z, Limit [8]float32
	Near           [8]float32 // Entry distance, zero inside. Ignore lanes outside the hit mask.
}

// slab is the scalar reference. For a parallel ray the origin alone determines
// whether the axis constrains the interval.
func slab[T float32 | float64](inv, lo, hi, near, far T) (T, T) {
	if inv == 0 {
		if lo > 0 || hi < 0 {
			return 0, -1
		}
		return near, far
	}
	a, b := lo*inv, hi*inv
	if a > b {
		a, b = b, a
	}
	if a > near {
		near = a
	}
	if b < far {
		far = b
	}
	return near, far
}

func Scalar2(p *Rays2, minX, minY, maxX, maxY float32) uint8 {
	var mask uint8
	for i := range p.Limit {
		near, far := slab(p.X[i], minX, maxX, 0, p.Limit[i])
		if near > far {
			continue
		}
		near, far = slab(p.Y[i], minY, maxY, near, far)
		if near <= far {
			mask |= 1 << i
		}
	}
	return mask
}

func Scalar3(p *Rays3, minX, minY, minZ, maxX, maxY, maxZ float32) uint8 {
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
