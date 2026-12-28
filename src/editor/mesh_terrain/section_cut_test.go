package mesh_terrain

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestConvertGridCuts(t *testing.T) {
	source, err := Grid(6, 4, 1, 1)
	requireEdit(t, err)
	source.Weights = map[string][]matrix.Float{"soil": {}, "wet": {}}
	for i, p := range source.Positions {
		source.Positions[i][1] = p[0] + p[2]/2
		source.Weights["soil"] = append(source.Weights["soil"], p[0]/6+.5)
		source.Weights["wet"] = append(source.Weights["wet"], p[2]/4+.5)
		source.NormalGroups = append(source.NormalGroups, 5)
		source.Colors = append(source.Colors, matrix.Color{float32(p[0]/6 + .5), 0, 1, float32(p[2]/4 + .5)})
	}
	before := source.Clone()
	op := DefaultOperation("convert")
	op.Source, op.SectionsX, op.SectionsY, op.SectionsZ = &source, 3, 2, 2
	legacy := op
	legacy.CutGrid = false
	m := checkGeometryEdit(t, Mesh{}, legacy, op)
	if !reflect.DeepEqual(source, before) || len(m.Positions) <= 4 {
		t.Fatal("source snapshot changed or crossing edges weren't clipped")
	}
	var area matrix.Float
	for i, cell := range m.Sections {
		tri := m.Indices[3*i : 3*i+3]
		a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
		projected := b.Subtract(a).Cross(c.Subtract(a))[1] / 2
		if projected <= 0 {
			t.Fatalf("triangle %d degenerate or reversed: %v, %v, %v", i, a, b, c)
		}
		area += projected
		corner := matrix.Vec3{matrix.Float(cell%3)*2 - 3, matrix.Float(cell/6)*4 - 4, matrix.Float(cell/3%2)*2 - 2}
		for _, id := range tri {
			p := m.Positions[id]
			for axis, width := range (matrix.Vec3{2, 4, 2}) {
				if p[axis] < corner[axis]-1e-5 || p[axis] > corner[axis]+width+1e-5 {
					t.Fatalf("cell %d spans a cut: %v beyond %v", cell, p, corner)
				}
			}
		}
	}
	if matrix.Abs(area-24) > 1e-4 {
		t.Fatal("cut changed projected area", area)
	}
	for _, e := range borderEdges(&m) {
		p, q := m.Positions[e.a], m.Positions[e.b]
		if !(p[0] == q[0] && matrix.Abs(p[0]) == 3 || p[2] == q[2] && matrix.Abs(p[2]) == 2) {
			t.Fatal("interior crack", p, q)
		}
	}
	for i, p := range m.Positions {
		u, v := p[0]/6+.5, p[2]/4+.5
		if m.NormalGroups[i] != 5 || matrix.Abs(m.Weights["soil"][i]-u) > 1e-5 || matrix.Abs(m.Weights["wet"][i]-v) > 1e-5 ||
			matrix.Abs(matrix.Float(m.Colors[i][0])-u) > 1e-5 || matrix.Abs(matrix.Float(m.Colors[i][3])-v) > 1e-5 ||
			matrix.Abs(m.UVs[i][0]-u) > 1e-5 || matrix.Abs(m.UVs[i][1]-v) > 1e-5 {
			t.Fatalf("lost interpolated channels at %d: %v, uv %v", i, p, m.UVs[i])
		}
	}
}

func TestConvertGridKeepsIslandsAndBudget(t *testing.T) {
	source := Mesh{
		Positions:    []matrix.Vec3{{-1, 0, -1}, {1, 0, -1}, {1, 0, 1}, {1, 0, 1}, {-1, 0, 1}, {-1, 0, -1}},
		Indices:      []uint32{0, 1, 2, 3, 4, 5},
		UVs:          []matrix.Vec2{{}, {}, {}, {1, 1}, {1, 1}, {1, 1}},
		NormalGroups: []uint32{1, 1, 1, 2, 2, 2},
	}
	op := Operation{Tool: "convert", Source: &source, CutGrid: true, SectionsX: 2, SectionsZ: 2, MaxTriangles: 1}
	m := buildGeometry(t, op)
	centers := map[uint32]matrix.Vec2{}
	for i, p := range m.Positions {
		if p == (matrix.Vec3{}) {
			centers[m.NormalGroups[i]] = m.UVs[i]
		}
	}
	if len(centers) != 2 || centers[1] != (matrix.Vec2{}) || centers[2] != (matrix.Vec2{1, 1}) {
		t.Fatal("joined distinct seam attribute islands", centers)
	}
	if len(Sections(&m)) != 8 || len(m.Indices) != 24 {
		t.Fatalf("expected eight one-face sections, got %v", m.Sections)
	}
	op.CutGrid = false
	if legacy := buildGeometry(t, op); !slices.Equal(legacy.Indices, source.Indices) {
		t.Fatal("legacy centroid mode changed the surface")
	}
}

