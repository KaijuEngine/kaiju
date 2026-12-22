package motion

import (
	"bytes"
	"image"
	"image/color"
	"kaijuengine.com/matrix"
	"testing"
)

func sample(t *testing.T, c *Canvas, w, h int) *image.RGBA {
	t.Helper()
	img, err := c.Preview(t.Context(), w, h)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestGroupsClipAndResize(t *testing.T) {
	c := New(100, 100)
	c.Save().At(50, 50).Rotate(90).Clip(-10, -10, 20, 20).Opacity(.5)
	c.Group(func() {
		c.Rect(-50, -50, 100, 100).Fill("#F00")
	}).Scale(-1, 1).Clip(0, -30, 30, 60).Opacity(.5)
	c.Restore()
	c.Circle(10, 10, 5).Fill("#0F0")
	for _, size := range [][2]int{{100, 100}, {300, 200}, {100, 300}} {
		w, h := size[0], size[1]
		img := sample(t, c, w, h)
		k := min(w, h) / 100
		at := func(x, y int) color.RGBA { return img.RGBAAt((w-100*k)/2+x*k, (h-100*k)/2+y*k) }
		if g := at(10, 10); g.G != 255 || g.A != 255 {
			t.Fatal("Restore", size, g)
		}
		if g := at(50, 45); g.R != 64 || g.A != 64 {
			t.Fatal("group opacity", size, g)
		}
		for _, xy := range [][2]int{{50, 55}, {61, 45}, {50, 38}, {38, 45}} {
			if at(xy[0], xy[1]).A != 0 {
				t.Fatal("nested clip", size, xy)
			}
		}
	}
}
func TestOrderingPivotAndReset(t *testing.T) {
	c := New(80, 80)
	r := c.Rect(10, 10, 40, 10).Pivot(20, 5).Rotate(90).Fill("#f00").Order(5)
	c.Rect(0, 0, 80, 80).Fill("#00f")
	before := sample(t, c, 80, 80)
	if before.RGBAAt(30, 30).R != 255 || before.RGBAAt(20, 15).B != 255 {
		t.Fatal("pivot or paint order")
	}
	r.Order(0)
	if sample(t, c, 80, 80).RGBAAt(30, 30).B != 255 {
		t.Fatal("lost original insertion order")
	}
	r.Order(5)
	if !bytes.Equal(before.Pix, sample(t, c, 80, 80).Pix) {
		t.Fatal("repeated draw changed output")
	}
	c.Reset()
	if sample(t, c, 80, 80).RGBAAt(30, 30).A != 0 {
		t.Fatal("Reset left stale geometry")
	}
	c.Close()
	c.Close()
}

func TestGradientsAndClipping(t *testing.T) {
	c := New(80, 60)
	c.Rect(0, 0, 80, 60).Clip(20, 0, 40, 60).FillPaint(Linear("#f00", "#00F"))
	c.Circle(40, 30, 10).FillPaint(Radial("#fff", "#000"))
	img := sample(t, c, 80, 60)
	if left, right := img.RGBAAt(20, 15), img.RGBAAt(59, 15); left.R < 180 || left.R > 200 || right.B != left.R || img.RGBAAt(19, 15).A != 0 {
		t.Fatal("clipped gradient changed coordinates", left, right)
	}
	if img.RGBAAt(40, 30).G < 220 || img.RGBAAt(48, 30).G > 50 {
		t.Fatal("radial gradient")
	}
}

func TestDrawRejectsInvalidInput(t *testing.T) {
	cases := []func(c *Canvas){
		func(c *Canvas) { c.Path(nil) },
		func(c *Canvas) { c.Circle(5, 5, 5).Fill("#z00") },
		func(c *Canvas) { c.Rect(0, 0, 10, 10).Blend(90) },
		func(c *Canvas) { c.Save().Scale(matrix.NaN(), 1) },
		func(c *Canvas) { c.Text("text", 10) },
	}
	for i, build := range cases {
		c := New(10, 10)
		build(c)
		if _, err := c.Preview(t.Context(), 10, 10); err == nil {
			t.Fatal("accepted case", i)
		}
	}
}

func TestTightCurveGlow(t *testing.T) {
	c := New(160, 130)
	// A radius smaller than the blur must not leave spokes or a hole.
	c.Arc(50, 60, 12, 0, 360).Stroke("#fff", 3).Glow("#00ff00aa", 16)
	img := sample(t, c, 320, 260)
	for y := 112; y <= 128; y++ {
		for x := 92; x <= 108; x++ {
			if got := img.RGBAAt(x, y); got.G < 100 || got.R != 0 {
				t.Fatalf("pinched glow at %d,%d: %v", x, y, got)
			}
		}
	}
	c.Reset()
	path := new(Path).MoveTo(10, 30).LineTo(30, 30).MoveTo(120, 30).LineTo(150, 30)
	c.Path(path).Stroke("#fff", 3).Glow("#fff", 5)
	if sample(t, c, 160, 130).RGBAAt(70, 30).A != 0 {
		t.Fatal("glow crossed disconnected paths")
	}
	c.Line(0, 0, 1e6, 0).Glow("#fff", 1)
	if err := c.compile(nil, 160, 130); err == nil {
		t.Fatal("unbounded glow")
	}
}

func BenchmarkCanvas4096(b *testing.B) {
	c := New(1280, 720)
	for i := range 4096 {
		c.Circle(matrix.Float(i%64)*20+10, matrix.Float(i/64)*11+6, 5)
	}
	if err := c.compile(nil, 1280, 720); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := c.compile(nil, 1280, 720); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(c.tris)), "triangles/frame")
}
