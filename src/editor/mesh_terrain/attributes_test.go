package mesh_terrain

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestEditAttributesSeamReplay(t *testing.T) {
	input := Mesh{
		Positions: []matrix.Vec3{{}, {0, 0, 1}, {1, 0, 0}, {}, {1, 0, 0}, {0, 2, 0}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
		UVs:       []matrix.Vec2{{}, {0, 1}, {1, 0}, {1, 1}, {1, 0}, {0, 1}},
		Colors:    []matrix.Color{matrix.ColorRed(), {}, {}, matrix.ColorWhite(), {}, {}},
		Weights:   map[string][]matrix.Float{"stone": {1, 0, 1, 0, 1, 0}},
	}
	s, err := New("Cliff", input)
	requireEdit(t, err)
	requireEdit(t, s.Apply(Operation{Tool: "editAttributes"}))
	want := matrix.Vec3{0, 1, 2}.Normal()
	check := func(m Mesh) {
		t.Helper()
		if !matrix.Vec3Approx(m.Normals[0], want) || m.Normals[0] != m.Normals[3] || m.Normals[2] != m.Normals[4] {
			t.Fatalf("split shading is discontinuous: %v", m.Normals)
		}
		if !slices.Equal(m.UVs, input.UVs) || !slices.Equal(m.Colors, input.Colors) || !slices.Equal(m.Weights["stone"], input.Weights["stone"]) || !slices.Equal(m.Indices, input.Indices) {
			t.Fatal("editing normals changed the seam attributes or indices")
		}
	}
	check(s.Mesh)
	if !s.Undo() || s.Mesh.Normals[0] == s.Mesh.Normals[3] || !s.Redo() {
		t.Fatal("undo/redo failed")
	}
	requireEdit(t, s.Apply(Operation{Tool: "transform", Delta: matrix.Vec3Right()}))
	check(s.Mesh)
	requireEdit(t, s.Apply(Operation{Tool: "heightSculpt", Radius: 8, Strength: .25}))
	check(s.Mesh)
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	requireEdit(t, s.Save(root, ""))
	fresh, err := Open(root, s.Path)
	requireEdit(t, err)
	check(fresh.Mesh)
	requireEdit(t, fresh.Apply(Operation{Tool: "remesh", Iterations: 1}))
	if fresh.Mesh.Normals[0] != fresh.Mesh.Normals[3] {
		t.Fatal("remeshing lost normal groups")
	}
}

func TestEditAttributesSection(t *testing.T) {
	s, err := New("Sections", Mesh{
		Positions: []matrix.Vec3{{}, {0, 0, 1}, {1, 0, 0}, {}, {1, 0, 0}, {0, 2, 0}, {}, {0, 1, 0}, {0, 0, 1}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8},
		Sections:  []int{2, 2, 3},
	})
	requireEdit(t, err)
	before := s.Mesh.Normals[6]
	requireEdit(t, s.Apply(Operation{Tool: "editAttributes", Mode: "section", Section: 2}))
	if s.Mesh.Normals[0] != s.Mesh.Normals[3] || s.Mesh.Normals[6] != before {
		t.Fatal("section scope ignored")
	}
	if s.Apply(Operation{Tool: "editAttributes", Mode: "section", Section: 9}) == nil {
		t.Fatal("accepted absent section")
	}
	requireEdit(t, s.Apply(Operation{Tool: "editAttributes", Mode: "all"}))
	if s.Mesh.Normals[0] != s.Mesh.Normals[6] {
		t.Fatal("global smoothing did not cross section boundary")
	}
}
