package mesh_terrain

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Simulate a change to an authored operation, a reload by another editor,
// then an edit back to the initial settings. Compare evaluated surfaces,
// including all vertex channels, instead of checking only serialized fields.
func checkGeometryEdit(t *testing.T, base Mesh, original, edited Operation) Mesh {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	s, err := New("Controls", base)
	requireEdit(t, err)
	requireEdit(t, s.Apply(original))
	initial := s.Mesh.Clone()
	requireEdit(t, s.OperationAction(0, "update", edited))
	changed := s.Mesh.Clone()
	if reflect.DeepEqual(initial, changed) {
		t.Fatal("edit did not affect the evaluated mesh")
	}
	requireEdit(t, s.Save(root, ""))
	s, err = Open(root, s.Path)
	requireEdit(t, err)
	if !reflect.DeepEqual(changed, s.Mesh.Clone()) {
		t.Fatal("edited mesh changed after reopening")
	}
	requireEdit(t, s.OperationAction(0, "update", original))
	if !reflect.DeepEqual(initial, s.Mesh.Clone()) || !s.Undo() || !reflect.DeepEqual(changed, s.Mesh.Clone()) {
		t.Fatal("restoring the original settings or undoing failed")
	}
	return changed
}

func TestGeometryAuthoredModes(t *testing.T) {
	s, err := New("Modes", Mesh{})
	requireEdit(t, err)
	requireEdit(t, s.Apply(Operation{Tool: "rectangle", Segments: 2}))
	for _, tool := range Tools() {
		if IsBrush(tool.ID) {
			continue
		}
		op := Operation{Tool: tool.ID, Hidden: true, Mode: "misspelled"}
		if s.Apply(op) == nil {
			t.Fatalf("accepted unknown mode on hidden %s", tool.ID)
		}
		for _, choice := range ToolChoices(tool.ID, "opMode") {
			op.Mode = choice
			requireEdit(t, checkGeometryMode(op, Operation{}))
		}
	}
	requireEdit(t, s.LayerAction("hide"))
	rev := s.Revision
	if s.OperationAction(0, "update", Operation{Tool: "stitch", Mode: "unknown"}) == nil ||
		s.OperationAction(0, "update", Operation{Tool: "boolean", Cutter: "plane"}) == nil || rev != s.Revision {
		t.Fatal("invalid edit committed to hidden layer")
	}
	// A formerly ignored mode on disk may still be replayed and edited.
	requireEdit(t, s.LayerAction("hide"))
	requireEdit(t, s.Edit(func(d *Document) error {
		d.Layers[0].Operations[0].Mode = "legacy"
		return nil
	}))
	op := s.Layer(0).Operations[0]
	op.SegmentsX = 3
	requireEdit(t, s.OperationAction(0, "update", op))
	if len(s.Mesh.Positions) != 12 {
		t.Fatal("legacy operation no longer editable")
	}
}

func TestGeometryShapePartitionControls(t *testing.T) {
	for _, tool := range Tools() {
		if tool.Group != "Shapes" {
			continue
		}
		t.Run(tool.ID, func(t *testing.T) {
			op := DefaultOperation(tool.ID)
			op.Segments = 6
			op.Center, op.Rotation = matrix.Vec3{2, 3, 4}, matrix.Vec3{10, 20, 30}
			edited := op
			edited.MaxTriangles = 3
			if !slices.Contains(ToolControls(op.Tool), "opMaxTriangles") {
				t.Fatal("missing partition control")
			}
			m := checkGeometryEdit(t, Mesh{}, op, edited)
			if m.Pivot != op.Center || len(Sections(&m)) <= 1 {
				t.Fatal("lost pivot or sections")
			}
			for _, part := range Sections(&m) {
				if len(part.Indices) > 9 {
					t.Fatal("section face limit ignored")
				}
			}
		})
	}
}

// A texture stamp on a transformed rectangle must agree with an imported
// heightmap using the same dimensions and raster, including the four edges.
func TestGeometryRotatedRaster(t *testing.T) {
	r := &Raster{Width: 3, Height: 2, Values: []matrix.Float{.25, 1, .5, .75, .25, 1}}
	plane := Operation{Tool: "rectangle", Size: matrix.Vec3{8, 2, 8}, Center: matrix.Vec3{10, -3, 1.5}, Rotation: matrix.Vec3{17, 28, -13}, SegmentsX: 4, SegmentsZ: 4}
	base := modifierResult(t, Mesh{}, plane)
	heights := plane
	heights.Tool, heights.Raster = "heightmap", r
	expected := modifierResult(t, Mesh{}, heights)
	texture := Operation{Tool: "texture", Center: plane.Center, Rotation: plane.Rotation, Radius: 4, Strength: 2, Raster: r, Mode: "replace"}
	mask := texture
	mask.Channel, mask.Strength = "elevation", 1
	result := checkGeometryEdit(t, base, mask, texture)
	channel := modifierResult(t, base, mask)
	for i, p := range expected.Positions {
		if p.Distance(result.Positions[i]) > 1e-5 {
			t.Fatalf("texture missed vertex %d, got %v want %v", i, result.Positions[i], p)
		}
		uv := base.UVs[i]
		if channel.Positions[i] != base.Positions[i] || matrix.Abs(channel.Weights["elevation"][i]-r.Sample(uv[0], uv[1])) > 1e-5 {
			t.Fatalf("rotated channel stamp mismatch at vertex %d", i)
		}
	}
}

