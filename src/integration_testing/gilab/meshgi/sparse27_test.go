package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestSparse27Gather(t *testing.T) {
	// All 128 contributions fit in each field, and no low bits
	// carry into the more significant colors.
	for _, color := range []vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {1, 1, 1}, {.1, .35, .75}} {
		var sum uint64
		for range sparseFine27 {
			sum += sparsePack27(color, 16383)
		}
		out := sparseUnpack27(sum, 1./(16383*sparseFine27))
		for k := range 3 {
			if matrix.Abs(out[k]-color[k]) > 1./16383 {
				t.Fatalf("gather of %v returned %v", color, out)
			}
		}
	}
}
func TestSparse27Reuse(t *testing.T) {
	scene, err := NewScene([]Instance{placed(room(1), 0), placed(auditPanel(), 1)})
	if err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	cfg := Config{Pages: 16, Width: 20, Height: 12, Spacing: .6}
	for _, makeOp := range []func(*Scene, Config) Operator27{newSparse27, newSparseFull27} {
		s := makeOp(scene, cfg).(*sparse27)
		first := s.Update(c, l, Screen{})
		if first.Rebuilt != 1 || first.Resident == 0 || first.Fresh == 0 || first.Direct == 0 || first.Bytes <= 0 {
			t.Fatalf("invalid setup: %+v", first)
		}
		for i := range 7 {
			l.Position[0] += .04
			r := s.Update(c, l, Screen{})
			if r.Rebuilt != 0 || r.Fresh != 0 || r.Direct != r.Resident || r.Bytes != first.Bytes {
				t.Fatalf("step %d failed to reuse transport: %+v", i, r)
			}
		}
		for range 2 {
			s.Update(c, l, Screen{})
		}
		idle := s.Update(c, l, Screen{})
		if idle.Direct != 0 || idle.TransferEdges != 0 || idle.Fresh != 0 {
			t.Fatalf("unexpected idle work: %+v", idle)
		}
		// Rolling visibility must equal a synchronous direct solve by this point.
		d := Solver{scene: scene}
		unitLight := Light{Position: l.Position, Power: vec{1, 1, 1}}
		for i, p := range s.patches[1:] {
			want := d.direct(p.pos, p.normal, p.rho, unitLight, 0)
			if s.direct[i+1].Subtract(want).Length() > 1e-5 {
				t.Fatalf("stale direct value at %d", i)
			}
		}
		m := matrix.Mat4Identity()
		m.Translate(vec{l.Position[0], 0, 0})
		if err := scene.SetTransform(1, m); err != nil {
			t.Fatal(err)
		}
		if r := s.Update(c, l, Screen{}); r.Rebuilt != 1 || r.Fresh == 0 {
			t.Fatal("stale topology")
		}
	}
}
