package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

// Each category counts area samples, including any fresh corrections.
// The 32-ray ceiling allows at most 128 evaluations with paired poses.
type directWork struct {
	evaluated, geometry, blocked uint8
}

type directCache struct {
	active        bool    // shared field computed this update
	samples       []uint8 // evaluated samples in that field, by slot
	blockers      []int32 // last occluder + 1, only a candidate for a new segment
	extent        vec
	reach, radius scalar
}

func (c *surfaceCache) enableDirect(s *solution) {
	c.enableSelective(s)
	start := time.Now()
	c.direct = &directCache{
		samples:  make([]uint8, cap(c.slots)),
		blockers: make([]int32, cap(c.slots)),
	}
	s.buildTime += time.Since(start)
}

func (d *directCache) begin(l emitter) {
	d.active = false
	d.extent = vec{}
	d.extent[l.u], d.extent[l.v] = l.width*.5, l.height*.5
	d.radius = d.extent.Length()
	d.reach = matrix.Abs(l.normal[l.u])*d.extent[l.u] + matrix.Abs(l.normal[l.v])*d.extent[l.v]
}

// Bound the entire emitter, including its corners. A grazing sample must
// survive, even if the center is behind the receiver or outside the beam.
func (d *directCache) excluded(l emitter, f *face, p vec) bool {
	v := p.Subtract(l.center)
	if d.extent[f.axis]-v[f.axis]*f.sign < .001-.00001 {
		return true
	}
	z := v.Dot(l.normal)
	if z+d.reach < -.00001 {
		return true
	}
	if !l.spot {
		return false
	}
	// tan(acos(.96)) = 7/24. Bound the lateral reach by the emitter
	// radius plus the widest cone section. Pad for float32 rounding.
	r := d.radius + max(0, z+d.reach)*(7.0/24) + .0001
	return v.Dot(v)-z*z > r*r
}

// A previous hit is only a shortcut if it still blocks this exact segment.
// Use the same front-face, open interval and edge rules as world.trace.
func blocksLight(f *face, p, ray vec) bool {
	if ray[f.axis]*f.sign >= 0 {
		return false
	}
	t := (f.origin[f.axis] - p[f.axis]) / ray[f.axis]
	if t <= 0 || t >= .99999 {
		return false
	}
	u, v := p[f.u]+ray[f.u]*t, p[f.v]+ray[f.v]*t
	return u >= f.origin[f.u] && u <= f.end[f.u] && v >= f.origin[f.v] && v <= f.end[f.v]
}

// Check the exact spotlight angle before paying for visibility. Use the
// same cosine as the unmodified reference, including the soft cone edge.
func (work *directWork) sample(w *world, f *face, p vec, u, v scalar, hint *int32) vec {
	l := w.light
	ray := l.sample(u, v).Subtract(p)
	if l.spot && -ray.Dot(l.normal) <= .96*matrix.Sqrt(ray.Dot(ray))-.00001 {
		work.geometry++
		return vec{}
	}
	if hint != nil && *hint > 0 && blocksLight(&w.faces[*hint-1], p, ray) {
		work.blocked++
		return vec{}
	}
	work.evaluated++
	radiance, id := w.directSegment(f, p, ray)
	if hint != nil && id >= 0 {
		*hint = int32(id + 1)
	}
	return radiance
}

func (d *directCache) area(w *world, h hit, count int, seed uint32, i int, work *directWork) vec {
	f := &w.faces[h.face]
	p := f.offset(h.pos)
	if d.excluded(w.light, f, p) {
		work.geometry = uint8(count)
		d.samples[i] = 0
		return vec{}
	}
	a, b := scalar(.5), scalar(.5)
	if seed != 0 {
		r := rng(seed * 2654435769)
		a, b = r.next(), r.next()
	}
	var sum vec
	for j := range count {
		u, v := areaUV(j, count, a, b)
		sum = sum.Add(work.sample(w, f, p, u, v, &d.blockers[i]))
	}
	d.samples[i] = work.evaluated
	// Skipped samples are known zeroes. Keep them in the denominator.
	return sum.Scale(1 / scalar(count))
}

func (work *directWork) correction(w *world, h hit, u, v scalar, d *directCache) vec {
	if d == nil {
		work.evaluated++
		return w.direct(h, u, v)
	}
	f := &w.faces[h.face]
	return work.sample(w, f, f.offset(h.pos), u, v, nil)
}

// Collect the same counts with or without ray diagnostics. Read the work
// recorded during gather, before deferred requests can change residency.
func (c *surfaceCache) directEvaluations() int {
	total := 0
	for i := range c.gathered {
		total += int(c.spatial.tiles[i].work.evaluated)
	}
	return total
}
