package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestAreaTableExact(t *testing.T) {
	w, _ := closure27(t)
	probes := wallProbes27(t, w)
	for _, screen := range []Screen{{}, {Axis: 2, Plane: 0, Width: 8, Low: -1, High: 4}} {
		a := compileArea(w, screen, probes[:], 64, 0)
		if a.Donors[0] != (Hit{}) || len(a.Links) != len(probes)*64 || a.Bytes() <= size(a.Donors)+size(a.Links) {
			t.Fatal("inconsistent layout")
		}
		visible := 0
		for _, id := range a.Links {
			if id != 0 {
				visible++
				if int(id) != visible {
					t.Fatal("unexpected sharing")
				}
			}
		}
		if visible == 0 || visible != len(a.Donors)-1 || (screen.Width > 0 && visible >= len(a.Links)) {
			t.Fatal("expected both active and empty directions", visible)
		}
		_, l := pose(0)
		off := l
		off.Power = vec{}
		out := make([]vec, len(probes))
		for _, lamp := range []Light{l, off, l} {
			q := newAreaDirection(&areaField{W: w, S: screen, Lamp: lamp, Exact: true}, 64)
			a.Relight(lamp, out)
			lit := false
			for i, h := range probes {
				expected, _ := q.Query(h)
				if out[i] != expected {
					t.Fatalf("%d relit %v, want %v", i, out[i], expected)
				}
				lit = lit || out[i] != (vec{})
			}
			if lit != (screen.Width == 0 && lamp.Power != (vec{})) {
				t.Fatal("wrong screen or blackout response")
			}
		}
	}
}

func TestAreaTableCells(t *testing.T) {
	for _, n := range []int{1, 2, 3, 7} {
		cells := map[areaCell]bool{}
		for i := range n {
			for j := range n - i {
				for _, f := range []scalar{1. / 3, 2. / 3} {
					if i+j == n-1 && f > .5 {
						continue
					}
					h := Hit{U: (scalar(i) + f) / scalar(n), V: (scalar(j) + f) / scalar(n), Side: 1}
					cells[areaCellAt(h, n)] = true
				}
			}
		}
		if len(cells) != n*n {
			t.Fatalf("%d distinct cells, want %d", len(cells), n*n)
		}
	}
}

func TestAreaTableMerge(t *testing.T) {
	white := vec{1, 1, 1}
	m := &Mesh{Positions: []vec{{-100, 0, -100}, {100, 0, -100}, {0, 0, 100}}, Colors: []vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
	w, err := NewScene([]Instance{{Mesh: m, Transform: matrix.Mat4Identity()}})
	if err != nil {
		t.Fatal(err)
	}
	hits := []Hit{{Position: vec{0, 1, 0}, Normal: vec{0, -1, 0}, Albedo: white}, {Position: vec{0, -1, 0}, Normal: vec{0, 1, 0}, Albedo: white}}
	b := compileArea(w, Screen{}, hits, 16, 0)
	a := compileArea(w, Screen{}, hits, 16, 1024)
	if len(a.Donors) != 3 {
		t.Fatal("expected one per side")
	}
	for i := 1; i <= 2; i++ {
		target := a.Donors[i]
		var meanPos, meanRGB vec
		var count scalar
		for j, id := range a.Links {
			if int(id) != i {
				continue
			}
			h := b.Donors[b.Links[j]]
			if target.Side != h.Side {
				t.Fatal("mixed sides")
			}
			meanPos.AddAssign(h.Position)
			meanRGB.AddAssign(h.Albedo)
			count++
		}
		if count < 1 || meanPos.Scale(1/count).Subtract(target.Position).Length() > 1e-5 || meanRGB.Scale(1/count).Subtract(target.Albedo).Length() > 1e-5 {
			t.Fatal("wrong centroid or albedo", target)
		}
	}
	out := make([]vec, 2)
	a.Relight(Light{Position: vec{0, 2, 0}, Power: white}, out)
	if !(luminance(out[0]) > 0 && out[1] == (vec{})) {
		t.Fatalf("side isolation %v", out)
	}
}
