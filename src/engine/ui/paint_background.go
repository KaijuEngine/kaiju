package ui

import (
	"image"
	"log/slog"
	"math"
	"slices"

	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
)

type gradientBackground struct {
	source           string
	images           []paint.Gradient
	sizes, positions [][2]BGDim
	effect           paintEffect
}

func (p *Panel) SetObjectFit(fit string) {
	p.paintState(true).objectFit = fit
	p.Base().paintChanged()
}

// Fit the replaced image at the default center position, without changing
// its layout box or hit target. Crop overflowing axes in texture space.
func fitImage(fit string, box, natural matrix.Vec2, uv matrix.Vec4) (matrix.Vec2, matrix.Vec4) {
	if natural.X() <= 0 || natural.Y() <= 0 || box.X() <= 0 || box.Y() <= 0 {
		return box, uv
	}
	x, y := box.X()/natural.X(), box.Y()/natural.Y()
	scale := min(x, y)
	switch fit {
	case "cover":
		scale = max(x, y)
	case "none":
		scale = 1
	case "scale-down":
		scale = min(1, scale)
	case "contain":
	default:
		return box, uv
	}
	for axis := range 2 {
		size := natural[axis] * scale
		if size > box[axis] {
			length := uv[axis+2] * box[axis] / size
			uv[axis] += (uv[axis+2] - length) / 2
			uv[axis+2] = length
		} else {
			box[axis] = size
		}
	}
	return box, uv
}

func (p *Panel) gradientState() *gradientBackground {
	s := p.paintState(true)
	if s.gradient == nil {
		s.gradient = new(gradientBackground)
	}
	return s.gradient
}
func (p *Panel) SetGradients(raw string, images []paint.Gradient) {
	g := p.gradientState()
	if g.source != raw {
		g.source, g.images, g.effect = raw, images, paintEffect{}
		p.Base().paintChanged()
	}
}
func (p *Panel) SetGradientMetrics(size bool, pairs [][2]BGDim) {
	g := p.gradientState()
	field := &g.positions
	if size {
		field = &g.sizes
	}
	if !slices.Equal(*field, pairs) {
		*field = pairs
		g.effect = paintEffect{}
		p.Base().paintChanged()
	}
}

func (p *Panel) queueGradients(man *Manager) {
	s := p.paintState(false)
	if s == nil || s.gradient == nil || len(s.gradient.images) == 0 {
		return
	}
	g := s.gradient
	e := &g.effect
	size, _ := p.effectPaintBox()
	b := p.layout.Border()
	if e.size != size || e.border != b || e.texture == nil && !e.failed {
		*e = paintEffect{size: size, border: b}
		w, h := float64(max(0, size.X()-b.Horizontal())), float64(max(0, size.Y()-b.Vertical()))
		layers := make([]paint.GradientLayer, len(g.images))
		for i, gr := range g.images {
			dims := [2]float64{w, h}
			var pos [2]float64
			if len(g.sizes) > 0 {
				for axis, n := range g.sizes[i%len(g.sizes)] {
					switch n.Kind {
					case BGDimLength:
						dims[axis] = float64(n.Value)
					case BGDimPercent:
						dims[axis] *= float64(n.Value)
					}
				}
			}
			if len(g.positions) > 0 {
				for axis, n := range g.positions[i%len(g.positions)] {
					pos[axis] = float64(n.Value)
					if n.Kind == BGDimPercent {
						pos[axis] *= [2]float64{w, h}[axis] - dims[axis]
					}
				}
			}
			layers[i] = paint.GradientLayer{Gradient: gr, Width: dims[0], Height: dims[1], X: pos[0], Y: pos[1]}
		}
		img, err := paint.RasterGradients(int(math.Ceil(w)), int(math.Ceil(h)), layers)
		if err == nil && !img.Bounds().Empty() {
			e.bounds = img.Bounds().Add(image.Pt(int(b.Left()), int(b.Top())))
			err = e.upload(p.Base().Host(), img)
		}
		if err != nil {
			slog.Error("CSS gradient", "error", err)
		}
		e.failed = e.texture == nil
	}
	p.queuePaintEffectColor(man, e, s.backgroundModulation())
}

func (p *Panel) SetBackgroundClip(clip string) {
	if s := p.paintState(true); s != nil {
		s.backgroundClip = clip
		p.Base().paintChanged()
	}
}
func (p *Panel) clipBackground(scissor matrix.Vec4) matrix.Vec4 {
	s := p.paintState(false)
	if s == nil || s.backgroundClip == "" || s.backgroundClip == "border-box" {
		return scissor
	}
	if b := p.layout.Border(); b != (matrix.Vec4{}) && (s.borderImage == nil || s.borderImage.Source == nil) {
		return scissor
	}
	insets := p.layout.Border()
	if s.backgroundClip == "content-box" {
		insets = insets.Add(p.layout.Padding())
	}
	m := p.Base().paintBoxModel()
	scissor[0] = max(scissor[0], m[12]-m[0]/2+insets.Left())
	scissor[2] = min(scissor[2], m[12]+m[0]/2-insets.Right())
	scissor[1] = max(scissor[1], m[13]-m[5]/2+insets.Bottom())
	scissor[3] = min(scissor[3], m[13]+m[5]/2-insets.Top())
	return scissor
}
