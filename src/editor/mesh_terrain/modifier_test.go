package mesh_terrain

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainCutterReplay(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	base := modifierResult(t, Mesh{}, Operation{Tool: "box", Size: matrix.Vec3{12, 8, 10}})
	for _, kind := range []string{"box", "cylinder", "capsule", "sphere"} {
		t.Run(kind, func(t *testing.T) {
			s, err := New(kind, base)
			requireEdit(t, err)
			op := Operation{Tool: "boolean", Mode: "subtract", Cutter: kind, Size: matrix.Vec3{3, 16, 3}, Rotation: matrix.Vec3{90, 0, 0}, Segments: 16}
			requireEdit(t, s.Apply(op))
			if len(s.Mesh.Indices) <= len(base.Indices) {
				t.Fatal("no interior faces")
			}
			checkCaveEdges(t, s.Mesh, false)
			requireEdit(t, s.Save(root, ""))
			if !s.Undo() || !reflect.DeepEqual(s.Mesh.Indices, base.Indices) {
				t.Fatal("undo did not restore the solid terrain")
			}
			reopened, err := Open(root, s.Path)
			requireEdit(t, err)
			if reopened.Layer(0).Operations[0].Cutter != kind || !s.Redo() || !reflect.DeepEqual(s.Mesh, reopened.Mesh) {
				t.Fatal("reopening the cutter and redoing it produced different surfaces")
			}
		})
	}
	s, err := New("Bad cutter", base)
	requireEdit(t, err)
	if s.Apply(Operation{Tool: "boolean", Mode: "subtract", Cutter: "plane", Radius: 2}) == nil {
		t.Fatal("accepted an open primitive as a cutter")
	}
}

func modifierResult(t *testing.T, base Mesh, ops ...Operation) Mesh {
	t.Helper()
	d := Document{Version: 1, ID: "test", Name: "Test", Base: base, Layers: []Layer{{Name: "Modifiers", Opacity: 1, Operations: ops}}}
	m, err := Evaluate(&d)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestModifierDisplacement(t *testing.T) {
	base, _ := Grid(4, 4, 2, 2)
	source, _ := Grid(3, 3, 1, 1)
	for i := range source.Positions {
		source.Positions[i][1] = -1
	}
	for _, tc := range []struct {
		op   Operation
		want matrix.Vec3
	}{
		{Operation{Tool: "mesh", Source: &source}, matrix.Vec3{0, -1, 0}},
		{Operation{Tool: "texture", Raster: &Raster{Width: 2, Height: 2, Values: []matrix.Float{1, 0, 1, 0}}}, matrix.Vec3{0, .5, 0}},
		{Operation{Tool: "patch", Center: matrix.Vec3{0, 4, 0}}, matrix.Vec3{0, 4, 0}},
		{Operation{Tool: "brush", Normal: matrix.Vec3Right()}, matrix.Vec3{1, 0, 0}},
		{Operation{Tool: "lattice", Points: []matrix.Vec3{{8, 0, 0}, {}, {}, {}, {}, {}, {}, {}}}, matrix.Vec3{1, 0, 0}},
		{Operation{Tool: "spline", Points: []matrix.Vec3{{-1, 1, 0}, {1, 3, 0}}}, matrix.Vec3{0, 2, 0}},
	} {
		t.Run(tc.op.Tool, func(t *testing.T) {
			tc.op.Strength, tc.op.Radius = 1, 1
			m := modifierResult(t, base, tc.op)
			if m.Positions[4] != tc.want || m.Positions[0] != base.Positions[0] {
				t.Fatalf("unexpected displacement %v", m.Positions)
			}
			if base.Positions[4] != (matrix.Vec3{}) {
				t.Fatal("input changed")
			}
		})
	}
}

func TestModifierStackWritesAndReadsMask(t *testing.T) {
	m, _ := Grid(4, 4, 8, 8)
	mask := Operation{Tool: "patch", Channel: "shore", Radius: 1, Strength: 1}
	noise := Operation{Tool: "noise", Mode: "ridged", Seed: 42, Iterations: 3, Strength: 2, Mask: "shore"}
	a := modifierResult(t, m, mask, noise)
	b := modifierResult(t, m, mask, noise)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("unstable replay")
	}
	if a.Positions[40].Y() == 0 || a.Positions[0].Y() != 0 {
		t.Fatal("noise did not respect painted mask")
	}
	noise.Seed++
	if reflect.DeepEqual(a, modifierResult(t, m, mask, noise)) {
		t.Fatal("different seed produced identical terrain")
	}
	noise.Hidden = true
	if !slices.Equal(m.Positions, modifierResult(t, m, mask, noise).Positions) {
		t.Fatal("hidden noise still active")
	}
}

