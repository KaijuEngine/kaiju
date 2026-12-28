package mesh_terrain

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func paintFixture(t *testing.T) *Session {
	t.Helper()
	base, err := Grid(2, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	base.Weights = map[string][]matrix.Float{"Snow": {.25, .5, .75, 1}}
	base.UVs = []matrix.Vec2{{-2, 4}, {2, 4}, {-2, -1}, {2, -1}}
	base.Sections = []int{0, 7}
	s, err := New("Paint", base)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func paintApply(t *testing.T, s *Session, op Operation) {
	t.Helper()
	if err := s.Apply(op); err != nil {
		t.Fatal(op.Tool, op.Mode, op.Brush.Action, err)
	}
}

func TestVertexPaintColorUtilities(t *testing.T) {
	s := paintFixture(t)
	op := DefaultOperation("vertexPaint")
	op.Color = matrix.Color{.25, .5, .75, 1}
	op.Brush.EraseColor = matrix.Color{1, .5, .25, 1}
	check := func(mode string, want matrix.Color) {
		t.Helper()
		op.Mode = mode
		paintApply(t, s, op)
		if got := s.Mesh.Colors[0]; got != want {
			t.Fatalf("%s returned %v want %v", mode, got, want)
		}
	}
	check("paintAll", op.Color)
	check("eraseAll", op.Brush.EraseColor)
	check("fillBlack", matrix.Color{0, 0, 0, 1})
	check("fillWhite", matrix.ColorWhite())
	op.Brush.Channels = "ga"
	op.Value = .25
	check("fillChannels", matrix.Color{1, .25, 1, .25})
	check("invertChannels", matrix.Color{1, .75, 1, .75})
	op.Brush.SourceComponent = "g"
	op.Brush.Channels = "rb"
	check("copyChannels", matrix.Color{.75, .75, .75, .75})
	op.Channel = "Snow"
	check("copyWeight", matrix.Color{.25, .75, .25, .75})
	op.Brush.TargetComponent = "b"
	check("swapChannels", matrix.Color{.25, .25, .75, .75})
	paintApply(t, s, Operation{Tool: "attribute", Channel: "Ice", Brush: BrushOptions{Action: "unpack", SourceComponent: "g"}})
	if !slices.Equal(s.Mesh.Weights["Snow"], s.Mesh.Weights["Ice"]) {
		t.Fatal("unpack lost weights")
	}
	if s.Apply(Operation{Tool: "vertexPaint", Mode: "copyWeight", Channel: "Absent"}) == nil {
		t.Fatal("accepted missing channel")
	}
}

func TestVertexPaintMirrorAndGroupLayer(t *testing.T) {
	m, err := Grid(4, 2, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Symmetry", m)
	if err != nil {
		t.Fatal(err)
	}
	op := DefaultOperation("vertexPaint")
	op.Center, op.Radius, op.Strength = m.Positions[5], .5, .5
	op.Brush.Symmetry = "auto"
	paintApply(t, s, op)
	for i, c := range s.Mesh.Colors {
		wanted := matrix.ColorWhite()
		if i == 5 || i == 9 {
			wanted = matrix.Color{1, .5, .5, 1}
		}
		if c != wanted {
			t.Fatalf("vertex %d got %v", i, c)
		}
	}
	op.Center = m.Positions[7]
	paintApply(t, s, op)
	if got := s.Mesh.Colors[7][1]; got != .5 {
		t.Fatalf("center stamped twice: %v", got)
	}
	s = paintFixture(t)
	paintApply(t, s, Operation{Tool: "attribute", Channel: "Saved", Brush: BrushOptions{Action: "captureGroups"}})
	m = s.Mesh.Clone()
	m.Sections = []int{3, 3}
	op = DefaultOperation("vertexPaint")
	op.Mode, op.Brush.HitFace, op.Brush.GroupLayer = "section", 1, "Saved"
	if err := applyBrush(&m, &s.Mesh, op); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Sections, []int{3, 3}) {
		t.Fatal("changed active groups")
	}
	for k, id := range m.Indices {
		if (k < 3) != (m.Colors[id] == op.Color) {
			t.Fatalf("wrong group at %d", k)
		}
	}
}

func TestPaintSelectionIsolationAndErase(t *testing.T) {
	s := paintFixture(t)
	op := DefaultOperation("paint")
	op.Mode, op.Channel, op.Strength = "erase", "Snow", 1
	op.Brush.Isolate = true
	if s.Apply(op) == nil {
		t.Fatal("empty isolation painted all")
	}
	op.Selection = &ElementEdit{Vertices: []int{3}}
	paintApply(t, s, op)
	if !slices.Equal(s.Mesh.Weights["Snow"], []matrix.Float{.25, .5, 0, 1}) {
		t.Fatal("scalar erasure did not respect selection")
	}
	op = DefaultOperation("vertexPaint")
	op.Mode = "fillBlack"
	op.Selection = &ElementEdit{Faces: []int{2}}
	op.Brush.Isolate = true
	view := op.PaintPreview(s.Mesh)
	if !slices.Equal(view.Indices[:3], []uint32{0, 0, 0}) || !slices.Equal(view.Indices[3:], s.Mesh.Indices[3:]) || slices.Equal(view.Indices, s.Mesh.Indices) {
		t.Fatal("isolation did not preserve IDs")
	}
	paintApply(t, s, op)
	for i, c := range s.Mesh.Colors {
		if slices.Contains(s.Mesh.Indices[3:], uint32(i)) != (c == (matrix.Color{0, 0, 0, 1})) {
			t.Fatal("utility ignored isolation", i, c)
		}
	}
	op.Selection = &ElementEdit{Faces: []int{9}}
	if s.Apply(op) == nil {
		t.Fatal("stale isolation accepted")
	}
}

func TestPaintLegacyNegativeRestoresLayer(t *testing.T) {
	s := paintFixture(t)
	before := slices.Clone(s.Mesh.Weights["Snow"])
	paintApply(t, s, Operation{Tool: "paint", Channel: "Snow", Mode: "fill", Strength: 1, Value: 1})
	paintApply(t, s, Operation{Tool: "paint", Channel: "Snow", Mode: "fill", Strength: -1})
	if !slices.Equal(before, s.Mesh.Weights["Snow"]) {
		t.Fatal("negative-strength operation lost its saved layer restore semantics")
	}
}

func TestPaintFloodBrushIslands(t *testing.T) {
	m := Mesh{
		Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 2}, {2, 0, 0}, {0, .5, 0}, {0, .5, 2}, {2, .5, 0}, {0, 2, 0}, {0, 2, 2}, {2, 2, 0}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8},
	}
	s, err := New("Rain", m)
	if err != nil {
		t.Fatal(err)
	}
	op := Operation{Tool: "paint", Mode: "floodBrush", Channel: "Rain", Radius: 1, Strength: .375}
	paintApply(t, s, op)
	if !slices.Equal(s.Mesh.Weights["Rain"], []matrix.Float{.375, .375, .375, .375, .375, .375, 0, 0, 0}) {
		t.Fatal("did not fill all and only touched islands")
	}
	op.Radius = .25
	op.Strength = -1
	paintApply(t, s, op)
	if !slices.Equal(s.Mesh.Weights["Rain"], []matrix.Float{0, 0, 0, .375, .375, .375, 0, 0, 0}) {
		t.Fatal("inverse flood cleared wrong islands")
	}
}

