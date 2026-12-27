package mesh_terrain

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainRegionCrossingFaces(t *testing.T) {
	m := Mesh{
		Positions:    []matrix.Vec3{{5, 0, 0}, {5, 0, 1}, {6, 0, 0}, {-4, 0, -3}, {0, 0, 4}, {4, 0, -3}},
		Indices:      []uint32{0, 1, 2, 3, 4, 5, 3, 5, 4},
		Sections:     []int{73, 73, 0},
		Pivot:        matrix.Vec3{1, 2, 3},
		UVs:          []matrix.Vec2{{}, {}, {}, {0, .2}, {.5, 1}, {1, .2}},
		Normals:      []matrix.Vec3{{}, {}, {}, {0, 1, 0}, {0, 1, 0}, {0, 1, 0}},
		NormalGroups: []uint32{0, 0, 0, 5, 5, 5},
		Colors:       []matrix.Color{{}, {}, {}, matrix.ColorRed(), matrix.ColorRed(), matrix.ColorRed()},
		Weights:      map[string][]matrix.Float{"rock": {0, 0, 0, .1, .5, 1}},
	}
	before := m.Clone()
	b := matrix.Vec3MinMax{Min: matrix.Vec3{-.2, 0, -.2}, Max: matrix.Vec3{.2, 0, .2}}
	id := 73
	out, faces := RegionPreview(&m, &b, &id)
	if !slices.Equal(faces, []int{1}) || !slices.Equal(out.Sections, []int{id}) ||
		!slices.Equal(out.Indices, []uint32{0, 1, 2}) || !slices.Equal(out.Positions, m.Positions[3:]) ||
		!slices.Equal(out.Weights["rock"], m.Weights["rock"][3:]) || !slices.Equal(out.Colors, m.Colors[3:]) ||
		!slices.Equal(out.Normals, m.Normals[3:]) || !slices.Equal(out.NormalGroups, m.NormalGroups[3:]) ||
		!slices.Equal(out.UVs, m.UVs[3:]) || out.Pivot != m.Pivot {
		t.Fatalf("crossing face or attributes lost: %v %+v", faces, out)
	}
	out.Positions[1][0], out.Indices[1], out.Weights["rock"][0], out.Sections[0] = -7, 0, 1, 0
	if !reflect.DeepEqual(m, before) {
		t.Fatal("region changed source")
	}
	m.Sections = nil
	id = 0
	if _, faces := RegionPreview(&m, &b, &id); !slices.Equal(faces, []int{1, 2}) {
		t.Fatalf("implicit section zero: %v", faces)
	}
}
