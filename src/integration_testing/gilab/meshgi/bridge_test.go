package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestBridgeAreaPDF(t *testing.T) {
	// A parallel unit patch at distance two has projected solid angle
	// 1/4. At a grazing origin include both cosines in the camera PDF.
	p, n := vec{0, 0, 2}, vec{0, 0, -1}
	if bridgePDF(vec{}, vec{0, 0, 1}, p, n) != .25 || bridgePDF(vec{}, vec{}, p, n) != .0625 ||
		bridgePDF(vec{2, 0, 0}, vec{0, 0, 1}, p, n) != .0625 ||
		bridgePDF(vec{}, vec{0, 0, -1}, p, n) != 0 || bridgePDF(vec{}, vec{}, p, n.Scale(-1)) != 0 {
		t.Fatal("inconsistent area measure or hemisphere")
	}
}

func TestBridgeCavity(t *testing.T) {
	w, faces := cavity27(t)
	hits := append(faces[0][:len(faces[0]):len(faces[0])], faces[1]...)
	b := newBridge(w, true).(*bridge)
	lamp := Light{Position: vec{0, 1.5, 0}, Power: vec{9, 8, 7}}
	build := b.Build(hits, Screen{})
	out, control := make([]pathValue, len(hits)), make([]pathValue, len(hits))
	st := b.Relight(lamp, out)
	solo := b.soloPaths.Relight(lamp, control)
	if st.LightDiscovery != 32*16 || st.Direct <= solo.Direct || st.RayChecks == 0 ||
		st.Edges <= solo.Edges || build.Bytes <= size(b.vertices) {
		t.Fatal("unreported extra work", build, st)
	}
	var first vec
	for i, v := range out {
		if v.tail != control[i].tail {
			t.Fatal("changed higher orders", i)
		}
		if i >= len(faces[0]) && v != (pathValue{}) {
			t.Fatal("leaked to adjacent room", i, v)
		}
		first.AddAssign(v.first.Scale(1. / 16))
	}
	rho := hits[0].Albedo
	expected := lamp.Power.Multiply(rho).Multiply(rho).Scale(4)
	for k, x := range first {
		if !(matrix.Abs(x/expected[k]-1) < .05) {
			t.Fatalf("integrated first %v expected %v", first, expected)
		}
	}
	t.Log("first-order integral", first, "expected", expected)
	lamp.Power = vec{}
	b.Relight(lamp, out)
	for _, v := range out {
		if v != (pathValue{}) {
			t.Fatal("blackout", v)
		}
	}
}

func TestBridgeScreen(t *testing.T) {
	w, _ := closure27(t)
	probes := wallProbes27(t, w)
	_, lamp := pose(0)
	b := newBridge(w, true)
	out := make([]pathValue, len(probes))
	for _, closed := range []bool{false, true, false} {
		var s Screen
		if closed {
			s = Screen{Axis: 2, Plane: 0, Width: 10, Low: -2, High: 6}
		}
		b.Build(probes[:], s)
		b.Relight(lamp, out)
		var lit bool
		for _, v := range out {
			lit = lit || v.first != (vec{}) || v.tail != (vec{})
		}
		if closed == lit {
			t.Fatalf("closed=%v lit=%v", closed, lit)
		}
	}
}