func TestPaintAngleLimitAndCaptureCollision(t *testing.T) {
	s := paintFixture(t)
	m := s.Mesh.Clone()
	// Lift just the vertex outside the picked triangle.
	for _, v := range m.Indices[3:] {
		if !slices.Contains(m.Indices[:3], v) {
			m.Positions[v][1] = 3
		}
	}
	op := Operation{Tool: "vertexPaint", Mode: "flood", Strength: 1, Color: matrix.Color{0, 0, 0, 1}, Brush: BrushOptions{HitFace: 1, FaceAngle: 15, HardEdges: true}}
	if err := applyBrush(&m, &s.Mesh, op); err != nil {
		t.Fatal(err)
	}
	for _, v := range m.Indices[3:] {
		if m.Colors[v] != matrix.ColorWhite() {
			t.Fatal("flood crossed steep fold")
		}
	}
	paintApply(t, s, Operation{Tool: "attribute", Channel: "UV.Existing.U", Value: .5})
	if s.Apply(Operation{Tool: "attribute", Channel: "Existing", Brush: BrushOptions{Action: "duplicateUV"}}) == nil {
		t.Fatal("overwrote existing channel")
	}
	if s.Mesh.Weights["UV.Existing.U"][0] != .5 || s.Mesh.Weights["UV.Existing.V"] != nil {
		t.Fatal("failed pair creation modified user channels")
	}
}

