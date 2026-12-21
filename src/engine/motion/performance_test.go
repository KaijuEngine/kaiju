package motion

import (
	"bytes"
	"image"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func motionChart() *Canvas {
	c := New(1280, 720)
	c.Rect(0, 0, 1280, 720).FillPaint(Linear("#121930", "#202640"))
	c.Rect(100, 80, 1080, 560).Radius(28).Fill("#000B1BCC")
	for i := range 32 {
		h := matrix.Float(100 + (i*53)%360)
		c.Rect(156+matrix.Float(i)*30, 600-h, 20, h).Radius(8).
			FillPaint(Linear("#78CCED", "#3891C6")).Pivot(0, h).
			Animate(Track{Property: "scaleY", From: 0, To: 1, Start: float64(i) / 60, Duration: 1, Ease: OutExpo})
	}
	c.Path(new(Path).MoveTo(146, 500).CubicTo(550, 0, 650, 700, 1134, 130)).Stroke("#F0AE44", 4).RoundCaps().Reveal(0, 1.5, InOutCubic)
	c.Circle(800, 345, 25).Fill("#F0AE44").Glow("#F0AE44CC", 24)
	return c
}

func BenchmarkPreviewAt720p(b *testing.B) {
	c := motionChart()
	if _, err := c.PreviewAt(b.Context(), 1280, 720, 1); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	frame := 0
	for b.Loop() {
		if _, err := c.PreviewAt(b.Context(), 1280, 720, float64(frame%90)/60); err != nil {
			b.Fatal(err)
		}
		frame++
	}
}

func BenchmarkPreviewInto720p(b *testing.B) {
	c := motionChart()
	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	if err := c.PreviewInto(b.Context(), dst, 1); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	frame := 0
	for b.Loop() {
		if err := c.PreviewInto(b.Context(), dst, float64(frame%90)/60); err != nil {
			b.Fatal(err)
		}
		frame++
	}
}

func TestPreviewInto(t *testing.T) {
	c := New(120, 120)
	c.Circle(65, 70, 40).Fill("#FF0066AA").FadeIn(0, 1)
	parent := image.NewRGBA(image.Rect(0, 0, 401, 361))
	for i := range parent.Pix {
		parent.Pix[i] = 255
	}
	dst := parent.SubImage(image.Rect(3, 5, 358, 360)).(*image.RGBA)
	for _, sec := range []float64{1, .5, 0} {
		want, err := c.PreviewAt(t.Context(), 355, 355, sec)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.PreviewInto(t.Context(), dst, sec); err != nil {
			t.Fatal(err)
		}
		for y := range parent.Rect.Dy() {
			for x := range parent.Rect.Dx() {
				got := parent.RGBAAt(x, y)
				if image.Pt(x, y).In(dst.Rect) {
					if got != want.RGBAAt(x-3, y-5) {
						t.Fatalf("frame %.2f changed at %d,%d", sec, x, y)
					}
				} else if got.A != 255 {
					t.Fatalf("modified outside destination at %d,%d", x, y)
				}
			}
		}
	}
	for _, bad := range []*image.RGBA{nil, {}, {Rect: image.Rect(0, 0, 16, 16), Stride: 64, Pix: make([]byte, 1023)}} {
		if err := c.PreviewInto(t.Context(), bad, .5); err == nil {
			t.Fatal("invalid buffer accepted")
		}
	}
}

// Compare against materializing the entire pose first and then rendering
// serially. Odd dimensions put stripe boundaries inside AA derivative pairs.
func TestSampledRasterMatchesSerial(t *testing.T) {
	c := motionChart()
	c.SetAssets(testTextAssets(t))
	c.Group(func() {
		c.Text("A A", 140).At(640, 350).Letters(.12).MoveFrom(0, 200, 0, 1, OutExpo)
		c.Ellipse(625, 357, 110, 195).Fill("#5FAED380").Blend(Additive)
		c.Rect(341, 196, 361, 305).Fill("#B7824387").Rotate(26).Blend(Multiply)
	}).Clip(290, 170, 580, 410).FadeIn(0, .6)
	const w, h = 397, 221
	for _, sec := range []float64{1.25, .32, 0, .32} {
		pose, err := c.AtTime(sec)
		if err != nil {
			t.Fatal(err)
		}
		if err := pose.compile(nil, w, h); err != nil {
			t.Fatal(err)
		}
		want := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := rasterRows(t.Context(), want, pose.tris, 1); err != nil {
			t.Fatal(err)
		}
		if err := c.compileAt(t.Context(), nil, w, h, sec); err != nil {
			t.Fatal(err)
		}
		for _, workers := range []int{2, 7, 16} {
			got := image.NewRGBA(want.Rect)
			if err := rasterRows(t.Context(), got, c.tris, workers); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want.Pix, got.Pix) {
				t.Fatalf("raster changed at %.2fs with %d workers", sec, workers)
			}
		}
	}
}

func animatedGrid() *Canvas {
	c := New(1024, 1024)
	for i := range 4096 {
		c.Circle(matrix.Float((i%64)*16)+8, matrix.Float((i/64)*16)+8, 5).ScaleFrom(.2, float64(i%64)*.01, .5, OutExpo)
	}
	return c
}

