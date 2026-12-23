package meshgi

import (
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Exact-depth intervention. Same antipodal Fibonacci lines as the sweep,
// but trace at the true receiver instead of reading a nearby beam column.
type sharedAxis struct {
	s     Solver
	axes  []vec
	light Light
}

func newSharedAxis(w *Scene, s Screen, n int) sharedWorld {
	q := &sharedAxis{s: Solver{scene: w, Screen: s}, axes: make([]vec, n)}
	for i := range n {
		z := (float64(i) + .5) / float64(n)
		r := math.Sqrt(1 - z*z)
		sn, cs := math.Sincos(2 * math.Pi * .6180339887498949 * float64(i))
		q.axes[i] = vec{scalar(r * cs), scalar(r * sn), scalar(z)}
	}
	return q
}
func (q *sharedAxis) Stats() sharedStats {
	return sharedStats{Bytes: int(unsafe.Sizeof(*q)) + size(q.axes)}
}
func (q *sharedAxis) Relight(l Light) { q.light = l }
func (q *sharedAxis) Query(h Hit) vec { v, _ := q.QueryCost(h); return v }
func (q *sharedAxis) QueryCost(h Hit) (vec, int) {
	p := h.Position.Add(h.Normal.Scale(offset))
	var sum vec
	var total scalar
	checks := 0
	for _, d := range q.axes {
		a := h.Normal.Dot(d)
		if a < 0 {
			d = d.Scale(-1)
			a = -a
		}
		total += a
		if a == 0 {
			continue
		}
		checks++
		b, ok := q.s.scene.Trace(p, d, matrix.FloatMax)
		if ok && !q.s.Screen.blocks(p, b.Position) {
			checks++
			sum.AddAssign(q.s.Direct(b, q.light).Scale(a))
		}
	}
	if total == 0 {
		return vec{}, checks
	}
	return sum.Multiply(h.Albedo).Scale(1 / total), checks
}

// A surface page is independent of camera and light. Each triangle side
// holds n² equal-area subtriangles in row order. The page experiment
// evaluates only requested addresses with exact lamp visibility, without
// pretending this is the cost of reading a fully populated atlas.
type sharedPage struct {
	field *areaField
	base  []int
	cuts  []int
	dir   *areaDirection
}

func newSharedPage(w *Scene, s Screen, res int) sharedWorld {
	f := newAreaField(w, s, Light{})
	f.Exact = true
	p := &sharedPage{field: f, base: make([]int, len(f.Faces)+1), cuts: make([]int, len(f.Faces)), dir: areaDirectionGrid(f, 1024, false)}
	for j, a := range f.Faces {
		length := max(a.A.Subtract(a.B).Length(), a.B.Subtract(a.C).Length(), a.C.Subtract(a.A).Length())
		n := max(1, int(math.Ceil(float64(length)*float64(res))))
		p.cuts[j] = n
		p.base[j+1] = p.base[j] + 2*n*n
	}
	return p
}
func (p *sharedPage) Stats() sharedStats {
	return sharedStats{Bytes: int(unsafe.Sizeof(*p)) + p.field.Bytes() + size(p.cuts) + size(p.base) + p.dir.Bytes(), Sites: p.base[len(p.cuts)]}
}
func (p *sharedPage) Relight(l Light) { p.field.Lamp = l }
func (p *sharedPage) address(h Hit) (int, Hit) {
	f := p.field.Start[h.Instance] + h.Triangle
	n := p.cuts[f]
	c := areaCellAt(h, n)
	id := p.base[f] + c.j*(2*n-c.j) + 2*c.i
	t := scalar(1. / 3)
	if c.upper {
		id++
		t = 2. / 3
	}
	if h.Side < 0 {
		id += n * n
	}
	a := p.field.Faces[f]
	u, v := (scalar(c.i)+t)/scalar(n), (scalar(c.j)+t)/scalar(n)
	h.Position = a.A.Add(a.B.Subtract(a.A).Scale(u)).Add(a.C.Subtract(a.A).Scale(v))
	h.U, h.V = u, v
	// Store unit receiver reflectance. The real material is applied at lookup.
	h.Albedo = vec{1, 1, 1}
	return id, h
}
func (p *sharedPage) connected(h, b Hit) bool {
	delta := h.Normal.Scale(offset)
	x, y := h.Position.Add(delta), b.Position.Add(delta)
	return x == y || !p.field.S.blocks(x, y) && !p.field.W.Occluded(x, y.Subtract(x), 1)
}
func (p *sharedPage) Query(h Hit) vec { v, _ := p.QueryCost(h); return v }
func (p *sharedPage) QueryCost(h Hit) (vec, int) {
	_, b := p.address(h)
	if !p.connected(h, b) {
		return vec{}, 1
	}
	rgb, c := p.dir.Query(b)
	return rgb.Multiply(h.Albedo), 1 + c.Rays + c.Shadows
}
