package meshgi

import (
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Project the visible hemisphere orthographically onto the unit disk.
// Lambertian measure becomes du dphi / (2*pi), u = sin(theta)^2. Rings
// grow in radius, not in u: at 4*m*m taps, ring i has 4*(2*i+1) equal
// sectors. Each cell takes its own nearest hit. The weights partition
// the whole disk; blocked and escaped cells always retain zero radiance.
type areaDirection struct {
	field         *areaField
	rings, budget int
	focus         bool
}

func newAreaDirection(f *areaField, budget int) areaQuery {
	return areaDirectionGrid(f, budget, false)
}

func newAreaFocus(f *areaField, budget int) areaQuery {
	return areaDirectionGrid(f, budget, true)
}

func areaDirectionGrid(f *areaField, budget int, focus bool) *areaDirection {
	if budget < 1 {
		panic("empty area quadrature")
	}
	return &areaDirection{f, max(1, int(math.Sqrt(float64(budget))/2)), budget, focus}
}

func (d *areaDirection) Bytes() int { return int(unsafe.Sizeof(*d)) }

// Narrow cells around target, preserving endpoints and monotonicity.
// Integrate over the transformed cells with their actual widths. Never
// weight by the warp evaluated at a sample or renormalize surviving bins.
func areaWarp(x, target, strength scalar) scalar {
	if x <= 0 || x >= 1 || x == target || strength == 0 {
		return x
	}
	delta := x - target
	length := 1 - target
	if delta < 0 {
		length = -target
	}
	return x - strength*delta*(1-delta/length)
}

func (d *areaDirection) Query(h Hit) (vec, areaCost) {
	return d.integrate(h, nil)
}

// A non-nil capture compiles geometry only. An empty Hit records a
// blocked bin without donating its projected area to another donor.
func (d *areaDirection) integrate(h Hit, capture func(int, Hit, scalar)) (vec, areaCost) {
	f := d.field
	n := h.Normal
	origin := h.Position.Add(n.Scale(offset))
	var sum vec
	var mass float64
	cost := areaCost{Rays: d.budget, Taps: d.budget, Regions: d.budget}
	// A repeatable rotation/scramble local to the actual receiver. No
	// camera index or frame number is used to select an orientation.
	key := hash(0x76f14fc3 ^ uint32(h.Instance) ^ hash(uint32(h.Triangle)) ^
		hash(math.Float32bits(float32(h.U))) ^ math.Float32bits(float32(h.V)))
	axis := vec{0, 1, 0}
	if matrix.Abs(n[1]) > .95 {
		axis = vec{1, 0, 0}
	}
	x := n.Cross(axis).Normal()
	var target, radial, forward, lateral scalar
	if d.focus {
		// A lamp on the front side can illuminate a strong, narrow lobe
		// around its direction. Even with ideal donors its actual position
		// within that lobe is unknown until the nearest surface is found.
		light := f.Lamp.Position.Subtract(origin)
		if light.LengthSquared() > offset*offset {
			l := light.Normal()
			forward = min(1, max(-1, n.Dot(l)))
			tangent := l.Subtract(n.Scale(forward))
			lateral = min(1, tangent.Length())
			if lateral > .0001 {
				x = n.Cross(tangent).Cross(n).Normal()
			}
			if forward >= 0 {
				target = lateral * lateral
				radial = .65
			}
		}
	}
	y := n.Cross(x)
	start := 0
	var lo scalar
	for i := 1; i <= d.rings; i++ {
		end := d.budget * i * i / (d.rings * d.rings)
		count := end - start
		hi := areaWarp(scalar(end)/scalar(d.budget), target, radial)
		// Compress azimuth only where a ray could approach the lamp.
		// Else keep the original equal azimuth cells.
		var az scalar
		if d.focus {
			u := (lo + hi) * .5
			near := max(0, lateral*matrix.Sqrt(u)+forward*matrix.Sqrt(1-u))
			az = .8 * min(1, near*near) * min(1, 2*lateral)
		}
		var left scalar
		for j := range count {
			right := areaWarp(scalar(j+1)/scalar(count), .5, az)
			// Opposing sectors share a scramble. On the unwarped disk
			// this cancels the first tangential moments exactly.
			pair := j
			if count%2 == 0 && j >= count/2 {
				pair -= count / 2
			}
			seed := hash(key + uint32(start+pair)*0x9e3779b9)
			u := min(scalar(1-1./16777216), lo+(hi-lo)*unit(seed))
			a := (left + (right-left)*unit(hash(seed)) - .5) * (2 * math.Pi)
			weight := (hi - lo) * (right - left)
			left = right
			r := matrix.Sqrt(u)
			ray := x.Scale(r * matrix.Cos(a)).Add(y.Scale(r * matrix.Sin(a))).Add(n.Scale(matrix.Sqrt(1 - u)))
			b, ok := f.W.Trace(origin, ray, matrix.FloatMax)
			if !ok || f.S.blocks(origin, b.Position) {
				if capture != nil {
					capture(start+j, Hit{}, weight)
				}
				continue
			}
			if capture != nil {
				capture(start+j, b, weight)
				continue
			}
			if f.Exact {
				cost.Shadows++
			}
			mass += float64(weight)
			sum.AddAssign(f.Radiance(b).Scale(weight))
		}
		start = end
		lo = hi
	}
	cost.Mass = scalar(mass)
	return sum.Multiply(h.Albedo), cost
}
