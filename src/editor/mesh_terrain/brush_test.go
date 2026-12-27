package mesh_terrain

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// A tent with four triangles. The center's neighbors include four distinct
// vertices, even though every edge to a neighbor is used twice.
func brushTent(height matrix.Float) Mesh {
	return Mesh{
		Positions: []matrix.Vec3{{0, height, 0}, {-1, 0, 0}, {0, 0, 1}, {1, 0, 0}, {0, 0, -1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 0, 3, 4, 0, 4, 1},
		Weights:   map[string][]matrix.Float{"grass": {1, 0, 0, 0, 0}},
	}
}

func requireBrush(t *testing.T, m, base *Mesh, op Operation) {
	t.Helper()
	if err := applyBrush(m, base, op); err != nil {
		t.Fatalf("%s: %v", op.Tool, err)
	}
	if err := ValidateMesh(m); err != nil {
		t.Fatalf("invalid result for %s: %v", op.Tool, err)
	}
}

func TestBrushPaletteIsReplayable(t *testing.T) {
	for _, tool := range BrushTools() {
		t.Run(tool, func(t *testing.T) {
			base := brushTent(.5)
			a := brushTent(1)
			b := a.Clone()
			op := Operation{Tool: tool, Radius: 2, Strength: .5, Falloff: .5, Channel: "grass", Value: .35, Color: matrix.ColorRed(), Delta: matrix.Vec3{0, .2, .1}, Normal: matrix.Vec3Up()}
			if tool == "smoothFill" {
				a.Positions[0][1] = -1
				b = a.Clone()
			}
			if tool == "paintErase" {
				base.Weights["grass"][0] = 0
			}
			requireBrush(t, &a, &base, op)
			if reflect.DeepEqual(a, b) {
				t.Fatalf("%s made no change", tool)
			}
			requireBrush(t, &b, &base, op)
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("%s is nondeterministic", tool)
			}
		})
	}
}

func TestBrushSingleVertexSmoothingAndSlope(t *testing.T) {
	for _, c := range []struct {
		tool string
		opts BrushOptions
		want matrix.Float
	}{
		{"heightSmooth", BrushOptions{}, 0},
		{"smooth", BrushOptions{}, 0},
		{"slopeErode", BrushOptions{Slope: new(matrix.Float(45))}, 1.5},
		{"slopeErode", BrushOptions{Slope: new(matrix.Float(45)), ErosionBias: 1}, 1},
		{"slopeErode", BrushOptions{Slope: new(matrix.Float(45)), ErosionBias: -1}, 2},
		{"slopeErode", BrushOptions{Slope: new(matrix.Float(80))}, 2},
		{"slopeErode", BrushOptions{SmoothingBlend: 1}, 0},
	} {
		m := brushTent(2)
		base := m.Clone()
		requireBrush(t, &m, &base, Operation{Tool: c.tool, Center: m.Positions[0], Radius: .2, Strength: 1, Brush: c.opts})
		if !matrix.Vec3Approx(m.Positions[0], matrix.Vec3{0, c.want, 0}) || !slices.Equal(m.Positions[1:], base.Positions[1:]) {
			t.Errorf("%s: center should reach %v, got %v", c.tool, c.want, m.Positions)
		}
	}
}

func TestBrushLayerEraseAndPlane(t *testing.T) {
	base := brushTent(.5)
	m := base.Clone()
	op := Operation{Tool: "heightFlatten", Radius: 3, Strength: 1, Value: 1.2, Brush: BrushOptions{Snap: .5, Side: "raise"}}
	requireBrush(t, &m, &base, op)
	if m.Positions[0].Y() != 1 {
		t.Fatal("height snap failed")
	}
	op.Value = .25
	requireBrush(t, &m, &base, op)
	if m.Positions[0].Y() != 1 {
		t.Fatal("flatten with raise lowered the mesh")
	}
	requireBrush(t, &m, &base, Operation{Tool: "flatten", Radius: 3, Strength: 1, Normal: matrix.Vec3{1, 0, 0}, Brush: BrushOptions{PlaneOrigin: &matrix.Vec3{.2, 0, 0}}})
	if !matrix.Vec3Approx(m.Positions[1], matrix.Vec3{.2, 1, 0}) {
		t.Fatal("vertical plane flatten failed")
	}
	op = Operation{Tool: "erase", Radius: 5, Strength: 1}
	requireBrush(t, &m, &base, op)
	for i, p := range base.Positions {
		if !matrix.Vec3Approx(m.Positions[i], p) {
			t.Fatalf("vertex %d did not restore", i)
		}
	}
	m.Indices = m.Indices[3:]
	if err := applyBrush(&m, &base, op); err == nil {
		t.Fatal("erased across topology change")
	}
}

