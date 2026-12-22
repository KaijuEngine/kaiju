package meshgi

import (
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Revisit a high-flux direction with a paired residual. Retain geometry,
// never the old correction. A moving point light can change shadows even
// when its contribution at a proxy is unchanged.
type residual27 struct {
	*sparse27
	raw               []vec
	samples           []residualHit27
	cursor, remaining int
}
type residualHit27 struct {
	h     Hit
	donor uint16
}

func (op *residual27) Update(c Camera, l Light, screen Screen) Stats {
	start := time.Now()
	g := op.sparse27
	prev := g.light
	prev.Power = l.Power
	r := g.Update(c, l, screen)
	n := len(g.patches) - 1
	if r.Rebuilt != 0 {
		op.samples = make([]residualHit27, n+1)
		op.raw = make([]vec, n+1)
		op.cursor = 0
	}
	r.Bytes += size(op.raw) + size(op.samples) + int(unsafe.Sizeof(*op))
	if prev != l || r.Rebuilt != 0 {
		op.remaining = n
	}
	if n == 0 || (op.remaining == 0 && r.Active == 0) {
		return r
	}
	l.Power = vec{1, 1, 1}
	budget := min(64, op.remaining)
	evaluator := Solver{scene: g.scene, Screen: screen}
	// Select a slot before tracing. Replace its original direct term with
	// the measured one at exactly 1/128 weight, leaving the tail untouched.
	parallel(budget, func(j int) {
		i := 1 + (op.cursor+j)%n
		row := &g.rows[i]
		var best scalar
		k := 0
		for slot, id := range row {
			if v := luminance(g.direct[id]); v > best {
				best, k = v, slot
			}
		}
		p := &g.patches[i]
		d := direction(p.normal, hash(uint32(i)), uint32(k))
		a := p.pos.Add(p.normal.Scale(offset))
		h, ok := g.scene.Trace(a, d, matrix.FloatMax)
		if !ok || screen.blocks(a, h.Position) {
			h = Hit{Instance: -1}
		}
		op.samples[i] = residualHit27{h, row[k]}
	})
	r.Fresh += budget
	count := budget
	if r.Active != 0 {
		copy(op.raw, g.incident)
		count = n
	}
	parallel(count, func(j int) {
		i := 1 + (op.cursor+j)%n
		sample := op.samples[i]
		g.incident[i] = op.raw[i]
		if sample.donor == 0 {
			return
		}
		v := evaluator.Direct(sample.h, l)
		x := g.incident[i].Add(v.Subtract(g.direct[sample.donor]).Scale(1.0 / sparseFine27))
		for k := range 3 {
			x[k] = max(0, x[k])
		}
		g.incident[i] = x
	})
	// During an idle fill only the new cohort needs reevaluation.
	op.cursor = (op.cursor + budget) % n
	op.remaining -= budget
	r.Direct += count // conservative upper bound including empty slots
	r.Corrected = count
	r.Active = max(r.Active, count)
	r.Total = time.Since(start)
	return r
}
