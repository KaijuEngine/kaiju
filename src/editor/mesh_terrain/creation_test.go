package mesh_terrain

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCreateRectangleLayoutAndPlacement(t *testing.T) {
	op := Operation{Tool: "rectangle", Size: matrix.Vec3{8, 0, 4}, SegmentsX: 3, SegmentsZ: 2, SectionsX: 3, SectionsZ: 2, SectionQuads: true, Center: matrix.Vec3{1, 3, 7}, Rotation: matrix.Vec3{0, 35, 0}, AlignNormal: true, Normal: matrix.Vec3Right()}
	m := buildGeometry(t, op)
	if len(m.Positions) != 50 || len(Sections(&m)) != 6 || m.Pivot != op.Center {
		t.Fatalf("invalid grid %d %d %v", len(m.Positions), len(Sections(&m)), m.Pivot)
	}
	for _, s := range Sections(&m) {
		if len(s.Indices) != 36 || s.Normals[0].Dot(op.Normal) < .999 {
			t.Fatal("grid layout or normal alignment lost on rotation", s.Normals[0])
		}
	}
	op.Placement = "ground"
	ground := buildGeometry(t, op)
	if ground.Pivot != (matrix.Vec3{1, 0, 7}) || ground.Normals[0].Y() < .999 {
		t.Fatal("ground placement retained elevation or alignment")
	}
	op.Placement = "origin"
	origin := buildGeometry(t, op)
	if origin.Pivot != (matrix.Vec3{}) {
		t.Fatal("origin placement retained center")
	}
	op.SegmentsX = math.MaxInt
	if _, err := shapeMesh(op); err == nil {
		t.Fatal("unbounded section resolution")
	}
}
func TestCreateSnapAndWeldResection(t *testing.T) {
	a := Operation{Tool: "rectangle", Size: matrix.Vec3{4, 0, 4}, Segments: 2}
	b := a
	b.Center = matrix.Vec3{4.25, 0, 0}
	b.SnapBoundary = true
	b.SnapDistance = .1
	miss := buildGeometry(t, a, b)
	if miss.Positions[9][0] != 2.25 {
		t.Fatal("snap accepted a distant boundary")
	}
	b.SnapDistance = .5
	m := buildGeometry(t, a, b)
	for i := 0; i < 3; i++ {
		if m.Positions[9+3*i] != m.Positions[2+3*i] {
			t.Fatal("gap or reversed border after snapping", m.Positions)
		}
	}
	plain := Operation{Tool: "resection", SectionsX: 2}
	welded := plain
	welded.WeldEdges = true
	result := checkGeometryEdit(t, m, plain, welded)
	if len(result.Positions) != 15 || len(Sections(&result)) != 2 {
		t.Fatal("resection failed to weld the border")
	}
}