func TestBrushRadialHeight(t *testing.T) {
	base := brushTent(1)
	m := base.Clone()
	op := Operation{Tool: "heightSculpt", Radius: 2, Strength: .5, Brush: BrushOptions{SphereCenter: &matrix.Vec3{}}}
	requireBrush(t, &m, &base, op)
	for i, p := range m.Positions {
		if p != base.Positions[i].Scale(1.5) {
			t.Fatalf("expected radial change, got %v", p)
		}
	}
	op.Tool, op.Strength, op.Value = "heightFlatten", 1, 1
	requireBrush(t, &m, &base, op)
	if !slices.Equal(m.Positions, base.Positions) {
		t.Fatal("sphere flatten failed")
	}
}

func TestBrushConnectedUsesPickedFace(t *testing.T) {
	m := Mesh{Positions: []matrix.Vec3{{-1, 0, 0}, {0, 0, 1}, {1, 0, 0}, {0, -.1, 0}, {1, -.1, 0}, {0, -.1, -1}}, Indices: []uint32{0, 1, 2, 3, 4, 5}}
	op := Operation{Tool: "heightSculpt", Radius: 2, Strength: 1, Brush: BrushOptions{Connected: true, HitFace: 1}}
	requireBrush(t, &m, nil, op)
	if m.Positions[3].Y() != -.1 || m.Positions[1].Y() != 1 {
		t.Fatalf("brush leaked onto lower sheet: %v", m.Positions)
	}
}

func TestBrushSculptMaxPreservesMask(t *testing.T) {
	m := brushTent(0)
	base := m.Clone()
	m.Positions[1][1] = 2
	op := Operation{Tool: "sculptMax", Normal: matrix.Vec3Up(), Strength: 2, Value: 1, Radius: 4, Mask: "grass"}
	requireBrush(t, &m, &base, op)
	if m.Positions[1].Y() != 2 || m.Positions[0].Y() != 1 {
		t.Fatalf("masked sculpt max changed wrong vertex %v", m.Positions)
	}
}

func TestBrushConnectedMaskAndAlpha(t *testing.T) {
	m := Mesh{Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 0, -1}, {0, .1, 0}, {1, .1, 0}, {0, .1, -1}}, Indices: []uint32{0, 1, 2, 3, 4, 5}}
	op := Operation{Tool: "offset", Radius: 2, Strength: 1, Falloff: 1, Brush: BrushOptions{Connected: true}}
	requireBrush(t, &m, nil, op)
	if m.Positions[0].Y() != 1 || m.Positions[1].Y() != .5 || m.Positions[3].Y() != .1 {
		t.Fatalf("offset missed falloff or leaked to another island: %v", m.Positions)
	}
	m = brushTent(0)
	op.Mask = "grass"
	op.Raster = &Raster{Width: 2, Height: 1, Values: []matrix.Float{0, 1}}
	requireBrush(t, &m, nil, op)
	if m.Positions[0].Y() != .5 || m.Positions[3].Y() != 0 {
		t.Fatal("mask and alpha not combined")
	}
	op.Brush.InvertMask = true
	op.Normal = matrix.Vec3Up()
	requireBrush(t, &m, nil, op)
	if m.Positions[0].Y() != .5 || m.Positions[3].Y() != .375 {
		t.Fatalf("bad inverted mask %v", m.Positions)
	}
}

func TestBrushPaintPathAndChannels(t *testing.T) {
	base := brushTent(0)
	m := base.Clone()
	op := Operation{Tool: "paint", Points: []matrix.Vec3{m.Positions[1], m.Positions[2]}, Radius: .2, Strength: .5, Channel: "grass", Value: 1}
	requireBrush(t, &m, &base, op)
	if !slices.Equal(m.Weights["grass"], []matrix.Float{1, .5, .5, 0, 0}) {
		t.Fatal(m.Weights)
	}
	op.Tool, op.Strength = "paintErase", 1
	requireBrush(t, &m, &base, op)
	if !slices.Equal(m.Weights["grass"], base.Weights["grass"]) {
		t.Fatal("paint erase failed")
	}
	op.Tool, op.Brush.Channels, op.Color = "vertexPaint", "rb", matrix.Color{}
	requireBrush(t, &m, &base, op)
	if m.Colors[0] != matrix.ColorWhite() || m.Colors[1] != (matrix.Color{0, 1, 0, 1}) {
		t.Fatal(m.Colors)
	}
	op.Strength = -1
	requireBrush(t, &m, &base, op)
	if m.Colors[1] != matrix.ColorWhite() {
		t.Fatal("negative paint did not restore white")
	}
}

