package mesh_terrain

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestModifierWindingTunnel(t *testing.T) {
	base := modifierResult(t, Mesh{}, Operation{Tool: "box", Size: matrix.Vec3{12, 8, 10}})
	op := DefaultOperation("boolean")
	if op.Mode != "add" || !op.UseWinding || op.TargetWinding != .5 || op.ToolWinding != .5 {
		t.Fatal("wrong new Boolean defaults")
	}
	op.Mode, op.Cutter = "subtract", "cylinder"
	op.Size, op.Rotation = matrix.Vec3{3, 16, 3}, matrix.Vec3{90, 0, 0}
	op.Channel, op.WeightSource, op.Value = "Cave", "constant", .75
	result := modifierResult(t, base, op)
	checkCaveEdges(t, result, false)
	if slices.Max(result.Weights["Cave"]) != .75 {
		t.Fatal("missing cave channel")
	}
	tree, err := tinybvh.New(result.Positions, result.Indices, tinybvh.Options{})
	requireEdit(t, err)
	for _, dir := range []matrix.Vec3{{0, 0, 1}, {0, 0, -1}, {0, 1, 0}, {0, -1, 0}} {
		hit, ok := tree.Intersect(tinybvh.Ray{Direction: dir, Limit: 20})
		if dir[2] != 0 && ok || dir[1] != 0 && (!ok || matrix.Abs(hit.T-1.5) > .001) {
			t.Fatalf("incorrect tunnel crossing %v %+v %v", dir, hit, ok)
		}
	}
}

func TestModifierWindingEmbedding(t *testing.T) {
	base, _ := Grid(20, 20, 1, 1)
	op := DefaultOperation("boolean")
	op.Mode, op.Size, op.Center = "subtract", matrix.Vec3{2, 2, 2}, matrix.Vec3{0, -3, 0}
	count := func() int {
		got := modifierResult(t, base, op)
		checkCaveEdges(t, got, true)
		n := 0
		for _, section := range got.Sections {
			if section == 1 {
				n++
			}
		}
		return n
	}
	if count() != 0 {
		t.Fatal("empty query should have zero winding")
	}
	op.Embedding = "inside"
	if count() != 12 {
		t.Fatal("explicit buried cutter should produce a full cavity")
	}
	op.Embedding, op.OperatorPadding[1] = "intersecting", 5
	if count() != 12 {
		t.Fatal("expanded query should see terrain above")
	}
	op.TargetWinding = 1
	if count() != 0 {
		t.Fatal("ignored terrain threshold")
	}
	op.Mode, op.Center = "trim", matrix.Vec3{}
	cut := modifierResult(t, base, op)
	op.ToolWinding = 1
	uncut := modifierResult(t, base, op)
	if len(cut.Indices) >= len(uncut.Indices) {
		t.Fatal("ignored cutter threshold")
	}
}

func TestModifierPreSimplification(t *testing.T) {
	src := modifierResult(t, Mesh{}, Operation{Tool: "sphere", Size: matrix.Vec3{6, 6, 6}, Segments: 20})
	before := src.Clone()
	op := Operation{Tool: "boolean", Source: &src, PreSimplify: 1}
	got, err := BooleanCutter(op)
	requireEdit(t, err)
	if len(got.Indices) >= len(src.Indices) || !slices.Equal(src.Positions, before.Positions) || !slices.Equal(src.Indices, before.Indices) {
		t.Fatal("expected fewer cutter faces without mutating input")
	}
	_, err = checkCutter(got)
	requireEdit(t, err)
}

func TestModifierFlipConstraints(t *testing.T) {
	base, _ := Grid(2, 2, 1, 1)
	base.Positions[3] = matrix.Vec3{3, 0, 1}
	op := Operation{Tool: "remesh", Frequency: 10, PostIterations: 2, EdgeFlips: true}
	result := modifierResult(t, base, op)
	if slices.Equal(result.Indices, base.Indices) || !slices.Equal(result.Positions, base.Positions) || len(result.Indices) != 6 || len(borderEdges(&result)) != 4 {
		t.Fatal("expected replacement of the long diagonal only")
	}
	for _, n := range result.Normals {
		if n.Y() < .99 {
			t.Fatal("flipped normal")
		}
	}
	check := func() {
		if !slices.Equal(modifierResult(t, base, op).Indices, base.Indices) {
			t.Fatal("flipped protected edge")
		}
	}
	base.Sections = []int{1, 2}
	check()
	base.Sections = nil
	base.UVs[3] = matrix.Vec2{.25, .25}
	check()
	base.UVs[3] = matrix.Vec2{1, 1}
	op.Mask = "Protected"
	base.Weights = map[string][]matrix.Float{"Protected": {1, 1, 1, 0}}
	check()
}

