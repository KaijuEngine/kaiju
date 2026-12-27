package mesh_terrain

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

// Keep this contract independent of the shared inspector implementation.
// Each row describes inputs consumed by the evaluator or its point editor.
// A working template alone would miss controls used outside the default mode.
func TestTerrainControlCoverage(t *testing.T) {
	const partition = " opSectionsX opSectionsY opSectionsZ opMaxTriangles"
	const shape = "opSize opCenter opRotation" + partition
	const grid = shape + " opSegments opSegmentsX opSegmentsZ"
	const transform = "opDelta opScale opRotation"
	const stamp = "opStrength opCenter opRadius opFalloff opMask brushProfile brushHitFace brushConnected brushInvertMask raster points "
	const modifier = "opStrength opCenter opRadius opFalloff opMask "
	want := map[string]string{}
	add := func(tools, controls string) {
		for _, id := range strings.Fields(tools) {
			if _, exists := want[id]; exists {
				t.Fatalf("duplicate %s", id)
			}
			want[id] = "opLabel " + controls
		}
	}
	add("rectangle plane", grid)
	add("heightmap", grid+" raster")
	add("box", shape)
	add("sphere cylinder capsule cone torus disc arrow stairs", shape+" opSegments")
	add("transform", transform)
	add("convert", transform+" source"+partition)
	add("pattern", transform+" source opMode opCenter opSegments opIterations")
	add("duplicate", transform+" source")
	add("merge", transform+" source opMode opValue opSection opOtherSection"+partition)
	add("stitch", transform+" source opMode opValue opCenter"+partition)
	add("pivot", "opCenter")
	add("split", "opSection opCenter opRadius opNormal")
	add("expand", "opDelta opMode opValue opCenter opRadius opIterations")
	add("resection", "opSegments"+partition)
	add("editAttributes", "opMode opSection")

	add("erase inflate scale", stamp)
	add("offset pinch twist sculptView", stamp+"opNormal")
	add("sculptMax", stamp+"opNormal opValue")
	add("move pull pullSharp", stamp+"opDelta")
	add("smooth smoothFill", stamp+"opIterations")
	add("heightSmooth", stamp+"opIterations brushSphereCenter")
	add("heightSculpt", stamp+"brushSphereCenter")
	add("slopeErode", stamp+"opIterations brushSlope brushErosionBias brushSmoothingBlend brushSphereCenter")
	add("heightFlatten", stamp+"brushSphereCenter brushSnap brushSide opValue")
	add("flatten", stamp+"opNormal brushPlaneOrigin brushSide")
	add("planeBrush", stamp+"opNormal brushPlaneOrigin brushSide opValue brushSnap")
	add("paint", stamp+"opMode opNormal opChannel opIterations opValue")
	add("vertexPaint", stamp+"opMode opNormal opColor opIterations brushChannels")
	add("paintErase", stamp+"opChannel")
	add("paintSmooth", stamp+"opChannel opIterations")
	add("attribute", "opChannel opValue opStrength brushAction brushName brushChannels")

	add("mesh brush", modifier+transform+" opChannel opNormal source")
	add("noise", modifier+"opSeed opIterations opFrequency opMode opRotation opNormal opChannel")
	add("texture", modifier+"opMode opValue opRotation opFrequency opIterations opChannel raster")
	add("spline", modifier+"opChannel opValue opMode opSegments points")
	add("splineRemesh", modifier+"opFrequency opIterations opMode opSegments points")
	add("remesh", modifier+"opFrequency opIterations opMode")
	add("patch", modifier+"opRotation opChannel")
	add("lattice", modifier+"opNormal opRotation points")
	add("boolean", transform+" opCenter opSize opRadius opMode opCutter opSegments source")

	modes := map[string]string{
		"paint":          "brush smooth triangle flood section fill lasso",
		"vertexPaint":    "brush smooth triangle flood section fill lasso",
		"editAttributes": "all section", "pattern": "linear grid radial",
		"merge": "merge weld pair pairWeld", "stitch": "weld fill bridge span",
		"expand": "extend mirror span", "boolean": "trim add subtract",
		"texture": "add min max replace", "noise": "fbm ridged billow",
		"spline": "open closed curve closedCurve", "splineRemesh": "open closed curve closedCurve smooth remesh",
		"remesh": "tessellate smooth remesh",
	}
	var controls, choices int
	for _, tool := range Tools() {
		id := tool.ID
		expected, got := strings.Fields(want[id]), ToolControls(id)
		delete(want, id)
		slices.Sort(expected)
		slices.Sort(got)
		if !slices.Equal(expected, got) {
			t.Errorf("%s controls: got %v, want %v", id, got, expected)
		}
		options := ToolChoices(id, "opMode")
		if !slices.Equal(options, strings.Fields(modes[id])) {
			t.Errorf("%s modes: got %v, want %s", id, options, modes[id])
		}
		controls += len(got)
		choices += len(options)
	}
	if len(want) > 0 {
		t.Fatalf("missing tools %v", slices.Sorted(maps.Keys(want)))
	}
	t.Logf("%d tools, %d control bindings, %d modes", len(Tools()), controls, choices)
}