func TestModifierSplineClosedAndCurved(t *testing.T) {
	op := Operation{Tool: "spline", Mode: "closedCurve", Segments: 8, Radius: .2, Strength: 1,
		Points: []matrix.Vec3{{-1, 1, -1}, {1, 1, -1}, {1, 1, 1}, {-1, 1, 1}}}
	points, closed, err := SplinePoints(op)
	if err != nil || !closed || len(points) != 32 || points[8] != op.Points[1] {
		t.Fatalf("bad preview: %v %v", points, err)
	}
	m, _ := Grid(4, 4, 4, 4)
	result := modifierResult(t, m, op)
	if result.Positions[12].Y() != 1 || result.Positions[0].Y() != 0 {
		t.Fatal("closed path did not fill the interior")
	}
}

func TestModifierRemeshChannels(t *testing.T) {
	m, _ := Grid(4, 4, 1, 1)
	m.Sections = []int{1, 2}
	m.Colors = []matrix.Color{matrix.ColorRed(), matrix.ColorRed(), matrix.ColorBlue(), matrix.ColorBlue()}
	m.Weights = map[string][]matrix.Float{"rock": {0, 0, 1, 1}}
	op := Operation{Tool: "remesh", Strength: 1, Mode: "smooth"}
	result := modifierResult(t, m, op)
	if len(result.Positions) != 9 || len(result.Indices) != 24 || !slices.Equal(result.Sections, []int{1, 1, 1, 1, 2, 2, 2, 2}) {
		t.Fatalf("unexpected topology %#v", result)
	}
	i := slices.Index(result.Positions, matrix.Vec3{})
	if i < 0 || result.Weights["rock"][i] != .5 || result.Colors[i][0] != .5 || result.UVs[i] != matrix.Vec2Half() {
		t.Fatal("missing midpoint channels")
	}
	op.Tool = "splineRemesh"
	op.Radius = .2
	op.Points = []matrix.Vec3{{-1, 0, 0}, {1, 0, 0}}
	result = modifierResult(t, m, op)
	if len(result.Positions) != 5 || len(result.Indices) != 12 {
		t.Fatalf("nonconforming spline remesh %#v", result)
	}
}

func TestModifierBooleanArea(t *testing.T) {
	for _, mode := range []string{"trim", "add", "subtract"} {
		t.Run(mode, func(t *testing.T) {
			for _, n := range []int{1, 3, 8} {
				m, _ := Grid(4, 4, n, n)
				op := Operation{Tool: "boolean", Mode: mode, Radius: 1}
				result := modifierResult(t, m, op)
				area := matrix.Float(0)
				edges := make(map[refinementEdge]int)
				for i := 0; i < len(result.Indices); i += 3 {
					tri := result.Indices[i : i+3]
					a, b, c := result.Positions[tri[0]], result.Positions[tri[1]], result.Positions[tri[2]]
					area += b.Subtract(a).Cross(c.Subtract(a)).Length() * .5
					for j, id := range tri {
						edges[refinementKey(id, tri[(j+1)%3])]++
					}
				}
				want := matrix.Float(24)
				if mode == "trim" {
					want = 12
				}
				if matrix.Abs(area-want) > .001 {
					t.Fatalf("grid %d area %f, want %f", n, area, want)
				}
				if mode == "trim" {
					continue
				}
				for edge, count := range edges {
					a, b := result.Positions[edge[0]], result.Positions[edge[1]]
					mid := matrix.Vec3Lerp(a, b, .5)
					if count != 2 && mid.Abs().LargestAxis() != 2 {
						t.Fatalf("grid %d unmatched internal edge %v to %v: %d", n, a, b, count)
					}
				}
			}
		})
	}
}