func TestGeometryLatticeCorners(t *testing.T) {
	box := Operation{Tool: "box", Size: matrix.Vec3{4, 4, 4}, Center: matrix.Vec3{3, -1, 6}, Rotation: matrix.Vec3{20, 45, 7}}
	base := modifierResult(t, Mesh{}, box)
	original := Operation{Tool: "lattice", Radius: 2, Strength: 1, Center: box.Center, Rotation: box.Rotation}
	op := original
	op.Points = make([]matrix.Vec3, 8)
	for i := range op.Points {
		op.Points[i] = matrix.Vec3{0, matrix.Float(i+1) * .1, 0}
	}
	result := checkGeometryEdit(t, base, original, op)
	q := matrix.QuaternionFromEuler(box.Rotation)
	inv := q
	inv.Conjugate()
	for i, p := range base.Positions {
		local := inv.Rotate(p.Subtract(box.Center))
		index := 0
		for axis, x := range local {
			if x > 0 {
				index |= 1 << axis
			}
		}
		want := p.Add(q.Rotate(op.Points[index]))
		if result.Positions[i].Distance(want) > 1e-5 {
			t.Fatalf("corner %d got %v want %v", index, result.Positions[i], want)
		}
	}
}

func TestGeometryImportedCutterControls(t *testing.T) {
	base, err := Grid(12, 12, 12, 12)
	requireEdit(t, err)
	source := modifierResult(t, Mesh{}, Operation{Tool: "box", Size: matrix.Vec3{2, 2, 2}, Center: matrix.Vec3{4, 0, 1}})
	initial := source.Clone()
	op := Operation{Tool: "boolean", Source: &source, Mode: "subtract", Cutter: "box", Radius: 5}
	edited := op
	edited.Delta, edited.Scale, edited.Rotation = matrix.Vec3{-5, 0, -1}, matrix.Vec3{-2, 1, 1}, matrix.Vec3{0, 90, 0}
	// Inactive primitive settings cannot override the source transform.
	edited.Cutter, edited.Center = "unused", matrix.Vec3{30, 30, 30}
	m := checkGeometryEdit(t, base, op, edited)
	for _, control := range []string{"source", "opDelta", "opScale", "opRotation", "opMode"} {
		if !slices.Contains(VisibleToolControls(edited), control) {
			t.Fatalf("missing source control %s", control)
		}
	}
	for _, control := range []string{"opCenter", "opSize", "opRadius", "opCutter", "opSegments"} {
		if slices.Contains(VisibleToolControls(edited), control) {
			t.Fatalf("unexpected primitive control %s", control)
		}
	}
	cutter, err := BooleanCutter(edited)
	requireEdit(t, err)
	if cutter.Pivot != (matrix.Vec3{-1, 0, 0}) || !reflect.DeepEqual(initial, source.Clone()) {
		t.Fatal("preview lost pivot or mutated its source")
	}
	bottom := 0
	for _, p := range m.Positions {
		if p.Y() < -.99 {
			bottom++
			if matrix.Abs(p.X()+1) > 1.0001 || matrix.Abs(p.Z()) > 2.0001 {
				t.Fatal("cutter result outside transformed source", p)
			}
		}
	}
	if bottom < 4 {
		t.Fatal("subtraction lost transformed cavity")
	}
}

func TestGeometryImportedPartitions(t *testing.T) {
	base, err := Grid(4, 4, 4, 4)
	requireEdit(t, err)
	source := base.Clone()
	op := Operation{Tool: "merge", Source: &source, Delta: matrix.Vec3{4, 0, 0}, Mode: "pair", Section: 0, OtherSection: 1, SectionsX: 2}
	pairWeld := op
	pairWeld.Mode = "pairWeld"
	joined := checkGeometryEdit(t, base, op, pairWeld)
	if len(Sections(&joined)) != 2 || len(joined.Positions) != 45 {
		t.Fatal("pair weld lost section or failed to weld shared border")
	}
	stitch := op
	stitch.Tool, stitch.Mode = "stitch", "weld"
	stitched := checkGeometryEdit(t, base, pairWeld, stitch)
	if len(Sections(&stitched)) != 3 || len(stitched.Positions) != 45 {
		t.Fatal("stitch lost imported sections")
	}
	whole := op
	whole.Mode, whole.SectionsX = "merge", MaxSections+1
	all := checkGeometryEdit(t, base, stitch, whole)
	if len(Sections(&all)) != 1 || len(all.Positions) != 50 {
		t.Fatal("whole merge used inactive pair settings")
	}
}

func TestGeometrySplinePathControls(t *testing.T) {
	base, err := Grid(8, 8, 8, 8)
	requireEdit(t, err)
	for _, tool := range []string{"spline", "splineRemesh"} {
		t.Run(tool, func(t *testing.T) {
			op := Operation{Tool: tool, Radius: .4, Strength: 1, Mode: "curve", Segments: 4, Points: []matrix.Vec3{{-2, 2, -2}, {2, 2, -2}, {2, 2, 2}, {-2, 2, 2}}}
			closed := op.CloneSettings()
			closed.Mode = "closedCurve"
			closed.Points[1][1] = 3
			result := checkGeometryEdit(t, base, op, closed)
			path, loop, err := SplinePoints(closed)
			requireEdit(t, err)
			if !loop || len(path) != 16 || path[4] != closed.Points[1] || op.Points[1].Y() != 2 {
				t.Fatal("lost knot or mutated original path")
			}
			if tool == "spline" {
				if result.Positions[40].Y() < 1.9 || result.Positions[0].Y() != 0 {
					t.Fatal("closed path did not raise its interior")
				}
			} else if !slices.Contains(result.Positions, matrix.Vec3{.5, 0, 0}) {
				t.Fatal("closed path did not refine its interior")
			}
		})
	}
}
