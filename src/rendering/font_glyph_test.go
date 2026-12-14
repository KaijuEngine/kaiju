/******************************************************************************/
/* font_glyph_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

// stubRenderCaches lets a font cache lay out glyphs without a GPU, as long
// as every glyph it is asked for already has a mesh.
type stubRenderCaches struct{}

func (stubRenderCaches) ShaderCache() *ShaderCache      { return nil }
func (stubRenderCaches) TextureCache() *TextureCache    { return nil }
func (stubRenderCaches) MeshCache() *MeshCache          { return nil }
func (stubRenderCaches) FontCache() *FontCache          { return nil }
func (stubRenderCaches) MaterialCache() *MaterialCache  { return nil }
func (stubRenderCaches) AssetDatabase() assets.Database { return nil }

const glyphTestFace = FontFace("GlyphTest")

// newGlyphTestCache returns a font cache with stand-in render caches and
// materials, and a face with a glyph and mesh for every printable ASCII rune.
func newGlyphTestCache() *FontCache {
	material := func() *Material { return &Material{Instances: make(map[MaterialInstanceKey]*Material)} }
	cache := &FontCache{renderCaches: stubRenderCaches{}, textMaterial: material(),
		textOrthoMaterial: material(), textMaterialTransparent: material(),
		textOrthoMaterialTransparent: material()}
	font := fontBin{texture: &Texture{Key: "atlas"}, width: 512, height: 512,
		letters:            make(map[rune]fontBinChar),
		cachedLetters:      make(map[rune]*cachedLetterMesh),
		cachedOrthoLetters: make(map[rune]*cachedLetterMesh),
		metrics:            fontBinMetrics{EMSize: 1, LineHeight: 1.36, Ascender: 1.07, Descender: -0.29}}
	quad := &Mesh{}
	for r := rune(' '); r <= '~'; r++ {
		c := fontBinChar{letter: r, advance: 0.55,
			planeBounds: [4]float32{0.05, -0.2, 0.5, 0.75},
			atlasBounds: [4]float32{float32(r-' ') * 5, 10, float32(r-' ')*5 + 4, 0}}
		font.letters[r] = c
		letter := &cachedLetterMesh{mesh: quad, transformation: matrix.Mat4Identity()}
		font.cachedLetters[r], font.cachedOrthoLetters[r] = letter, letter
	}
	cache.fontFaces = map[string]fontBin{glyphTestFace.string(): font}
	return cache
}

// glyphTestText is laid out like a settings label's text.
const glyphTestText = "Setting number 42, with a longer name"

func layoutGlyphTestText(cache *FontCache, glyph func(TextGlyph)) {
	cache.EachWrappedGlyph(stubRenderCaches{}, glyphTestText, 0, 0, 0, 14, 400,
		matrix.ColorWhite(), matrix.ColorBlack(), FontJustifyLeft, FontBaselineTop,
		matrix.Vec3{400, 20, 1}, true, false, glyphTestFace, 0, 0, nil, false, glyph)
}

// TestGlyphShaderDataRewriteAllocationFree guards that laying text out
// again over the shader data of its last layout allocates nothing, which
// labels rely on to rebuild glyphs without allocating.
func TestGlyphShaderDataRewriteAllocationFree(t *testing.T) {
	cache := newGlyphTestCache()
	var kept []*TextShaderData
	layoutGlyphTestText(cache, func(g TextGlyph) { kept = append(kept, g.NewShaderData()) })
	if len(kept) != len(glyphTestText) {
		t.Fatalf("laid out %d glyphs, want %d", len(kept), len(glyphTestText))
	}
	allocs := testing.AllocsPerRun(100, func() {
		i := 0
		layoutGlyphTestText(cache, func(g TextGlyph) {
			g.WriteShaderData(kept[i])
			i++
		})
	})
	if allocs != 0 {
		t.Errorf("%v allocations rewriting glyph shader data, want 0", allocs)
	}
}

// BenchmarkGlyphRebuild measures laying out the glyphs of a label's text
// again. "new_drawings" gives every glyph a new drawing and shader data, as
// labels did before they kept their glyph drawings; "kept_drawings" rewrites
// the shader data of the last layout, as labels do now when their glyph
// count doesn't grow.
func BenchmarkGlyphRebuild(b *testing.B) {
	cache := newGlyphTestCache()
	b.Run("new_drawings", func(b *testing.B) {
		var drawings []Drawing
		b.ReportAllocs()
		for b.Loop() {
			drawings = cache.AppendWrappedMeshesOnPixelGrid(drawings[:0], stubRenderCaches{},
				glyphTestText, 0, 0, 0, 14, 400, matrix.ColorWhite(), matrix.ColorBlack(),
				FontJustifyLeft, FontBaselineTop, matrix.Vec3{400, 20, 1}, true, false,
				glyphTestFace, 0, 0, nil, nil, false)
		}
	})
	b.Run("kept_drawings", func(b *testing.B) {
		var kept []*TextShaderData
		layoutGlyphTestText(cache, func(g TextGlyph) { kept = append(kept, g.NewShaderData()) })
		b.ReportAllocs()
		for b.Loop() {
			i := 0
			layoutGlyphTestText(cache, func(g TextGlyph) {
				g.WriteShaderData(kept[i])
				i++
			})
		}
	})
}
