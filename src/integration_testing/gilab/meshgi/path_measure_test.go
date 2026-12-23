package meshgi

import (
	"kaijuengine.com/matrix"
	"runtime"
	"testing"
	"time"
)

// Evaluate the reconstructed arbitrary-hit answer. The independent kernel
// audit uses a different stream and removes reconstruction entirely.
func TestPathTerms(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	views := append(views27(c, l), view27{"turn", vec{0, c.Eye[1], -4.9}, c.Target, l.Position})
	for _, v := range views {
		eye, lamp := c, l
		eye.Eye, eye.Target, lamp.Position = v.eye, v.target, v.light
		ref := heldReference(w, heldView{v.name, eye, lamp}, 2048)
		for _, name := range names {
			p := newPathSolver(w, name)
			if v.name == "turn" {
				p.Update(c, l, Screen{})
			}
			p.Update(eye, lamp, Screen{})
			var a, b, z heldMetric
			var n, checks, miss int
			for _, r := range ref {
				if r.hit.Instance < 0 {
					continue
				}
				x, ok, count := p.sample(r.hit)
				n++
				checks += count
				if !ok {
					miss++
				}
				a.add(luminance(x.first), r.first, 0, !ok)
				b.add(luminance(x.tail), luminance(r.total)-r.first, 0, !ok)
				z.add(luminance(x.first.Add(x.tail)), luminance(r.total), 0, !ok)
			}
			t.Logf("PATHTERMS,%s,%s,%d,%d,%d,%.8g,%.8g,%.8g,%.8g,%.8g,%.8g,%.8g,%.8g", name, v.name, n, miss, checks, a.ref, b.ref, a.estimate/a.ref, a.err/a.ref, b.estimate/b.ref, b.err/b.ref, z.estimate/z.ref, z.err/z.ref)
		}
	}
}

func TestPathCut(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	away := c
	away.Eye[2] = -4.9
	_, moved := moved27(c, l, "relight", 29)
	screen := Screen{Axis: 2, Plane: 0, Width: 5, High: 4}
	for _, name := range names {
		p := newPathSolver(w, name)
		for _, q := range []struct {
			phase string
			c     Camera
			l     Light
			s     Screen
		}{
			{"cold", c, l, Screen{}}, {"cut", away, l, Screen{}}, {"jump", away, moved, Screen{}}, {"close", away, moved, screen}, {"open", away, moved, Screen{}}, {"return", c, l, Screen{}},
		} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			r := p.Update(q.c, q.l, q.s)
			elapsed := ms(time.Since(start))
			runtime.ReadMemStats(&after)
			t.Logf("PATHCUT,%s,%s,%.7f,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", name, q.phase, elapsed, r.Bytes, after.TotalAlloc-before.TotalAlloc, r.Visible, r.Resident-r.Visible, r.Discovery, r.Fresh, r.Direct, r.RayChecks, r.Edges, r.Unmapped, r.Rebuilt, r.Active)
		}
		var start, end runtime.MemStats
		var refills, checks, peak, shadows int
		var signal scalar
		runtime.ReadMemStats(&start)
		for i := range 120 {
			cam, lamp := moved27(c, l, "relight", i)
			r := p.Update(cam, lamp, Screen{})
			refills += r.Rebuilt
			checks += r.RayChecks
			peak = max(peak, r.Direct)
			shadows += r.Direct
			for _, v := range p.values[:len(p.hits)] {
				signal += luminance(v.first.Add(v.tail))
			}
		}
		runtime.ReadMemStats(&end)
		if !(signal > 0) {
			t.Fatal(name, signal)
		}
		t.Logf("PATHMOTION,%s,%d,%d,%d,%d,%d,%d,%.8g", name, refills, checks, peak, shadows, end.Mallocs-start.Mallocs, end.TotalAlloc-start.TotalAlloc, signal)
	}
}

func TestPathLifecycle(t *testing.T) {
	w, open := closure27(t)
	c, l := pose(0)
	for _, name := range []string{"solo", "swap", "knot", "bridge"} {
		p := newPathSolver(w, name)
		a := p.Update(c, l, Screen{})
		if a.Fresh == 0 || a.Bytes <= 0 || a.Visible == 0 {
			t.Fatal(a)
		}
		if r := p.Update(c, l, Screen{}); r.Fresh != 0 || r.Direct != 0 || r.Active != 0 {
			t.Fatal(r)
		}
		wall := wallProbes27(t, w)
		if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
			t.Fatal(err)
		}
		if _, ok := p.Lookup(wall[0]); ok {
			t.Fatal("stale hit")
		}
		if r := p.Update(c, l, Screen{}); r.Fresh == 0 {
			t.Fatal("stale build")
		}
		for _, h := range wall {
			if x, _ := p.Lookup(h); x != (vec{}) {
				t.Fatal(name, x)
			}
		}
		if err := w.SetTransform(1, open.Transform); err != nil {
			t.Fatal(err)
		}
	}
}
