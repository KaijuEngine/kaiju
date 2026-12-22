package rendering

import "kaijuengine.com/matrix"

// FontAtlas exposes the same MSDF metrics to custom drawing code with or
// without a GPU. Key names the resolved atlas, including any face fallback.
// Texture belongs to the font cache and is nil before renderer initialization.
type FontAtlas struct {
	Key                             string
	Texture                         *Texture
	LineHeight, Ascender, Descender matrix.Float
	PxRange                         matrix.Vec2
	letters                         map[rune]fontBinChar
	inverseSize                     matrix.Vec2
}

// Atlas resolves a face using the same rules as MeasureString.
func (cache *FontCache) Atlas(face FontFace) (FontAtlas, bool) {
	f := cache.requireFace(face)
	if f.width <= 0 || f.height <= 0 || f.letters == nil {
		return FontAtlas{}, false
	}
	return FontAtlas{
		Key: f.atlasKey, Texture: f.texture,
		LineHeight: matrix.Float(f.metrics.LineHeight),
		Ascender:   matrix.Float(f.metrics.Ascender), Descender: matrix.Float(f.metrics.Descender),
		PxRange: msdfAtlasPxRange(), letters: f.letters,
		inverseSize: matrix.Vec2{1 / matrix.Float(f.width), 1 / matrix.Float(f.height)},
	}, true
}

// AtlasGlyph contains the advance and baseline-relative plane bounds in ems,
// and normalized atlas UVs. Both rectangles are (left, top, right, bottom)
// in top-left coordinates with positive Y pointing down.
type AtlasGlyph struct {
	Advance   matrix.Float
	Plane, UV matrix.Vec4
}

// Glyph substitutes the engine's missing glyph proxy for an unknown rune.
func (a *FontAtlas) Glyph(r rune) AtlasGlyph {
	g := lookupGlyph(a.letters, r)
	p, uv := g.planeBounds, g.atlasBounds
	// The bundled atlases store top before bottom. Other exporters use
	// bottom first. Both are in Y-up units measured from the baseline (or
	// the atlas bottom), so normalize each axis before flipping it.
	top, bottom := max(p[1], p[3]), min(p[1], p[3])
	vTop, vBottom := max(uv[1], uv[3]), min(uv[1], uv[3])
	return AtlasGlyph{
		Advance: matrix.Float(g.advance),
		Plane:   matrix.Vec4{matrix.Float(p[0]), -matrix.Float(top), matrix.Float(p[2]), -matrix.Float(bottom)},
		UV: matrix.Vec4{
			matrix.Float(uv[0]) * a.inverseSize[0], 1 - matrix.Float(vTop)*a.inverseSize[1],
			matrix.Float(uv[2]) * a.inverseSize[0], 1 - matrix.Float(vBottom)*a.inverseSize[1],
		},
	}
}
