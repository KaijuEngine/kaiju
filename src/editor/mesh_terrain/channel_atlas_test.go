package mesh_terrain

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestChannelAtlasLinearWeights(t *testing.T) {
	m, err := Grid(8, 8, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"Wet": {0, 1, 0, 1}, "Rock": {.5, .5, .5, .5}, "Ash": {-.1, -.1, -.1, -.1}, "Dirt": {2, 2, 2, 2}}
	m.Colors = []matrix.Color{matrix.ColorRed(), matrix.ColorBlue(), matrix.ColorWhite(), matrix.ColorGreen()}
	before := m.Clone()
	names := []string{"Rock", "Wet", "Dirt", "Missing", "Ash", "Dirt2", "Wet2", "Rock2", "Foo", "Bar"}
	for len(names) < 24 {
		names = append(names, fmt.Sprint(len(names)))
	}
	names[23] = "Deep"
	m.Weights["Deep"] = []matrix.Float{.75, .75, .75, .75}
	before.Weights["Deep"] = slices.Clone(m.Weights["Deep"])
	a, err := BakeChannels(&m, names, .25)
	if err != nil {
		t.Fatal(err)
	}
	if a.PreservedUVs || !reflect.DeepEqual(m, before) || !slices.Equal(a.Mesh.Colors, before.Colors) || len(a.Pages) != 6 || !slices.Equal(names, a.Names) {
		t.Fatal("changed source, tint, UVs or slot order")
	}
	if len(a.Pages[0]) != 6 {
		t.Fatalf("32x32 through 1x1 expected, got %d levels", len(a.Pages[0]))
	}
	for page, levels := range a.Pages {
		for level, img := range levels {
			n := 32 >> level
			if img.Rect != image.Rect(0, 0, n, n) {
				t.Fatal(img.Rect)
			}
			for y := 0; y < n; y++ {
				for x := 0; x < n; x++ {
					c := img.NRGBAAt(x, y)
					switch page {
					case 0:
						want := (32*(matrix.Float(x)+.5)/matrix.Float(n) - .5) * 255 / 31
						if c.R != 128 || c.B != 255 || c.A != 0 || matrix.Abs(matrix.Float(c.G)-want) > 1.5 {
							t.Fatalf("level %d pixel %d,%d got %v", level, x, y, c)
						}
					case 5:
						if c != (color.NRGBA{A: 191}) {
							t.Fatal(c)
						}
					default:
						if c != (color.NRGBA{}) {
							t.Fatal(c)
						}
					}
				}
			}
		}
	}
	if a.Mesh.UVs[0] != (matrix.Vec2{.5 / 32, .5 / 32}) || a.Mesh.UVs[3] != (matrix.Vec2{31.5 / 32, 31.5 / 32}) {
		t.Fatal("outer UVs would blend opposite terrain edges")
	}
	for i, uv := range m.UVs {
		m.UVs[i] = uv.Scale(.75).Add(matrix.Vec2{.125, .125})
	}
	untouched, err := BakeChannels(&m, names, .25)
	if err != nil || !untouched.PreservedUVs || !reflect.DeepEqual(untouched.Mesh, m) {
		t.Fatal("safe UVs changed", err)
	}
	// A zero alpha weight cannot suppress other independent channels.
	var buf bytes.Buffer
	img := a.Pages[0][0]
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := decoded.(*image.NRGBA); !ok || !bytes.Equal(img.Pix, got.Pix) {
		t.Fatal("PNG lost linear RGBA8 values with zero alpha")
	}
}

func TestChannelAtlasStackedSurfaces(t *testing.T) {
	m := Mesh{
		Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 2}, {2, 0, 0}, {0, 4, 0}, {0, 4, 2}, {2, 4, 0}},
		UVs:       []matrix.Vec2{{0, 0}, {0, 1}, {1, 0}, {0, 0}, {0, 1}, {1, 0}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
		Sections:  []int{23, 23},
		Weights:   map[string][]matrix.Float{"Rock": {0, 0, 0, 1, 1, 1}, "Mud": {1, 1, 1, 0, 0, 0}},
	}
	before := m.Clone()
	a, err := BakeChannels(&m, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if a.PreservedUVs || !reflect.DeepEqual(before, m) || !slices.Equal(a.Names, []string{"Mud", "Rock"}) || len(a.Pages[0]) < 2 || len(a.Mesh.Normals) != 6 {
		t.Fatal("failed to isolate stacked surfaces")
	}
	if err := ValidateMesh(&a.Mesh); err != nil {
		t.Fatal(err)
	}
	for i, uv := range a.Mesh.UVs {
		expected := color.NRGBA{R: 255}
		if i >= 3 {
			expected = color.NRGBA{G: 255}
		}
		for level, img := range a.Pages[0] {
			n := matrix.Float(img.Rect.Dx())
			x, y := uv[0]*n-.5, uv[1]*n-.5
			if level == 0 && (matrix.Floor(x) != x || matrix.Floor(y) != y) {
				t.Fatal("corner between texels")
			}
			for _, px := range []int{int(matrix.Floor(x)), int(matrix.Ceil(x))} {
				for _, py := range []int{int(matrix.Floor(y)), int(matrix.Ceil(y))} {
					if got := img.NRGBAAt(px, py); got != expected {
						t.Fatalf("sheet leak at vertex %d mip %d: %v", i, level, got)
					}
				}
			}
		}
	}
}

func TestChannelAtlasMixedChartSizes(t *testing.T) {
	m, err := Grid(16, 16, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	m.Positions[0][1] = 18
	m.UVs = nil
	m.Weights = map[string][]matrix.Float{"Wet": make([]matrix.Float, len(m.Positions))}
	for i := range m.Positions {
		m.Weights["Wet"][i] = matrix.Float(i) / matrix.Float(len(m.Positions))
	}
	before := m.Clone()
	a, err := BakeChannels(&m, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if a.PreservedUVs || !reflect.DeepEqual(before, m) {
		t.Fatal("source mutated")
	}
	img := a.Pages[0][0]
	for i, id := range m.Indices {
		idx := a.Mesh.Indices[i]
		if a.Mesh.Positions[idx] != m.Positions[id] || a.Mesh.Normals[idx] != m.Normals[id] {
			t.Fatal("split changed geometry")
		}
		uv := a.Mesh.UVs[idx].Scale(matrix.Float(img.Rect.Dx()))
		c := img.NRGBAAt(int(uv[0]), int(uv[1]))
		if c.R != byte(m.Weights["Wet"][id]*255+.5) {
			t.Fatalf("corner %d points into another chart", i)
		}
	}
}

func TestChannelAtlasValidation(t *testing.T) {
	m, err := Grid(2, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{{" "}, {"a", "a"}, make([]string, 25)} {
		if _, err := BakeChannels(&m, names, 0); err == nil {
			t.Fatalf("bad slots accepted: %v", names)
		}
	}
	for _, width := range []matrix.Float{-1, matrix.Inf(1), 1e-9} {
		if _, err := BakeChannels(&m, []string{"x"}, width); err == nil {
			t.Fatalf("bad width %v accepted", width)
		}
	}
}
