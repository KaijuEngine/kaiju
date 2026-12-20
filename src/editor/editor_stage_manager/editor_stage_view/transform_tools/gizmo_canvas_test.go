package transform_tools

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestCanvasLineWidthAndReuse(t *testing.T) {
	var c gizmoCanvas
	draw := func(length matrix.Float) {
		c.begin(matrix.Vec2{800, 600})
		c.line(matrix.Vec2{20, 40}, matrix.Vec2{20 + length, 40}, 3, matrix.ColorRed())
	}
	draw(90)
	batch := c.batches[0]
	batch.dirty = false
	draw(90)
	if batch.dirty {
		t.Fatal("unchanged geometry queued another vertex upload")
	}
	draw(220)
	if !batch.dirty || batch != c.batches[0] {
		t.Fatal("extension did not update the original mesh batch")
	}
	for i, wantY := range []matrix.Float{38, 39, 41, 42} {
		for j := range 2 {
			v := batch.vertices[2*i+j]
			if v.Position.Y() != wantY || v.Position.X() != matrix.Float(20+220*j) {
				t.Fatalf("line strip point %d/%d = %v", i, j, v.Position)
			}
			if (v.Color.A() == 0) != (i == 0 || i == 3) {
				t.Fatalf("unexpected feather coverage at row %d", i)
			}
		}
	}
}

func TestCanvasBatchBoundaryAndHide(t *testing.T) {
	var c gizmoCanvas
	c.begin(matrix.Vec2{800, 600})
	for i := range canvasBatchSize + 1 {
		c.triangle(matrix.Vec2{matrix.Float(i), 0}, matrix.Vec2{100, 10}, matrix.Vec2{10, 100}, matrix.ColorBlue())
	}
	if len(c.batches) != 2 || c.batches[1].vertices[0].Position.X() != canvasBatchSize {
		t.Fatal("a primitive was split or dropped at the end of a batch")
	}
	c.hide()
	for _, batch := range c.batches {
		if batch.IsInView() {
			t.Error("hidden canvas still visible")
		}
	}
}

func TestCanvasClosedCurveHasSeamlessJoins(t *testing.T) {
	var c gizmoCanvas
	points := []matrix.Vec2{{0, 0}, {20, 30}, {40, 0}, {20, -30}, {0, 0}}
	for i := range len(points) - 1 {
		c.curveSegment(points, i, 3, matrix.ColorWhite())
	}
	v := c.batches[0].vertices
	for i := range len(points) - 1 {
		next := (i + 1) % (len(points) - 1)
		for j := range 4 {
			if v[i*8+j*2+1] != v[next*8+j*2] {
				t.Fatalf("gap between segments %d and %d at row %d", i, next, j)
			}
		}
	}
}

func TestCanvasLabelClampsToActivePane(t *testing.T) {
	for _, tt := range []struct{ at, size, want matrix.Vec2 }{
		{matrix.Vec2{-20, 250}, matrix.Vec2{90, 26}, matrix.Vec2{49, 183}},
		{matrix.Vec2{220, 80}, matrix.Vec2{90, 26}, matrix.Vec2{151, 80}},
		{matrix.Vec2{220, -1}, matrix.Vec2{270, 26}, matrix.Vec2{100, 17}},
	} {
		if got := canvasLabelCenter(tt.at, tt.size, matrix.Vec2{200, 200}); got != tt.want {
			t.Fatalf("center for %v = %v, want %v", tt.at, got, tt.want)
		}
	}
}

func TestCanvasLabelsStaySeparateAtSplitPaneEdge(t *testing.T) {
	previous := new(canvasPanel)
	c := gizmoCanvas{size: matrix.Vec2{300, 180}, offset: matrix.Vec2{100, -380}, backgrounds: []*canvasPanel{previous}, labels: 1}
	previous.Size2D = matrix.Vec4{180, 26}
	for _, y := range []float32{17, 163} {
		m := matrix.Mat4Identity()
		m.Translate(c.offset.Add(matrix.Vec2{150, matrix.Float(y)}).AsVec3())
		previous.SetModel(m)
		next := c.placeLabel(matrix.Vec2{150, matrix.Float(y)}, matrix.Vec2{100, 26})
		if matrix.Abs(next.Y()-matrix.Float(y)) < 30 || next.Y() < 17 || next.Y() > 163 {
			t.Fatalf("labels at y=%v overlap or leave pane at %v", y, next)
		}
	}
}
