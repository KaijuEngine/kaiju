// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"bytes"
	"image"
	"image/png"
	"math/rand/v2"
	"os/exec"
	"slices"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/materialbuild"
)

func decodedPage(t *testing.T, asset string) *image.Gray {
	t.Helper()
	data, err := EmbeddedPNG(asset)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img.(*image.Gray)
}

func TestPaintFullResolutionPages(t *testing.T) {
	state, _ := FromPreset("toon-glass")
	before := Revision(state)
	mask := paintedMask()
	mask.Resolution, mask.Tiles, mask.Origin = 4096, [2]int{2, 1}, [2]int{-1, 0}
	mask.Strokes[0].Points = []matrix.Vec2{{0, .5}}
	mask.Strokes[0].Radius = .002
	ids := mask.TextureIDs()
	if len(ids) != 2 {
		t.Fatalf("expected two pages, got %v", ids)
	}
	var painter MaskPainter
	set := func() {
		t.Helper()
		if err := painter.SetMask(&state, mask); err != nil {
			t.Fatal(err)
		}
		if err := ValidateSource(state); err != nil {
			t.Fatal(err)
		}
	}
	set()
	if len(painter.Updates()) != 2 {
		t.Fatal("both pages should be initialized")
	}
	for i, id := range ids {
		if name, ok := PaintTextureLayer(id); !ok || name != mask.Layer {
			t.Fatal(id)
		}
		update := painter.Updates()[i]
		if update.Previous != "" || update.ID != id || update.Dirty != image.Rect(0, 0, 4096, 4096) {
			t.Fatal("unexpected first update", i)
		}
		img := decodedPage(t, Parameter(&state.Doc, id).Asset)
		if img.Bounds() != update.Dirty || img.GrayAt((1-i)*4095, 2048).Y != 255 || img.GrayAt(i*4095, 2048).Y != 0 {
			t.Fatal("stroke did not cross page boundary cleanly", i)
		}
	}
	program, err := m.Compile(state.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := program.Emit(m.RendererGLSL{PBR: state.PBR, Blend: state.Blend}); err != nil {
		t.Fatal(err)
	}
	if _, err := program.Emit(m.WGSL{}); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("glslc"); err == nil {
		asset, err := materialbuild.Build(t.Context(), state.Doc, materialbuild.Options{
			ID: "paint-pages", IncludeDir: "../../editor_embedded_content/editor_content/renderer/src",
			PBR: state.PBR, Blend: state.Blend, Picking: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := asset.ValidateProgram(); err != nil {
			t.Fatal(err)
		}
	}
	initial := Parameter(&state.Doc, ids[0]).Asset
	right := Parameter(&state.Doc, ids[1]).Asset
	unchanged := &painter.pages[1].strips[0].encoded[0]
	dab := mask.Strokes[0]
	dab.Points = []matrix.Vec2{{.5, .75}}
	mask.Strokes = append(mask.Strokes, dab)
	set()
	if len(painter.Updates()) != 1 || Parameter(&state.Doc, ids[0]).Asset != initial {
		t.Fatal("paint on second page invalidated first page")
	}
	update := painter.Updates()[0]
	if update.ID != ids[1] || update.Previous != right || update.Asset != Parameter(&state.Doc, ids[1]).Asset ||
		update.Dirty != image.Rect(2016, 3040, 2080, 3104) || update.Pixels.GrayAt(2048, 3072).Y != 255 {
		t.Fatal("unexpected page-local update", update.ID, update.Dirty)
	}
	if unchanged != &painter.pages[1].strips[0].encoded[0] {
		t.Fatal("recompressed untouched strip")
	}
	if img := decodedPage(t, update.Asset); img.GrayAt(2048, 3072).Y != 255 || img.GrayAt(0, 2048).Y != 255 {
		t.Fatal("incremental encode dropped changed or unchanged rows")
	}
	set()
	if len(painter.Updates()) != 0 {
		t.Fatal("identical graph emitted updates")
	}
	Parameter(&state.Doc, ids[1]).Asset = initial
	if err := painter.SetMask(&state, mask); err == nil || len(painter.Updates()) != 0 {
		t.Fatal("overwrote artist edit or published failed transaction")
	}
	Parameter(&state.Doc, ids[1]).Asset = update.Asset
	mask.Resolution = 512
	set()
	if Parameter(&state.Doc, ids[1]) != nil || FindNode(&state.Doc, "", ids[1]) != nil {
		t.Fatal("orphaned page after resize")
	}
	mask.Strokes = nil
	set()
	if Revision(state) != before {
		t.Fatal("removal failed to restore original unpainted material")
	}
}

// The compute test runner has one storage binding. Use constant texture
// samples to isolate the generated graph's exact weights at a four-page seam.
func TestPaintVulkanPageCorner(t *testing.T) {
	d := m.New("Mask corner", m.DomainCompute)
	mask := PaintMask{Resolution: 4096, Origin: [2]int{-1, -1}, Tiles: [2]int{2, 2}}
	d.Nodes = []m.Node{
		m.Apply("index", "index"), m.Constant("half", m.Float, .5), m.Constant("quarter", m.Float, .25),
		m.Apply("step", "mul", "index", "quarter"), m.Apply("delta", "sub", "step", "half"),
		m.Constant("pixel", m.Float, 1.0/4096), m.Apply("pos", "mul", "delta", "pixel"),
	}
	for _, n := range mask.brushNodes("paint.") {
		switch n.Op {
		case "param":
			continue
		case "uv":
			n = m.Apply(n.ID, "make_uv", "pos", "pos")
		case "sample":
			var value matrix.Float
			if n.ID == "paint.page3.sample" {
				value = 1
			}
			n = m.Constant(n.ID, m.Vec4, value, 0, 0, 0)
		}
		d.Nodes = append(d.Nodes, n)
	}
	d.Nodes = append(d.Nodes, m.Apply("out", "vec4", "paint.value", "paint.valid", "paint.page1.valid", "paint.page2.valid"))
	d.Outputs["value"] = "out"
	checkStudioSamples(t, d, map[int]matrix.Vec4{
		0: {0, 1, 0, 0},
		1: {.0625, .5625, .1875, .1875},
		2: {.25, .25, .25, .25},
		3: {.5625, .0625, .1875, .1875},
		4: {1, 0, 0, 0},
	})
}

func TestPaintLegacyPNGIsEditable(t *testing.T) {
	state, _ := FromPreset("toon-glass")
	mask := paintedMask()
	if err := SetMask(&state, mask); err != nil {
		t.Fatal(err)
	}
	img, err := mask.Rasterize()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	old := EmbeddedTexture(buf.Bytes())
	id := mask.TextureIDs()[0]
	Parameter(&state.Doc, id).Asset = old
	dab := mask.Strokes[0]
	dab.Points = []matrix.Vec2{{.5, .5}}
	mask.Strokes = append(mask.Strokes, dab)
	var painter MaskPainter
	if err := painter.SetMask(&state, mask); err != nil {
		t.Fatal(err)
	}
	if len(painter.Updates()) != 1 || painter.Updates()[0].Previous != old {
		t.Fatal("failed to retain prior asset identity")
	}
	if got := decodedPage(t, Parameter(&state.Doc, id).Asset); !bytes.Equal(got.Pix, painter.pixels.Pix) {
		t.Fatal("migrated PNG does not match stroke replay")
	}
}

func TestPaintPageBudgetAndPartialPages(t *testing.T) {
	mask := paintedMask()
	mask.Resolution, mask.Tiles = 128, [2]int{33, 33}
	grid, err := mask.grid()
	if err != nil || len(mask.TextureIDs()) != 4 || grid.pageBounds(3) != image.Rect(4096, 4096, 4224, 4224) {
		t.Fatal("incorrect partial page", err)
	}
	mask.Tiles = [2]int{65, 33}
	if _, _, err := mask.Dimensions(); err == nil || mask.TextureIDs() != nil {
		t.Fatal("page budget not enforced")
	}
	mask.Tiles = [2]int{128, 1}
	if w, h, err := mask.Dimensions(); err != nil || w != 16384 || h != 128 {
		t.Fatal("long page grid rejected", err)
	}
	state, _ := FromPreset("toon-glass")
	if err := SetMask(&state, mask); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSource(state); err != nil {
		t.Fatal(err)
	}
	ids := mask.TextureIDs()
	state.Doc.Parameters = slices.DeleteFunc(state.Doc.Parameters, func(p m.Parameter) bool { return p.ID == ids[3] })
	if err := validateExploration(state); err == nil {
		t.Fatal("missing page accepted")
	}
}

func TestPaintStripPNGRoundTrip(t *testing.T) {
	g := maskGrid{size: 128, width: 4224, height: 128}
	img := image.NewGray(image.Rect(0, 0, g.width, g.height))
	rng := rand.New(rand.NewPCG(8, 7))
	for i := range img.Pix {
		img.Pix[i] = byte(rng.Uint32())
	}
	var enc stripEncoder
	for _, page := range g.pages(img) {
		asset, err := page.encode(&enc)
		if err != nil {
			t.Fatal(err)
		}
		got := decodedPage(t, asset)
		for y := range got.Rect.Dy() {
			start := y * page.pixels.Stride
			if !bytes.Equal(got.Pix[y*got.Stride:(y+1)*got.Stride], page.pixels.Pix[start:start+got.Stride]) {
				t.Fatal("lost bytes across strips on strided image", y)
			}
		}
	}
}

// Compare the same one-block edit with the current and cold strip cache.
// Both cases return complete embedded PNG assets for undo and publishing.
func BenchmarkPaintPage4K(b *testing.B) {
	g := maskGrid{size: 4096, width: 4096, height: 4096}
	img := image.NewGray(image.Rect(0, 0, g.width, g.height))
	for y := range g.height {
		for x := 0; x < g.width; x++ {
			img.Pix[y*img.Stride+x] = byte((x + y) >> 4)
		}
	}
	for _, cold := range []bool{false, true} {
		name := "one_strip"
		if cold {
			name = "all_strips"
		}
		b.Run(name, func(b *testing.B) {
			var enc stripEncoder
			page := g.pages(img)[0]
			if _, err := page.encode(&enc); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				img.Pix[0] ^= 1
				page.invalidate(0, 0)
				if cold {
					clear(page.strips)
				}
				if _, err := page.encode(&enc); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
