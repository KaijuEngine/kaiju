// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/tinybvh"
)

// NewPropagation reuses a fixed compact field for a finite number of diffuse
// orders. An order of one is the ordinary first-bounce control. Updates solve
// from the current lights, so no energy from a removed lamp can survive.
// The extra orders use a non-expansive gather and never read display padding.
func NewPropagation(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3, cell matrix.Float, bounces int) (*Field, error) {
	return NewEmissivePropagation(faces, levels, directions, sample, cell, bounces, false, nil)
}

// NewGuidedPropagation narrows rectangular proposals when opaque parallel
// surfaces cover at least three quarters of the donor. It falls back to the
// original proposals for nonrectangular donors and scenes over 512 triangles.
func NewGuidedPropagation(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3, cell matrix.Float, bounces int) (*Field, error) {
	return NewEmissivePropagation(faces, levels, directions, sample, cell, bounces, true, nil)
}

// NewEmissivePropagation adds textured outgoing radiance to a compact
// area-sampled field. emit is a linear RGB lookup at the same barycentrics
// as sample and must support concurrent reads. A nil lookup emits nothing.
// Rebuild on material edits. Only the integrated source term is retained.
func NewEmissivePropagation(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3, cell matrix.Float, bounces int, guided bool, emit func(int, matrix.Float, matrix.Float) matrix.Vec3) (*Field, error) {
	if !(cell >= .0001 && cell <= 1e6) {
		return nil, errors.New("incident: invalid compact donor cell size")
	}
	if bounces < 1 || bounces > 16 {
		return nil, errors.New("incident: expected 1 to 16 diffuse orders")
	}
	f, err := buildSources(faces, levels, directions, sample, true, true, cell, guided, emit)
	if err != nil || bounces == 1 {
		return f, err
	}
	c := f.cache
	// Reserve both restart arrays before the field is admitted to any
	// snapshot budget. Relighting cannot grow their retained capacity.
	n := len(f.values)
	saved := make([]matrix.Vec3, 2*n)
	p := &propagation{
		orders: bounces, levels: slices.Clone(levels), taps: make([]donorTap, len(c.donors)),
		scale: make([]matrix.Vec3, n), scratch: make([]matrix.Vec3, n), first: make([]matrix.Vec3, n),
		saved: restartSolution{first: saved[:n:n], total: saved[n:]},
	}
	offsets := make([]int, len(faces))
	for i := 1; i < len(faces); i++ {
		offsets[i] = offsets[i-1] + gi.Stride(int(levels[i-1]))
	}
	for i, h := range c.donors {
		p.taps[i] = f.makeTap(h, faces[h.face], int(levels[h.face]), offsets[h.face])
	}
	for i := range c.rows {
		// The quadrature may locally overestimate the projected solid
		// angle. Cap each channel's row sum at one for feedback only.
		var sum matrix.Vec3
		for _, weight := range c.rows[i].reflectance {
			sum.AddAssign(weight)
		}
		for k, x := range sum {
			p.scale[i][k] = 1 / max(x, matrix.Float(directions))
		}
	}
	p.contractive = p.decays(c)
	c.propagation = p
	return f, nil
}

type propagation struct {
	contractive           bool
	levels                []uint8
	age                   int
	orders                int
	taps                  []donorTap
	scale, scratch, first []matrix.Vec3
	saved                 restartSolution
}

// An immutable field fixes the transfer operator and number of orders.
// Store one activation independently of both display and rolling feedback.
type restartSolution struct {
	first, total []matrix.Vec3
	light        Point
	valid        bool
}

type donorTap struct {
	sites  [3]uint16
	weight matrix.Vec3
}

func (p *propagation) bytes() int {
	if p == nil {
		return 0
	}
	vectors := cap(p.scale) + cap(p.scratch) + cap(p.first) + cap(p.saved.first) + cap(p.saved.total)
	return cap(p.levels) + int(unsafe.Sizeof(*p)) + cap(p.taps)*int(unsafe.Sizeof(donorTap{})) + vectors*int(unsafe.Sizeof(matrix.Vec3{}))
}

func (f *Field) makeTap(h hit, face Triangle, n, offset int) donorTap {
	// Recover coordinates on the dominant plane. Use the same centered
	// vertices and inset boundary origins as the first-hit builder.
	a := face.P[0].Subtract(f.center)
	u, v := face.P[1].Subtract(f.center).Subtract(a), face.P[2].Subtract(f.center).Subtract(a)
	d := h.position.Subtract(a)
	cross := u.Cross(v)
	k := 0
	for axis := 1; axis < 3; axis++ {
		if matrix.Abs(cross[axis]) > matrix.Abs(cross[k]) {
			k = axis
		}
	}
	x := min(matrix.Float(n), max(0, d.Cross(v)[k]/cross[k]*matrix.Float(n)))
	y := min(matrix.Float(n)-x, max(0, u.Cross(d)[k]/cross[k]*matrix.Float(n)))
	i := min(int(x), n-1)
	j := min(int(y), n-1-i)
	x -= matrix.Float(i)
	y -= matrix.Float(j)
	var result donorTap
	start := h.position.Add(f.surfaces[h.face].lift)
	add := func(l, r, s int, w matrix.Float) {
		if w <= 0 {
			return
		}
		tx, ty, den := matrix.Float(r), matrix.Float(s), matrix.Float(n)
		if r == 0 || s == 0 || r+s == n {
			tx += .01
			ty += .01
			den += .03
		}
		end := a.Add(u.Scale(tx / den)).Add(v.Scale(ty / den)).Add(f.surfaces[h.face].lift)
		delta := end.Subtract(start)
		if delta.LengthSquared() != 0 && f.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: delta, Limit: 1}) {
			return
		}
		result.sites[l] = uint16(offset + gi.Index(n, r, s))
		result.weight[l] = w
	}
	if x+y > 1 && i+j+2 <= n {
		add(0, i+1, j+1, x+y-1)
		add(1, i, j+1, 1-x)
		add(2, i+1, j, 1-y)
	} else {
		add(0, i, j, 1-x-y)
		add(1, i+1, j, x)
		add(2, i, j+1, y)
	}
	if w := result.weight[0] + result.weight[1] + result.weight[2]; w > 0 {
		result.weight.ScaleAssign(1 / w)
	}
	return result
}

