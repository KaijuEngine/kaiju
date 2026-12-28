package mesh_terrain

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// A single connected sheet bends up a wall then back over its own floor.
// The ceiling has two sections sharing the central row of vertex indices.
func foldedTerrain(t *testing.T) Mesh {
	t.Helper()
	m, err := Grid(6, 14, 6, 14)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = make([]int, len(m.Indices)/3)
	m.Weights = map[string][]matrix.Float{"moss": make([]matrix.Float, len(m.Positions))}
	for i, p := range m.Positions {
		row := i / 7
		switch {
		case row <= 6:
			p[2] = matrix.Float(row - 3)
		case row <= 8:
			p[1], p[2] = matrix.Float(row-6), 3
		default:
			p[1], p[2] = 2, matrix.Float(11-row)
		}
		m.Positions[i] = p
		uv := m.UVs[i]
		m.Colors = append(m.Colors, matrix.Color{float32(uv[0]), float32(uv[1]), 0, 1})
		m.Weights["moss"][i] = uv[1]
	}
	for i := range m.Sections {
		switch {
		case i < 72:
			m.Sections[i] = 0
		case i < 96:
			m.Sections[i] = 1
		case i%12 < 6:
			m.Sections[i] = 2
		default:
			m.Sections[i] = 3
		}
	}
	return m
}

func TestSparseRemeshFoldedCeiling(t *testing.T) {
	base := foldedTerrain(t)
	op := Operation{Tool: "remesh", Center: matrix.Vec3{0, 2, 0}, Radius: 1.25, Frequency: .31, Iterations: 2}
	m := modifierResult(t, base, op)
	if !reflect.DeepEqual(m, modifierResult(t, base, op)) {
		t.Fatal("nondeterministic local refinement")
	}
	if len(m.Indices) <= len(base.Indices) || len(m.Indices) >= 3*len(base.Indices) {
		t.Fatalf("unexpected local refinement: %d faces", len(m.Indices)/3)
	}
	if !slices.Equal(m.Indices[:96*3], base.Indices[:96*3]) || !slices.Equal(m.Positions[:len(base.Positions)], base.Positions) {
		t.Fatal("ceiling stamp changed original positions or floor and wall faces")
	}
	for i := len(base.Positions); i < len(m.Positions); i++ {
		p, uv := m.Positions[i], m.UVs[i]
		if p.Y() != 2 || p.Distance(op.Center) > op.Radius {
			t.Fatal("refinement leaked outside the 3D brush", p)
		}
		if !matrix.Vec3Approx(matrix.Vec3{uv[0], uv[1], m.Weights["moss"][i]}, matrix.Vec3{(p.X() + 3) / 6, (11 - p.Z()) / 14, uv[1]}) ||
			matrix.Abs(m.Colors[i][0]-float32(uv[0])) > 1e-6 || matrix.Abs(m.Colors[i][1]-float32(uv[1])) > 1e-6 || m.Colors[i][3] != 1 {
			t.Fatalf("lost attributes at %d", i)
		}
	}
	// Count directed edge uses. Every internal edge (including section
	// borders and the two bends) must have exactly one reversed partner.
	edges := make(map[refinementEdge]int)
	var area [4]matrix.Float
	for i, id := range m.Sections {
		tri := m.Indices[3*i : 3*i+3]
		for j, v := range tri {
			edges[refinementEdge{v, tri[(j+1)%3]}]++
		}
		a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
		n := b.Subtract(a).Cross(c.Subtract(a))
		area[id] += n.Length() / 2
		if id == 0 && n.Y() <= 0 || id == 1 && n.Z() >= 0 || id >= 2 && n.Y() >= 0 {
			t.Fatal("fold winding reversed", i)
		}
	}
	if area != ([4]matrix.Float{36, 12, 18, 18}) {
		t.Fatal("face coverage or section assignment changed", area)
	}
	open := 0
	for e, count := range edges {
		if count != 1 {
			t.Fatal("duplicate directed edge", e)
		}
		if edges[refinementEdge{e[1], e[0]}] == 0 {
			open++
			a, b := m.Positions[e[0]], m.Positions[e[1]]
			if !(matrix.Abs(a.X()) == 3 && a.X() == b.X()) && !(a.Z() == -3 && b.Z() == -3 && a.Y() == b.Y()) {
				t.Fatal("interior crack", a, b)
			}
		}
	}
	if open != 40 {
		t.Fatal("changed boundary count", open)
	}
	t.Logf("%d → %d triangles, %d → %d vertices; full two-pass subdivision would produce %d triangles", len(base.Indices)/3, len(m.Indices)/3, len(base.Positions), len(m.Positions), 16*len(base.Indices)/3)
}

