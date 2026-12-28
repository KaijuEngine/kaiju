package mesh_terrain

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBrushHeightReferences(t *testing.T) {
	base := brushTent(0)
	m := base.Clone()
	op := Operation{Tool: "heightSculpt", Strength: 2, Radius: .2, Normal: matrix.Vec3Right(), Brush: BrushOptions{Column: true}}
	requireBrush(t, &m, &base, op)
	if m.Positions[1].X() != 1 || m.Positions[3].X() != 3 || m.Positions[2].X() != 0 {
		t.Fatal("tilted column missed a vertex")
	}
	op.Tool = "heightFlatten"
	op.Brush.PlaneOrigin = &matrix.Vec3{.25, 0, 0}
	op.Brush.StrokeStart = true
	op.Brush.Snap = .5
	op.Points = []matrix.Vec3{{.86, 0, 0}, {9, 0, 1}}
	requireBrush(t, &m, &base, op)
	if m.Positions[1].X() != .75 || m.Positions[2].X() != .75 || m.Positions[4].X() != 0 {
		t.Fatalf("stroke target drifted or snapped in the wrong frame: %v", m.Positions)
	}
	m = base.Clone()
	op = Operation{Tool: "heightSculpt", Center: matrix.Vec3{3, 0, 0}, Strength: 1, Radius: .25, Brush: BrushOptions{Column: true, SphereCenter: &matrix.Vec3{}}}
	requireBrush(t, &m, &base, op)
	if m.Positions[3].X() != 2 || m.Positions[1].X() != -1 {
		t.Fatal("radial column crossed the opposite hemisphere")
	}
}

func TestBrushMotionConstraints(t *testing.T) {
	base := brushTent(0)
	m := base.Clone()
	op := Operation{Tool: "move", Delta: matrix.Vec3{1, 2, 3}, Strength: 1, Brush: BrushOptions{AdaptiveSize: 1, MoveAxis: "xz", LockBoundaries: true}}
	requireBrush(t, &m, &base, op)
	if m.Positions[0] != (matrix.Vec3{1, 0, 3}) || !slices.Equal(m.Positions[1:], base.Positions[1:]) {
		t.Fatal("axis or boundary lock ignored")
	}
	m = base.Clone()
	op = Operation{Tool: "pinch", Radius: 2, Strength: 1, Normal: matrix.Vec3Up(), Delta: matrix.Vec3Right(), Brush: BrushOptions{Depth: .25, PerpDamping: true}}
	requireBrush(t, &m, &base, op)
	if m.Positions[0].Y() != -.5 || m.Positions[3].X() != .5 || m.Positions[2].Z() != 0 {
		t.Fatalf("pinch path or depth ignored: %v", m.Positions)
	}
}

func TestBrushSmoothWeightsAndSections(t *testing.T) {
	base := brushTent(1)
	base.UVs = []matrix.Vec2{{0, 0}, {.25, 0}, {0, 1}, {1, 0}, {0, -1}}
	base.Sections = []int{0, 0, 1, 1}
	m := base.Clone()
	op := Operation{Tool: "smooth", Radius: 1.1, Center: matrix.Vec3Up(), Strength: 1, Brush: BrushOptions{PreserveUV: true}}
	requireBrush(t, &m, &base, op)
	if !matrix.ApproxTo(m.Positions[0].X(), -3.0/7, matrix.Tiny) || m.Positions[0].Y() != 0 {
		t.Fatalf("unexpected UV weighting %v", m.Positions[0])
	}
	base.Positions[2][1] = 1
	m = base.Clone()
	op.Radius = .6
	op.Brush = BrushOptions{FavorSections: true}
	requireBrush(t, &m, &base, op)
	if m.Positions[0] != (matrix.Vec3{}) || m.Positions[2] != base.Positions[2] {
		t.Fatalf("section boundary smoothed across its seam: %v", m.Positions)
	}
}

func TestBrushComponentAndSection(t *testing.T) {
	base := brushTent(0)
	base.Positions = append(base.Positions, matrix.Vec3{0, -.1, 0}, matrix.Vec3{.5, -.1, 0}, matrix.Vec3{0, -.1, .5})
	base.Indices = append(base.Indices, 5, 7, 6)
	base.Weights = nil
	base.Sections = []int{0, 0, 1, 1, 0}
	op := Operation{Tool: "offset", Radius: 3, Strength: 1, Normal: matrix.Vec3Up(), Brush: BrushOptions{Filter: "section", HitFace: 1}}
	m := base.Clone()
	requireBrush(t, &m, &base, op)
	if m.Positions[4].Y() != 0 || m.Positions[5].Y() <= 0 {
		t.Fatal("section selection did not follow face IDs")
	}
	m = base.Clone()
	op.Brush.Filter = "component"
	requireBrush(t, &m, &base, op)
	if m.Positions[4].Y() != 1 || m.Positions[5].Y() >= 0 {
		t.Fatal("component selection crossed disconnected geometry")
	}
}

func TestBrushFrameAlpha(t *testing.T) {
	base := brushTent(0)
	m := base.Clone()
	op := Operation{Tool: "offset", Normal: matrix.Vec3Up(), Strength: 1, Radius: 1, Raster: &Raster{Width: 2, Height: 1, Values: []matrix.Float{0, 1}}, Brush: BrushOptions{AlphaAngle: 90}}
	requireBrush(t, &m, &base, op)
	if !matrix.ApproxTo(m.Positions[3].Y(), .5, matrix.Tiny) || m.Positions[2].Y() != 1 {
		t.Fatal("stamp angle ignored")
	}
	op.Brush.AlphaRandom = 90
	op.Seed = 19
	m = base.Clone()
	requireBrush(t, &m, &base, op)
	b := base.Clone()
	requireBrush(t, &b, &base, op)
	if !slices.Equal(m.Positions, b.Positions) {
		t.Fatal("alpha variation not deterministic")
	}
	op.Seed++
	b = base.Clone()
	requireBrush(t, &b, &base, op)
	if slices.Equal(m.Positions, b.Positions) {
		t.Fatal("alpha seed ignored")
	}
	op.Brush = BrushOptions{Profile: "boxInverse"}
	if frameForStamp(op).distanceSquared(matrix.Vec3{.9, 0, .9}) >= 1 || brushWeight(.5, 1, "boxInverse") != .125 {
		t.Fatal("square or inverse falloff ignored")
	}
}