func TestModifierPostPassReplay(t *testing.T) {
	base, _ := Grid(2, 2, 2, 2)
	base.Positions[4][0] = .5
	base.UVs[4][0] = .75
	op := Operation{Tool: "remesh", Frequency: 10, PostIterations: 1, PostSmooth: 1, ResampleUVs: true}
	out := modifierResult(t, base, op)
	if len(out.Indices) != len(base.Indices) || out.Positions[4].Length() > .001 || out.UVs[4].Distance(matrix.Vec2{.5, .5}) > .001 {
		t.Fatal("post smoothing or UV source sampling failed", out.Positions, out.UVs)
	}
	for i, uv := range out.UVs {
		if i != 4 && uv != base.UVs[i] {
			t.Fatal("changed border UV")
		}
	}
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	s, err := New("Post passes", base)
	requireEdit(t, err)
	requireEdit(t, s.Apply(op))
	requireEdit(t, s.Save(root, ""))
	loaded, err := Open(root, s.Path)
	requireEdit(t, err)
	if !reflect.DeepEqual(s.Mesh, loaded.Mesh) || !reflect.DeepEqual(loaded.Layer(0).Operations[0], op) {
		t.Fatal("post pass changed after reopening")
	}
}

func TestModifierQualitySettings(t *testing.T) {
	for _, bad := range []Operation{
		{Tool: "remesh", PostIterations: 41}, {Tool: "splineRemesh", PostSmooth: 2},
		{Tool: "boolean", PreSimplify: -1}, {Tool: "boolean", TargetWinding: -1},
		{Tool: "boolean", ToolWinding: 2},
	} {
		if ValidateToolSettings(bad) == nil {
			t.Fatal("invalid modifier settings accepted")
		}
	}
	if op := DefaultOperation("remesh"); op.Mode != "remesh" || op.Iterations != 15 || op.Smoothing != "uniform" || op.Strength != .25 {
		t.Fatal("wrong remesh defaults")
	}
	if op := DefaultOperation("lattice"); op.CageX*op.CageY*op.CageZ != 125 {
		t.Fatal("wrong cage defaults")
	}
}

func TestModifierLinkedSculpt(t *testing.T) {
	base, _ := Grid(6, 6, 6, 6)
	source := base.Clone()
	for i := range source.Positions {
		source.Positions[i][1] = 1
	}
	stamp := Operation{Tool: "heightSculpt", Center: matrix.Vec3Up(), Radius: .75, Strength: 2}
	brush := DefaultOperation("brush")
	brush.Radius, brush.Falloff, brush.Source = 20, 0, &source
	brush.SculptLayer, brush.DiscardUntouched = "Stamp", true
	doc := Document{ID: "test", Name: "project", Version: 1, Base: base, Layers: []Layer{
		{Name: "Stamp", Hidden: true, Opacity: 1, Children: []Layer{
			{Name: "Relief", Opacity: .5, Operations: []Operation{stamp}},
		}},
		{Name: "Apply", Opacity: 1, Operations: []Operation{brush}},
	}}
	evaluate := func() Mesh {
		out, err := Evaluate(&doc)
		requireEdit(t, err)
		return out
	}
	got := evaluate()
	if got.Positions[24].Y() != 2 || got.Positions[23].Y() != 0 || got.Positions[22].Y() != 0 {
		t.Fatal("wrong projected stamp, boundary fade or untouched region", got.Positions[22:25])
	}
	doc.Layers[0].Children[0].Opacity = 1
	doc.Layers[1].Operations[0].BoundaryFade = 0
	got = evaluate()
	if got.Positions[24].Y() != 3 || got.Positions[23].Y() != 1 || got.Positions[22].Y() != 0 || source.Positions[24].Y() != 1 {
		t.Fatal("source edit was lost or escaped its layer", got.Positions[22:25])
	}
	doc.Layers[1].Operations[0].SculptLayer = "Apply"
	if _, err := Evaluate(&doc); err == nil {
		t.Fatal("cyclic projection accepted")
	}
}

