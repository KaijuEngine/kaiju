// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"math"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func paintedMask() PaintMask {
	return PaintMask{Layer: "layer.highlight", Strokes: []Stroke{{Points: []matrix.Vec2{{.33, .8}}, Radius: .03, Strength: 1, Hardness: 1, Spacing: .3}}}
}

func TestPaintTiledGraphResizeAndRestore(t *testing.T) {
	s, _ := FromPreset("toon-glass")
	original := Revision(s)
	mask := paintedMask()
	set := func() {
		t.Helper()
		if err := SetMask(&s, mask); err != nil {
			t.Fatal(err)
		}
		if err := ValidateSource(s); err != nil {
			t.Fatal(err)
		}
		p, err := m.Compile(s.Doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Emit(m.RendererGLSL{PBR: s.PBR, Blend: s.Blend}); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Emit(m.WGSL{}); err != nil {
			t.Fatal(err)
		}
	}
	set()
	mask.Origin = [2]int{-1, 0}
	mask.Tiles = [2]int{3, 2}
	mask.Resolution = 512
	dab := mask.Strokes[0]
	dab.Points = []matrix.Vec2{{-.1, 1.6}}
	mask.Strokes = append(mask.Strokes, dab)
	set()
	key := mask.Layer + ".paint."
	for _, res := range []int{512, 1024, 128} {
		mask.Resolution = res
		set()
		data, err := EmbeddedPNG(Parameter(&s.Doc, key+"texture").Asset)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 3*res || img.Bounds().Dy() != 2*res {
			t.Fatal(img.Bounds())
		}
		for _, p := range []matrix.Vec2{{-.1, 1.6}, {.33, .8}} {
			x, y := int((p[0]+1)*matrix.Float(res)), int(p[1]*matrix.Float(res))
			if r, _, _, _ := img.At(x, y).RGBA(); r != 65535 {
				t.Fatal("lost dab", p, res, r)
			}
		}
	}
	n := FindNode(&s.Doc, "", key+"xOrigin")
	if n == nil || n.Value[0] != -1 {
		t.Fatal("missing atlas offset")
	}
	n.Value[0] = 99
	before := Revision(s)
	if err := SetMask(&s, mask); err == nil || Revision(s) != before {
		t.Fatal("lost hand edit")
	}
	n.Value[0] = -1
	mask = paintedMask()
	set()
	if FindNode(&s.Doc, "", key+"xOrigin") != nil {
		t.Fatal("stale atlas mapping")
	}
	if err := SetMask(&s, PaintMask{Layer: mask.Layer}); err != nil || Revision(s) != original {
		t.Fatal("did not restore", err)
	}
}

func TestPaintTileChartResolution(t *testing.T) {
	mask := paintedMask()
	mask.Resolution = 512
	mask.Tiles = [2]int{2, 1}
	mask.Origin = [2]int{-1, 0}
	uv := []matrix.Vec2{{-1, 0}, {-1, 1}, {.4, 0}, {.4, 1}, {.4, 0}, {.4, 1}, {1, 0}, {1, 1}}
	a, w := BuildMaskUVAtlas(uv, []uint32{0, 1, 2, 1, 2, 3, 4, 5, 6, 5, 6, 7}, mask)
	if a == nil || len(w) != 0 {
		t.Fatal(w)
	}
	clip, ok := a.ChartAt(mask.Strokes[0].Points[0])
	if !ok || clip == "" {
		t.Fatal("missing clip")
	}
	mask.Strokes[0].Radius = .6
	mask.Strokes[0].Chart = clip
	raw, _ := json.Marshal(mask)
	var reopened PaintMask
	if err := json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	for _, res := range []int{128, 512, 1024} {
		reopened.Resolution = res
		img, err := reopened.Rasterize()
		if err != nil {
			t.Fatal(err)
		}
		if img.GrayAt(res, 3*res/4).Y != 255 || img.GrayAt(res+res/2, 3*res/4).Y != 0 {
			t.Fatal("wrong chart ownership", res)
		}
	}
	// Legacy 16-bit inclusive range covering just one row in the middle.
	legacy := paintedMask()
	legacy.Strokes[0].Chart = base64.StdEncoding.EncodeToString([]byte{0, 0, 204, 255, 204})
	legacy.Resolution = 512
	img, err := legacy.Rasterize()
	if err != nil || img.GrayAt(169, 408).Y != 255 || img.GrayAt(169, 407).Y != 0 {
		t.Fatal("legacy chart migration", err)
	}
}

func TestPaintPressureWrapAndBudgets(t *testing.T) {
	mask := paintedMask()
	s := &mask.Strokes[0]
	s.WrapU = true
	s.Points = []matrix.Vec2{{.95, .5}, {.05, .5}}
	s.Pressure = []matrix.Float{.2, 1}
	img, err := mask.Rasterize()
	if err != nil {
		t.Fatal(err)
	}
	if img.GrayAt(254, 128).Y < 100 || img.GrayAt(2, 128).Y < 100 || img.GrayAt(128, 128).Y != 0 || img.GrayAt(237, 128).Y >= img.GrayAt(12, 128).Y {
		t.Fatal("wrap seam or pressure interpolation")
	}
	v := mask.clone()
	v.Strokes[0].Pressure[0] = 0
	if s.Pressure[0] == 0 {
		t.Fatal("pressure alias")
	}
	for _, bad := range []func(*PaintMask){
		func(m *PaintMask) { m.Resolution = math.MaxInt },
		func(m *PaintMask) { m.Resolution = 129 },
		func(m *PaintMask) { m.Tiles = [2]int{math.MaxInt, 1} },
		func(m *PaintMask) { m.Origin = [2]int{math.MinInt, 0} },
		func(m *PaintMask) { m.Strokes[0].Pressure = []matrix.Float{.5} },
		func(m *PaintMask) { m.Strokes[0].Pressure[0] = matrix.Float(math.NaN()) },
		func(m *PaintMask) {
			m.Strokes[0].Chart = base64.StdEncoding.EncodeToString([]byte{2, 0, 0, 0, 0, 0, 1, 0, 1, 0, 1, 0, 0, 0, 0, 255, 255, 255, 255})
		},
	} {
		v = mask.clone()
		bad(&v)
		if _, err := v.Rasterize(); err == nil {
			t.Fatal("invalid mask accepted")
		}
	}
	mask.Resolution = 4096
	if img, err = mask.Rasterize(); err != nil || img.GrayAt(4095, 2048).Y < 100 {
		t.Fatal("4K mask", err)
	}
}

func TestPaintWrapCornersAndVerticalPressure(t *testing.T) {
	// Asymmetric, offset tiles catch both accidental wrapping per tile and
	// code that uses the U period on the V axis.
	mask := paintedMask()
	mask.Resolution, mask.Origin, mask.Tiles = 128, [2]int{-1, -2}, [2]int{2, 3}
	s := &mask.Strokes[0]
	s.Points = []matrix.Vec2{{-.995, -1.995}}
	s.Strength = .5
	for _, u := range []bool{false, true} {
		for _, v := range []bool{false, true} {
			s.WrapU, s.WrapV = u, v
			img, err := mask.Rasterize()
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range []struct {
				x, y int
				want bool
			}{{0, 0, true}, {255, 0, u}, {0, 383, v}, {255, 383, u && v}, {128, 128, false}} {
				want := byte(0)
				if p.want {
					want = 128
				}
				if got := img.GrayAt(p.x, p.y).Y; got != want {
					t.Fatalf("wrap %v,%v at %d,%d got %d, want %d", u, v, p.x, p.y, got, want)
				}
			}
		}
	}
	s.Points, s.Pressure = []matrix.Vec2{{0, .91}, {0, -1.91}}, []matrix.Float{.1, 1}
	s.Strength = 1
	img, err := mask.Rasterize()
	if err != nil {
		t.Fatal(err)
	}
	if img.GrayAt(128, 0).Y < 120 || img.GrayAt(128, 383).Y < 120 || img.GrayAt(128, 192).Y != 0 || img.GrayAt(128, 372).Y >= img.GrayAt(128, 11).Y {
		t.Fatal("pressure ramp didn't follow vertical seam")
	}
}

func TestPaintBigWrappedBrushReplaysOnce(t *testing.T) {
	mask := paintedMask()
	s := &mask.Strokes[0]
	s.WrapU, s.WrapV, s.Radius, s.Strength = true, true, 1, .5
	s.Points = []matrix.Vec2{{1, 1}}
	var painter MaskPainter
	if _, err := painter.texture(mask); err != nil {
		t.Fatal(err)
	}
	erase := *s
	erase.Erase = true
	mask.Strokes = append(mask.Strokes, erase)
	asset, err := painter.texture(mask)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(mask)
	var reopened PaintMask
	if err := json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	if want, err := new(MaskPainter).texture(reopened); err != nil || want != asset {
		t.Fatal("corner replay differs after save", err)
	}
	for i, value := range painter.pixels.Pix {
		if value != 64 {
			t.Fatalf("overlapping stamps applied strength more than once at %d: %d", i, value)
		}
	}
}

func TestPaintCompactChartPreservesBounds(t *testing.T) {
	mask := paintedMask()
	atlas, warnings := BuildUVAtlas([]matrix.Vec2{{0, 0}, {0, 1}, {1, 0}, {1, 1}}, []uint32{0, 1, 2, 1, 2, 3})
	if atlas == nil {
		t.Fatal(warnings)
	}
	chart, ok := atlas.ChartAt(matrix.Vec2{.5, .5})
	clip, err := decodeChart(chart, true)
	if !ok || err != nil || clip.bits != nil || clip.end != 256*256 {
		t.Fatal("full chart should use a single range", err)
	}
	mask.Strokes[0].Chart = chart
	mask.Strokes[0].Points = []matrix.Vec2{{.995, .5}}
	mask.Resolution = 512
	mask.Tiles = [2]int{2, 1}
	img, err := mask.Rasterize()
	if err != nil || img.GrayAt(511, 256).Y != 255 || img.GrayAt(512, 256).Y != 0 {
		t.Fatal("expanded tile grid lost the original chart bounds", err)
	}
}

func TestMaskPainterIncrementalMatchesReplay(t *testing.T) {
	cache := new(MaskPainter)
	s, _ := FromPreset("toon-glass")
	mask := paintedMask()
	for i := 0; i < 16; i++ {
		if i == 8 {
			mask.Strokes[0].Radius = .12
		}
		if i == 12 {
			mask.Resolution = 512
		}
		if err := cache.SetMask(&s, mask); err != nil {
			t.Fatal(err)
		}
		got := Parameter(&s.Doc, mask.Layer+".paint.texture").Asset
		want, err := new(MaskPainter).texture(mask)
		if err != nil || got != want {
			t.Fatal("stale incremental paint", i, err)
		}
		stroke := mask.Strokes[0]
		stroke.Erase = i%2 == 1
		stroke.Points = []matrix.Vec2{{matrix.Float(i) * .05, .8}}
		mask.Strokes = append(mask.Strokes, stroke)
	}
	Parameter(&s.Doc, mask.Layer+".paint.texture").Asset = "user-texture"
	if err := cache.SetMask(&s, mask); err == nil {
		t.Fatal("replaced hand-edited asset")
	}
}
