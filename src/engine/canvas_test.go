package engine

import (
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestCanvasGeometry(t *testing.T) {
	h := new(Host)
	c := h.WorldDraw(.05)
	red, blue := matrix.ColorRed(), matrix.ColorBlue()
	p := matrix.Vec2{}
	perimeter := []matrix.Vec2{{0, 2}, {2, 2}, {2, 0}}
	c.Fan(p, perimeter, red, blue)
	l := c.list()
	if l.used != 2 {
		t.Fatalf("fan size %d", l.used)
	}
	v := l.batches[0].vertices[:]
	if v[0].Position != (matrix.Vec3{0, .05, 0}) || v[0].Color != red || v[1].Color != blue {
		t.Fatal("wrong origin or gradient")
	}
	c.Fan(p, []matrix.Vec2{{2, 0}, {2, 2}}, red, blue)
	c.Triangle(p, perimeter[0], perimeter[1], red, blue, red)
	c.Quad([4]matrix.Vec2{p, perimeter[0], perimeter[1], perimeter[2]}, [4]matrix.Color{red, red, blue, blue})
	if l.used != 5 {
		t.Fatal("triangle and quad")
	}
	for i := 0; i < 4*l.used; i += 4 {
		a, b, d, e := v[i].Position, v[i+1].Position, v[i+2].Position, v[i+3].Position
		n := b.Subtract(a).Cross(d.Subtract(a)).Add(d.Subtract(a).Cross(e.Subtract(a)))
		if n[1] <= 0 {
			t.Fatalf("world quad %d is back-facing: %v", i/4, n)
		}
	}
	c.Clear()
	c.Disc(p, 1, red)
	if l.used != 72 || v[3].Position != v[71*4+2].Position {
		t.Fatal("disc seam")
	}
	c.Clear()
	c.Ring(p, 3, .5, blue)
	if v[0].Position[0] != 2.5 || v[3].Position[0] != 3 {
		t.Fatal("ring width")
	}
	c.Clear()
	c.Sector(p, 3, 0, 90, blue, red)
	c.Arc(p, 3, .5, 90, -90, red)
	if l.used != 36 {
		t.Fatal("sweep angle")
	}
	c.Clear()
	c.Polyline(perimeter, .5, red)
	if l.used != 2 || v[0].Position[2] != 1.75 || v[1].Position[2] != 2.25 {
		t.Fatalf("line width %v %v", v[0], v[1])
	}
	c.Clear()
	c.DashedLine(p, matrix.Vec2{7, 0}, 1, 2, 1, red)
	if l.used != 3 || v[10].Position[0] != 7 {
		t.Fatal("last dash must be clipped")
	}
	c.Clear()
	c.Line(p, p, 1, red)
	c.Ring(p, 1, -1, red)
	c.DashedLine(p, perimeter[0], 1, 0, 0, red)
	c.Arc(p, 1, 1, 0, 0, blue)
	c.Sector(p, -1, 0, 90, red, blue)
	c.Polyline(nil, 1, red)
	if l.used != 0 {
		t.Fatal("empty geometry produced draws")
	}
}

func TestCanvasLifetime(t *testing.T) {
	h := new(Host)
	c := h.ScreenDraw()
	color := matrix.ColorWhite()
	p := matrix.Vec2{4, 6}
	c.Text(p, "test", 24, color)
	c.Billboard(p, matrix.Vec2{2, 4}, color)
	l := c.list()
	l.faceCamera(matrix.Vec3Right(), matrix.Vec3Up())
	if l.used != 1 || l.batches[0].vertices[0].Position != (matrix.Vec3{3, -8, 0}) || l.labels[0].position != (matrix.Vec3{4, -6, 0}) {
		t.Fatal("top-left pixel convention")
	}
	saved := h.WorldDraw(1).Persistent()
	saved.Disc(p, 1, color)
	c.Persistent().Ring(p, 5, 1, color)
	h.primitives.flush(h)
	if len(l.labels) != 0 || len(l.billboards) != 0 || l.used != 0 {
		t.Fatal("single-frame submissions leaked")
	}
	if saved.list().used == 0 || c.Persistent().list().used == 0 {
		t.Fatal("lost retained drawings")
	}
	saved.Clear()
	if saved.list().used != 0 || c.Persistent().list().used == 0 {
		t.Fatal("clear must affect only its own list")
	}
}

func TestCanvasBatches(t *testing.T) {
	h := new(Host)
	c := h.WorldDraw(0)
	var jobs sync.WaitGroup
	for range 4 {
		jobs.Go(func() {
			for range 33 {
				c.Line(matrix.Vec2{}, matrix.Vec2{1, 0}, .1, matrix.ColorWhite())
			}
		})
	}
	jobs.Wait()
	l := c.list()
	if l.used != 132 || len(l.batches) != 2 {
		t.Fatalf("quads=%d, batches=%d", l.used, len(l.batches))
	}
	ids := primitiveIndices()
	if len(ids) != 6*quadsPerBatch || ids[len(ids)-1] != 4*quadsPerBatch-1 {
		t.Fatal("invalid index buffer")
	}
	b := l.batches[0]
	b.shader = &rendering.TextShaderData{}
	c.Clear()
	c.Line(matrix.Vec2{}, matrix.Vec2{1, 0}, .1, matrix.ColorWhite())
	h.meshCache = rendering.NewMeshCache(nil, nil)
	b.update(h, false, 1, 0)
	if b.vertices[4] != (rendering.Vertex{}) || b.used != 1 {
		t.Fatal("stale quad after shrinking")
	}
	b.update(h, false, 0, 0)
	if b.shader.IsInView() {
		t.Fatal("empty batch still visible")
	}
	b.update(h, false, 1, 0)
	if !b.shader.IsInView() {
		t.Fatal("batch not reused")
	}
}

func TestCanvasSteadyState(t *testing.T) {
	h := new(Host)
	c := h.WorldDraw(0)
	step := func() {
		c.Clear()
		c.Ring(matrix.Vec2{}, 1, .1, matrix.ColorWhite())
		c.Sector(matrix.Vec2{}, 1, 45, 90, matrix.ColorWhite(), matrix.ColorTransparent())
		c.Fan(matrix.Vec2{}, []matrix.Vec2{{1, 0}, {0, 1}}, matrix.ColorWhite(), matrix.ColorBlack())
	}
	step()
	b := c.list().batches[0]
	b.dirty = false
	if n := testing.AllocsPerRun(100, step); n != 0 {
		t.Fatalf("%.1f allocations/rebuild", n)
	}
	if b.dirty {
		t.Fatal("idle geometry requested reupload")
	}
}