func TestSparseRemeshInteriorHit(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		base := Mesh{
			Positions: []matrix.Vec3{{}, {0, 0, 8}, {8, 0, 0}, {0, 4, 0}, {8, 4, 0}, {0, 4, 8}},
			Indices:   []uint32{0, 1, 2, 3, 4, 5}, Sections: []int{2, 5},
			UVs:     []matrix.Vec2{{}, {}, {}, {}, {1, 0}, {0, 1}},
			Colors:  []matrix.Color{{}, {}, {}, matrix.ColorRed(), matrix.ColorBlue(), matrix.ColorBlue()},
			Weights: map[string][]matrix.Float{"wet": {0, 0, 0, 1, 0, 0}},
		}
		op := Operation{Tool: "remesh", Mode: "smooth", Center: matrix.Vec3{2, 4, 2}, Radius: .125, Strength: 1, Frequency: .1}
		if vertical {
			for i, p := range base.Positions {
				base.Positions[i] = matrix.Vec3{p.Y(), p.Z(), p.X()}
			}
			op.Center = matrix.Vec3{4, 2, 2}
		}
		m := modifierResult(t, base, op)
		if len(m.Positions) != 7 || m.Positions[6] != op.Center || !slices.Equal(m.Sections, []int{2, 5, 5, 5}) || !slices.Equal(m.Indices[:3], base.Indices[:3]) {
			t.Fatal("missed small placement on a coarse face or crossed to the other sheet", m)
		}
		if m.UVs[6] != (matrix.Vec2{.25, .25}) || m.Colors[6] != (matrix.Color{.5, 0, .5, 1}) || m.Weights["wet"][6] != .5 {
			t.Fatal("seed did not interpolate attributes")
		}
		op.Mask = "wet"
		clear(base.Weights["wet"])
		if masked := modifierResult(t, base, op); !slices.Equal(masked.Indices, base.Indices) {
			t.Fatal("refined a zero-weight region")
		}
	}
}

func TestSparseRemeshOffCenterEdge(t *testing.T) {
	base, err := Grid(8, 8, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	base.Sections = []int{0, 1}
	op := Operation{Tool: "remesh", Center: matrix.Vec3{-2, 0, -2}, Radius: .125, Iterations: 1}
	m := modifierResult(t, base, op)
	if len(m.Positions) != 5 || !matrix.Vec3Approx(m.Positions[4], op.Center) || !slices.Equal(m.Sections, []int{0, 0, 1, 1}) || len(borderEdges(&m)) != 4 {
		t.Fatal("nonconforming edge patch", m)
	}
	if m.UVs[4].Distance(matrix.Vec2{.25, .25}) > matrix.Tiny {
		t.Fatalf("edge channels use the wrong interpolation factor %v", m.UVs[4])
	}
	op.Iterations = 3
	m = modifierResult(t, base, op)
	if len(m.Positions) <= 5 || len(borderEdges(&m)) != 4 {
		t.Fatal("subsequent sparse passes failed")
	}
	for _, p := range m.Positions[4:] {
		if p.Distance(op.Center) > op.Radius+matrix.Tiny {
			t.Fatal("refinement spilled outside sparse brush", p)
		}
	}
}

func TestSparseRemeshSplitUVSeam(t *testing.T) {
	// The same diagonal runs in opposite index order on two UV islands.
	base := Mesh{
		Positions:    []matrix.Vec3{{}, {0, 0, 10}, {10, 0, 10}, {10, 0, 10}, {10, 0, 0}, {}},
		Indices:      []uint32{0, 1, 2, 3, 4, 5},
		UVs:          []matrix.Vec2{{}, {}, {}, {1, 1}, {1, 1}, {1, 1}},
		NormalGroups: []uint32{1, 1, 1, 1, 1, 1},
	}
	op := Operation{Tool: "remesh", Center: matrix.Vec3{.37, 0, .37}, Radius: .1}
	m := modifierResult(t, base, op)
	if len(m.Positions) != 8 || m.Positions[6] != m.Positions[7] {
		t.Fatal("crack between UV islands", m.Positions)
	}
	if m.UVs[6] != base.UVs[0] || m.UVs[7] != base.UVs[3] || m.NormalGroups[6] != 1 || m.NormalGroups[7] != 1 {
		t.Fatal("did not preserve UVs and normal groups at the seam")
	}
}
