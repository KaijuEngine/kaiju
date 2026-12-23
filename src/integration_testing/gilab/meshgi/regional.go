package meshgi

import (
	"math"
	"sort"
)

// A chart is one oriented triangle. Area controls the base rate so
// long, thin triangles do not dominate the storage. A clear surface
// connection is mandatory, even on a single face.
type regional struct {
	p       *sharedPage
	lo, hi  vec
	dims    [3]int
	sources []Light
}

func newRegional(w *Scene, s Screen, density, budget int) *regional {
	p := newSharedPage(w, s, 1).(*sharedPage)
	p.dir = areaDirectionGrid(p.field, budget, false)
	for i, a := range p.field.Faces {
		area := a.B.Subtract(a.A).Cross(a.C.Subtract(a.A)).Length() * .5
		n := max(1, int(math.Ceil(math.Sqrt(float64(area))*float64(density))))
		p.cuts[i] = n
		p.base[i+1] = p.base[i] + 2*n*n
	}
	r := &regional{p: p}
	r.box(vec{-3.6, .8, -3.4}, vec{3.6, 2.8, 1.6}, [3]int{8, 3, 6})
	return r
}
func (r *regional) box(lo, hi vec, dims [3]int) {
	r.lo, r.hi, r.dims = lo, hi, dims
	r.sources = make([]Light, dims[0]*dims[1]*dims[2])
	for i := range r.sources {
		l := Light{Power: vec{1, 1, 1}}
		j := i
		for k, n := range dims {
			l.Position[k] = lo[k] + (hi[k]-lo[k])*scalar(j%n)/scalar(n-1)
			j /= n
		}
		r.sources[i] = l
	}
}
func (r *regional) coord(l Light) (vec, bool) {
	var u vec
	for k, p := range l.Position {
		if p < r.lo[k] || p > r.hi[k] {
			return vec{}, false
		}
		u[k] = (p - r.lo[k]) / (r.hi[k] - r.lo[k])
	}
	return u, true
}
func (r *regional) count() int { return r.p.base[len(r.p.cuts)] }

// Two uint32 per triangle (base and subdivisions), plus instance starts.
func (r *regional) bytes(words int) int {
	return 4 * (r.count()*words + 2*len(r.p.cuts) + len(r.p.field.Start) + 16)
}
func (r *regional) site(id int) Hit {
	p := r.p
	f := sort.Search(len(p.cuts), func(i int) bool { return p.base[i+1] > id })
	n := p.cuts[f]
	d := id - p.base[f]
	neg := d >= n*n
	if neg {
		d -= n * n
	}
	j := n - int(math.Ceil(math.Sqrt(float64(n*n-d))))
	col := d - j*(2*n-j)
	t := scalar(1. / 3)
	if col&1 != 0 {
		t = 2. / 3
	}
	h := p.field.Hit(f, (scalar(col/2)+t)/scalar(n), (scalar(j)+t)/scalar(n))
	if neg {
		h.Normal = h.Normal.Scale(-1)
		h.Side = -1
	}
	h.Albedo = vec{1, 1, 1}
	return h
}
func (r *regional) train(h Hit, lights []Light) ([]vec, int) {
	values := make([]vec, len(lights))
	if h.Normal.LengthSquared() == 0 {
		return values, 0
	}
	s := Solver{scene: r.p.field.W, Screen: r.p.field.S}
	calls := 0
	h.Albedo = vec{1, 1, 1}
	r.p.dir.integrate(h, func(_ int, b Hit, a scalar) {
		if b.Side == 0 {
			return
		}
		calls += len(lights)
		for j, l := range lights {
			values[j].AddAssign(s.Direct(b, l).Scale(a))
		}
	})
	return values, calls
}

type regStencil struct {
	id     [8]int
	weight [8]scalar
}

func (r *regional) stencil(uvw vec) regStencil {
	var st regStencil
	for j := range 8 {
		w := scalar(1)
		stride := 1
		for k, n := range r.dims {
			x := uvw[k] * scalar(n-1)
			i := min(int(x), n-2)
			a := x - scalar(i)
			if j&(1<<k) == 0 {
				w *= 1 - a
			} else {
				w *= a
				i++
			}
			st.id[j] += stride * i
			stride *= n
		}
		st.weight[j] = w
	}
	return st
}
func (r *regional) clear(l Light, st regStencil) bool {
	f := r.p.field
	for j, id := range st.id {
		q := r.sources[id].Position
		if st.weight[j] > 0 && (f.S.blocks(l.Position, q) || f.W.Occluded(l.Position, q.Subtract(l.Position), 1)) {
			return false
		}
	}
	return true
}
func regLerp(st regStencil, data []vec) vec {
	var v vec
	for i, w := range st.weight {
		v.AddAssign(data[st.id[i]].Scale(w))
	}
	return v
}
