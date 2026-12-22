package meshgi

import (
	"slices"
	"testing"
)

func TestCascade27Recovery(t *testing.T) {
	w, err := NewScene([]Instance{placed(room(1), 0)})
	if err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	cfg := Config{Pages: 12, Width: 20, Height: 12, Spacing: .6}
	d := NewOperator27("cascade", w, cfg).(*cascade27)
	first := d.Update(c, l, Screen{})
	if first.Rebuilt != 1 || first.Fresh == 0 || first.Bytes <= d.fast.resident.Bytes+size(d.detail.rows) {
		t.Fatal("missing cascade data")
	}
	initial := slices.Clone(d.detail.field)
	original := l
	l.Position[0] += .07
	if r := d.Update(c, l, Screen{}); r.Fresh != 0 || !d.moving || slices.Equal(initial, d.detail.field) {
		t.Fatal("smooth update did not propagate")
	}
	// Return to the anchor without ever asking the fine solver to move.
	d.Update(c, original, Screen{})
	d.Update(c, original, Screen{})
	if d.moving || !slices.Equal(initial, d.detail.field) {
		t.Fatal("old correction after return")
	}
	d.Update(c, l, Screen{})
	d.Update(c, l, Screen{})
	d.Update(c, l, Screen{})
	if r := d.Update(c, l, Screen{}); r.Active != 0 || r.Bytes != first.Bytes || d.moving || d.detail.lamp != l {
		t.Fatal("did not settle")
	}
	// Recompute all rows on this geometry to check the recovered field.
	recovered := slices.Clone(d.detail.field)
	d.detail.solve(l, true, &Stats{})
	if !slices.Equal(recovered, d.detail.field) {
		t.Fatal("stale residual after stop")
	}
	l.Power = vec{}
	if r := d.Update(c, l, Screen{}); r.Active != 0 {
		t.Fatal("recomputed on power change")
	}
	for _, p := range d.detail.nodes[1:] {
		h := Hit{Position: p.pos, Normal: p.normal, Albedo: p.rho, Instance: p.instance}
		if v, ok := d.Lookup(h); !ok || v != (vec{}) {
			t.Fatalf("blackout %v %v", v, ok)
		}
	}
	w.revision++
	if r := d.Update(c, l, Screen{}); r.Rebuilt != 1 || d.fast.revision != w.revision || d.detail.revision != w.revision {
		t.Fatal("invalid revision")
	}
}

func TestResidual27BudgetAndSettle(t *testing.T) {
	w, err := NewScene([]Instance{placed(room(1), 0)})
	if err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	op := NewOperator27("residual", w, Config{Pages: 24, Width: 20, Height: 12, Spacing: .45}).(*residual27)
	op.Update(c, l, Screen{})
	for range 7 {
		l.Position[0] += .02
		if r := op.Update(c, l, Screen{}); r.Fresh != min(r.Resident, 64) {
			t.Fatalf("unexpected budget: %d", r.Fresh)
		}
	}
	for range len(op.patches)/64 + 5 {
		op.Update(c, l, Screen{})
	}
	if r := op.Update(c, l, Screen{}); r.Fresh != 0 || r.Active != 0 || r.Direct != 0 {
		t.Fatal("idle maintenance")
	}
	old := slices.Clone(op.incident)
	// Force an independent full refresh on the same rows at rest. Previously
	// corrected slots must never have the same correction applied twice.
	op.pending = 1
	op.Update(c, l, Screen{})
	if !slices.Equal(old, op.incident) {
		t.Fatal("duplicate or stale residual")
	}
}