func TestBrushAttributeCommands(t *testing.T) {
	m := brushTent(0)
	cmd := func(channel, action, dest string) {
		requireBrush(t, &m, nil, Operation{Tool: "attribute", Channel: channel, Value: .25, Brush: BrushOptions{Action: action, Name: dest}})
	}
	cmd("grass", "copy", "other")
	cmd("other", "invert", "")
	cmd("other", "rename", "ice")
	if m.Weights["ice"][0] != 0 || m.Weights["grass"][0] != 1 || m.Weights["other"] != nil {
		t.Fatal(m.Weights)
	}
	cmd("grass", "delete", "")
	cmd("grass", "add", "")
	if m.Weights["grass"][0] != .25 {
		t.Fatal("add did not initialize channel")
	}
	m.Weights["grass"][1] = .5
	cmd("grass", "normalize", "")
	if !slices.Equal(m.Weights["grass"], []matrix.Float{0, 1, 0, 0, 0}) {
		t.Fatal(m.Weights)
	}
}

func TestBrushPackReplay(t *testing.T) {
	doc := Document{ID: "test", Name: "test", Version: 1, Base: brushTent(0), Layers: []Layer{
		{Name: "Paint", Opacity: 1, Operations: []Operation{{Tool: "paint", Channel: "stone", Radius: .3, Strength: 1, Value: .3}}},
		{Name: "Material", Opacity: 1, Operations: []Operation{
			{Tool: "attribute", Channel: "grass", Brush: BrushOptions{Action: "pack"}},
			{Tool: "attribute", Channel: "stone", Brush: BrushOptions{Action: "pack", Channels: "gA"}},
		}},
	}}
	for _, target := range []matrix.Float{.3, .8} {
		doc.Layers[0].Operations[0].Value = target
		m, err := Evaluate(&doc)
		if err != nil {
			t.Fatal(err)
		}
		if m.Colors[0] != (matrix.Color{1, float32(target), 1, float32(target)}) || m.Colors[1] != (matrix.Color{0, 0, 1, 0}) {
			t.Fatalf("material weights did not replay: %v", m.Colors)
		}
		if m.Weights["stone"][0] != target || doc.Base.Colors != nil {
			t.Fatal("packing mutated source data")
		}
	}
}

func TestBrushHiddenChannelWriters(t *testing.T) {
	source := brushTent(0)
	source.Weights = map[string][]matrix.Float{"rock": {1, 1, 1, 1, 1}}
	for _, writer := range []Operation{
		{Tool: "paintErase", Channel: "rock", Radius: 1, Strength: 1},
		{Tool: "duplicate", Source: &source},
		{Tool: "pattern", Source: &source, Iterations: 2},
	} {
		t.Run(writer.Tool, func(t *testing.T) {
			doc := Document{ID: "test", Name: "test", Version: 1, Base: brushTent(0), Layers: []Layer{
				{Name: "Source", Hidden: true, Opacity: 1, Operations: []Operation{writer}},
				{Name: "Material", Opacity: 1, Operations: []Operation{
					{Tool: "attribute", Channel: "rock", Brush: BrushOptions{Action: "pack", Channels: "a"}},
					{Tool: "heightSculpt", Radius: 2, Strength: 1, Mask: "rock"},
				}},
			}}
			m, err := Evaluate(&doc)
			if err != nil {
				t.Fatal(err)
			}
			if m.Colors[0][3] != 0 || m.Positions[0] != doc.Base.Positions[0] {
				t.Fatal("hidden source contributed to mask or material")
			}
			doc.Layers[1].Operations[1].Mask = "typo"
			if _, err := Evaluate(&doc); err == nil {
				t.Fatal("unknown mask was silently accepted")
			}
		})
	}
}

func TestBrushProceduralAttributeReplay(t *testing.T) {
	doc := Document{ID: "test", Name: "test", Version: 1, Base: brushTent(0), Layers: []Layer{
		{Name: "Raise", Opacity: 1, Operations: []Operation{{Tool: "heightSculpt", Radius: .1, Strength: 1}}},
		{Name: "Biome", Opacity: 1, Operations: []Operation{
			{Tool: "attribute", Channel: "snow", Value: .5, Strength: 2, Brush: BrushOptions{Action: "height"}},
			{Tool: "attribute", Channel: "cliff", Strength: 90, Brush: BrushOptions{Action: "slope"}},
			{Tool: "attribute", Channel: "grass", Value: 45, Strength: -45, Brush: BrushOptions{Action: "slope"}},
			{Tool: "attribute", Channel: "high", Value: 1, Brush: BrushOptions{Action: "height"}},
		}},
	}}
	m, err := Evaluate(&doc)
	if err != nil {
		t.Fatal(err)
	}
	if m.Weights["snow"][0] != .15625 || m.Weights["snow"][1] != 0 || m.Weights["high"][0] != 1 || m.Weights["high"][1] != 0 {
		t.Fatalf("incorrect elevation mask %v", m.Weights)
	}
	if !matrix.ApproxTo(m.Weights["cliff"][1], .5, matrix.Tiny) || m.Weights["cliff"][0] != 0 || m.Weights["grass"][0] != 1 || m.Weights["grass"][1] > matrix.Tiny {
		t.Fatalf("incorrect inclination mask %v", m.Weights)
	}
	doc.Layers[0].Hidden = true
	m, err = Evaluate(&doc)
	if err != nil {
		t.Fatal(err)
	}
	if m.Weights["snow"][0] != 0 || m.Weights["cliff"][1] != 0 || m.Weights["grass"][1] != 1 || m.Weights["high"][0] != 0 {
		t.Fatalf("masks did not update after editing earlier layer %v", m.Weights)
	}
}