func TestModifierWeightAndInstancedPatch(t *testing.T) {
	base, _ := Grid(8, 2, 8, 2)
	op := DefaultOperation("patch")
	op.Radius, op.Falloff, op.Channel = 2, 1, "Banks"
	op.Mode, op.Points = "instances", []matrix.Vec3{{-2, 1, 0}, {2, -2, 0}}
	out := modifierResult(t, base, op)
	if out.Positions[11].Y() != 1 || out.Positions[15].Y() != -2 || out.Positions[13].Y() != 0 || out.Weights["Banks"][12] != .5 {
		t.Fatal("instance centers or falloff lost")
	}
	op.Mode, op.Channel, op.WeightBlend = "weight", "Grass", "set"
	op.CosineWeight, op.OuterValue = true, .25
	out = modifierResult(t, base, op)
	if !slices.Equal(out.Positions, base.Positions) || !slices.Equal(out.Weights["Grass"][13:17], []matrix.Float{1, .625, .25, 0}) {
		t.Fatal("weight utility profile", out.Weights["Grass"])
	}
	for i := range base.Indices {
		if i%3 == 0 {
			base.Indices[i], base.Indices[i+1] = base.Indices[i+1], base.Indices[i]
		}
	}
	if m := modifierResult(t, base, op); slices.Max(m.Weights["Grass"]) != 0 {
		t.Fatal("painted a downward-facing ceiling")
	}
}

func TestModifierExternalCoverage(t *testing.T) {
	base, _ := Grid(2, 2, 2, 2)
	coverage := Operation{Tool: "texture", Hidden: true, Label: "Fade", Raster: &Raster{Width: 2, Height: 1, Values: []matrix.Float{1, 1}, Colors: []matrix.Color{{}, {0, 1, 0, 0}}}}
	stamp := Operation{Tool: "texture", Radius: 1, Strength: 2, AlphaLabel: "Fade", AlphaComponent: "green",
		Raster: &Raster{Width: 1, Height: 1, Values: []matrix.Float{1}}, Outputs: []ModifierOutput{{Channel: "Wet"}}}
	out := modifierResult(t, base, coverage, stamp)
	if !slices.Equal(out.Weights["Wet"][3:6], []matrix.Float{0, .5, 1}) || out.Positions[4].Y() != 1 || out.Positions[5].Y() != 2 {
		t.Fatal("independent image did not mask both geometry and paint")
	}
}

func TestModifierCageResampling(t *testing.T) {
	old := Operation{Tool: "lattice", Mode: "cubic", Points: make([]matrix.Vec3, 8)}
	old.Points[7] = matrix.Vec3{1, 2, 3}
	next := DefaultOperation("lattice")
	requireEdit(t, next.ResampleCage(old))
	if len(next.Points) != 125 || next.Points[124] != old.Points[7] || next.Points[62] != old.Points[7].Scale(.125) {
		t.Fatal("lost corner displacement or wrong interpolation")
	}
}

func TestSparseRemeshGrazingSphere(t *testing.T) {
	// A radius larger than the entire face can still graze only a tiny
	// patch of it when approaching almost tangentially from the next floor.
	base, _ := Grid(2, 2, 1, 1)
	for _, point := range []matrix.Vec3{{-.5, 0, -.5}, {-.5, 0, .5}} {
		op := Operation{Tool: "remesh", Center: point.Add(matrix.Vec3{0, 1.999, 0}), Radius: 2}
		got := modifierResult(t, base, op)
		if len(got.Positions) != 5 || got.Positions[4].Distance(point) > .001 || len(borderEdges(&got)) != 4 {
			t.Fatal("missed grazing patch or split unrelated edges", point, got.Positions)
		}
	}
}
