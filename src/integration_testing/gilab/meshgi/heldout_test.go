package meshgi

import (
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

type heldView struct {
	name string
	c    Camera
	l    Light
}

// A folded thin divider hides one side of a closed room. The orange
// reflector behind the first camera becomes visible after the cut.
// Reuse the operator across the cut and a subsequent source relocation.
func heldFixture(t *testing.T) (*Scene, []heldView) {
	t.Helper()
	var parts []Instance
	panel := func(name string, o, u, v, rho vec) {
		m := &Mesh{Name: name, Positions: []vec{o, o.Add(u), o.Add(v), o.Add(u).Add(v)}, Indices: []uint32{0, 1, 2, 2, 1, 3}, Albedo: rho}
		parts = append(parts, placed(m, 0))
	}
	o := vec{-2.8, 0, -2.3}
	x, y, z := vec{5.6, 0, 0}, vec{0, 3.2, 0}, vec{0, 0, 4.6}
	plaster := vec{.62, .63, .61}
	panel("orange", o.Add(z), y, x, vec{.81, .32, .11})
	panel("floor", o, z, x, vec{.49, .44, .42})
	panel("ceiling", o.Add(y), x, z, plaster)
	panel("end", o, x, y, plaster)
	panel("west", o, y, z, plaster)
	panel("east", o.Add(x), z, y, vec{.18, .63, .75})
	seam := vec{.1, 0, .35}
	height := vec{0, 2.35, 0}
	panel("divider", seam, vec{0, 0, -2.65}, height, plaster)
	panel("wing", seam, vec{1, 0, .75}, height, plaster)
	panel("shelf", vec{-2.8, .9, -1.78}, vec{0, 0, 1.72}, vec{1.3, .41, .08}, vec{.18, .72, .29})
	w, err := NewScene(parts)
	if err != nil {
		t.Fatal(err)
	}
	front := Camera{Eye: vec{-1.1, 1.28, 1.85}, Target: vec{-.25, 1, -1}, Up: vec{0, 1, 0}, FovY: 62, Aspect: 16. / 9}
	reverse := front
	reverse.Eye, reverse.Target = vec{1.91, 1.65, -1.85}, vec{.2, 1.35, 1.85}
	l := Light{Position: vec{1.95, 1.95, 1.57}, Power: vec{9, 8, 7}}
	moved := l
	moved.Position = vec{1.68, 1.01, -1.25}
	return w, []heldView{{"front", front, l}, {"reverse", reverse, l}, {"relit", reverse, moved}}
}

type heldPoint struct {
	hit                      Hit
	total                    vec
	first, noise, firstNoise scalar
}

// Split independent walks in two to estimate the reference noise floor.
// The first-bounce term comes from the same paths as the five-bounce
// total. Keep both on the original reflected radiance scale.
func heldReference(w *Scene, v heldView, walks int) []heldPoint {
	ref := NewSolver(w, Config{Width: 32, Height: 18, Pages: 1})
	ref.discover(v.c)
	points := make([]heldPoint, len(ref.view))
	parallel(len(points), func(i int) {
		h := ref.view[i]
		if h.Instance < 0 {
			points[i].hit = h
			return
		}
		rng := rand.New(rand.NewPCG(uint64(i), 0x24cba6))
		var total [2]vec
		var first [2]scalar
		for j := range total {
			var terms [depth]scalar
			for range walks / 2 {
				total[j].AddAssign(walkEnergy(ref, h, v.l, rng, &terms))
			}
			total[j].ScaleAssign(2 / scalar(walks))
			first[j] = terms[0] * 2 / scalar(walks)
		}
		points[i] = heldPoint{h, total[0].Add(total[1]).Scale(.5), (first[0] + first[1]) * .5,
			matrix.Abs(luminance(total[0])-luminance(total[1])) * .5, matrix.Abs(first[0]-first[1]) * .5}
	})
	return points
}

// Prove the source reaches the orange donor, which can illuminate
// visible receivers even though it is outside the initial frustum.
func TestHeldFixture(t *testing.T) {
	w, views := heldFixture(t)
	l := views[0].l
	donor, ok := w.Trace(l.Position, vec{-.7, 0, 1}, 2)
	s := Solver{scene: w}
	if !ok || donor.Instance != 0 || luminance(s.Direct(donor, l)) <= 0 {
		t.Fatal("offscreen reflector is unlit")
	}
	for j, v := range views {
		var first, all scalar
		visible, lit, shaded, linked := 0, 0, 0, 0
		for _, p := range heldReference(w, v, 16) {
			h := p.hit
			if h.Instance < 0 {
				t.Fatal("camera sees a hole")
			}
			if h.Instance == 0 {
				visible++
			}
			if luminance(s.Direct(h, v.l)) > 0 {
				lit++
			} else {
				shaded++
			}
			first += p.first
			all += luminance(p.total)
			a := h.Position.Add(h.Normal.Scale(offset))
			d := donor.Position.Subtract(a)
			if h.Normal.Dot(d) > 0 && donor.Normal.Dot(d) < 0 && !w.Occluded(a, d, .9999) {
				linked++
			}
		}
		if (j == 0 && (visible != 0 || linked == 0)) || (j > 0 && visible == 0) || lit == 0 || (j == 0 && shaded == 0) || !(all > first && first > 0) {
			t.Fatalf("%s donor=%d linked=%d lit=%d shadow=%d first=%g all=%g", v.name, visible, linked, lit, shaded, first, all)
		}
	}
}

type heldMetric struct {
	misses                             int
	ref, estimate, err, missing, noise scalar
}

func (m *heldMetric) add(v, ref, noise scalar, miss bool) {
	if miss {
		m.misses++
		m.missing += ref
		v = 0
	}
	m.ref += ref
	m.estimate += v
	m.err += matrix.Abs(v - ref)
	m.noise += noise
}

func measureHeld(t *testing.T, op Operator27, mode, view string, points []heldPoint) {
	t.Helper()
	firstOp, hasFirst := op.(interface{ LookupFirst(Hit) (vec, bool) })
	var all, first heldMetric
	var mae scalar
	for _, p := range points {
		if p.hit.Instance < 0 {
			t.Fatal("invalid held-out probe")
		}
		v, miss := probe27(t, op, p.hit)
		all.add(luminance(v), luminance(p.total), p.noise, miss != 0)
		mae += difference(v, p.total)
		var f vec
		ok := false
		if hasFirst {
			f, ok = firstOp.LookupFirst(p.hit)
			for _, channel := range f {
				if !(channel >= 0 && channel < matrix.FloatMax) {
					t.Fatalf("invalid first bounce %v", f)
				}
			}
		}
		first.add(luminance(f), p.first, p.firstNoise, !ok)
	}
	if !(all.ref > 0 && first.ref > 0) {
		t.Fatal("unlit reference")
	}
	firstBrightness, firstError, firstMissing := first.estimate/first.ref, first.err/first.ref, first.missing/first.ref
	if !hasFirst {
		first.misses, firstBrightness, firstError, firstMissing = -1, -1, -1, -1
	}
	// mode, view, hits, misses, brightness, normalized L1, RGB MAE,
	// normalized half-difference, lost reference share, summed reference,
	// then the same first-bounce metrics excluding RGB MAE.
	t.Logf("HELDOUT,%s,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%d,%.9g,%.9g,%.9g,%.9g,%.9g",
		mode, view, len(points), all.misses, all.estimate/all.ref, all.err/all.ref, mae/scalar(len(points)),
		all.noise/all.ref, all.missing/all.ref, all.ref, first.misses, firstBrightness, firstError,
		first.noise/first.ref, firstMissing, first.ref)
}

func TestHeldOutFirst(t *testing.T) {
	if os.Getenv("KAIJU_GI_27") != "1" {
		t.Skip("set KAIJU_GI_27=1 for the held-out transfer test")
	}
	names := os.Getenv("KAIJU_GI_27_MODES")
	if names == "" {
		names = "indexed,fine"
	}
	w, views := heldFixture(t)
	refs := make([][]heldPoint, len(views))
	for i, v := range views {
		refs[i] = heldReference(w, v, 1024)
	}
	for name := range strings.SplitSeq(names, ",") {
		op := NewOperator27(name, w, DefaultConfig())
		for i, v := range views {
			for range 64 {
				op.Update(v.c, v.l, Screen{})
			}
			measureHeld(t, op, name, v.name, refs[i])
		}
	}
}