func TestVertexPaintBlendingAndVisibility(t *testing.T) {
	s := paintFixture(t)
	op := DefaultOperation("vertexPaint")
	op.Strength = 1
	op.Mode = "fill"
	op.Color = matrix.Color{0, 0, 1, .5}
	op.Brush.ColorBlend = "mix"
	paintApply(t, s, op)
	if c := s.Mesh.Colors[0]; c != (matrix.Color{.5, .5, 1, 1}) {
		t.Fatal(c)
	}
	op.Brush.ColorBlend = "multiply"
	op.Color = matrix.Color{.5, 1, 0, 1}
	paintApply(t, s, op)
	if c := s.Mesh.Colors[0]; c != (matrix.Color{.25, .5, 0, 1}) {
		t.Fatal(c)
	}
	op.Mode = "eraseColor"
	op.Brush.EraseColor = matrix.Color{.25, .5, .75, .625}
	paintApply(t, s, op)
	if c := s.Mesh.Colors[0]; c != op.Brush.EraseColor {
		t.Fatal(c)
	}
	// A horizontal top triangle completely occludes a second from the eye.
	base := Mesh{Positions: []matrix.Vec3{{-2, 1, -2}, {0, 1, 2}, {2, 1, -2}, {-2, 0, -2}, {0, 0, 2}, {2, 0, -2}}, Indices: []uint32{0, 1, 2, 3, 4, 5}}
	m, err := New("Shadow", base)
	if err != nil {
		t.Fatal(err)
	}
	op.Mode = "fill"
	op.Brush.Visibility = "unoccluded"
	op.Brush.ColorBlend = "lerp"
	paintApply(t, m, op)
	if len(m.Mesh.Colors) != 6 || m.Mesh.Colors[0] != op.Color || m.Mesh.Colors[3] != matrix.ColorWhite() {
		t.Fatalf("occlusion %v", m.Mesh.Colors)
	}
	op.Brush.Visibility = "frontFacing"
	op.Brush.Eye = matrix.Vec3{0, -10, 0}
	paintApply(t, m, op)
	if m.Mesh.Colors[3] != matrix.ColorWhite() {
		t.Fatal("backface painted")
	}
	op.Brush.Eye = matrix.Vec3{0, 10, 0}
	paintApply(t, m, op)
	if m.Mesh.Colors[3] != op.Color {
		t.Fatal("front face skipped")
	}
}

func TestVertexPaintSplitRestoreAndSeams(t *testing.T) {
	s := paintFixture(t)
	before := s.Mesh.Clone()
	op := Operation{Tool: "vertexPaint", Mode: "triangle", Color: matrix.Color{1, 0, 0, 1}, Strength: 1, Brush: BrushOptions{HardEdges: true, HitFace: 1}}
	paintApply(t, s, op)
	if len(s.Mesh.Positions) != 6 || len(s.Mesh.Weights["Snow"]) != 6 || len(s.Mesh.UVs) != 6 {
		t.Fatal("split did not copy attributes")
	}
	for i, v := range s.Mesh.Indices {
		if (i < 3) != (s.Mesh.Colors[v] == op.Color) {
			t.Fatal("hard color leaked through shared edge")
		}
	}
	after := s.Mesh.Clone()
	if !s.Undo() || !reflect.DeepEqual(s.Mesh, before) || !s.Redo() || !reflect.DeepEqual(s.Mesh, after) {
		t.Fatal("split mutated history")
	}
	for _, mode := range []string{"soften", "blendSeams"} {
		op.Mode, op.Radius = mode, 4
		paintApply(t, s, op)
		found := 0
		for i, p := range s.Mesh.Positions {
			for j := 0; j < i; j++ {
				if p == s.Mesh.Positions[j] {
					found++
					if s.Mesh.Colors[i] != (matrix.Color{1, .5, .5, 1}) || s.Mesh.Colors[j] != s.Mesh.Colors[i] {
						t.Fatal(mode, s.Mesh.Colors)
					}
				}
			}
		}
		if found != 2 || !s.Undo() {
			t.Fatal("missing shared corner")
		}
	}
	op.Mode = "flood"
	op.Brush.HardEdges = false
	op.Brush.StopUV = true
	op.Color = matrix.Color{0, 0, 1, 1}
	paintApply(t, s, op)
	if s.Mesh.Colors[s.Mesh.Indices[3]] != op.Color {
		t.Fatal("matching UVs did not connect split corners")
	}
	// Divergent UVs or normals block propagation between triangles.
	for i := range 3 {
		after.UVs[after.Indices[i]][0] += 2
		after.Normals[after.Indices[i]] = matrix.Vec3Down()
	}
	for _, uv := range []bool{false, true} {
		op.Brush.StopUV = uv
		op.Brush.StopNormals = !uv
		if err := applyBrush(&after, &before, op); err != nil {
			t.Fatal(err)
		}
		if after.Colors[after.Indices[3]] != matrix.ColorWhite() {
			t.Fatal("crossed disconnected seam")
		}
	}
}

