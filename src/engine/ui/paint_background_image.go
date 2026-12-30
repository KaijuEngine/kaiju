package ui

import (
	"image"
	"log/slog"

	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type cssBackgroundImage struct {
	texture       *rendering.Texture
	previous      *rendering.Texture
	previousColor matrix.Color
	previousUVs   matrix.Vec4
	previousEdges matrix.Vec2
	slice         textures.NineSlice
	effect        paintEffect
}

func (p *Panel) HasCSSBackgroundImage() bool {
	s := p.paintState(false)
	return s != nil && s.backgroundImage != nil
}

func (p *Panel) SetBackgroundMultiply(multiply bool) {
	if s := p.paintState(multiply); s != nil && s.backgroundMultiply != multiply {
		s.backgroundMultiply = multiply
		p.Base().paintChanged()
	}
}

// SetBackgroundSliceScale overrides the texture's display scale for one
// panel. Pass zero to resume using the texture metadata.
func (p *Panel) SetBackgroundSliceScale(scale float32) {
	if scale < 0 || matrix.IsNaN(scale) || matrix.IsInf(scale, 0) {
		scale = 0
	}
	if s := p.paintState(scale != 0); s != nil && s.backgroundSliceScale != scale {
		s.backgroundSliceScale = scale
		if s.backgroundImage != nil {
			s.backgroundImage.effect = paintEffect{}
		}
		p.Base().paintChanged()
	}
}

func (p *Panel) SetCSSBackgroundImage(tex *rendering.Texture, slice *textures.NineSlice) {
	s := p.paintState(true)
	if s == nil || tex == nil {
		return
	}
	var ns textures.NineSlice
	if slice != nil {
		ns = *slice
	}
	bg := s.backgroundImage
	if bg == nil {
		bg = &cssBackgroundImage{previous: p.Background(), previousColor: p.Color(),
			previousUVs: p.shaderData.UVs, previousEdges: p.shaderData.BorderLen}
		s.backgroundImage = bg
	}
	if bg.texture != tex || bg.slice != ns {
		bg.texture, bg.slice, bg.effect = tex, ns, paintEffect{}
		p.Base().paintChanged()
	}
	if p.Background() != tex {
		p.SetBackground(tex)
	}
	p.SetColor(matrix.ColorWhite())
	// Native panel textures default to 8px corners. Only authored metadata
	// may enable slicing on a CSS URL, never on an ordinary sprite atlas.
	p.shaderData.BorderLen = matrix.Vec2{}
	p.shaderData.SetCSSBackgroundImage()
}

func (p *Panel) ClearCSSBackgroundImage() {
	s := p.paintState(false)
	if s == nil || s.backgroundImage == nil {
		return
	}
	bg := s.backgroundImage
	s.backgroundImage = nil
	white := p.man.Value().whiteTexture()
	if bg.previous != nil {
		p.SetBackground(bg.previous)
	} else if white != nil {
		p.SetBackground(white)
	}
	p.shaderData.BgAtlas = false
	if bg.previous != nil && bg.previous != white {
		// A temporary URL style may have covered a control's native image.
		p.shaderData.UVs, p.shaderData.BorderLen = bg.previousUVs, bg.previousEdges
		p.SetColor(bg.previousColor)
	} else {
		p.shaderData.UVs = matrix.Vec4{0, 0, 1, 1}
		p.shaderData.BorderLen = matrix.Vec2{}
		p.SetColor(s.backgroundColor)
	}
	p.Base().paintChanged()
}

// For multiply against a solid backdrop, the source RGB multiplier is
// (1 - backdropAlpha) + backdropAlpha * backdropRGB. Source alpha stays
// intact whether or not the texture requests a separate fill.
func (s *paintState) backgroundModulation() matrix.Color {
	if !s.backgroundMultiply {
		return matrix.ColorWhite()
	}
	return matrix.ColorOver(s.backgroundColor, matrix.ColorWhite())
}

func (p *Panel) paintBackgroundImage(man *Manager, s *paintState, data *ShaderData, model matrix.Mat4, size matrix.Vec2) *rendering.Texture {
	bg := s.backgroundImage
	// image-rendering can select a different sampler for the same URL.
	tex := p.Background()
	ns := bg.slice
	sliced := ns.HasBorders() && tex.Key == bg.texture.Key
	// A cut-out plate can use the background color solely as its tint.
	tintOnly := sliced && ns.PreserveTransparency && s.backgroundMultiply
	if s.backgroundColor.A() > 0 && !tintOnly {
		fill := *data
		fill.FgColor = s.backgroundColor
		fill.UVs = matrix.Vec4{0, 0, 1, 1}
		fill.BorderLen, fill.BorderSize, fill.OutlineSize = matrix.Vec2{}, matrix.Vec4{}, matrix.Vec2{}
		p.Base().submitPanel(man, man.whiteTexture(), &fill, model, nil)
	}
	data.FgColor.MultiplyAssign(s.backgroundModulation())
	data.Size2D[2], data.Size2D[3] = matrix.Float(tex.Width), matrix.Float(tex.Height)
	if !sliced {
		return tex
	}
	// A whole-texture nine-slice maps to the panel box, not an atlas window.
	data.UVs = matrix.Vec4{0, 0, 1, 1}
	if s.backgroundSliceScale > 0 {
		ns.DisplayScale = s.backgroundSliceScale
	}
	scale := matrix.Float(ns.EffectiveDisplayScale())
	destLeft, destTop := matrix.Float(ns.Left)*scale, matrix.Float(ns.Top)*scale
	if ns.Left == ns.Right && ns.Top == ns.Bottom && !ns.OmitCenter &&
		(ns.Repeat == "" || ns.Repeat == "stretch") &&
		matrix.Float(ns.Left)*2 < matrix.Float(tex.Width) &&
		matrix.Float(ns.Top)*2 < matrix.Float(tex.Height) &&
		destLeft*2 < size.X() && destTop*2 < size.Y() {
		// ui_nine.frag derives the source cut from BorderLen / Size2D.zw.
		// Scale both so the UV cut stays fixed as the displayed edge changes.
		data.BorderLen = matrix.Vec2{destLeft, destTop}
		data.Size2D[2] *= scale
		data.Size2D[3] *= scale
		return tex
	}
	// The panel shader only supports symmetric stretch. Reuse the CSS
	// rasterizer for other modes and for boxes smaller than their corners.
	// Width scales the source insets to the destination corner size.
	e := &bg.effect
	if e.size != size || e.texture == nil && !e.failed {
		*e = paintEffect{size: size}
		img, err := bg.raster(man, size, ns)
		if err == nil {
			err = e.upload(man.Host, img)
		}
		if err != nil {
			e.failed = true
			slog.Error("CSS background nine-slice", "texture", tex.Key, "error", err)
		}
	}
	if e.texture != nil {
		data.Size2D[2], data.Size2D[3] = matrix.Float(e.texture.Width), matrix.Float(e.texture.Height)
		return e.texture
	}
	return tex
}

func (bg *cssBackgroundImage) raster(man *Manager, size matrix.Vec2, ns textures.NineSlice) (*image.NRGBA, error) {
	pixels, err := man.Host.TextureCache().TexturePixels(bg.texture.Key, bg.texture.Filter)
	if err != nil {
		return nil, err
	}
	// Use the same decoded pixels as the GPU path, including cooked assets.
	rect := image.Rect(0, 0, pixels.Width, pixels.Height)
	var src *image.NRGBA
	if pixels.InternalFormat == textures.TextureInputTypeRgba8 && pixels.Blocks == nil &&
		pixels.Width > 0 && pixels.Height > 0 && len(pixels.Mem)/4/pixels.Width >= pixels.Height {
		src = &image.NRGBA{Pix: pixels.Mem, Stride: pixels.Width * 4, Rect: rect}
	} else {
		read, err := pixels.ColorReader()
		if err != nil {
			return nil, err
		}
		src = image.NewNRGBA(rect)
		for i := 0; i < len(src.Pix)/4; i++ {
			for j, c := range read(i) {
				src.Pix[4*i+j] = byte(max(0, min(1, c))*255 + 0.5)
			}
		}
	}
	b := paint.BackgroundSlices(src, ns)
	return paint.RasterBorderImage(b, float32(size.X()), float32(size.Y()), matrix.Vec4{})
}
