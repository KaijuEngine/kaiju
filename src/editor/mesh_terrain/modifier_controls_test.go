package mesh_terrain

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestModifierMultipleOutputs(t *testing.T) {
	base, _ := Grid(4, 4, 4, 4)
	opacity := matrix.Float(.5)
	op := Operation{Tool: "texture", Strength: 2, Radius: 2, Raster: &Raster{Width: 2, Height: 2, Values: []matrix.Float{0, .5, 0, .5}}, Outputs: []ModifierOutput{
		{Channel: "grass", Scale: 2, Bias: .125}, {Channel: "rock", Invert: true, Opacity: &opacity}, {Channel: "moss", Source: "constant", Value: .125, Blend: "add"},
	}}
	out := modifierResult(t, base, op)
	if out.Positions[12].Y() != .5 || out.Weights["rock"][12] != .375 || out.Weights["grass"][12] != .625 || out.Weights["moss"][12] != .125 {
		t.Fatal("texture output weights do not match sample")
	}
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	s, err := New("Output stack", base)
	requireEdit(t, err)
	requireEdit(t, s.Apply(op))
	opacity = 0
	op.Outputs[0].Channel = "other"
	requireEdit(t, s.Save(root, ""))
	again, err := Open(root, s.Path)
	requireEdit(t, err)
	if !reflect.DeepEqual(again.Mesh, out) {
		t.Fatal("source or opacity reference was mutated after apply")
	}
	duplicate := s.Layer(0).Operations[0].CloneSettings()
	duplicate.Outputs[1].Channel = "grass"
	if s.OperationAction(0, "update", duplicate) == nil || s.Layer(0).Operations[0].Outputs[1].Channel != "rock" {
		t.Fatal("duplicate output accepted")
	}
}

func TestModifierMeshAndCapOutputs(t *testing.T) {
	base, _ := Grid(8, 8, 4, 4)
	source := modifierResult(t, Mesh{}, Operation{Tool: "box", Size: matrix.Vec3{3, 2, 3}})
	source.Weights = map[string][]matrix.Float{"paint": {}}
	for range source.Positions {
		source.Colors = append(source.Colors, matrix.Color{0, .25, 0, 1})
		source.Weights["paint"] = append(source.Weights["paint"], .75)
	}
	outputs := []ModifierOutput{{Channel: "plants", Source: "green"}, {Channel: "gravel", Source: "paint"}, {Channel: "soil", Source: "constant", Value: .5}}
	for _, tool := range []string{"mesh", "brush", "boolean"} {
		op := Operation{Tool: tool, Source: &source, Outputs: outputs, Radius: 6, Strength: 1}
		if tool == "boolean" {
			op.Mode = "subtract"
			op.SplitCaps = true
		}
		out := modifierResult(t, base, op)
		if slices.Max(out.Weights["plants"]) != .25 || slices.Max(out.Weights["gravel"]) != .75 || slices.Max(out.Weights["soil"]) != .5 {
			t.Fatalf("%s did not transfer all three channels", tool)
		}
	}
}

func TestModifierDirectionalProjection(t *testing.T) {
	base, _ := Grid(4, 4, 2, 2)
	src, _ := Grid(2, 2, 1, 1)
	for i := range src.Positions {
		src.Positions[i][1] = 1
		src.Colors = append(src.Colors, matrix.Color{.25, 0, 0, 1})
	}
	op := Operation{Tool: "mesh", Source: &src, Strength: 1, Channel: "dirt", WeightSource: "red", WriteSurface: true, HeightBlend: "raise", BlendSoftness: 2}
	out := modifierResult(t, base, op)
	if out.Positions[4].Y() != .75 || out.Weights["dirt"][4] != .25 {
		t.Fatalf("combined blend failed %v %v", out.Positions, out.Weights)
	}
	op.HeightBlend = "lower"
	op.WeightBlend = "add"
	out = modifierResult(t, out, op)
	if out.Positions[4].Y() != .75 || out.Weights["dirt"][4] != .5 {
		t.Fatal("independent weight and height blends failed")
	}
	op.Tool, op.Mode, op.Channel, op.Radius, op.HeightBlend = "brush", "closest", "", 5, "set"
	op.ClosestLimit = 1.1
	out = modifierResult(t, base, op)
	if out.Positions[4].Y() != 1 || out.Positions[0] != base.Positions[0] {
		t.Fatal("closest point limit ignored")
	}
	op.ClosestLimit = 3
	out = modifierResult(t, base, op)
	if out.Positions[0] != (matrix.Vec3{-1, 1, -1}) {
		t.Fatalf("nearest surface: %v", out.Positions[0])
	}
}

