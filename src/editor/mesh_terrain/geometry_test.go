package mesh_terrain

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func buildGeometry(t *testing.T, ops ...Operation) Mesh {
	t.Helper()
	m := Mesh{}
	for _, op := range ops {
		if err := applyGeometry(&m, op); err != nil {
			t.Fatal(op.Tool, err)
		}
		m.RecalculateNormals()
		if err := ValidateMesh(&m); err != nil {
			t.Fatal(op.Tool, err)
		}
	}
	return m
}

func TestTerrainGridDimensionsAndWinding(t *testing.T) {
	m, err := Grid(8, 6, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Positions) != 20 || len(m.Indices) != 72 || m.Positions[0] != (matrix.Vec3{-4, 0, -3}) || m.Positions[19] != (matrix.Vec3{4, 0, 3}) {
		t.Fatal("incorrect grid extent or cell count")
	}
	m.RecalculateNormals()
	for i, n := range m.Normals {
		if n != matrix.Vec3Up() {
			t.Fatalf("grid normal %d: %v", i, n)
		}
	}
	for _, n := range []int{-1, 0, math.MaxInt, MaxVertices} {
		if _, err := Grid(1, 1, n, 2); err == nil {
			t.Errorf("accepted %d grid cells", n)
		}
	}
}

func TestTerrainSolidsManifold(t *testing.T) {
	for _, kind := range []string{"box", "sphere", "cylinder", "capsule", "cone", "torus", "arrow", "stairs"} {
		t.Run(kind, func(t *testing.T) {
			for _, n := range []int{3, 10, 16} {
				m := buildGeometry(t, Operation{Tool: kind, Segments: n})
				var volume matrix.Float
				edges := make(map[refinementEdge]int)
				for i := 0; i < len(m.Indices); i += 3 {
					tri := m.Indices[i : i+3]
					for j, v := range tri {
						edges[refinementEdge{v, tri[(j+1)%3]}]++
					}
					a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
					if b.Subtract(a).Cross(c.Subtract(a)).LengthSquared() == 0 {
						t.Fatalf("degenerate face %v", tri)
					}
					volume += a.Dot(b.Cross(c)) / 6
				}
				if volume <= 0 {
					t.Fatal("winding of solid is inverted")
				}
				for e, count := range edges {
					if count != 1 || edges[refinementEdge{e[1], e[0]}] != 1 {
						t.Fatalf("nonmanifold edge %v", e)
					}
				}
			}
		})
	}
	for _, kind := range []string{"rectangle", "plane", "disc"} {
		m := buildGeometry(t, Operation{Tool: kind, Segments: 7, Center: matrix.Vec3Up()})
		for i, p := range m.Positions {
			if p.Y() != 1 || m.Normals[i].Y() < .999 {
				t.Fatalf("invalid oriented surface: %s", kind)
			}
		}
	}
}

