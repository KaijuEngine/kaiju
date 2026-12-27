package terrainvt

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func rasterPlane(y matrix.Float, rgb matrix.Color) Triangle {
	return Triangle{
		P:     [3]matrix.Vec3{{-1, y, -1}, {-1, y, 4}, {4, y, -1}},
		Color: [3]matrix.Color{rgb, rgb, rgb},
	}
}

func TestRasterizeTopSurface(t *testing.T) {
	// Heights differ by less than one output step. Both orders must keep
	// the higher surface. A downward-facing shelf must never occlude it.
	floor := rasterPlane(-2, matrix.ColorRed())
	ledge := rasterPlane(-1.999, matrix.Color{-.1, 1.1, .5, 0})
	underside := rasterPlane(1, matrix.ColorBlue())
	underside.P[0], underside.P[1] = underside.P[1], underside.P[0]
	outside := rasterPlane(3, matrix.ColorBlue())
	dst := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	lo, hi := matrix.Vec3{0, -2, 0}, matrix.Vec3{1, 2, 1}
	for _, tris := range [][]Triangle{{floor, ledge, underside, outside}, {outside, underside, ledge, floor}} {
		Rasterize(tris, lo, hi, dst)
		if got := dst.NRGBAAt(0, 0); got != (color.NRGBA{0, 255, 128, 1}) {
			t.Fatalf("wrong depth order, winding or RGB packing %v", got)
		}
	}
	Rasterize([]Triangle{underside}, lo, hi, dst)
	if dst.NRGBAAt(0, 0) != (color.NRGBA{}) {
		t.Fatal("underside or stale data visible on reused page")
	}
	depth := []float64{10}
	rasterize([]Triangle{floor}, lo, hi, dst, depth)
	if depth[0] != -2 || dst.NRGBAAt(0, 0).A != 1 {
		t.Fatal("reused depth rejected a hit on an empty page")
	}
}

func TestRasterizeInterpolationAndClipping(t *testing.T) {
	tri := Triangle{
		P:     [3]matrix.Vec3{{0, 0, 0}, {0, 4, 4}, {4, 0, 0}},
		Color: [3]matrix.Color{matrix.ColorRed(), {0, 1, 0, 1}, matrix.ColorBlue()},
	}
	dst := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	Rasterize([]Triangle{tri}, matrix.Vec3{}, matrix.Vec3{4, 4, 4}, dst)
	if got := dst.NRGBAAt(0, 0); got != (color.NRGBA{191, 32, 32, 33}) {
		t.Fatalf("interpolated texel %v", got)
	}
	if got := dst.NRGBAAt(2, 1); got != (color.NRGBA{0, 96, 159, 96}) {
		t.Fatalf("sample on shared diagonal %v", got)
	}
	if dst.NRGBAAt(3, 3) != (color.NRGBA{}) {
		t.Fatal("triangle wrote outside coverage")
	}
	Rasterize([]Triangle{tri}, matrix.Vec3{0, .5, 0}, matrix.Vec3{4, 1.5, 4}, dst)
	for z, want := range []byte{1, 255, 0, 0} {
		if got := dst.NRGBAAt(0, z).A; got != want {
			t.Fatalf("row %d expected alpha %d, got %d", z, want, got)
		}
	}
}