func TestPaintAttributeSets(t *testing.T) {
	s := paintFixture(t)
	attr := func(action, name string) Operation {
		return Operation{Tool: "attribute", Channel: name, Brush: BrushOptions{Action: action}}
	}
	paintApply(t, s, attr("duplicateUV", "Rock"))
	paintApply(t, s, attr("addUV", "Blank"))
	if s.Apply(attr("duplicateUV", "Rock")) == nil {
		t.Fatal("overwrote named UV set")
	}
	paintApply(t, s, attr("clearUV", ""))
	if len(s.Mesh.UVs) != 0 {
		t.Fatal("active UVs not cleared")
	}
	paintApply(t, s, Operation{Tool: "remesh", Mode: "tessellate", Iterations: 1, Strength: 1})
	paintApply(t, s, attr("restoreUV", "Rock"))
	if len(s.Mesh.UVs) <= 4 || s.Mesh.UVs[0] != (matrix.Vec2{-2, 4}) || !slices.Contains(s.Mesh.UVs, matrix.Vec2{0, 4}) {
		t.Fatal("subdivision lost unclamped coordinates", s.Mesh.UVs)
	}
	paintApply(t, s, attr("deleteUV", "Blank"))
	if s.Mesh.Weights["UV.Blank.U"] != nil || s.Mesh.Weights["UV.Blank.V"] != nil {
		t.Fatal("UV set remained")
	}
	if s.Mesh.Weights["Snow"][1] != .5 {
		t.Fatal("user channel changed")
	}
	before := s.Mesh.Clone()
	paintApply(t, s, attr("captureGroups", "Zones"))
	paintApply(t, s, Operation{Tool: "merge"})
	paintApply(t, s, attr("restoreGroups", "Zones"))
	if !slices.Equal(s.Mesh.Sections, before.Sections) {
		t.Fatalf("section restore %v / %v", s.Mesh.Sections, before.Sections)
	}
	evaluated, err := Evaluate(&s.Doc)
	if err != nil || !reflect.DeepEqual(evaluated, s.Mesh) {
		t.Fatal("replay differs", err)
	}
	if s.Apply(attr("captureGroups", "Snow")) == nil {
		t.Fatal("overwrote existing channel")
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p := DefaultPath("Paint")
	for _, value := range []matrix.Float{.25, .75, .25} {
		if err := s.Edit(func(doc *Document) error {
			doc.Base.UVs[0][1] = 4 + value
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.Save(root, p); err != nil {
			t.Fatal(err)
		}
		s, err = Open(root, p)
		if err != nil {
			t.Fatal(err)
		}
		if s.Mesh.UVs[0] != (matrix.Vec2{-2, 4 + value}) || s.Mesh.Weights["UV.Rock.V"][0] != 4+value || !slices.Equal(s.Mesh.Sections, before.Sections) {
			t.Fatal("saved UV or groups lost")
		}
	}
}
