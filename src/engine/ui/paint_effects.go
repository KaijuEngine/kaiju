package ui

import (
	"crypto/sha256"
	"fmt"
	"image"
	"log/slog"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// One instance per effect phase, never per shadow. Texture upload occurs only
// in RunBeforeQueue, not on parallel style/layout workers. The GPU content
// cache shares identical rasters across unrelated owners.
type paintEffect struct {
	size       matrix.Vec2
	border     matrix.Vec4
	foreground matrix.Color
	// tint, when tinted, multiplies the raster at paint time (border
	// images only): the raster is baked from the untinted source, so
	// without it a background-color tint on the element is lost.
	tint     matrix.Color
	tinted   bool
	bounds   image.Rectangle
	texture  *rendering.Texture
	material *rendering.Material

	failed bool
}

func (p *Panel) queueShadow(man *Manager, inset bool) {
	s := p.paintState(false)
	if s == nil || len(s.shadows) == 0 {
		return
	}
	index := 0
	if inset {
		index = 1
	}
	e := &s.effects[index]
	size, _ := p.effectPaintBox()
	border := p.layout.Border()
	foreground := p.ForegroundColor()
	if e.texture == nil && !e.failed || e.size != size || e.border != border || e.foreground != foreground {
		*e = paintEffect{size: size, border: border, foreground: foreground}
		resolved := slices.Clone(s.shadows)
		for i := range resolved {
			if resolved[i].CurrentColor {
				resolved[i].Color = foreground
			}
		}
		raster, err := p.man.Value().paint.rasters.Shadows(resolved, float32(size.X()), float32(size.Y()), border, inset)
		if err != nil {
			e.failed = true
			slog.Error("CSS shadow raster failed", "error", err)
			return
		}
		if raster.Bounds().Empty() {
			e.failed = true
			return
		}
		e.bounds = raster.Bounds()
		if err := e.upload(p.Base().Host(), raster); err != nil {
			e.failed = true
			slog.Error("CSS effect upload failed", "error", err)
			return
		}
	}
	p.queuePaintEffect(man, e)
}
func (p *Panel) queueBorderImage(man *Manager) {
	s := p.paintState(false)
	if s == nil || s.borderImage == nil || s.borderImage.Source == nil {
		return
	}
	e := &s.borderEffect
	size, _ := p.effectPaintBox()
	border := p.layout.Border()
	if e.texture == nil && !e.failed || e.size != size || e.border != border {
		*e = paintEffect{size: size, border: border}
		raster, err := paint.RasterBorderImage(*s.borderImage, float32(size.X()), float32(size.Y()), border)
		if err != nil {
			e.failed = true
			slog.Error("CSS border image failed", "error", err)
			return
		}
		e.bounds = raster.Bounds()
		if err = e.upload(p.Base().Host(), raster); err != nil {
			e.failed = true
			slog.Error("CSS border image upload failed", "error", err)
			return
		}
	}
	// Tint is applied at paint time, so a background-color change
	// repaints without re-rasterizing. A fully transparent FgColor is
	// the CSS-initial state, not a tint: fall back to untinted white.
	// Semi-transparent tints keep their RGB at full opacity, matching
	// how the same color tints the element's own drawing.
	if tint := p.Color(); tint.A() > 0 {
		tint.SetA(1)
		e.tint, e.tinted = tint, true
	} else {
		e.tinted = false
	}
	p.queuePaintEffect(man, e)
}

func (e *paintEffect) upload(host *engine.Host, raster *image.NRGBA) error {
	key := fmt.Sprintf("css-effect:%dx%d:%x", raster.Rect.Dx(), raster.Rect.Dy(), sha256.Sum256(raster.Pix))
	var err error
	e.texture, err = host.TextureCache().InsertRawTexture(key, raster.Pix, raster.Rect.Dx(), raster.Rect.Dy(), textures.TextureFilterNearest)
	return err
}

// CSS effects are rasterized and positioned against the same snapped border
// box as the owner's background. Using the layout origin here makes a shadow
// jump by one pixel when resizing through a half-device-pixel edge.
func (p *Panel) effectPaintBox() (matrix.Vec2, matrix.Vec3) {
	size, center := p.paintSizeAndCenter()
	if p.UsesCSSPaint() && p.entity.Transform.WorldRotation() == (matrix.Vec3{}) {
		snapPaintBox(&center, &size, p.Base().Host().Window)
	}
	return size, center
}

func (p *Panel) queuePaintEffect(man *Manager, e *paintEffect) {
	if e.texture == nil || e.failed {
		return
	}
	size, wp := p.effectPaintBox()
	r := e.bounds
	model := matrix.Mat4Identity()
	model.Scale(matrix.NewVec3(float32(r.Dx()), float32(r.Dy()), 1))
	model.Translate(matrix.NewVec3(wp.X()-size.X()/2+matrix.Float(r.Min.X+r.Max.X)/2, wp.Y()+size.Y()/2-matrix.Float(r.Min.Y+r.Max.Y)/2, wp.Z()))
	color := matrix.ColorWhite()
	if e.tinted {
		color = e.tint
	}
	p.Base().paintQuad(man, e.texture, model, color)
}

func InlineSVGTexture(host *engine.Host, source string) (*rendering.Texture, error) {
	key := fmt.Sprintf("inline-svg:%x", sha256.Sum256([]byte(source)))
	if tex, ok := host.TextureCache().Find(key, textures.TextureFilterNearest); ok {
		return tex, nil
	}
	raster, err := paint.DecodeInlineSVG(source)
	if err != nil {
		return nil, err
	}
	return host.TextureCache().InsertRawTexture(key, raster.Pix, raster.Rect.Dx(), raster.Rect.Dy(), textures.TextureFilterNearest)
}

func CSSDataTexture(host *engine.Host, source string) (*rendering.Texture, error) {
	key := fmt.Sprintf("css-image:%x", sha256.Sum256([]byte(source)))
	if tex, ok := host.TextureCache().Find(key, textures.TextureFilterNearest); ok {
		return tex, nil
	}
	pixels, err := paint.DecodeCSSImage(source)
	if err != nil {
		return nil, err
	}
	return host.TextureCache().InsertRawTexture(key, pixels.Pix, pixels.Rect.Dx(), pixels.Rect.Dy(), textures.TextureFilterNearest)
}