func TestEditWeldSpans(t *testing.T) {
	a, _ := Grid(2, 2, 1, 2)
	a.Weights = map[string][]matrix.Float{"snow": {0, 0, .5, .5, 1, 1}}
	b, _ := Grid(2, 2, 1, 3)
	op := Operation{Tool: "stitch", Mode: "weldSpan", Center: matrix.Vec3{1, 0, 0}, SpanTarget: matrix.Vec3{1.3, 0, 0}, Source: &b, Delta: matrix.Vec3{2.3, 0, 0}}
	m := a.Clone()
	requireEdit(t, applyGeometry(&m, op))
	requireEdit(t, ValidateMesh(&m))
	if len(m.Indices) != 39 || len(borderEdges(&m)) != 9 || len(Sections(&m)) != 2 {
		t.Fatalf("span topology: %d triangles; %d boundary edges", len(m.Indices)/3, len(borderEdges(&m)))
	}
	count := 0
	for i, p := range m.Positions {
		if p[0] == 1 {
			count++
			if matrix.Abs(m.Weights["snow"][i]-(p.Z()+1)*.5) > matrix.Tiny {
				t.Fatal("lost interpolated weight on seam")
			}
		}
	}
	if count != 5 {
		t.Fatal("did not merge both sets of samples", count)
	}
	op.SpanTarget = op.Center
	if err := applyGeometry(&a, op); err == nil {
		t.Fatal("accepted identical spans")
	}
}
func TestEditSplitAndCoordinates(t *testing.T) {
	grid := Operation{Tool: "rectangle", Size: matrix.Vec3{2, 0, 2}, Segments: 1}
	base := buildGeometry(t, grid, Operation{Tool: "duplicate", Delta: matrix.Vec3{4, 0, 0}})
	for _, tc := range []struct {
		mode string
		want []int
	}{
		{"triangle", []int{0, 0, 7, 1}}, {"component", []int{0, 0, 7, 7}}, {"section", []int{0, 0, 7, 7}}, {"invert", []int{7, 7, 1, 1}},
	} {
		op := Operation{Tool: "split", Mode: tc.mode, Section: 7, Brush: BrushOptions{HitFace: 3}, Center: matrix.Vec3{4, 0, 0}, Radius: 2}
		m := base.Clone()
		requireEdit(t, applyGeometry(&m, op))
		if !slices.Equal(m.Sections, tc.want) {
			t.Errorf("%s: %v", tc.mode, m.Sections)
		}
	}
	m := base.Clone()
	requireEdit(t, applyGeometry(&m, Operation{Tool: "pivot", Mode: "right"}))
	if m.Pivot != (matrix.Vec3{5, 0, 0}) {
		t.Fatalf("pivot = %v", m.Pivot)
	}
	op := Operation{Tool: "transform", Mode: "nonuniform", SkipRotation: true, Rotation: matrix.Vec3{0, 180, 0}, Scale: matrix.Vec3{2, 2, -4}, RecenterPivot: true}
	requireEdit(t, applyGeometry(&m, op))
	if m.Pivot != (matrix.Vec3{2, 0, 0}) || m.Positions[0] != (matrix.Vec3{-1, 0, 2}) || m.Indices[2] != 0 {
		t.Fatal("nonuniform bake lost signed scale, winding or pivot", m)
	}
}
func TestEditExpandFrames(t *testing.T) {
	grid := Operation{Tool: "rectangle", Size: matrix.Vec3{4, 0, 4}, Segments: 2}
	op := Operation{Tool: "expand", Mode: "local", Iterations: 2, StepSize: 1, EvenSteps: true}
	m := buildGeometry(t, grid, op)
	if len(m.Positions) != 25 || !slices.Contains(m.Positions, matrix.Vec3{4, 0, 4}) {
		t.Fatalf("uneven miter: %v", m.Positions)
	}
	op.Mode, op.Center, op.MinSpan = "localSpan", matrix.Vec3{2, 0, 0}, 2
	strip := buildGeometry(t, grid, op)
	if len(strip.Positions) != 15 || !slices.Contains(strip.Positions, matrix.Vec3{4, 0, -2}) {
		t.Fatalf("wrong selected span: %v", strip.Positions)
	}
	op.NeighborFrames = true
	spread := buildGeometry(t, grid, op)
	if !slices.Contains(spread.Positions, matrix.Vec3{4, 0, -4}) {
		t.Fatalf("unselected frame was not included %v", spread.Positions)
	}
	op.MinSpan = 3
	if err := applyGeometry(&m, op); err == nil {
		t.Fatal("selected short span")
	}
	mirrored := buildGeometry(t, grid, Operation{Tool: "expand", Mode: "mirror", MirrorCorners: true, Delta: matrix.Vec3{-1, 0, 1}})
	if len(mirrored.Positions) != 25 || !slices.Contains(mirrored.Positions, matrix.Vec3{-6, 0, 6}) {
		t.Fatal("mirror missed corner tile")
	}
}
func TestCreateDrawSplineFittingAndReplay(t *testing.T) {
	base, _ := Grid(8, 8, 4, 4)
	base.Positions[12][1] = 2
	op := Operation{Tool: "drawSpline", Label: "River", Points: []matrix.Vec3{{-3, 5, 0}, {3, 5, 0}}, MaxFitPoints: 1, FitSurface: true, Value: 1}
	pts, closed, err := DrawnPath(&base, op)
	requireEdit(t, err)
	if closed || len(pts) != 3 || pts[1] != (matrix.Vec3{0, 3, 0}) || op.Points[0][1] != 5 {
		t.Fatal("incorrect fit or mutated input", pts)
	}
	s, err := New("Paths", base)
	requireEdit(t, err)
	requireEdit(t, s.Apply(op))
	if !slices.Equal(s.Mesh.Positions, base.Positions) {
		t.Fatal("path deformed mesh")
	}
	requireEdit(t, s.Apply(Operation{Tool: "spline", PathLabel: "River", Radius: 1, Strength: 1}))
	if s.Mesh.Positions[12].Y() != 3 {
		t.Fatal("modifier did not resolve the fitted path", s.Mesh.Positions[12])
	}
	op.Value = 2
	requireEdit(t, s.OperationAction(0, "update", op))
	if s.Mesh.Positions[12].Y() != 4 {
		t.Fatal("path change did not update linked modifier")
	}
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	requireEdit(t, s.Save(root, ""))
	s, err = Open(root, s.Path)
	requireEdit(t, err)
	if s.Mesh.Positions[12].Y() != 4 {
		t.Fatal("lost path after reload")
	}
	requireEdit(t, s.OperationAction(0, "hide", Operation{}))
	if !slices.Equal(s.Mesh.Positions, base.Positions) || !s.Undo() || s.Mesh.Positions[12].Y() != 4 {
		t.Fatal("hidden or restored path replay failed")
	}
	if err = s.Apply(Operation{Tool: "spline", PathLabel: "missing", Radius: 1, Strength: 1}); err == nil {
		t.Fatal("accepted missing reference")
	}
}