func TestAnimatedBatchStress(t *testing.T) {
	c := animatedGrid()
	var batches [4]gpuBatch
	for i := range batches {
		batches[i].vertices = make([]rendering.Vertex, 3*batchTriangles)
	}
	for frame := range 24 {
		// Replaying each seek must leave all four batches clean.
		if err := c.compileAt(t.Context(), nil, 1024, 1024, float64(frame/2)/12); err != nil {
			t.Fatal(err)
		}
		tris := c.tris
		for j := range batches {
			if len(tris) < batchTriangles || batchLength(tris) != batchTriangles {
				t.Fatalf("frame %d: unexpected split at batch %d", frame, j)
			}
			dirty := batches[j].write(tris[:batchTriangles])
			if dirty != (frame%2 == 0) {
				t.Fatalf("frame %d batch %d: dirty = %t", frame, j, dirty)
			}
			tris = tris[batchTriangles:]
		}
		if len(tris) != 0 {
			t.Fatalf("frame %d has %d excess triangles", frame, len(tris))
		}
	}
	c.Close()
	if c.tris != nil || len(c.root.children) != 0 {
		t.Fatal("close retained frame data")
	}
}

func BenchmarkAnimatedGrid4096(b *testing.B) {
	c := animatedGrid()
	if err := c.compile(nil, 1024, 1024); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	frame := 0
	for b.Loop() {
		if err := c.compileAt(b.Context(), nil, 1024, 1024, float64(frame%60)/60); err != nil {
			b.Fatal(err)
		}
		frame++
	}
}

// Match the long gradient polylines of a procedural canvas without including
// the scripting VM or rasterization. Moving paths invalidate the packed batches.
func BenchmarkDenseStrokes(b *testing.B) {
	c := New(1280, 720)
	for j := range 26 {
		p := new(Path)
		for i := range 241 {
			a := matrix.Deg2Rad(matrix.Float(i) * 1.5)
			r := matrix.Float(175+j*2) + 60*matrix.Cos(a*3)
			p.LineTo(620+r*matrix.Cos(2*a), 350+r*matrix.Sin(2*a))
		}
		c.Path(p).StrokePaint(Linear("#FB6623", "#ABCDEF"), 1.5).RoundCaps()
	}
	if err := c.compile(nil, 1280, 720); err != nil {
		b.Fatal(err)
	}
	batches := make([]gpuBatch, (len(c.tris)+batchTriangles-1)/batchTriangles)
	for i := range batches {
		batches[i].vertices = make([]rendering.Vertex, 3*batchTriangles)
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, s := range c.root.children {
			s.x = 1 - s.x
		}
		if err := c.compile(nil, 1280, 720); err != nil {
			b.Fatal(err)
		}
		for i := range batches {
			batches[i].write(c.tris[i*batchTriangles : min(len(c.tris), (i+1)*batchTriangles)])
		}
	}
	b.ReportMetric(float64(len(c.tris)), "triangles/frame")
}

// A snug clip forces per-triangle clipping for the same fully visible path.
// Compare the complete triangle stream so gradients, coverage, winding and
// translucent painter order remain identical for the two submission paths.
func TestStrokeSpanMatchesClipped(t *testing.T) {
	p := new(Path).MoveTo(0, 10).LineTo(10, 10).LineTo(20, 11).LineTo(22, 19).LineTo(15, 30).LineTo(0, 10).Close()
	p.MoveTo(0, 13).LineTo(5, 8).LineTo(13, 8).LineTo(30, 10)
	for _, width := range []matrix.Float{.5, 1, 1.6, 3} {
		c := New(160, 160)
		s := c.Path(p).StrokePaint(Radial("#99663388", "#3344BB55"), width).RoundCaps().RoundJoins().At(105, 50).Rotate(21).Scale(-1, 1)
		if err := c.compile(nil, 160, 160); err != nil {
			t.Fatal(err)
		}
		before := append([]triangle(nil), c.tris...)
		s.Clip(-4, 4, 38, 30)
		if err := c.compile(nil, 160, 160); err != nil {
			t.Fatal(err)
		}
		if len(c.tris) != len(before) || len(c.tris) == 0 {
			t.Fatalf("width %v emitted %d triangles before and %d after", width, len(before), len(c.tris))
		}
		for i := range before {
			if before[i] != c.tris[i] {
				t.Fatalf("width %v triangle %d changed", width, i)
			}
		}
	}
}

func TestStrokeJoinTolerance(t *testing.T) {
	triangles := func(step, width matrix.Float) int {
		p := new(Path).MoveTo(0, 0).LineTo(step, 0).LineTo(2*step, step*.1)
		n := 0
		p.StrokeMesh(width, 1, false, false, func(_, _, _ PathVertex) { n++ })
		return n
	}
	// Two spans of six triangles and two caps of two triangles. The
	// bevel adds three triangles when the corner cannot be shared.
	if triangles(10, 2) != 16 || triangles(.01, 2) != 19 || triangles(100, 32) != 19 {
		t.Fatal("unexpected smooth, short, or thick segment join")
	}
}