func TestAdaptiveRemeshConservesSeamsAndChannels(t *testing.T) {
	base, _ := Grid(8, 8, 16, 16)
	base.Sections = make([]int, len(base.Indices)/3)
	base.Weights = map[string][]matrix.Float{"active": make([]matrix.Float, len(base.Positions)), "u": make([]matrix.Float, len(base.Positions))}
	for i, p := range base.Positions {
		if p.X() < 2 {
			base.Weights["active"][i] = 1
		}
		base.Weights["u"][i] = base.UVs[i].X()
	}
	for i := range base.Sections {
		if i%32 >= 16 {
			base.Sections[i] = 1
		}
	}
	op := Operation{Tool: "remesh", Mode: "remesh", Frequency: .9, Mask: "active", Iterations: 2}
	coarse := modifierResult(t, base, op)
	if len(coarse.Positions) >= len(base.Positions) {
		t.Fatal("short interior edges not collapsed")
	}
	for _, p := range base.Positions {
		if p.X() == 0 || p.X() >= 2 || p.Abs().LargestAxis() == 4 {
			if !slices.Contains(coarse.Positions, p) {
				t.Fatalf("seam, masked or perimeter point %v was modified", p)
			}
		}
	}
	for i, p := range coarse.Positions {
		if coarse.Weights["u"][i] != coarse.UVs[i].X() || matrix.Abs((p.X()+4)/8-coarse.UVs[i].X()) > 1e-5 {
			t.Fatalf("broken attribute at %d", i)
		}
	}
	for i, id := range coarse.Sections {
		a, b, c := coarse.Positions[coarse.Indices[i*3]], coarse.Positions[coarse.Indices[i*3+1]], coarse.Positions[coarse.Indices[i*3+2]]
		if (a.X()+b.X()+c.X() < 0) != (id == 0) || b.Subtract(a).Cross(c.Subtract(a)).Y() <= 0 {
			t.Fatalf("inverted or reassigned triangle %d", i)
		}
	}
	op.Frequency = .25
	finer := modifierResult(t, coarse, op)
	if len(finer.Positions) <= len(base.Positions) {
		t.Fatal("long edges not subdivided")
	}
}

func TestModifierSourceTransformReplay(t *testing.T) {
	base, _ := Grid(6, 6, 6, 6)
	source, _ := Grid(2, 2, 1, 1)
	initial := slices.Clone(source.Positions)
	for _, tool := range []string{"mesh", "brush"} {
		op := Operation{Tool: tool, Source: &source, Radius: 5, Strength: 1, Delta: matrix.Vec3{1, 2, 0}, Scale: matrix.Vec3{2, 1, 1}, Rotation: matrix.Vec3{0, 90, 0}}
		out := modifierResult(t, base, op)
		if out.Positions[4+4*7].Y() != 2 || out.Positions[2+3*7].Y() != 0 {
			t.Fatalf("%s did not move the source footprint", tool)
		}
	}
	if !slices.Equal(initial, source.Positions) {
		t.Fatal("projector edited its source")
	}
	box, err := shapeMesh(Operation{Tool: "box", Size: matrix.Vec3One()})
	if err != nil {
		t.Fatal(err)
	}
	cut := modifierResult(t, base, Operation{Tool: "boolean", Mode: "subtract", Source: &box, Delta: matrix.Vec3Right(), Scale: matrix.Vec3{1, 2, 1}})
	if !slices.Contains(cut.Positions, matrix.Vec3{.5, -1, .5}) || slices.Contains(cut.Positions, matrix.Vec3{-.5, -1, .5}) {
		t.Fatal("Boolean cutter did not follow the source transform")
	}
}