func (p *propagation) restart(c *donorCache, total []matrix.Vec3, light Point) {
	p.age = 0
	s := &p.saved
	// A match against a finite saved first order proves the new one
	// is finite too. The caller resolves seams and padding afterwards.
	if s.valid && s.light == light && slices.Equal(s.first, total) {
		copy(p.first, total)
		copy(p.scratch, s.total)
		copy(total, s.total)
		return
	}
	p.accumulate(c, total)
	for i := range total {
		if !within(p.first[i], 0, matrix.FloatMax) || !within(total[i], 0, matrix.FloatMax) {
			return
		}
	}
	copy(s.first, p.first)
	copy(s.total, total)
	s.light, s.valid = light, true
}

func (p *propagation) accumulate(c *donorCache, total []matrix.Vec3) {
	// Compare incoming energy before mixing in history. A tiny lamp
	// displacement can put every direct segment behind a blocker. Rebase
	// on a large change or loss of support. Otherwise replace the old
	// first order before advancing the remaining diffuse tail.
	if p.age != 0 {
		var energy, change matrix.Float
		// A bright room must not mask a newly black receiver elsewhere.
		// Check support separately on each face and in each color channel,
		// without using the display seam or padding values.
		start := 0
		for _, n := range p.levels {
			end := start + gi.Stride(int(n))
			var before, after matrix.Vec3
			for i := start; i < end; i++ {
				for k, v := range total[i] {
					old := p.first[i][k]
					before[k] += old
					after[k] += v
					energy += v
					change += matrix.Abs(v - old)
					p.scratch[i][k] = v + max(0, p.scratch[i][k]-old)
				}
			}
			for k := range before {
				if (before[k] == 0) != (after[k] == 0) {
					p.age = 0
				}
			}
			start = end
		}
		if energy == 0 || change > energy*.1 {
			p.age = 0
		}
	}
	copy(p.first, total)
	prev := total
	last := p.orders
	if p.age != 0 {
		// Scratch contains the corrected unpadded sum. One iteration
		// applies the current direct term plus transport of that sum.
		prev = p.scratch
		last = 2
	}
	for order := 2; order <= last; order++ {
		// All donors are sampled before overwriting any site. The direct
		// light scratch can be reused once its first order has been gathered.
		p.transfer(c, prev, total)
		prev = p.scratch
	}
	copy(p.scratch, total)
}

// FeedbackAge counts consecutive incremental steps since a full solution.
func (f *Field) FeedbackAge() int {
	if f.cache == nil || f.cache.propagation == nil {
		return 0
	}
	return f.cache.propagation.age
}

// transfer reads all three taps of each donor before writing any sites,
// so prev may alias scratch. A nil total requests only the next order.
func (p *propagation) transfer(c *donorCache, prev, total []matrix.Vec3) {
	c.execute(len(c.donors), func(first, end int) {
		for i := first; i < end; i++ {
			t := &p.taps[i]
			a, b, d := prev[t.sites[0]], prev[t.sites[1]], prev[t.sites[2]]
			c.radiance[i] = a.Scale(t.weight[0]).Add(b.Scale(t.weight[1])).Add(d.Scale(t.weight[2]))
		}
	})
	c.execute(len(prev), func(first, end int) {
		for i := first; i < end; i++ {
			row := &c.rows[i]
			indices := row.indices[:len(row.reflectance)]
			var r, g, b matrix.Float
			for j := range row.reflectance {
				w := &row.reflectance[j]
				light := &c.radiance[indices[j]]
				r += light[0] * w[0]
				g += light[1] * w[1]
				b += light[2] * w[2]
			}
			next := matrix.Vec3{r, g, b}.Multiply(p.scale[i])
			p.scratch[i] = next
			if total != nil {
				total[i].AddAssign(next)
			}
		}
	})

}

// The transport matrix T is nonnegative. Thus the largest channel of
// T^k applied to the all-ones field bounds its maximum absolute row sum.
// Only keep a rolling solution indefinitely if energy demonstrably decays.
// The 0.9 cutoff leaves ample margin for floating-point summation. No light
// or display padding participates. All scratch is overwritten on first use.
func (p *propagation) decays(c *donorCache) bool {
	for i := range p.scratch {
		p.scratch[i] = matrix.Vec3One()
	}
	for range 8 {
		p.transfer(c, p.scratch, nil)
		decayed := true
		for _, v := range p.scratch {
			if !within(v, 0, .9) {
				decayed = false
				break
			}
		}
		if decayed {
			return true
		}
	}
	return false
}
