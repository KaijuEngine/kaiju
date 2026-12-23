package meshgi

import (
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// Build a rippled, pleated screen across two high-albedo bays. Staggered
// apertures let a light in the other bay illuminate just part of the room.
// Include both sides of a single zero-thickness sheet with varying normals.
func pleatedScene(t *testing.T) (*Scene, heldView, []heldView) {
	t.Helper()
	var parts []Instance
	panel := func(name string, o, u, v, rho vec) {
		m := &Mesh{Name: name, Positions: []vec{o, o.Add(u), o.Add(v), o.Add(u).Add(v)}, Indices: []uint32{0, 1, 2, 2, 1, 3}, Albedo: rho}
		parts = append(parts, placed(m, 0))
	}
	o := vec{-4, 0, -3.5}
	x, y, z := vec{8, 0, 0}, vec{0, 4, 0}, vec{0, 0, 7}
	white := vec{.76, .75, .73}
	panel("warm", o.Add(z), y, x, vec{.83, .47, .21})
	panel("cool", o, x, y, vec{.31, .53, .85})
	panel("floor", o, z, x, vec{.59, .57, .52})
	panel("ceiling", o.Add(y), x, z, white)
	panel("west", o, y, z, white)
	panel("east", o.Add(x), z, y, white)

	curtain := &Mesh{Name: "pleats", Albedo: vec{.72, .77, .66}}
	const nx, ny = 64, 24
	for j := 0; j <= ny; j++ {
		h := 4 * scalar(j) / ny
		for i := 0; i <= nx; i++ {
			u := 8*scalar(i)/nx - 4
			ridge := scalar(2-matrix.Abs(scalar(i%8)-4)) * .13
			d := ridge + .11*matrix.Sin(h*2+u*.91) + .06*matrix.Cos(u*4-h*.75)
			curtain.Positions = append(curtain.Positions, vec{u, h, d})
			// Six vertical rows out of every twelve contain staggered slots.
			if i == nx || j == ny || (i%4 != 0 && (j+(i/4%2)*6)%12 >= 3 && (j+(i/4%2)*6)%12 < 9) {
				continue
			}
			k := uint32(j*(nx+1) + i)
			curtain.Indices = append(curtain.Indices, k, k+1, k+nx+1, k+nx+1, k+1, k+nx+2)
		}
	}
	parts = append(parts, placed(curtain, 0))
	w, err := NewScene(parts)
	if err != nil {
		t.Fatal(err)
	}
	a := Camera{Eye: vec{-1.03, 1.27, 2.95}, Target: vec{.33, 1.89, 0}, Up: vec{0, 1, 0}, FovY: 72, Aspect: 16. / 9}
	b := a
	b.Eye, b.Target = vec{.64, 2.22, -3.17}, vec{-.07, 1.55, .02}
	l := Light{Position: vec{1.58, 2.75, 1.04}, Power: vec{10, 9, 8}}
	moved := Light{Position: vec{-2.02, .98, -1.23}, Power: vec{7, 10, 13}}
	base := a
	base.Eye, base.Target = vec{2.63, 1.82, 2.5}, vec{-.68, 1.76, 1.5}
	seed := heldView{"seed", base, Light{Position: vec{-.96, 2.31, 2.45}, Power: vec{8, 8, 8}}}
	return w, seed, []heldView{{"near", a, l}, {"far", b, l}, {"cross", b, moved}}
}

func responseGallery(c Camera) []heldView {
	a, b := c, c
	a.Eye, a.Target = vec{1.11, .72, 3.52}, vec{-.48, 1.01, -1.36}
	b.Eye, b.Target = vec{-2.79, 2.58, -3.26}, vec{.68, .59, .16}
	return []heldView{
		{"low", a, Light{Position: vec{-.97, .96, .34}, Power: vec{9, 12, 17}}},
		{"upper", b, Light{Position: vec{2.38, 2.47, -2.89}, Power: vec{20, 11, 7}}},
	}
}

// Shift the reference rays only. Centering them in a 16x9 grid would
// coincide exactly with every fifth site on the 80x45 discovery grid.
func responseHits(w *Scene, c Camera) []Hit {
	f := c.Target.Subtract(c.Eye).Normal()
	c.Right = f.Cross(c.Up).Normal()
	c.Up = c.Right.Cross(f)
	c.CenterX, c.CenterY = .5+.1875/16, .5+.3125/9
	q := NewSolver(w, Config{Width: 16, Height: 9, Pages: 1})
	q.discover(c)
	return q.view
}

func checkPleats(t *testing.T, w *Scene, seed heldView, views []heldView) {
	t.Helper()
	ref := NewSolver(w, DefaultConfig())
	ref.discover(seed.c)
	seen := map[vec]bool{}
	for _, h := range ref.view {
		seen[h.Normal] = true
	}
	var changed int
	for i, v := range views {
		var lit, shadow, facing, through int
		novel := map[vec]bool{}
		for _, h := range responseHits(w, v.c) {
			if h.Instance < 0 {
				t.Fatal("hole in outer room")
			}
			bright := luminance(ref.Direct(h, v.l)) > 0
			if bright {
				lit++
			} else {
				shadow++
			}
			if w.Instances[h.Instance].Mesh.Name == "pleats" {
				if (h.Side > 0) == (i == 0) {
					facing++
					if !seen[h.Normal] {
						novel[h.Normal] = true
					}
				}
			} else if h.Position[2]*v.c.Eye[2] < 0 {
				through++
			}
			if i == 2 && bright != (luminance(ref.Direct(h, views[1].l)) > 0) {
				changed++
			}
		}
		if lit == 0 || shadow == 0 || facing < 10 || len(novel) < 5 || through == 0 {
			t.Fatalf("%s invalid probe distribution lit=%d shadow=%d facing=%d novel=%d through=%d", v.name, lit, shadow, facing, len(novel), through)
		}
	}
	if changed < 10 {
		t.Fatalf("relocation changes only %d visibility classifications", changed)
	}
}

func TestPleatedScene(t *testing.T) {
	w, seed, v := pleatedScene(t)
	checkPleats(t, w, seed, v)
}

var responseLabels = [5]string{"first", "tail", "four", "fifth", "total"}

type responsePoint struct {
	h      Hit
	halves [2][5]vec
}

// Independent cosine sampling by rejection from the unit disk. Accumulate
// RGB separately at every order, including escape paths with zero energy.
func responseReference(w *Scene, v heldView, walks int) []responsePoint {
	hits := responseHits(w, v.c)
	out := make([]responsePoint, len(hits))
	ref := Solver{scene: w}
	parallel(len(hits), func(i int) {
		p := &out[i]
		p.h = hits[i]
		if p.h.Instance < 0 {
			return
		}
		rng := rand.New(rand.NewPCG(uint64(i), 0x8b96f31c))
		for half := range p.halves {
			var orders [5]vec
			for range walks / 2 {
				h := p.h
				weight := h.Albedo
				for k := range orders {
					var x, y, r2 scalar
					for {
						x, y = 2*scalar(rng.Float32())-1, 2*scalar(rng.Float32())-1
						r2 = x*x + y*y
						if r2 < 1 {
							break
						}
					}
					n := h.Normal
					a := vec{0, 0, 1}
					if matrix.Abs(n[2]) > .9 {
						a = vec{1, 0, 0}
					}
					b := n.Cross(a).Normal()
					d := b.Scale(x).Add(n.Cross(b).Scale(y)).Add(n.Scale(matrix.Sqrt(1 - r2)))
					next, ok := w.Trace(h.Position.Add(n.Scale(offset)), d, matrix.FloatMax)
					if !ok {
						break
					}
					orders[k].AddAssign(weight.Multiply(ref.Direct(next, v.l)))
					weight.MultiplyAssign(next.Albedo)
					h = next
				}
			}
			for k := range orders {
				orders[k].ScaleAssign(2 / scalar(walks))
			}
			middle := orders[1].Add(orders[2]).Add(orders[3])
			four := orders[0].Add(middle)
			p.halves[half] = [5]vec{orders[0], middle.Add(orders[4]), four, orders[4], four.Add(orders[4])}
		}
	})
	return out
}

func scoreResponse(t *testing.T, op splitTerms, name, view string, step int, points []responsePoint) {
	t.Helper()
	var scores [5]heldMetric
	var mae [5]scalar
	n := 0
	for _, p := range points {
		if p.h.Instance < 0 {
			continue
		}
		n++
		total, miss := probe27(t, op, p.h)
		first, tail, four, ok := op.Components(p.h)
		if ok != (miss == 0) {
			t.Fatalf("%s inconsistent coverage", name)
		}
		if !ok {
			first, tail, four = vec{}, vec{}, vec{}
		}
		tol := scalar(1e-5) * (1 + total.Length())
		if first.Add(tail).Subtract(total).Length() > tol {
			t.Fatalf("%s inconsistent terms", name)
		}
		fifth := total.Subtract(four)
		for k := range 3 {
			if !(first[k] >= 0 && first[k] < matrix.FloatMax && tail[k] >= -tol && tail[k] < matrix.FloatMax &&
				four[k] >= first[k]-tol && fifth[k] >= -tol) {
				t.Fatalf("%s invalid decomposition %v %v %v %v", name, first, tail, four, total)
			}
		}
		for k, estimate := range [5]vec{first, tail, four, fifth, total} {
			a, b := p.halves[0][k], p.halves[1][k]
			target := a.Add(b).Scale(.5)
			scores[k].add(luminance(estimate), luminance(target), matrix.Abs(luminance(a)-luminance(b))*.5, !ok)
			mae[k] += difference(estimate, target)
		}
	}
	for k, s := range scores {
		if n < 32 || !(s.ref > 0) {
			t.Fatalf("%s %s insufficient reference hits=%d energy=%g", view, responseLabels[k], n, s.ref)
		}
		// solver,view,step,term,hits,misses,brightness,error,mae,noise,missing,ref
		t.Logf("RESPONSEBLIND,%s,%s,%d,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", name, view, step, responseLabels[k],
			n, s.misses, s.estimate/s.ref, s.err/s.ref, mae[k]/scalar(n), s.noise/s.ref, s.missing/s.ref, s.ref)
	}
}

// Only the unscored seed camera and lamp are available during compilation.
// Never reset the operator when testing view and lighting changes.
func TestResponseBlind(t *testing.T) {
	names, gallery, c, l, cfg := experiment27(t)
	if os.Getenv("KAIJU_GI_27_MODES") == "" {
		names = []string{"strata"}
	}
	room, base, views := pleatedScene(t)
	checkPleats(t, room, base, views)
	run := func(w *Scene, seed heldView, tests []heldView) {
		refs := make([][]responsePoint, len(tests))
		for i, v := range tests {
			refs[i] = responseReference(w, v, 1024)
		}
		for _, name := range names {
			op, ok := NewOperator27(name, w, cfg).(splitTerms)
			if !ok {
				t.Fatalf("%s has no order decomposition", name)
			}
			for range 32 {
				op.Update(seed.c, seed.l, Screen{})
			}
			for i, v := range tests {
				for step := 1; step <= 64; step++ {
					op.Update(v.c, v.l, Screen{})
					if step == 1 || step == 4 || step == 64 {
						scoreResponse(t, op, name, v.name, step, refs[i])
					}
				}
			}
		}
	}
	run(room, base, views)
	run(gallery, heldView{"seed", c, l}, responseGallery(c))
}

// A change to the benchmark camera or transforms can leave a probe inside
// a prop. Check reference energy and visible, lit geometry before a long run.
func TestResponseReferences(t *testing.T) {
	w, _, views := pleatedScene(t)
	check := func(w *Scene, v heldView) {
		var sums [5]scalar
		s := Solver{scene: w}
		lit, n := 0, 0
		for _, p := range responseReference(w, v, 16) {
			if p.h.Instance < 0 {
				continue
			}
			n++
			if luminance(s.Direct(p.h, v.l)) > 0 {
				lit++
			}
			for _, terms := range p.halves {
				for k, x := range terms {
					sums[k] += luminance(x)
				}
				if difference(terms[0].Add(terms[1]), terms[4]) > 1e-5*(1+terms[4].Length()) {
					t.Fatal("inconsistent reference terms")
				}
			}
		}
		t.Logf("%s hits=%d lit=%d reference terms=%g", v.name, n, lit, sums)
		if n < 32 || lit == 0 || lit == n || sums[0] <= 0 || sums[3] <= 0 {
			t.Fatalf("degenerate %s view", v.name)
		}
	}
	for _, v := range views {
		check(w, v)
	}
	if _, err := os.Stat(benchmarkGallery()); os.IsNotExist(err) {
		return
	}
	g, c, _, _, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range responseGallery(c) {
		check(g, v)
	}
}
