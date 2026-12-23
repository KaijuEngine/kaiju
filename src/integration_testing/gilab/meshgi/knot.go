package meshgi

import (
	"math"
	"unsafe"
)

// Four vertices suffice for affine interpolation. Sort the three source
// coordinates inside a cube, then step from low to high corner in this
// order. A dyadic shift avoids placing vertices on common integer walls.
func knotSimplex(p vec) (v [4]vec, weights [4]scalar) {
	const pitch, shift = .5, .1875
	var f vec
	for i, x := range p {
		lo := scalar(math.Floor(float64((x - shift) / pitch)))
		v[0][i] = lo*pitch + shift
		f[i] = (x - v[0][i]) / pitch
	}
	a, b, c := 0, 1, 2
	if f[a] < f[b] {
		a, b = b, a
	}
	if f[b] < f[c] {
		b, c = c, b
	}
	if f[a] < f[b] {
		a, b = b, a
	}
	for j, axis := range [3]int{a, b, c} {
		v[j+1] = v[j]
		v[j+1][axis] += pitch
	}
	return v, [4]scalar{1 - f[a], f[a] - f[b], f[b] - f[c], f[c]}
}

type knotSlots struct {
	pos   [4]vec
	valid [4]bool
}

type knotPlan struct {
	weight [4]scalar
	fill   [4]bool
	exact  scalar
}

// Find reusable vertices before evicting anything. Only missing visible
// vertices require new illumination. Replace obstructed weights with an
// actual sample at the source. Never donate them to a surviving vertex.
func (c *knotSlots) plan(s *Solver, l Light, st *Stats) (r knotPlan) {
	if l.U.Cross(l.V).LengthSquared() > 0 {
		r.exact = 1
		return
	}
	v, w := knotSimplex(l.Position)
	for i, x := range w {
		if x == 0 {
			continue
		}
		delta := v[i].Subtract(l.Position)
		if delta != (vec{}) {
			st.RayChecks++
			if s.Screen.blocks(l.Position, l.Position.Add(delta.Scale(1.00001))) || s.scene.Occluded(l.Position, delta, 1.00001) {
				r.exact += x
				st.Unmapped++
				w[i] = 0
				continue
			}
		}
		for j, q := range c.pos {
			if c.valid[j] && q == v[i] {
				r.weight[j] = x
				w[i] = 0
				break
			}
		}
	}
	for i, x := range w {
		if x == 0 {
			continue
		}
		for j, u := range r.weight {
			if u != 0 {
				continue
			}
			c.valid[j], c.pos[j] = true, v[i]
			r.weight[j], r.fill[j] = x, true
			st.Rebuilt++
			break
		}
	}
	return
}

// Knot and Reconnect share traced walks and exchange weights. Keep order
// one exact. Store only the two unit-power suffix sums needed to recover
// both the five-order result and its four-order counterpart.
type knotTail struct{ middle, last vec }

type knot struct {
	*reconnect
	slots        knotSlots
	cache        [][4]knotTail
	first, tails int
}

func newKnot(w *Scene, dense bool) pathKernel {
	return &knot{reconnect: newReconnect(w, dense).(*reconnect)}
}

func (k *knot) bytes() int {
	return int(unsafe.Sizeof(*k)) + k.reconnect.bytes() + size(k.cache)
}

func (k *knot) Build(hits []Hit, s Screen) Stats {
	st := k.reconnect.Build(hits, s)
	k.slots = knotSlots{}
	if cap(k.cache) < len(k.paths) {
		k.cache = make([][4]knotTail, len(k.paths))
	}
	k.cache = k.cache[:len(k.paths)]
	k.first, k.tails = 0, 0
	for i := range k.paths {
		if k.paths[i].count > 0 {
			k.first++
		}
		if k.paths[i].count > 1 {
			k.tails++
		}
	}
	st.Bytes = k.bytes()
	return st
}

func knotEvaluate(s *Solver, p *exchangePath, position vec) (t knotTail) {
	l := Light{Position: position, Power: vec{1, 1, 1}}
	for j := 1; j < p.count; j++ {
		v := &p.vertices[j]
		x := s.direct(v.position, v.normal, v.throughput, l, 1)
		if j == depth-1 {
			t.last = x
		} else {
			t.middle.AddAssign(x)
		}
	}
	return
}

func (k *knot) Relight(l Light, out []pathValue) Stats {
	if k.revision != k.scene.revision || l.U.Cross(l.V).LengthSquared() > 0 || k.tails == 0 {
		st := k.reconnect.Relight(l, out)
		st.Bytes = k.bytes()
		return st
	}
	st := Stats{Bytes: k.bytes(), Edges: k.edges + len(k.paths)}
	s := Solver{scene: k.scene, Screen: k.screen}
	plan := k.slots.plan(&s, l, &st)
	fills := st.Rebuilt
	if plan.exact > 0 {
		fills++
		st.Edges += k.tails
	}
	st.Direct = k.first + fills*(k.direct-k.first)
	for _, w := range plan.weight {
		if w > 0 {
			st.Edges += k.tails
		}
	}
	parallel(len(k.paths), func(i int) {
		p := &k.paths[i]
		if p.count == 0 {
			return
		}
		v := &p.vertices[0]
		first := s.direct(v.position, v.normal, v.throughput, l, 1)
		var middle, last vec
		if p.count > 1 {
			for j, w := range plan.weight {
				if w == 0 {
					continue
				}
				t := &k.cache[i][j]
				if plan.fill[j] {
					*t = knotEvaluate(&s, p, k.slots.pos[j])
				}
				middle.AddAssign(t.middle.Scale(w))
				last.AddAssign(t.last.Scale(w))
			}
			if plan.exact > 0 {
				t := knotEvaluate(&s, p, l.Position)
				middle.AddAssign(t.middle.Scale(plan.exact))
				last.AddAssign(t.last.Scale(plan.exact))
			}
		}
		p.value = pathValue{first, middle.Add(last).Multiply(l.Power), first.Add(middle.Multiply(l.Power))}
	})
	k.gather(out)
	return st
}