func TestModifierCageResolutionAndCubic(t *testing.T) {
	base, _ := Grid(2, 2, 4, 4)
	op := Operation{Tool: "lattice", CageX: 3, CageY: 3, CageZ: 3, Points: make([]matrix.Vec3, 27), Strength: 1, Size: matrix.Vec3{2, 2, 2}}
	op.Points[13][1] = 1
	linear := modifierResult(t, base, op)
	op.Mode = "cubic"
	cubic := modifierResult(t, base, op)
	if linear.Positions[12].Y() != 1 || cubic.Positions[12].Y() != 1 || linear.Positions[13].Y() != .5 || cubic.Positions[13].Y() <= .5 || cubic.Positions[0] != base.Positions[0] {
		t.Fatal("cage control interpolation failed")
	}
	op.CageZ = 128
	if _, err := LatticeResolution(op); err == nil {
		t.Fatal("unbounded lattice")
	}
}

func TestModifierShapeAndNoise(t *testing.T) {
	base, _ := Grid(4, 4, 4, 4)
	patch := Operation{Tool: "patch", Center: matrix.Vec3{0, 3, 0}, Radius: 4, Strength: 1, ReachDown: 2}
	if !slices.Equal(modifierResult(t, base, patch).Positions, base.Positions) {
		t.Fatal("projected outside the vertical extent")
	}
	noise := Operation{Tool: "noise", Mode: "sine", Size: matrix.Vec3{3, 4, 1}, Frequency: .25, Strength: 2, WorldNoise: true}
	out := modifierResult(t, base, noise)
	if matrix.Abs(out.Positions[13].Y()-2) > 1e-5 || out.Positions[17] != base.Positions[17] {
		t.Fatalf("sine or coverage: %v", out.Positions)
	}
	noise.Mode = "ridged"
	first := modifierResult(t, base, noise)
	noise.NoiseGamma, noise.NoiseSmooth, noise.Lacunarity, noise.Persistence = 1.3, .6, 1.6, .8
	second := modifierResult(t, base, noise)
	if slices.Equal(first.Positions, second.Positions) || !reflect.DeepEqual(second, modifierResult(t, base, noise)) {
		t.Fatal("noise settings did not persist deterministically")
	}
}

func TestModifierTextureControls(t *testing.T) {
	base, _ := Grid(2, 2, 1, 1)
	op := Operation{Tool: "texture", Raster: &Raster{Width: 2, Height: 2, Values: []matrix.Float{1, 1, 1, 1}}, Strength: 1, Size: matrix.Vec3{2, 0, 2}, Iterations: 1, MaxEdge: 1}
	out := modifierResult(t, base, op)
	if len(out.Positions) != 9 || out.Positions[0].Y() != 1 {
		t.Fatalf("explicit texture coverage: %v", out.Positions)
	}
	op.CornerRadius = .5
	out = modifierResult(t, base, op)
	if out.Positions[0].Y() != 0 {
		t.Fatal("rounded corner did not clip texture")
	}
	op.SelfMask, op.Value, op.MaxEdge = .2, .9, 0
	out = modifierResult(t, base, op)
	if !slices.Equal(out.Positions, base.Positions) {
		t.Fatal("texture tolerance left displacement or excessive subdivision")
	}
}