func TestTerrainConditionalControls(t *testing.T) {
	options := map[string]string{
		"brushAction":  "fill add rename copy delete invert normalize pack height slope",
		"brushSide":    "both raise lower",
		"brushProfile": "smooth linear tip sphere",
		"opCutter":     "box cylinder sphere capsule",
	}
	for _, tool := range Tools() {
		union := map[string]bool{}
		active := ToolControls(tool.ID)
		base := DefaultOperation(tool.ID)
		for field, expected := range options {
			if slices.Contains(active, field) && !slices.Equal(ToolChoices(tool.ID, field), strings.Fields(expected)) {
				t.Errorf("%s choices for %s should be %s", tool.ID, field, expected)
			}
		}
		check := func(op Operation) {
			for _, field := range VisibleToolControls(op) {
				union[field] = true
			}
		}
		check(base)
		for _, mode := range append(ToolChoices(tool.ID, "opMode"), "") {
			op := base
			op.Mode = mode
			check(op)
			op.Source = &Mesh{}
			check(op)
		}
		for _, action := range ToolChoices(tool.ID, "brushAction") {
			op := base
			op.Brush.Action = action
			check(op)
		}
		base.Cutter, base.Radius, base.SectionsX, base.SectionsZ, base.Iterations = "cylinder", 0, 0, 0, 1
		check(base)
		for _, field := range active {
			if !union[field] {
				t.Errorf("%s control %s was never accessible", tool.ID, field)
			}
		}
	}
	for _, tc := range []struct {
		op         Operation
		show, hide string
	}{
		{Operation{Tool: "paint", Mode: "lasso"}, "opNormal points opValue", "opRadius opFalloff raster brushHitFace"},
		{Operation{Tool: "vertexPaint", Mode: "smooth"}, "opIterations brushChannels", "opNormal opColor"},
		{Operation{Tool: "attribute", Brush: BrushOptions{Action: "pack"}}, "brushChannels", "opStrength opValue brushName"},
		{Operation{Tool: "boolean", Size: matrix.Vec3One()}, "opCutter opSize", "opRadius opSegments opDelta"},
		{Operation{Tool: "boolean", Source: &Mesh{}}, "opDelta opRotation opScale", "opSize opRadius opCenter opCutter"},
		{Operation{Tool: "merge", Mode: "pair", Source: &Mesh{}}, "opSectionsX opOtherSection", "opValue"},
		{Operation{Tool: "lattice", Points: make([]matrix.Vec3, 8)}, "points", "opNormal"},
		{Operation{Tool: "noise", Channel: "grass"}, "opChannel", "opNormal"},
		{Operation{Tool: "texture", Channel: "grass"}, "opIterations", "opValue opMode opFrequency"},
		{Operation{Tool: "texture", Channel: "grass", Iterations: 1}, "opFrequency opValue", "opMode"},
	} {
		visible := VisibleToolControls(tc.op)
		for _, field := range strings.Fields(tc.show + " " + tc.hide) {
			if slices.Contains(visible, field) != slices.Contains(strings.Fields(tc.show), field) {
				t.Errorf("%s mode %q: incorrect visibility of %s in %v", tc.op.Tool, tc.op.Mode, field, visible)
			}
		}
	}
}
