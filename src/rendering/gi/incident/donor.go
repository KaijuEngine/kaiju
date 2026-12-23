// Copyright (c) 2015-present Brent Farris. MIT License.
package incident

import (
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type donorCache struct {
	propagation *propagation
	donors      []hit
	radiance    []matrix.Vec3
	indices     []uint16
	rows        [][]weightedDonor
	links       int
}

func (c *donorCache) bytes() int {
	if c == nil {
		return 0
	}
	return c.propagation.bytes() + int(unsafe.Sizeof(*c)) + cap(c.donors)*int(unsafe.Sizeof(hit{})) + cap(c.radiance)*int(unsafe.Sizeof(matrix.Vec3{})) + 2*cap(c.indices) +
		cap(c.rows)*int(unsafe.Sizeof([]weightedDonor{})) + c.links*int(unsafe.Sizeof(weightedDonor{}))
}

type weightedDonor struct {
	reflectance matrix.Vec3
	index       uint16
}

// NewCompactLevels builds a fixed shared area field without retaining
// per-ray positions. Use NewAreaLevels or NewRefinedLevels for exact audits.
// Changing the cell size requires a new field.
func NewCompactLevels(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3, cell matrix.Float, refined bool) (*Field, error) {
	if !(cell >= .0001 && cell <= 1e6) {
		return nil, errors.New("incident: invalid compact donor cell size")
	}
	return buildField(faces, levels, directions, sample, true, refined, cell, false)
}

type donorKey struct {
	face uint32
	xyz  [3]int64
}

type donorBuilder struct {
	field   *Field
	cache   *donorCache
	cell    matrix.Float
	buckets map[donorKey]uint16
	err     error
}

func newDonorBuilder(f *Field, c *donorCache, cell matrix.Float) *donorBuilder {
	return &donorBuilder{field: f, cache: c, cell: cell, buckets: make(map[donorKey]uint16)}
}

func (b *donorBuilder) representative(h hit) uint16 {
	k := donorKey{face: h.face}
	for axis, x := range h.position {
		k.xyz[axis] = int64(matrix.Floor(x / b.cell))
	}
	c := b.cache
	index, used := b.buckets[k]
	if used {
		delta := c.donors[index].position.Subtract(h.position)
		origin := h.position.Add(b.field.surfaces[h.face].lift)
		if delta.LengthSquared() == 0 || !b.field.tree.IsOccluded(tinybvh.Ray{Origin: origin, Direction: delta, Limit: 1}) {
			return index
		}
	}
	if len(c.donors) >= 1<<16 {
		b.err = errors.New("incident: donor capacity exceeded")
		return 0
	}
	index = uint16(len(c.donors))
	c.donors = append(c.donors, h)
	if !used {
		b.buckets[k] = index
	}
	return index
}

func (b *donorBuilder) storeRow(site int, hits []hit, samples []matrix.Vec3) bool {
	f := b.field
	row := make([]weightedDonor, f.counts[site])
	for j := range row {
		row[j] = weightedDonor{samples[j], b.representative(hits[j])}
		if b.err != nil {
			return false
		}
	}
	b.cache.rows[site] = row
	b.cache.links += len(row)
	return true
}

// ShareDonors reuses the light-to-surface query within one spatial cell on
// the same face. Each hit keeps its own material sample. A clear connection
// to the representative is necessary, but does not guarantee identical lamp
// visibility near a shadow edge. Zero restores exact point evaluation.
func (f *Field) ShareDonors(cell matrix.Float) error {
	if f.cache != nil && f.cache.rows != nil {
		return errors.New("incident: compact fields require rebuilding to change sharing")
	}
	if cell == 0 {
		f.cache = nil
		f.valid = false
		return nil
	}
	if f.tree == nil || !(cell >= .0001 && cell <= 1e6) {
		return errors.New("incident: invalid donor cell size or field")
	}
	var c donorCache
	c.indices = make([]uint16, len(f.hits))
	b := newDonorBuilder(f, &c, cell)
	for site, count := range f.counts {
		start := site * f.directions
		for j, h := range f.hits[start : start+int(count)] {
			c.indices[start+j] = b.representative(h)
			if b.err != nil {
				return b.err
			}
		}
	}
	c.radiance = make([]matrix.Vec3, len(c.donors))
	f.cache = &c
	f.valid = false
	return nil
}

func (f *Field) Donors() int {
	if f.cache == nil {
		return 0
	}
	return len(f.cache.donors)
}

// Neighboring sites often share the same shadowing and number of links.
// Spread nearby blocks over workers without changing any row's sum order.
func (c *donorCache) execute(size int, run func(int, int)) {
	const block = 32
	const lanes = 4
	if c.rows == nil || size <= block*lanes {
		parallel(size, run)
		return
	}
	parallel(lanes, func(first, end int) {
		for lane := first; lane < end; lane++ {
			for i := lane * block; i < size; i += lanes * block {
				run(i, min(size, i+block))
			}
		}
	})
}

func (f *Field) shadeCached() {
	c := f.cache
	c.execute(len(c.donors), func(first, end int) {
		for i := first; i < end; i++ {
			h := c.donors[i]
			c.radiance[i] = f.direct(h, f.surfaces[h.face])
		}
	})
	weight := 1 / (math.Pi * matrix.Float(f.directions))
	if c.rows != nil {
		c.execute(len(f.values), func(first, end int) {
			for i := first; i < end; i++ {
				// Keep running channels in registers. Preserve link order
				// and allow fused multiply-add as in the dense shared control.
				row := c.rows[i]
				var r, g, b matrix.Float
				for j := range row {
					link := &row[j]
					light := &c.radiance[link.index]
					r += light[0] * link.reflectance[0]
					g += light[1] * link.reflectance[1]
					b += light[2] * link.reflectance[2]
				}
				f.values[i] = matrix.Vec3{r * weight, g * weight, b * weight}
			}
		})
		for i, e := range f.emitted {
			f.values[i].AddAssign(e)
		}
		if c.propagation != nil {
			c.propagation.accumulate(c, f.values)
		}
		return
	}
	parallel(len(f.values), func(first, end int) {
		for i := first; i < end; i++ {
			start := i * f.directions
			var sum matrix.Vec3
			for k, idx := range c.indices[start : start+int(f.counts[i])] {
				var reflectance matrix.Vec3
				if f.sampled != nil {
					reflectance = f.sampled[start+k]
				} else {
					reflectance = f.surfaces[f.hits[start+k].face].reflectance
				}
				sum.AddAssign(c.radiance[idx].Multiply(reflectance))
			}
			f.values[i] = sum.Scale(weight)
		}
	})
}

// DonorError reruns exact-hit shading on the same visibility samples. It
// measures only the error of sharing direct illumination. Outside timing runs.
// Returns NaN for compact fields, which discard exact hit positions.
func (f *Field) DonorError() float64 {
	if f.cache != nil && f.cache.rows != nil {
		return math.NaN()
	}
	if !f.valid || f.cache == nil {
		return 0
	}
	ref := *f
	ref.values = make([]matrix.Vec3, len(f.values))
	parallel(len(ref.values), ref.shade)
	ref.resolveChart()
	var total, err float64
	for i, r := range ref.values {
		for k, x := range r {
			total += float64(x)
			err += float64(matrix.Abs(x - f.values[i][k]))
		}
	}
	if total == 0 && err == 0 {
		return 0
	}
	return err / total
}