func TestModifierTextureRefinesOnlyHighErrorEdges(t *testing.T) {
	base, _ := Grid(2, 2, 1, 1)
	r := Raster{Width: 3, Height: 3, Values: []matrix.Float{0, 0, 0, 0, 1, 0, 0, 0, 0}}
	op := Operation{Tool: "texture", Raster: &r, Radius: 1, Iterations: 1, Strength: 2}
	out := modifierResult(t, base, op)
	if len(out.Positions) != 5 || out.Positions[4] != (matrix.Vec3{0, 2, 0}) {
		t.Fatalf("expected the center peak, got %v", out.Positions)
	}
	r.Values = []matrix.Float{0, .5, 1, 0, .5, 1, 0, .5, 1}
	flat := modifierResult(t, base, op)
	if len(flat.Positions) != 4 {
		t.Fatal("linear ramp was unnecessarily refined")
	}
}

func TestModifierRiverBedAndBank(t *testing.T) {
	base, _ := Grid(6, 6, 12, 12)
	op := Operation{Tool: "spline", Points: []matrix.Vec3{{-3, 0, 0}, {3, 0, 0}}, Radius: 2, Falloff: .5, Strength: 1, Value: 2, Channel: "Water"}
	base.Positions[6*13+5][1] = -3
	river := modifierResult(t, base, op)
	if river.Positions[6*13+5].Y() != -3 || river.Positions[6*13+6].Y() != -2 || river.Positions[9*13+6].Y() != -1 || matrix.Abs(river.Positions[10*13+6].Y()) > 1e-6 {
		t.Fatalf("expected preserved bed, channel bottom, bank, dry land. Got %g, %g, %g, %g", river.Positions[6*13+5].Y(), river.Positions[6*13+6].Y(), river.Positions[9*13+6].Y(), river.Positions[10*13+6].Y())
	}
	wet := river.Weights["Water"]
	if wet[6*13+6] != 1 || wet[9*13+6] <= 0 || wet[9*13+6] >= 1 || wet[10*13+6] > 1e-6 {
		t.Fatal("unexpected river mask")
	}
}

func TestModifierRotatedBoolean(t *testing.T) {
	m, _ := Grid(6, 6, 9, 9)
	for _, shape := range []string{"box", "sphere"} {
		source, err := shapeMesh(Operation{Tool: shape, Size: matrix.Vec3{2, 2, 2}, Segments: 10})
		if err != nil {
			t.Fatal(err)
		}
		for _, angle := range []matrix.Vec3{{12, 17, 8}, {0, 30, 0}, {45, 0, 15}, {2, 7, 8}} {
			result := modifierResult(t, m, Operation{Tool: "boolean", Mode: "subtract", Source: &source, Rotation: angle})
			edges := make(map[refinementEdge]int)
			for i := 0; i < len(result.Indices); i += 3 {
				for j := range 3 {
					edges[refinementKey(result.Indices[i+j], result.Indices[i+(j+1)%3])]++
				}
			}
			for k, n := range edges {
				a, b := result.Positions[k[0]], result.Positions[k[1]]
				if n != 2 && matrix.Vec3Lerp(a, b, .5).Abs().LargestAxis() < 2.999 {
					t.Fatalf("%s at %v has a non-manifold cut edge %v to %v (%d uses)", shape, angle, a, b, n)
				}
			}
		}
	}
}

func TestModifierBooleanRejectsOpenCutter(t *testing.T) {
	m, _ := Grid(6, 6, 4, 4)
	source, _ := Grid(1, 1, 2, 2)
	if err := applyModifier(&m, Operation{Tool: "boolean", Mode: "trim", Source: &source}); err == nil {
		t.Fatal("accepted an open cutter")
	}
	box, err := shapeMesh(Operation{Tool: "box"})
	if err != nil {
		t.Fatal(err)
	}
	op := Operation{Tool: "boolean", Mode: "subtract", Source: &box}
	exterior := modifierResult(t, m, op)
	for i := 0; i < len(box.Indices); i += 3 {
		slices.Reverse(box.Indices[i : i+3])
	}
	reversed := modifierResult(t, m, op)
	if !reflect.DeepEqual(reversed, exterior) {
		t.Fatal("reversing cutter winding changed the Boolean")
	}
}