func TestModifierRefinementControls(t *testing.T) {
	base, _ := Grid(8, 8, 8, 8)
	base = modifierResult(t, base, Operation{Tool: "attribute", Channel: "density", Value: .4})
	remesh := Operation{Tool: "remesh", Frequency: 1.8, Iterations: 2, Mode: "simplify", Mask: "density", WeightThreshold: .5}
	if got := modifierResult(t, base, remesh); len(got.Indices) != len(base.Indices) {
		t.Fatal("threshold allowed simplification")
	}
	remesh.Brush.InvertMask = true
	remesh.Frequency = 3
	out := modifierResult(t, base, remesh)
	if len(out.Indices) >= len(base.Indices) {
		t.Fatal("inverted mask did not simplify")
	}
	coarse, _ := Grid(2, 2, 1, 1)
	fixed := modifierResult(t, coarse, Operation{Tool: "remesh", Mode: "tessellate", Boundary: "fixed"})
	if len(fixed.Positions) != 5 {
		t.Fatal("boundary was split")
	}
	path := Operation{Tool: "splineRemesh", Mode: "remesh", PathShape: "closed", Frequency: .55, Radius: .1, Points: []matrix.Vec3{{-2, 0, -2}, {2, 0, -2}, {2, 0, 2}, {-2, 0, 2}}}
	filled := modifierResult(t, base, path)
	path.RimOnly = true
	rim := modifierResult(t, base, path)
	if len(filled.Indices) <= len(rim.Indices) {
		t.Fatal("closed contour was not filled independently of remesh mode")
	}
}

func TestModifierBooleanPadding(t *testing.T) {
	base, _ := Grid(12, 12, 8, 8)
	op := Operation{Tool: "boolean", Mode: "subtract", Center: matrix.Vec3{0, -4, 0}, Size: matrix.Vec3{2, 2, 2}, Channel: "wall", WeightSource: "constant", Value: 1}
	countCaps := func(m Mesh) int {
		count := 0
		for _, id := range m.Sections {
			if id == 1 {
				count++
			}
		}
		return count
	}
	if countCaps(modifierResult(t, base, op)) == 0 {
		t.Fatal("legacy full-height search did not see ground above the cutter")
	}
	op.OperatorPadding = matrix.Vec3{.5, .5, .5}
	if countCaps(modifierResult(t, base, op)) != 0 {
		t.Fatal("bounded tool picked up distant ground")
	}
	op.OperatorPadding[1] = 3.5
	if countCaps(modifierResult(t, base, op)) == 0 {
		t.Fatal("expanded bounds did not pick up ground")
	}
	op.OperatorPadding[1] = -1
	if ValidateToolSettings(op) == nil {
		t.Fatal("negative padding accepted")
	}
	op.OperatorPadding = matrix.Vec3{}
	op.CutterSolid = "invalid"
	if ValidateToolSettings(op) == nil {
		t.Fatal("invalid solid preview accepted")
	}
}

func TestModifierBooleanEmbeddingAndWeights(t *testing.T) {
	base, _ := Grid(8, 8, 4, 4)
	op := Operation{Tool: "boolean", Mode: "subtract", Embedding: "inside", Center: matrix.Vec3{0, -4, 0}, Size: matrix.Vec3{3, 2, 3}, Channel: "cave", WeightSource: "constant", Value: .6}
	out := modifierResult(t, base, op)
	if len(out.Indices) != len(base.Indices)+36 || slices.Max(out.Weights["cave"]) != .6 {
		t.Fatal("buried tool did not create a painted cavity")
	}
	op.Embedding = "outside"
	if len(modifierResult(t, base, op).Indices) != len(base.Indices) {
		t.Fatal("outside cutter carved a cavity")
	}
	op.Embedding, op.Center, op.SplitCaps = "intersecting", matrix.Vec3{}, true
	out = modifierResult(t, base, op)
	seen := map[uint32]int{}
	for i, v := range out.Indices {
		section := out.Sections[i/3]
		if s, ok := seen[v]; ok && s != section {
			t.Fatal("cap retained a shared vertex")
		}
		seen[v] = section
		if (section == 1) != (out.Weights["cave"][v] == .6) {
			t.Fatal("cap weights crossed the split")
		}
	}
}
