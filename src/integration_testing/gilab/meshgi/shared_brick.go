package meshgi

import (
	"math"
	"unsafe"
)

// One loaded light cell. Evaluate requested addresses of a conceptual
// eight-corner table, never precomputing through a disconnected wall.
type sharedBrick struct {
	p       *sharedPage
	scale   scalar
	lamps   [8]Light
	weights [8]scalar
	tests   int
}

func newSharedBrick(w *Scene, s Screen, n int) sharedWorld {
	return &sharedBrick{p: newSharedPage(w, s, 64).(*sharedPage), scale: scalar(n)}
}
func (b *sharedBrick) Stats() sharedStats {
	st := b.p.Stats()
	st.Bytes += int(unsafe.Sizeof(*b))
	st.Checks = b.tests
	return st
}
func (b *sharedBrick) Relight(l Light) {
	b.p.Relight(l)
	b.tests = 0
	for i := range b.lamps {
		c := l
		weight := scalar(1)
		for k, v := range l.Position {
			x := v*b.scale - .37
			floor := scalar(math.Floor(float64(x)))
			frac := x - floor
			if i&(1<<k) != 0 {
				floor++
				weight *= frac
			} else {
				weight *= 1 - frac
			}
			c.Position[k] = (floor + .37) / b.scale
		}
		b.tests++
		if b.p.field.S.blocks(l.Position, c.Position) || b.p.field.W.Occluded(l.Position, c.Position.Subtract(l.Position), 1) {
			weight = 0
		}
		b.lamps[i], b.weights[i] = c, weight
	}
}
func (b *sharedBrick) Query(h Hit) vec { v, _ := b.QueryCost(h); return v }
func (b *sharedBrick) QueryCost(h Hit) (vec, int) {
	_, site := b.p.address(h)
	if !b.p.connected(h, site) {
		return vec{}, 1
	}
	values, n := b.fill(site)
	var sum vec
	for j, x := range values {
		sum.AddAssign(x.Scale(b.weights[j]))
	}
	return sum.Multiply(h.Albedo), n + 1
}

// Sample a site without any knowledge of where inside the light cell
// the light actually is. These RGB values can be reused anywhere in it.
func (b *sharedBrick) fill(site Hit) ([8]vec, int) {
	var values [8]vec
	s := Solver{scene: b.p.field.W, Screen: b.p.field.S}
	tests := b.p.dir.budget
	b.p.dir.integrate(site, func(_ int, h Hit, a scalar) {
		if h.Side == 0 {
			return
		}
		for j, l := range b.lamps {
			tests++
			values[j].AddAssign(s.Direct(h, l).Scale(a))
		}
	})
	return values, tests
}
