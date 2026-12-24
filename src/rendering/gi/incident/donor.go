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
	rows        []donorRow
	links       int
}

func (c *donorCache) bytes() int {
	if c == nil {
		return 0
	}
	return c.propagation.bytes() + int(unsafe.Sizeof(*c)) + cap(c.donors)*int(unsafe.Sizeof(hit{})) + cap(c.radiance)*int(unsafe.Sizeof(matrix.Vec3{})) + 2*cap(c.indices) +
		cap(c.rows)*int(unsafe.Sizeof(donorRow{})) + c.links*int(unsafe.Sizeof(matrix.Vec3{})+unsafe.Sizeof(uint16(0)))
}

// Separate columns avoid alignment padding after every donor index.
type donorRow struct {
	reflectance []matrix.Vec3
	indices     []uint16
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
	buckets map[uint64]uint16
	wide    map[donorKey]uint16
	err     error
}

func newDonorBuilder(f *Field, c *donorCache, cell matrix.Float) *donorBuilder {
	return &donorBuilder{field: f, cache: c, cell: cell, buckets: make(map[uint64]uint16)}
}

// Use a single-word lookup when the rebased grid fits. This is an exact
// encoding, never a hash used as identity. Outliers use the full key.
func (k donorKey) compact() (uint64, bool) {
	x, y, z := k.xyz[0]+32768, k.xyz[1]+32768, k.xyz[2]+32768
	if uint64(x|y|z|int64(k.face)) > math.MaxUint16 {
		return 0, false
	}
	return uint64(k.face)<<48 | uint64(x)<<32 | uint64(y)<<16 | uint64(z), true
}

func (b *donorBuilder) representative(h hit) uint16 {
	k := donorKey{face: h.face}
	for axis, x := range h.position {
		k.xyz[axis] = int64(matrix.Floor(x / b.cell))
	}
	c := b.cache
	key, compact := k.compact()
	var index uint16
	var used bool
	if compact {
		index, used = b.buckets[key]
	} else {
		index, used = b.wide[k]
	}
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
	if !used && compact {
		b.buckets[key] = index
	} else if !used {
		if b.wide == nil {
			b.wide = make(map[donorKey]uint16)
		}
		b.wide[k] = index
	}
	return index
}

// The completed trace window has a known link count. Allocate exactly that
// many entries once per column, then partition them in site order. Serial
// tracing uses the same path with a single row.
func (b *donorBuilder) storeRows(first, end int, hits []hit, samples []matrix.Vec3) bool {
	f := b.field
	counts := f.counts[first:end]
	total := 0
	for _, count := range counts {
		total += int(count)
	}
	weights := make([]matrix.Vec3, total)
	indices := make([]uint16, total)
	for i, count := range counts {
		n, at := int(count), i*f.directions
		row := donorRow{weights[:n:n], indices[:n:n]}
		copy(row.reflectance, samples[at:at+n])
		for j, h := range hits[at : at+n] {
			row.indices[j] = b.representative(h)
			if b.err != nil {
				return false
			}
		}
		b.cache.rows[first+i] = row
		weights, indices = weights[n:], indices[n:]
	}
	b.cache.links += total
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

func (f *Field) shadeCached(restart bool) {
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
				f.values[i] = matrix.Vec3{r * weight, g * weight, b * weight}
			}
		})
		for i, e := range f.emitted {
			f.values[i].AddAssign(e)
		}
		if p := c.propagation; p != nil {
			if restart {
				p.restart(c, f.values, f.lights[0])
			} else {
				p.accumulate(c, f.values)
			}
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
