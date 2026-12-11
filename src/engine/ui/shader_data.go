/******************************************************************************/
/* shader_data.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"unsafe"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type ShaderData struct {
	rendering.ShaderDataBase
	UVs           matrix.Vec4
	FgColor       matrix.Color
	BgColor       matrix.Color
	Scissor       matrix.Vec4
	Size2D        matrix.Vec4
	BorderRadius  matrix.Vec4
	BorderSize    matrix.Vec4
	BorderColor   [4]matrix.Color
	BorderLen     matrix.Vec2
	OutlineColor  matrix.Color
	OutlineSize   matrix.Vec2
	BgAtlas       bool
	BgPos, BgSize [2]BGDim
}

func (ShaderData) Size() int {
	return int(rendering.ShaderBaseDataSize +
		unsafe.Sizeof(ShaderData{}.UVs) +
		unsafe.Sizeof(ShaderData{}.FgColor) +
		unsafe.Sizeof(ShaderData{}.BgColor) +
		unsafe.Sizeof(ShaderData{}.Scissor) +
		unsafe.Sizeof(ShaderData{}.Size2D) +
		unsafe.Sizeof(ShaderData{}.BorderRadius) +
		unsafe.Sizeof(ShaderData{}.BorderSize) +
		unsafe.Sizeof(ShaderData{}.BorderColor) +
		unsafe.Sizeof(ShaderData{}.BorderLen) +
		unsafe.Sizeof(ShaderData{}.OutlineColor) +
		unsafe.Sizeof(ShaderData{}.OutlineSize))
}

func (s *ShaderData) setUVSize(width, height float32) {
	s.UVs.SetZ(width)
	s.UVs.SetW(height)
}

func (s *ShaderData) setUVXY(x, pixelY, texSizeY float32) {
	s.UVs.SetX(x)
	s.UVs.SetY((texSizeY-pixelY)/texSizeY - s.UVs.W())
}

func (s *ShaderData) resetSize2D(ui *UI) {
	ws := ui.Entity().Transform.WorldScale()
	s.Size2D[0] = ws.X()
	s.Size2D[1] = ws.Y()
	s.Size2D[2] = ui.textureSize.X()
	s.Size2D[3] = ui.textureSize.Y()
	if s.BgAtlas {
		s.recomputeBgUVs(ws.X(), ws.Y(), ui.textureSize.X(), ui.textureSize.Y())
	}
}

func (s *ShaderData) setSize2d(ui *UI) {
	ws := ui.Entity().Transform.WorldScale()
	s.Size2D[0] = ws.X()
	s.Size2D[1] = ws.Y()
	if s.BgAtlas {
		s.recomputeBgUVs(ws.X(), ws.Y(), ui.textureSize.X(), ui.textureSize.Y())
	}
}

type BGDimKind = style.BGDimKind
type BGDim = style.BGDim

const (
	BGDimAuto    = style.BGDimAuto
	BGDimLength  = style.BGDimLength
	BGDimPercent = style.BGDimPercent
	BGDimContain = style.BGDimContain
	BGDimCover   = style.BGDimCover
)

// SetCSSBackgroundImage marks this panel's background as CSS-painted with
// standard CSS box semantics. background-size defaults to the natural texture
// size and background-position to 0 0 until the CSS processors refine them.
// While set, the atlas UV rect is recomputed every frame from the panel's
// current pixel size (see recomputeBgUVs), so sprites stay correct through
// layout and window changes.
func (s *ShaderData) SetCSSBackgroundImage() {
	s.BgAtlas = true
}

// SetCSSBackgroundSize sets both background-size components.
func (s *ShaderData) SetCSSBackgroundSize(w, h BGDim) {
	s.BgSize[0] = w
	s.BgSize[1] = h
}

// SetCSSBackgroundPositionX sets the horizontal background-position component.
func (s *ShaderData) SetCSSBackgroundPositionX(x BGDim) {
	s.BgPos[0] = x
}

// SetCSSBackgroundPositionY sets the vertical background-position component.
func (s *ShaderData) SetCSSBackgroundPositionY(y BGDim) {
	s.BgPos[1] = y
}

// recomputeBgUVs maps standard CSS background-image semantics onto the
// shader's atlas UV rect (xy = normalized offset, zw = normalized scale):
//
//   - background-size is the size the full image is scaled to (auto = natural
//     texture size, percentages are relative to the element, contain/cover
//     preserve aspect).
//   - background-position offsets the scaled image relative to the element's
//     top-left; NEGATIVE offsets slide the element's window into the image
//     (the canonical sprite-atlas idiom).
//
// The texture rows are stored top-first (v=0 samples the image's top row) and
// the shared UI quad maps quadUV.y=0 to the element's screen-top edge, so the
// element's top edge samples image row oy directly (no v flip).
func (s *ShaderData) recomputeBgUVs(w, h, texW, texH float32) {
	if w <= 0 || h <= 0 || texW <= 0 || texH <= 0 {
		return
	}
	bw, bh := resolveBGSize(s.BgSize[0], s.BgSize[1], w, h, texW, texH)
	if bw <= 0 || bh <= 0 {
		return
	}
	ox := resolveBGOffset(s.BgPos[0], w, bw)
	oy := resolveBGOffset(s.BgPos[1], h, bh)
	s.UVs.SetX(-ox / bw)
	s.UVs.SetZ(w / bw)
	s.UVs.SetY(1 - (h-oy)/bh)
	s.UVs.SetW(h / bh)
}

// resolveBGSize computes the scaled background image size (bw, bh) in pixels.
func resolveBGSize(x, y BGDim, w, h, texW, texH float32) (bw, bh float32) {
	switch x.Kind {
	case BGDimContain:
		scale := min(w/texW, h/texH)
		return texW * scale, texH * scale
	case BGDimCover:
		scale := max(w/texW, h/texH)
		return texW * scale, texH * scale
	}
	switch x.Kind {
	case BGDimPercent:
		bw = w * x.Value
	case BGDimLength:
		bw = x.Value
	default: // auto
		bw = texW
	}
	switch y.Kind {
	case BGDimPercent:
		bh = h * y.Value
	case BGDimLength:
		bh = y.Value
	default: // auto
		if x.Kind == BGDimAuto {
			bh = texH
		} else {
			// One auto dimension preserves the image's aspect ratio.
			bh = bw * texH / texW
		}
	}
	return bw, bh
}

// resolveBGOffset computes the background-position offset in pixels for one
// axis: elem is the element size, img the scaled image size.
func resolveBGOffset(d BGDim, elem, img float32) float32 {
	if d.Kind == BGDimPercent {
		// CSS: a percentage p aligns the image's p% point with the area's
		// p% point (0% = left/top, 50% = center, 100% = right/bottom).
		return (elem - img) * d.Value
	}
	// Lengths offset the image directly (auto resolves to 0).
	return d.Value
}
