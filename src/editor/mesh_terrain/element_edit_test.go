package mesh_terrain

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainElementEditHistory(t *testing.T) {
	m, _ := Grid(4, 4, 2, 2)
	m.Sections = []int{3, 3, 4, 4, 5, 5, 6, 6}
	m.Weights = map[string][]matrix.Float{"grass": {0, .1, .2, .3, .4, .5, .6, .7, .8}}
	m.Colors = make([]matrix.Color, len(m.Positions))
	m.NormalGroups = make([]uint32, len(m.Positions))
	for _, action := range []string{"transform", "delete", "clean", "offset", "inset", "outset", "extrude", "disconnect"} {
		t.Run(action, func(t *testing.T) {
			s, err := New("Elements", m)
			if err != nil {
				t.Fatal(err)
			}
			before := s.Mesh.Clone()
			e := &ElementEdit{Action: action, Faces: []int{1, 2}, Amount: .25, Geometry: true}
			op := Operation{Tool: "transform", Selection: e, Delta: matrix.Vec3{0, 1, 0}}
			if err := s.Apply(op); err != nil {
				t.Fatal(err)
			}
			applied := s.Mesh.Clone()
			if err := ValidateMesh(&applied); err != nil {
				t.Fatal(err)
			}
			switch action {
			case "transform", "offset":
				height := matrix.Float(1)
				if action == "offset" {
					height = .25
				}
				for i, p := range applied.Positions {
					expected := matrix.Float(0)
					if i == 0 || i == 1 || i == 3 || i == 4 {
						expected = height
					}
					if p[1] != expected {
						t.Fatalf("vertex %d height %v", i, p)
					}
				}
			case "delete":
				if len(applied.Indices) != 18 || !slices.Equal(applied.Sections, m.Sections[2:]) {
					t.Fatal("delete section IDs")
				}
			case "clean":
				if len(applied.Indices) != 24 || applied.Normals[0][1] < .99 {
					t.Fatal("bad triangulation")
				}
			case "disconnect":
				if len(applied.Positions) != 12 {
					t.Fatalf("duplicated the wrong boundary %d", len(applied.Positions))
				}
				for _, i := range applied.Indices[:6] {
					if slices.Contains(applied.Indices[6:], i) {
						t.Fatal("patch still connected")
					}
				}
			default:
				if len(applied.Indices) != 48 || len(applied.Positions) != 13 {
					t.Fatal("missing rim")
				}
				if applied.Weights["grass"][9] != m.Weights["grass"][0] {
					t.Fatal("missing weight")
				}
			}
			e.Faces[0] = 8
			replay, err := Evaluate(&s.Doc)
			if err != nil || !reflect.DeepEqual(replay, applied) {
				t.Fatalf("replay: %v", err)
			}
			if !s.Undo() || !reflect.DeepEqual(before, s.Mesh) || !s.Redo() || !reflect.DeepEqual(applied, s.Mesh) {
				t.Fatal("history failed")
			}
		})
	}
}
func TestTerrainElementInvalid(t *testing.T) {
	m, _ := Grid(1, 1, 1, 1)
	s, _ := New("Bad IDs", m)
	for _, edit := range []ElementEdit{{}, {Vertices: []int{0}}, {Faces: []int{3}}, {Faces: []int{2, 2}}, {Vertices: []int{3}, Action: "clean"}, {Faces: []int{1}, Action: "extrude"}, {Vertices: []int{1}, Action: "unsupported"}} {
		before := s.Revision
		if err := s.Apply(Operation{Tool: "transform", Selection: &edit}); err == nil || s.Revision != before {
			t.Fatalf("accepted %v", edit)
		}
	}
}
