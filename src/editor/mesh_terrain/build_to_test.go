package mesh_terrain

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainBuildToNestedLayers(t *testing.T) {
	m, err := Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Profile", m)
	if err != nil {
		t.Fatal(err)
	}
	raised := Operation{Tool: "heightSculpt", Radius: 12, Strength: 2}
	err = s.Edit(func(d *Document) error {
		d.Layers = []Layer{
			{Name: "Group", Opacity: .5, Children: []Layer{
				{Name: "Slope", Opacity: 1, Operations: []Operation{raised, raised}},
				{Name: "Cliff", Opacity: 1, Operations: []Operation{raised}},
			}},
			{Name: "Outside", Opacity: 1, Operations: []Operation{raised}},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before := s.Clone()
	for _, tc := range []struct {
		layer, index int
		height       matrix.Float
	}{{1, 0, 1}, {1, -1, 2}, {0, -1, 3}, {3, -1, 5}} {
		trial, r, err := s.BuildTo(tc.layer, tc.index)
		if err != nil {
			t.Fatal(err)
		}
		if trial.Mesh.Positions[12].Y() != tc.height || !reflect.DeepEqual(trial.Doc, s.Doc) || r.ChangedFaces <= 0 || r.Milliseconds < 0 || !slices.Equal(r.Sections, []int{0}) {
			t.Fatalf("build %+v got y=%v report=%+v", tc, trial.Mesh.Positions[12], r)
		}
		trial.Doc.Layers[0].Name = "Modified copy"
	}
	if _, _, err := s.BuildTo(0, 0); err == nil {
		t.Fatal("invalid operation accepted")
	}
	if !reflect.DeepEqual(s.Clone(), before) || !s.Undo() || s.Undo() {
		t.Fatal("prefix changed source or history")
	}
}

func TestTerrainBuildSections(t *testing.T) {
	m, err := Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = make([]int, len(m.Indices)/3)
	for i := range m.Sections {
		m.Sections[i] = []int{0, MaxTriangles}[i%2]
	}
	original := m.Clone()
	parts, err := BuildSections(&m, 7)
	if err != nil || len(parts) != 6 {
		t.Fatal(err, len(parts))
	}
	total := 0
	for i, part := range parts {
		total += len(part.Indices)
		if len(part.Indices) > 21 || part.Sections[0] != []int{0, 1, 2, 3, 4, MaxTriangles}[i] {
			t.Fatal("limit or sparse ID lost")
		}
	}
	if total != len(m.Indices) || !sameMesh(&m, &original) {
		t.Fatal("output partition changed source mesh")
	}
}