func TestBrushSmoothVertexPaint(t *testing.T) {
	m := brushTent(0)
	ensureVertexColors(&m)
	m.Colors[0] = matrix.Color{}
	requireBrush(t, &m, nil, Operation{Tool: "vertexPaint", Mode: "smooth", Brush: BrushOptions{Channels: "ga"}, Radius: .3, Strength: .5})
	if m.Colors[0] != (matrix.Color{0, .5, 0, .5}) {
		t.Fatalf("incorrect color smoothing: %v", m.Colors)
	}
}

func TestBrushWholeRegionPainting(t *testing.T) {
	base := Mesh{
		Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 1}, {1, 0, 0}, {1, 0, 1}, {2, 0, 0}, {3, 0, 0}, {2, 0, 1}},
		Indices:   []uint32{0, 1, 2, 2, 1, 3, 4, 6, 5}, Sections: []int{2, 3, 2},
		Weights: map[string][]matrix.Float{"mask": {1, 1, .5, 1, 1, 1, 1}},
	}
	for mode, want := range map[string][]matrix.Float{
		"triangle": {1, 1, .5, 0, 0, 0, 0},
		"section":  {1, 1, .5, 0, 1, 1, 1},
		"flood":    {1, 1, .5, 1, 0, 0, 0},
		"fill":     {1, 1, .5, 1, 1, 1, 1},
		"lasso":    {0, 0, .5, 1, 0, 0, 0},
	} {
		m := base.Clone()
		op := Operation{Tool: "paint", Mode: mode, Channel: "ice", Mask: "mask", Strength: 1, Value: 1, Brush: BrushOptions{HitFace: 1}}
		if mode == "lasso" {
			op.Points = []matrix.Vec3{{.75, 0, -.5}, {.75, 0, 2}, {1.25, 0, 2}, {1.25, 0, -.5}}
		}
		requireBrush(t, &m, &base, op)
		if !slices.Equal(m.Weights["ice"], want) {
			t.Errorf("%s got %v, want %v", mode, m.Weights["ice"], want)
		}
		op.Tool = "vertexPaint"
		op.Color = matrix.ColorBlack()
		requireBrush(t, &m, &base, op)
		for i, w := range want {
			if m.Colors[i].R() != float32(1-w) {
				t.Errorf("%s wrong vertex color at %d: %v", mode, i, m.Colors[i])
			}
		}
	}
}

func BenchmarkBrushStamp(b *testing.B) {
	m, err := Grid(512, 512, 512, 512)
	if err != nil {
		b.Fatal(err)
	}
	for _, id := range []string{"heightSculpt", "smooth", "inflate"} {
		b.Run(id, func(b *testing.B) {
			op := Operation{Tool: id, Radius: 16, Strength: .001, Falloff: .8}
			b.ReportAllocs()
			for b.Loop() {
				if err := applyBrush(&m, nil, op); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestBrushRejectsInvalidSettings(t *testing.T) {
	m := brushTent(0)
	for _, op := range []Operation{
		{Tool: "heightSculpt"},
		{Tool: "smooth", Radius: 1, Iterations: 101},
		{Tool: "paint", Radius: 1},
		{Tool: "move", Radius: 1, Mask: "missing"},
		{Tool: "flatten", Radius: 1, Brush: BrushOptions{Side: "out"}},
		{Tool: "heightSculpt", Radius: 1, Brush: BrushOptions{Profile: "other"}},
		{Tool: "slopeErode", Radius: 1, Brush: BrushOptions{Slope: new(matrix.Float(90))}},
		{Tool: "vertexPaint", Radius: 1, Brush: BrushOptions{Channels: "z"}},
		{Tool: "attribute", Channel: "grass", Brush: BrushOptions{Action: "copy", Name: "grass"}},
	} {
		if err := applyBrush(&m, nil, op); err == nil {
			t.Errorf("accepted invalid settings %#v", op)
		}
	}
}
