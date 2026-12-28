package mesh_terrain

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

func TestMeshAtPriorityAndGeneratedReplay(t *testing.T) {
	m, err := Grid(8, 8, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Steps", m)
	if err != nil {
		t.Fatal(err)
	}
	earlier := Operation{Tool: "patch", Radius: 1, Strength: 1, Center: matrix.Vec3{0, 2, 0}, Subpriority: -1}
	later := earlier
	later.Subpriority = 8
	later.Center[1] = 6
	err = s.Edit(func(d *Document) error {
		d.Layers[0].Opacity = .5
		d.Layers[0].Children = []Layer{{Name: "Child", Opacity: .5, Operations: []Operation{later, earlier}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	checkpoint, err := s.MeshAt(2, 0, &zero)
	if err != nil || checkpoint.Positions[12].Y() != 2 {
		t.Fatalf("expected exclusive input before parent and child opacity, got %v %v", checkpoint, err)
	}
	if s.Mesh.Positions[12].Y() != 1.5 {
		t.Fatal("checkpoint mutated live mesh")
	}
	if _, err = s.MeshAt(2, 1, &zero); err == nil {
		t.Fatal("accepted conflicting checkpoint selectors")
	}
	lo, hi := matrix.Vec3{0, 2, 0}, matrix.Vec3{0, 2, 0}
	points, err := checkpoint.QueryPoints(lo, hi, []string{"Silt"})
	if err != nil || len(points) != 1 {
		t.Fatal(points, err)
	}
	points[0].Position[1] = 4
	points[0].Weights["Silt"] = 1
	if err = s.WritePoints(2, 0, "Bed", lo, hi, points); err != nil {
		t.Fatal(err)
	}
	points[0].Weights["Silt"] = 0
	if s.Mesh.Weights["Silt"][12] != .25 || s.Mesh.Positions[12].Y() != 1.5 {
		t.Fatal("later operation or layer blending was bypassed")
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = s.Save(root, ""); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Open(root, s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Mesh.Weights["Silt"][12] != .25 {
		t.Fatal("stored input was mutable")
	}
	points[0].Weights["Silt"] = .5
	if err = reloaded.WritePoints(2, 0, "Bed", lo, hi, points); err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Doc.Layers[0].Children[0].Operations) != 3 || reloaded.Mesh.Weights["Silt"][12] != .125 {
		t.Fatal("group was not replaced after reopening")
	}
	if err = reloaded.Edit(func(d *Document) error { d.Layers[0].Locked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if err = reloaded.WritePoints(2, 0, "Bed", lo, hi, points); err == nil {
		t.Fatal("ignored parent lock")
	}
}

func TestTerrainPointBounded(t *testing.T) {
	m, err := Grid(64, 64, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := matrix.Vec3{-32, -1, -32}, matrix.Vec3{32, 1, 32}
	if _, err = m.QueryPoints(lo, hi, nil); err == nil {
		t.Fatal("silently truncated an oversized region")
	}
	if _, err = m.QueryPoints(lo, hi, []string{"A", "A"}); err == nil {
		t.Fatal("accepted duplicate weights")
	}
}

func TestTerrainPointDormantMask(t *testing.T) {
	m, err := Grid(8, 8, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Sample", m)
	if err != nil {
		t.Fatal(err)
	}
	p := matrix.Vec3{}
	rows, err := s.Mesh.QueryPoints(p, p, []string{"Mask"})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	rows[0].Position[1] = 3
	rows[0].Weights["Mask"] = 1
	if err = s.WritePoints(1, 0, "Rise", p, p, rows); err != nil {
		t.Fatal(err)
	}
	if err = s.Apply(Operation{Tool: "patch", Radius: 1, Strength: 1, Mask: "Mask", Center: matrix.Vec3{0, 4, 0}, Subpriority: 1}); err != nil {
		t.Fatal(err)
	}
	if s.Mesh.Positions[12].Y() != 4 {
		t.Fatal("mask did not apply")
	}
	if err = s.Edit(func(d *Document) error {
		d.Base.Positions[12][1] = 1
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if s.Mesh.Positions[12].Y() != 1 || s.Mesh.Weights["Mask"][12] != 0 {
		t.Fatal("stale write affected the replacement vertex")
	}
	if !s.Undo() || s.Mesh.Positions[12].Y() != 4 {
		t.Fatal("restoring the original source did not wake the write")
	}
}
