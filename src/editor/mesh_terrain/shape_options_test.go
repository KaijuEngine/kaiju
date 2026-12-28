package mesh_terrain

import (
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestShapeOptionsRoundTrip(t *testing.T) {
	for _, op := range []Operation{
		{Tool: "box", SegmentsX: 2, SegmentsY: 3, SegmentsZ: 4, ShapeGroups: "face"},
		{Tool: "sphere", Mode: "box", Segments: 6, ShapeRadius: 1.75},
		{Tool: "sphere", Mode: "latLong", Segments: 9, ShapeSlices: 7},
		{Tool: "cylinder", Segments: 10, SegmentsY: 5, ShapeRadius: 1},
		{Tool: "cone", Segments: 11, SegmentsY: 3, ShapeRadius: 2},
		{Tool: "capsule", Segments: 9, SegmentsY: 4, ShapeLength: 2, ShapeRadius: .4, ShapeSlices: 5},
		{Tool: "torus", Segments: 12, ShapeRadius: 3, ShapeMinorRadius: 1, ShapeSlices: 5},
		{Tool: "arrow", Segments: 12, ShapeLength: 4, ShapeHeadLength: 2, ShapeMinorRadius: 2, ShapeRadius: .75, SegmentsY: 4},
		{Tool: "stairs", Mode: "linear", Segments: 7, ShapeStep: matrix.Vec3{2, .25, .75}},
		{Tool: "stairs", Mode: "floating", Segments: 7},
		{Tool: "stairs", Mode: "curved", Segments: 8, ShapeRadius: 4, ShapeAngle: -135},
		{Tool: "stairs", Mode: "spiral", Segments: 15, ShapeRadius: 3, ShapeAngle: 540},
		{Tool: "plane", Mode: "rounded", SegmentsX: 3, SegmentsZ: 4, ShapeSlices: 5, ShapeRadius: .3},
		{Tool: "disc", Mode: "punctured", Segments: 16, ShapeMinorRadius: .5, ShapeSlices: 4},
	} {
		t.Run(op.Tool+"_"+op.Mode, func(t *testing.T) {
			m := checkGeometryEdit(t, Mesh{}, Operation{Tool: op.Tool, Segments: 4}, op)
			flat := op.Tool == "plane" || op.Tool == "disc"
			edges := make(map[refinementEdge]int)
			var volume matrix.Float
			for i := 0; i < len(m.Indices); i += 3 {
				ids := m.Indices[i : i+3]
				for j, v := range ids {
					edges[refinementEdge{v, ids[(j+1)%3]}]++
				}
				a, b, c := m.Positions[ids[0]], m.Positions[ids[1]], m.Positions[ids[2]]
				normal := b.Subtract(a).Cross(c.Subtract(a))
				if normal.LengthSquared() == 0 || flat && normal.Y() <= 0 {
					t.Fatalf("bad triangle %v", ids)
				}
				volume += a.Dot(b.Cross(c)) / 6
			}
			if !flat && volume <= 0 {
				t.Fatal("nonpositive winding")
			}
			for edge, count := range edges {
				if count != 1 || !flat && edges[refinementEdge{edge[1], edge[0]}] != 1 {
					t.Fatalf("nonmanifold %v", edge)
				}
			}
			lo, hi := shapeBounds(&m)
			switch op.Tool {
			case "box":
				if len(m.Positions) != 54 || len(m.Indices) != 312 || len(Sections(&m)) != 6 {
					t.Fatal("unexpected subdivided box topology")
				}
			case "sphere":
				if op.Mode == "box" {
					for _, p := range m.Positions {
						if matrix.Abs(p.Length()-op.ShapeRadius) > 1e-5 {
							t.Fatal("invalid sphere radius")
						}
					}
				} else if len(m.Positions) != 56 {
					t.Fatal("incorrect latitude resolution")
				}
			case "plane":
				if lo.X() != -1 || hi.Z() != 1 {
					t.Fatal("dimensions changed")
				}
			case "capsule":
				if matrix.Abs(hi.Y()-lo.Y()-2.8) > 1e-5 {
					t.Fatal("capsule length")
				}
			case "arrow":
				if hi.Y()-lo.Y() != 6 {
					t.Fatal("arrow height")
				}
			case "stairs":
				if op.Mode == "linear" && hi.Subtract(lo) != (matrix.Vec3{2, 1.75, 5.25}) {
					t.Fatal("step size")
				}
			case "disc":
				if len(borderEdges(&m)) != 32 || len(m.Positions) != 80 {
					t.Fatal("expected two 16-edge loops and five rings")
				}
			}
		})
	}
}

func TestShapePlacementAndLimits(t *testing.T) {
	op := Operation{Tool: "box", ShapePivot: "base", Placement: "scene", Normal: matrix.Vec3Right(), AlignNormal: true, ShapeWorldUV: true, ShapeUVScale: .25, ShapeGroups: "quad"}
	m := buildGeometry(t, op)
	lo, hi := shapeBounds(&m)
	if matrix.Abs(lo.X()) > 1e-5 || matrix.Abs(hi.X()-2) > 1e-5 || len(Sections(&m)) != 6 {
		t.Fatal(lo, hi)
	}
	plane := buildGeometry(t, Operation{Tool: "plane", Mode: "rounded", Segments: 2, ShapeRadius: .5, ShapeExpand: true, ShapeWorldUV: true, ShapeUVScale: .25, ShapeGroups: "quad"})
	lo, hi = shapeBounds(&plane)
	if hi.X()-lo.X() != 3 {
		t.Fatal("rounded rectangle expansion")
	}
	for i, p := range plane.Positions {
		if plane.UVs[i] != p.Subtract(lo).XZ().Scale(.25) {
			t.Fatal("world UV scale")
		}
	}
	for _, invalid := range []Operation{
		{Tool: "box", SegmentsX: 1024, SegmentsY: 1024, SegmentsZ: 1024},
		{Tool: "sphere", ShapeSlices: 1}, {Tool: "sphere", Mode: "box", Segments: 1024},
		{Tool: "torus", ShapeRadius: 1, ShapeMinorRadius: 2},
		{Tool: "disc", Mode: "punctured", ShapeMinorRadius: 1},
		{Tool: "stairs", Mode: "curved", ShapeAngle: 370},
		{Tool: "plane", Mode: "rounded", ShapeSlices: 1025},
		{Tool: "plane", ShapeGroups: "quad", Segments: 70},
	} {
		if _, err := shapeMesh(invalid); err == nil {
			t.Errorf("accepted invalid settings: %s", invalid.Tool)
		}
	}
}

func TestShapePatternGridAndCircle(t *testing.T) {
	source := buildGeometry(t, Operation{Tool: "box"})
	op := Operation{Tool: "pattern", Source: &source, Mode: "grid", PatternSpacing: "packed", PatternPadding: matrix.Vec3{.5, 0, 0}, PatternExtent: 5, PatternCentered: true, PatternRowSpacing: "step", PatternRowExtent: 4, PatternRowStep: 2, PatternRowsCentered: true, PatternPlane: "xy"}
	grid := buildGeometry(t, op)
	guides := 0
	requireEdit(t, DrawPatternBounds(&Mesh{}, op, func(lo, hi matrix.Vec3) {
		if guides%2 == 0 && hi.X()-lo.X() != 2.5 {
			t.Fatal("missing packing clearance")
		}
		guides++
	}))
	if guides != 18 {
		t.Fatal("expected element and padded bounds at each grid point", guides)
	}
	lo, hi := shapeBounds(&grid)
	if len(Sections(&grid)) != 9 || lo != (matrix.Vec3{-3.5, -3, -1}) || hi != (matrix.Vec3{3.5, 3, 1}) {
		t.Fatal(lo, hi)
	}
	op.Mode, op.PatternSpacing, op.Iterations = "radial", "count", 4
	op.PatternRadius, op.PatternOriented, op.PatternShift = 4, true, 90
	circle := buildGeometry(t, op)
	for i, part := range Sections(&circle) {
		a, b := shapeBounds(&part)
		center := a.Add(b).Scale(.5)
		if matrix.Abs(center.Length()-4) > 1e-5 || i == 0 && matrix.Abs(center.Y()-4) > 1e-5 {
			t.Fatal("circle layout", center)
		}
	}
	op.PatternEnd, op.PatternShift = 180, 0
	op.PatternSpacing, op.PatternStep = "step", 45
	arc := buildGeometry(t, op)
	if len(Sections(&arc)) != 5 {
		t.Fatal("partial circle missing endpoint")
	}
}

func TestShapePatternProjectionRandomAndInterpolation(t *testing.T) {
	terrain := buildGeometry(t, Operation{Tool: "rectangle", Size: matrix.Vec3{24, 1, 24}, Segments: 6})
	source := buildGeometry(t, Operation{Tool: "box", ShapePivot: "base"})
	op := Operation{Tool: "pattern", PatternSpacing: "count", PatternExtent: 6, PatternAxis: "z", Iterations: 3, PatternProject: true, PatternOffset: .25, Source: &source, Center: matrix.Vec3{0, 8, 0}, PatternMove: true, PatternEndDelta: matrix.Vec3{2, 0, 0}, PatternResize: true, PatternUniform: true, PatternEndScale: matrix.Vec3{2, 1, 1}}
	parts := terrain.Clone()
	requireEdit(t, placePattern(&parts, op))
	for i, part := range Sections(&parts)[1:] {
		lo, hi := shapeBounds(&part)
		center := lo.Add(hi).Scale(.5)
		if lo.Y() != .25 || hi.Y() != matrix.Float(i)+2.25 || center.X() != matrix.Float(i) || center.Z() != 3*matrix.Float(i) {
			t.Fatal("unexpected projected copy", lo, hi)
		}
	}
	sample := Operation{Tool: "pattern", PatternSpacing: "count", PatternExtent: 12, Iterations: 6, PatternHide: true, PatternElements: "random", PatternJitterDelta: matrix.Vec3One(), PatternJitterRotation: matrix.Vec3{2, 5, 8}, PatternJitterScale: matrix.Vec3{.1, .2, .3}, PatternOutput: "combined"}
	edited := sample
	edited.Seed = 42
	a := checkGeometryEdit(t, parts, sample, edited)
	b := parts.Clone()
	requireEdit(t, placePattern(&b, edited))
	b.RecalculateNormals()
	if len(Sections(&a)) != 1 || !reflect.DeepEqual(a, b.Clone()) {
		t.Fatal("seeded replay or hide source failed")
	}
	sample.PatternSpacing = "step"
	if err := placePattern(&parts, sample); err == nil {
		t.Fatal("accepted zero step")
	}
}

func TestShapePatternPreservesSourceWeights(t *testing.T) {
	source := buildGeometry(t, Operation{Tool: "plane", Segments: 1})
	weights := []matrix.Float{0, .25, .5, 1}
	source.Weights = map[string][]matrix.Float{"Grass": weights}
	op := Operation{Tool: "pattern", PatternSpacing: "count", Iterations: 4, PatternExtent: 20}
	requireEdit(t, placePattern(&source, op))
	requireEdit(t, ValidateMesh(&source))
	if len(source.Weights["Grass"]) != 5*len(weights) {
		t.Fatal("unexpected channel length")
	}
	for i, v := range source.Weights["Grass"] {
		if v != weights[i%len(weights)] {
			t.Fatalf("weight changed on vertex %d", i)
		}
	}
}

func TestShapePatternTemplateAndLegacyReplay(t *testing.T) {
	tile := DefaultOperation("plane")
	op := DefaultOperation("pattern")
	m := buildGeometry(t, tile, op)
	lo, hi := shapeBounds(&m)
	if len(Sections(&m)) != 10 || lo[0] != -5.5 || hi[0] != 5.5 {
		t.Fatal("expected ten centered copies replacing the source", lo, hi)
	}
	op.Mode = "grid"
	grid := buildGeometry(t, tile, op)
	lo, hi = shapeBounds(&grid)
	if len(Sections(&grid)) != 100 || lo[2] != -5.5 || hi[2] != 5.5 {
		t.Fatal("expected ten rows on the ground plane", lo, hi)
	}
	legacy := Operation{Tool: "pattern", Iterations: 2, Delta: matrix.Vec3{8, 0, 0}}
	m = buildGeometry(t, tile, legacy)
	lo, hi = shapeBounds(&m)
	if lo[0] != -.5 || hi[0] != 16.5 || len(m.Indices) != 18 {
		t.Fatal("legacy translation must retain original and two additional copies", lo, hi)
	}
	if s := DefaultOperation("splineRemesh"); s.Radius != 5 || s.Frequency != 10 {
		t.Fatal("spline influence radius and remesh edge length have independent defaults")
	}
}