func TestRasterizeWriterColor(t *testing.T) {
	// Vertex colors and tint use float32 even with F64 writer registers.
	program := &m.RVTProgram{Module: m.Module{
		Stage: m.Fragment, Outputs: map[string]int{"rvt_color": 3},
		Instructions: []m.Instruction{
			{Op: "vertex_color", Type: m.Vec4},
			{Op: "rgb", Type: m.Color, Args: []int{0}},
			{Op: "param", Type: m.Color, Name: "tint"},
			{Op: "mul", Type: m.Color, Args: []int{1, 2}},
		},
	}}
	writer, err := CompileWriter(program, func(string) (any, bool) {
		return matrix.Color{.5, .25, 1, 1}, true
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tri := Triangle{
		P:      [3]matrix.Vec3{{0, 0, 0}, {0, 0, 2}, {2, 0, 0}},
		Color:  [3]matrix.Color{matrix.ColorRed(), {0, 1, 0, 1}, matrix.ColorBlue()},
		Writer: writer,
	}
	dst := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	Rasterize([]Triangle{tri}, matrix.Vec3{}, matrix.Vec3One(), dst)
	if got := dst.NRGBAAt(0, 0); got != (color.NRGBA{64, 16, 64, 1}) {
		t.Fatalf("tinted vertex color %v", got)
	}
}

func TestRasterizeCliff(t *testing.T) {
	cliff := Triangle{
		P:     [3]matrix.Vec3{{.49, 0, 0}, {.49, 0, 2}, {.51, 10, 0}},
		Color: [3]matrix.Color{matrix.ColorRed(), matrix.ColorRed(), matrix.ColorRed()},
	}
	wall := cliff
	wall.P[0][0], wall.P[1][0], wall.P[2][0] = .5, .5, .5
	dst := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	hi := matrix.Vec3{2, 10, 2}
	Rasterize([]Triangle{wall}, matrix.Vec3{}, hi, dst)
	if !bytes.Equal(dst.Pix, make([]byte, len(dst.Pix))) {
		t.Fatal("exactly vertical wall covered a texel")
	}
	Rasterize([]Triangle{cliff}, matrix.Vec3{}, hi, dst)
	if dst.NRGBAAt(0, 0) != (color.NRGBA{255, 0, 0, 128}) || dst.NRGBAAt(1, 0).A != 0 || dst.NRGBAAt(0, 1).A != 0 {
		t.Fatal("incorrect steep cliff coverage", dst.Pix)
	}
}

func TestRasterizePageEdges(t *testing.T) {
	// Split the same sloped surface into rectangular pages and compare
	// every byte to the single-page result. The diagonal passes directly
	// through texel centers and neither triangle has a vertex in the atlas.
	a, b := matrix.Vec3{-8, -2, -8}, matrix.Vec3{-8, 2, 8}
	c, d := matrix.Vec3{8, 2, 8}, matrix.Vec3{8, -2, -8}
	red, blue := matrix.ColorRed(), matrix.ColorBlue()
	tris := []Triangle{
		{P: [3]matrix.Vec3{a, b, c}, Color: [3]matrix.Color{red, blue, blue}},
		{P: [3]matrix.Vec3{a, c, d}, Color: [3]matrix.Color{red, blue, red}},
	}
	want := image.NewNRGBA(image.Rect(-6, -4, 6, 4))
	Rasterize(tris, matrix.Vec3{-6, -2, -4}, matrix.Vec3{6, 2, 4}, want)
	atlas := image.NewNRGBA(image.Rect(-7, -5, 7, 5))
	for i := range atlas.Pix {
		atlas.Pix[i] = 73
	}
	for z := -4; z < 4; z += 4 {
		for x := -6; x < 6; x += 6 {
			page := atlas.SubImage(image.Rect(x, z, x+6, z+4)).(*image.NRGBA)
			Rasterize(tris, matrix.NewVec3(x, -2, z), matrix.NewVec3(x+6, 2, z+4), page)
		}
	}
	for p := atlas.Rect.Min; p.Y < atlas.Rect.Max.Y; p.Y++ {
		for p.X = atlas.Rect.Min.X; p.X < atlas.Rect.Max.X; p.X++ {
			expected := color.NRGBA{73, 73, 73, 73}
			if p.In(want.Rect) {
				expected = want.NRGBAAt(p.X, p.Y)
				if expected.A == 0 {
					t.Fatal("hole at shared edge", p)
				}
			}
			if got := atlas.NRGBAAt(p.X, p.Y); got != expected {
				t.Fatalf("page mismatch at %v, got %v want %v", p, got, expected)
			}
		}
	}
}

func TestRasterizeInvalidPage(t *testing.T) {
	tri := rasterPlane(.5, matrix.ColorRed())
	out := image.NewNRGBA(image.Rect(5, 3, 6, 4))
	for _, end := range []matrix.Vec3{{1, 0, 1}, {-1, 1, 1}, {1, 1, matrix.NaN()}, {1, matrix.Inf(1), 1}} {
		out.Pix[3] = 255
		Rasterize([]Triangle{tri}, matrix.Vec3{}, end, out)
		if out.Pix[3] != 0 {
			t.Fatal("stale data after invalid page bounds", end)
		}
	}
	tri.P[0][2] = matrix.NaN()
	Rasterize([]Triangle{tri}, matrix.Vec3{}, matrix.Vec3One(), out)
	if out.Pix[3] != 0 {
		t.Fatal("invalid triangle produced coverage")
	}
}