func TestHeightmapPrecisionAndResampling(t *testing.T) {
	img := image.NewGray16(image.Rect(0, 0, 2, 2))
	for i, v := range []uint16{0, 1, 65534, 65535} {
		img.SetGray16(i%2, i/2, color.Gray16{Y: v})
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	r, err := DecodeHeightmap(data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ReadRaster(bytes.NewReader([]byte{0, 0, 1, 0, 254, 255, 255, 255}), ".R16", 2, 2)
	if err != nil || !slices.Equal(r.Values, raw.Values) || r.Sample(2, -1) != matrix.Float(1)/65535 {
		t.Fatalf("lost 16-bit samples: %v / %v (%v)", r, raw, err)
	}
	m := buildGeometry(t, Operation{Tool: "heightmap", Size: matrix.Vec3{4, 8, 2}, Segments: 2, Raster: r})
	if m.Positions[4] != (matrix.Vec3{0, 4, 0}) || m.Positions[8] != (matrix.Vec3{2, 8, 1}) {
		t.Fatal(m.Positions)
	}
	if _, err := DecodeR16(nil, math.MaxInt, math.MaxInt); err == nil {
		t.Error("oversized R16 accepted")
	}
	if _, err := DecodeHeightmap([]byte("invalid")); err == nil {
		t.Error("invalid image accepted")
	}
}

func TestPartitionPreservesBordersAndPaint(t *testing.T) {
	source := buildGeometry(t, Operation{Tool: "rectangle", Segments: 2, Size: matrix.Vec3{4, 0, 4}})
	source.Positions[4][1] = 2
	source.Weights = map[string][]matrix.Float{"grass": make([]matrix.Float, 9)}
	source.Weights["grass"][4] = .75
	source.Colors = make([]matrix.Color, 9)
	source.Colors[4] = matrix.ColorRed()
	m := buildGeometry(t, Operation{Tool: "convert", Source: &source}, Operation{Tool: "pivot", Center: matrix.Vec3Up()}, Operation{Tool: "resection", Segments: 2})
	parts := Sections(&m)
	if len(parts) != 4 {
		t.Fatal("expected four sections")
	}
	for i, p := range parts {
		if err := ValidateMesh(&p); err != nil {
			t.Fatal(err)
		}
		if len(p.Indices) != 6 || len(p.Positions) != 4 || p.Sections[0] != i || p.Pivot != m.Pivot {
			t.Fatal("incorrect section or pivot")
		}
		v := slices.Index(p.Positions, m.Positions[4])
		if v < 0 || p.Weights["grass"][v] != .75 || p.Colors[v] != matrix.ColorRed() || p.Normals[v] != m.Normals[4] || p.UVs[v] != m.UVs[4] {
			t.Fatal("lost border attributes")
		}
	}
	if err := applyGeometry(&m, Operation{Tool: "merge"}); err != nil || len(Sections(&m)) != 1 {
		t.Fatal("merge", err)
	}
	if err := applyGeometry(&m, Operation{Tool: "split", Normal: matrix.Vec3Right()}); err != nil || len(Sections(&m)) != 2 {
		t.Fatal("split", err)
	}
	if len(source.Sections) != 8 || source.Pivot != (matrix.Vec3{}) {
		t.Error("mutated immutable source")
	}
}

func TestConvertPreservesSourceSections(t *testing.T) {
	source, err := Grid(2, 2, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	source.Sections = []int{0, 1, 0, 8}
	convert := Operation{Tool: "convert", Source: &source}
	first := buildGeometry(t, convert)
	if !slices.Equal(first.Sections, source.Sections) || len(Sections(&first)) != 3 {
		t.Fatalf("first conversion lost authored sections: %v", first.Sections)
	}
	// Reserve 0 for the base and 1 and 8 for their original source faces.
	base := Operation{Tool: "rectangle", Segments: 1}
	appended := buildGeometry(t, base, convert)
	if !slices.Equal(appended.Sections, []int{0, 0, 2, 1, 2, 8}) {
		t.Fatalf("appending should only renumber collisions: %v", appended.Sections)
	}
	pair := Operation{Tool: "merge", Mode: "pair", Source: &source, Section: 0, OtherSection: 8}
	merged := buildGeometry(t, base, pair)
	if !slices.Equal(merged.Sections, []int{0, 0, 2, 1, 2, 0}) {
		t.Fatalf("merge failed to target authored section: %v", merged.Sections)
	}
	convert.SectionsX = 1
	override := buildGeometry(t, base, convert)
	if !slices.Equal(override.Sections, []int{0, 0, 1, 1, 1, 1}) || !slices.Equal(source.Sections, []int{0, 1, 0, 8}) {
		t.Fatalf("repartition changed the snapshot or retained stale sections: %v / %v", source.Sections, override.Sections)
	}
}

func TestAutoSectionsBoundFaceCounts(t *testing.T) {
	source := buildGeometry(t, Operation{Tool: "rectangle", Segments: 5})
	for budget := 1; budget <= 50; budget++ {
		m := buildGeometry(t, Operation{Tool: "box"}, Operation{Tool: "convert", Source: &source, MaxTriangles: budget})
		parts := Sections(&m)
		if len(parts) != 1+(50+budget-1)/budget || len(parts[0].Indices) != 36 {
			t.Fatal("incorrect section count or existing mesh changed", budget, len(parts))
		}
		total := 0
		for _, part := range parts[1:] {
			if len(part.Indices) > 3*budget {
				t.Fatal("section exceeds budget", budget)
			}
			total += len(part.Indices)
		}
		if total != 150 {
			t.Fatal("lost faces")
		}
	}
	m := buildGeometry(t, Operation{Tool: "rectangle", Segments: 6, SectionsX: 3, SectionsZ: 2, MaxTriangles: 8})
	if len(Sections(&m)) != 12 {
		t.Fatal("each of six cells should split into two sections")
	}
	if err := applyGeometry(&m, Operation{Tool: "resection", SectionsX: math.MaxInt, SectionsZ: 2}); err == nil {
		t.Fatal("accepted unbounded section grid")
	}
	if err := applyGeometry(&m, Operation{Tool: "split", Section: -1}); err == nil {
		t.Fatal("accepted negative section")
	}
}

func TestStitchBridgesUnequalBorderCounts(t *testing.T) {
	lower := buildGeometry(t, Operation{Tool: "disc", Segments: 8})
	m := buildGeometry(t, Operation{Tool: "disc", Segments: 16, Center: matrix.Vec3Up()},
		Operation{Tool: "stitch", Source: &lower, Scale: matrix.Vec3{-1, 1, 1}, Rotation: matrix.Vec3{180, 0, 0}, Mode: "bridge"})
	if len(m.Indices) != 3*(8+16+24) || len(borderEdges(&m)) > 0 {
		t.Fatal("disconnected bridge")
	}
	if len(Sections(&m)) != 3 {
		t.Fatal("bridge must be a new section")
	}
	for i := 24 * 3; i < len(m.Indices); i += 3 {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		if b.Subtract(a).Cross(c.Subtract(a)).Dot(matrix.Vec3{a.X(), 0, a.Z()}) <= 0 {
			t.Fatal("inverted bridge face", i/3)
		}
	}
	if err := applyGeometry(&lower, Operation{Tool: "stitch", Mode: "bridge"}); err == nil {
		t.Fatal("accepted single border bridge")
	}
}

func TestGridAxisResolutionAndVerticalPartition(t *testing.T) {
	floor := Operation{Tool: "rectangle", SegmentsX: 3, SegmentsZ: 2}
	m := buildGeometry(t, floor, Operation{Tool: "duplicate", Delta: matrix.Vec3Up()},
		Operation{Tool: "resection", SectionsX: 3, SectionsY: 2})
	if len(m.Positions) != 24 || len(m.Indices) != 72 || len(Sections(&m)) != 6 {
		t.Fatal("unexpected axis resolution")
	}
	for i, part := range Sections(&m) {
		for _, p := range part.Positions {
			if p.Y() != matrix.Float(i/3) {
				t.Fatal("section crossed vertical partition")
			}
		}
	}
	if err := applyGeometry(&m, Operation{Tool: "resection", SectionsY: math.MaxInt}); err == nil {
		t.Fatal("unbounded vertical grid")
	}
	if err := applyGeometry(&m, Operation{Tool: "rectangle", SegmentsZ: -2}); err == nil {
		t.Fatal("negative resolution")
	}
}

func TestSelectiveMergeKeepsUnselectedBorders(t *testing.T) {
	grid := Operation{Tool: "rectangle", Segments: 1}
	east := grid
	east.Center[0] = 2.01
	west := grid
	west.Center[0] = -2
	for _, mode := range []string{"pair", "pairWeld"} {
		m := buildGeometry(t, grid, east, west, Operation{Tool: "merge", Mode: mode, Section: 1, OtherSection: 0, Value: .02})
		if !slices.Equal(m.Sections, []int{1, 1, 1, 1, 2, 2}) {
			t.Fatalf("lost original section IDs: %v", m.Sections)
		}
		expected := 12
		if mode == "pairWeld" {
			expected = 10
		}
		target := east.Center.Add(matrix.Vec3{-1, 0, -1})
		if len(m.Positions) != expected || !slices.Contains(m.Positions, target) {
			t.Fatal("wrong vertices welded", m.Positions)
		}
		if err := applyGeometry(&m, Operation{Tool: "merge", Mode: mode, Section: 1, OtherSection: 3}); err == nil {
			t.Fatal("missing section accepted")
		}
	}
}

func TestBoundaryExpansionAndWelding(t *testing.T) {
	base := Operation{Tool: "rectangle", Segments: 1}
	for _, op := range []Operation{
		{Tool: "expand", Delta: matrix.Vec3{2, 0, 0}},
		{Tool: "expand", Delta: matrix.Vec3Right(), Mode: "mirror"},
		{Tool: "duplicate", Delta: matrix.Vec3{2, 0, 0}},
	} {
		m := buildGeometry(t, base, op, Operation{Tool: "stitch"})
		if len(m.Positions) != 6 || len(m.Indices) != 12 || len(borderEdges(&m)) != 6 || len(Sections(&m)) != 2 {
			t.Fatal(op.Tool, op.Mode, m)
		}
		for _, n := range m.Normals {
			if n.Y() < .999 {
				t.Fatal("inverted expansion")
			}
		}
	}
	m := buildGeometry(t, Operation{Tool: "box"})
	m.Indices = m.Indices[6:]
	m.Sections = m.Sections[2:]
	if err := applyGeometry(&m, Operation{Tool: "stitch", Mode: "fill"}); err != nil {
		t.Fatal(err)
	}
	if len(m.Indices) != 36 || len(borderEdges(&m)) != 0 {
		t.Fatal("hole remains")
	}
}

func TestTransformPatternAndBounds(t *testing.T) {
	m := buildGeometry(t, Operation{Tool: "plane", Segments: 1}, Operation{Tool: "pivot", Center: matrix.Vec3{1, 0, 0}},
		Operation{Tool: "transform", Scale: matrix.Vec3{-2, 1, 1}, Delta: matrix.Vec3{0, 1, 0}},
		Operation{Tool: "pattern", Delta: matrix.Vec3{0, 0, 3}, Iterations: 2})
	if len(m.Positions) != 12 || m.Positions[8] != (matrix.Vec3{5, 1, 5}) || m.Normals[8] != matrix.Vec3Up() {
		t.Fatal(m)
	}
	if err := applyGeometry(&m, Operation{Tool: "pattern", Iterations: math.MaxInt}); err == nil {
		t.Fatal("accepted unbounded pattern")
	}
}

func TestPatternGridAndRing(t *testing.T) {
	tile := Operation{Tool: "plane", Segments: 1}
	m := buildGeometry(t, tile, Operation{Tool: "pattern", Mode: "grid", Iterations: 5, Segments: 3, Delta: matrix.Vec3{2, 1, 3}})
	if len(Sections(&m)) != 6 || m.Positions[20] != (matrix.Vec3{3, 1, 2}) {
		t.Fatal("incorrect grid pattern")
	}
	ring := buildGeometry(t, tile, Operation{Tool: "pattern", Mode: "radial", Iterations: 4, Center: matrix.Vec3Up(), Delta: matrix.Vec3{3, 0, 0}})
	for i, want := range []matrix.Vec3{{3, 1, 0}, {0, 1, -3}, {-3, 1, 0}, {0, 1, 3}} {
		base := 4 * (i + 1)
		got := ring.Positions[base].Add(ring.Positions[base+3]).Scale(.5)
		if !matrix.Vec3Approx(got, want) {
			t.Fatalf("radial copy %d centered at %v, want %v", i, got, want)
		}
	}
}

func TestStitchAndExpandFacingSpans(t *testing.T) {
	a := Operation{Tool: "plane", Segments: 2}
	b := buildGeometry(t, Operation{Tool: "plane", Segments: 4, Center: matrix.Vec3{3, 0, 0}})
	m := buildGeometry(t, a, Operation{Tool: "stitch", Mode: "span", Source: &b, Center: matrix.Vec3{1.5, 0, 0}})
	if len(borderEdges(&m)) != 20 || len(Sections(&m)[2].Indices) != 18 {
		t.Fatal("span did not bridge the full adjacent edges")
	}
	for _, n := range m.Normals {
		if n.Y() < .999 {
			t.Fatal("inverted span triangle")
		}
	}
	wall := buildGeometry(t, a, Operation{Tool: "expand", Mode: "span", Center: matrix.Vec3Right(), Delta: matrix.Vec3Up(), Iterations: 2})
	if len(wall.Positions) != 15 || len(wall.Indices) != 48 {
		t.Fatal("incorrect span expansion")
	}
	for _, p := range wall.Positions[9:] {
		if p.X() != 1 || p.Y() <= 0 {
			t.Fatal("wrong span expanded")
		}
	}
	for _, uv := range wall.UVs[9:] {
		if uv[0] <= 1 {
			t.Fatal("extrusion collapsed UVs", uv)
		}
	}
}
