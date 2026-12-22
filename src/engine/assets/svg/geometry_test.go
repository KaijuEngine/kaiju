package svg

import (
	"bytes"
	"errors"
	"image"
	"math"
	"testing"
)

var unitTransform = affine{1, 0, 0, 1, 0, 0}

func testMask(t *testing.T, tag string, a map[string]string, m affine, odd bool, stroke *strokeStyle) *image.Alpha {
	t.Helper()
	b := rasterBudget{}
	g, err := b.shape(tag, a, m, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	result, err := g.mask(image.Rect(0, 0, 64, 64), odd, stroke)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestSVGPathSyntax(t *testing.T) {
	for _, pair := range [][2]string{
		{"m2,2 5-1l20 20h5V40H2z", "M2 2L7 1 27 21 32 21 32 40 2 40Z"},
		{"M2e0 20q10-12 20 0t20 0", "M2 20Q12 8 22 20 Q32 32 42 20Z"},
		{"M2,20c5-12 10-12 20 0s15 12 20 0", "M2,20C7 8 12 8 22 20C32 32 37 32 42 20"},
		{"M5 5a8 6 30 0115 15", "M5 5 A8,6,30,0,1,20,20"},
		{"M1.5.5 20 20 2 30z m10,0l20 0-10 20", "M1.5 0.5 L20 20 2 30z M11.5 0.5 L31.5 0.5 21.5 20.5z"},
		{"M1,1H20V20Z l30,5V40", "M1,1H20V20Z M1,1L31,6V40"},
	} {
		mask := func(data string) *image.Alpha {
			return testMask(t, "path", map[string]string{"d": data}, unitTransform, false, nil)
		}
		a, b := mask(pair[0]), mask(pair[1])
		if a.Rect.Empty() || a.Rect != b.Rect || !bytes.Equal(a.Pix, b.Pix) {
			t.Errorf("expected equivalent paths: %v, %v vs %v", pair, a.Rect, b.Rect)
		}
	}
	for _, invalid := range []string{"L1 1", "M1", "M5,5,", "M0 0 Z 3", "M1 1R20 0", "M5,5Q", "M1,1A2 2 0 2 1 3 4", "M0 0L1e666 20"} {
		if _, err := new(rasterBudget).shape("path", map[string]string{"d": invalid}, unitTransform, 64, 64); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestSVGCoverage(t *testing.T) {
	for _, x := range []struct {
		name, tag string
		a         map[string]string
		odd       bool
		area      float64
	}{
		{"evenodd", "path", map[string]string{"d": "M-4 -4H20V20H-4z M4 4h8v8h-8z"}, true, 336},
		{"nonzero", "path", map[string]string{"d": "M-4 -4H20V20H-4z M4 4h8v8h-8z"}, false, 400},
		{"opposite winding", "path", map[string]string{"d": "M-4 -4H20V20H-4z M4 4v8h8v-8z"}, false, 336},
		{"clipped", "rect", map[string]string{"x": "-10", "width": "200%", "height": "100%"}, false, 4096},
		{"implicit close", "polyline", map[string]string{"points": "5,5 25,5 5,25"}, false, 200},
		{"concave", "polygon", map[string]string{"points": "0,0 10,0 10,10 5,5 0,10"}, false, 75},
		{"rounded", "rect", map[string]string{"x": "1", "width": "40", "height": "30", "rx": "8"}, false, 1200 - 64*(4-math.Pi)},
		{"ellipse", "ellipse", map[string]string{"cx": "30", "cy": "30", "rx": "25", "ry": "11"}, false, math.Pi * 25 * 11},
		{"circle", "circle", map[string]string{"cx": "20", "cy": "20", "r": "10"}, false, math.Pi * 100},
		{"arcs", "path", map[string]string{"d": "M10 20A4 4 0 0 1 30 20 A10 10 0 0 1 10 20"}, false, math.Pi * 100},
		{"quadratic", "path", map[string]string{"d": "M5 5Q25 35 45 5"}, false, 400},
	} {
		t.Run(x.name, func(t *testing.T) {
			m := testMask(t, x.tag, x.a, unitTransform, x.odd, nil)
			sum := 0.
			for _, p := range m.Pix {
				sum += float64(p) / 255
			}
			if math.Abs(sum-x.area) > max(.01*x.area, 1.) {
				t.Errorf("area %g, expected %g", sum, x.area)
			}
		})
	}
	m := testMask(t, "rect", map[string]string{"x": "1.25", "y": "2.5", "width": "3", "height": "3"}, unitTransform, false, nil)
	if m.AlphaAt(1, 2).A != 96 || m.AlphaAt(4, 3).A != 64 {
		t.Error("partial pixel coverage")
	}
}

func TestSVGStroke(t *testing.T) {
	for _, tc := range []struct {
		style strokeStyle
		x, y  int
		want  uint8
	}{
		{strokeStyle{width: 10, lineCap: "butt"}, 6, 10, 0},
		{strokeStyle{width: 10, lineCap: "round"}, 6, 10, 255},
		{strokeStyle{width: 10, lineCap: "round"}, 5, 5, 0},
		{strokeStyle{width: 10, lineCap: "square"}, 5, 5, 255},
		{strokeStyle{width: 10, lineJoin: "bevel"}, 34, 5, 0},
		{strokeStyle{width: 10, lineJoin: "miter", miterLimit: 4}, 34, 5, 255},
		{strokeStyle{width: 10, lineJoin: "miter", miterLimit: 1}, 34, 5, 0},
		{strokeStyle{width: 10, lineJoin: "round"}, 33, 7, 255},
		{strokeStyle{width: 4, dash: []float64{5}}, 17, 10, 0},
		{strokeStyle{width: 4, dash: []float64{5}, dashOffset: 3}, 17, 10, 255},
		{strokeStyle{width: 4, dash: []float64{5, 5}, dashOffset: -3}, 10, 10, 0},
		{strokeStyle{width: 4, dash: []float64{5, 5}, dashOffset: -3}, 30, 14, 255},
	} {
		m := testMask(t, "path", map[string]string{"d": "M10 10H30V35"}, unitTransform, true, &tc.style)
		if got := m.AlphaAt(tc.x, tc.y).A; got != tc.want {
			t.Errorf("%+v (%d,%d) = %d, expected %d", tc.style, tc.x, tc.y, got, tc.want)
		}
	}
	m := testMask(t, "line", map[string]string{"x1": "2", "x2": "10", "y1": "2", "y2": "2"}, affine{2, 0, 0, 3, 5, 1}, false, &strokeStyle{width: 2})
	if m.Rect != image.Rect(9, 4, 25, 10) {
		t.Errorf("stretched stroke: %v", m.Rect)
	}
}

func TestSVGRasterBudget(t *testing.T) {
	b := rasterBudget{points: 1<<20 - 1}
	if _, err := b.shape("path", map[string]string{"d": "M1 1L2 2"}, unitTransform, 64, 64); !errors.Is(err, errRasterBudget) {
		t.Fatal(err)
	}
	for _, b := range []rasterBudget{{samples: 24 << 20}, {edges: 2 << 20}, {pixels: 128 << 20}} {
		g, err := b.shape("path", map[string]string{"d": "M0 0H64V64Z"}, unitTransform, 64, 64)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = g.mask(image.Rect(0, 0, 64, 64), false, nil); !errors.Is(err, errRasterBudget) {
			t.Fatal(err)
		}
	}
}

func TestStrokeDashPrecision(t *testing.T) {
	g, err := new(rasterBudget).shape("path", map[string]string{"d": "M10 20H50"}, unitTransform, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	clip := image.Rect(0, 0, 64, 64)
	// Length zero followed by a gap is common dotted-line syntax.
	m, err := g.mask(clip, false, &strokeStyle{width: 6, lineCap: "round", dash: []float64{0, 10}})
	if err != nil || m.AlphaAt(20, 20).A != 255 || m.AlphaAt(25, 20).A != 0 {
		t.Fatal("dotted stroke", err)
	}
	if _, err := g.mask(clip, false, &strokeStyle{width: 6, dash: []float64{1, 1e-30}}); !errors.Is(err, errRasterBudget) {
		t.Fatal("non-progressing dash", err)
	}
}