func TestSectionSelectionReplay(t *testing.T) {
	source, err := Grid(8, 2, 4, 1)
	requireEdit(t, err)
	source.Sections = []int{0, 0, 4, 4, 7, 7, 12, 12}
	merge := Operation{Tool: "merge", Mode: "weld", Selection: &ElementEdit{Groups: []int{8, 5, 13}}}
	resection := Operation{Tool: "resection", SectionsX: 3, Selection: &ElementEdit{Groups: []int{5, 8, 13}}}
	m := checkGeometryEdit(t, source, merge, resection)
	if !slices.Equal(m.Sections, source.Sections) {
		t.Fatal("selected resection lost stable section IDs", m.Sections)
	}
	m = buildGeometry(t, Operation{Tool: "convert", Source: &source}, merge)
	if !slices.Equal(m.Sections, []int{0, 0, 7, 7, 7, 7, 7, 7}) {
		t.Fatal("merge destination or unselected group changed", m.Sections)
	}
	split := Operation{Tool: "split", Selection: &ElementEdit{Faces: []int{4, 7}}}
	requireEdit(t, applyGeometry(&m, split))
	if !slices.Equal(m.Sections, []int{0, 0, 7, 8, 7, 7, 8, 7}) {
		t.Fatal("unexpected selected split", m.Sections)
	}
	for _, bad := range []Operation{
		{Tool: "split", Selection: &ElementEdit{Faces: []int{1, 1}}},
		{Tool: "split", Selection: &ElementEdit{Faces: []int{9}}},
		{Tool: "merge", Selection: &ElementEdit{Groups: []int{1, 2}}},
		{Tool: "resection", Selection: &ElementEdit{Groups: []int{0}}},
	} {
		if applyGeometry(&m, bad) == nil {
			t.Fatal("accepted stale or ambiguous IDs", bad.Selection)
		}
	}
}

func TestSectionSelectionRestrictedWeld(t *testing.T) {
	source, err := Grid(2, 2, 1, 1)
	requireEdit(t, err)
	m := buildGeometry(t,
		Operation{Tool: "convert", Source: &source},
		Operation{Tool: "convert", Source: &source, Delta: matrix.Vec3{2, 0, 0}},
		Operation{Tool: "convert", Source: &source, Delta: matrix.Vec3{4, 0, 0}},
	)
	op := Operation{Tool: "merge", Mode: "weld", Selection: &ElementEdit{Groups: []int{1, 2}}}
	before := m.Clone()
	requireEdit(t, applyGeometry(&m, op))
	requireEdit(t, ValidateMesh(&m))
	if len(m.Positions) != 10 || !slices.Equal(m.Sections, []int{0, 0, 0, 0, 2, 2}) {
		t.Fatalf("expected only first seam welded: %d vertices, %v", len(m.Positions), m.Sections)
	}
	for i := 12; i < len(m.Indices); i++ {
		if m.Positions[m.Indices[i]] != before.Positions[before.Indices[i]] {
			t.Fatal("unselected geometry moved")
		}
	}
}

func TestConvertCutDensePlanarGrid(t *testing.T) {
	// Several planes coincide with existing grid edges. Clipping across a
	// diagonal shared by two faces must not introduce an open interior edge.
	for _, n := range []int{1, 3, 7, 17} {
		source, err := Grid(2, 2, n, n)
		requireEdit(t, err)
		m := buildGeometry(t, Operation{Tool: "convert", Source: &source, CutGrid: true, SectionsX: 15, SectionsZ: 7})
		if len(Sections(&m)) != 105 {
			t.Fatal("unexpected section count", n)
		}
		for _, e := range borderEdges(&m) {
			p, q := m.Positions[e.a], m.Positions[e.b]
			if !(p[0] == q[0] && matrix.Abs(p[0]) == 1 || p[2] == q[2] && matrix.Abs(p[2]) == 1) {
				t.Fatalf("crack n=%d: %v, %v", n, p, q)
			}
		}
	}
}
