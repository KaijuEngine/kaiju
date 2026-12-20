package ui

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// An explicit auto stops inheritance. Removing a declaration restores it.
func (p *Panel) SetAccentColor(color matrix.Color, auto bool) {
	if s := p.paintState(true); s != nil && (s.accent != color || !s.hasAccent || s.autoAccent != auto) {
		s.accent, s.hasAccent, s.autoAccent = color, true, auto
		p.Base().paintSubtreeChanged() // Descendant controls inherit it.
	}
}

func (p *Panel) ResetAccentColor() {
	if s := p.paintState(false); s != nil && s.hasAccent {
		s.hasAccent = false
		p.Base().paintSubtreeChanged()
	}
}

func (p *Panel) AccentColor() (matrix.Color, bool) {
	for panel := p; panel != nil; panel = FirstPanelOnEntity(panel.entity.Parent) {
		if s := panel.paintState(false); s != nil && s.hasAccent {
			return s.accent, !s.autoAccent
		}
		if panel.entity.Parent == nil {
			break
		}
	}
	return matrix.Color{}, false
}

// Split the checked sprites into fill and mark alpha masks. Both controls
// share one texture across all CSS colors, including animated colors.
func checkMasks(src textures.TextureData) []byte {
	w, h := src.Width/checkColumns, src.Height/checkRows
	if w == 0 || h == 0 || len(src.Mem) != src.Width*src.Height*4 {
		return nil
	}
	out := make([]byte, 2*w*2*h*4)
	for row := range 2 {
		// The idle tile has a light surface and a dark tick or radio dot.
		// Use its opaque pixels to recover the antialiased mark coverage.
		tile := (row*2 + 1) * h * src.Width * 4
		lo, hi := 255, 0
		for y := range h {
			for x := range w {
				i := tile + (y*src.Width+x)*4
				if src.Mem[i+3] == 255 {
					v := int(src.Mem[i])
					lo = min(lo, v)
					hi = max(hi, v)
				}
			}
		}
		if hi <= lo {
			return nil
		}
		for y := range h {
			for x := range w {
				i := tile + (y*src.Width+x)*4
				j := ((row*h+y)*2*w + x) * 4
				a := int(src.Mem[i+3])
				mark := matrix.Clamp((hi*a-int(src.Mem[i])*255)/(hi-lo), 0, a)
				copy(out[j:], []byte{255, 255, 255, byte(a)})
				copy(out[j+w*4:], []byte{255, 255, 255, byte(mark)})
			}
		}
	}
	return out
}

func (man *Manager) checkMaskTexture() *rendering.Texture {
	if man.native.checkMasks == nil {
		const key = "css:checkbox-masks"
		const filter = textures.TextureFilterLinear
		cache := man.Host.TextureCache()
		tex, ok := cache.Find(key, filter)
		if !ok {
			src, err := cache.TexturePixels("checkbox_atlas.png", filter)
			if err != nil {
				return nil
			}
			pixels := checkMasks(src)
			if pixels == nil {
				return nil
			}
			tex, err = cache.InsertRawTexture(key, pixels, 2*(src.Width/checkColumns), 2*(src.Height/checkRows), filter)
			if err != nil {
				return nil
			}
		}
		man.native.checkMasks = tex
	}
	return man.native.checkMasks
}

func (cb *Checkbox) paintAccent(man *Manager, data *ShaderData, model matrix.Mat4) bool {
	if !cb.IsChecked() || cb.IsDisabled() {
		return false
	}
	color, ok := cb.Base().ToPanel().AccentColor()
	if !ok {
		return false
	}
	masks := man.checkMaskTexture()
	if masks == nil {
		return false
	}
	if cb.flags.hovering() {
		if cb.flags.isDown() {
			color = matrix.ColorMix(color, matrix.ColorBlack(), 0.12)
		} else {
			color = matrix.ColorMix(color, matrix.ColorWhite(), 0.12)
		}
	}
	mark := matrix.ColorWhite()
	if .299*color.R()+.587*color.G()+.114*color.B() > .55 {
		mark = matrix.ColorBlack()
	}
	mark[3] = color.A()
	fill := *data
	fill.UVs = matrix.Vec4{0, .5, .5, .5}
	if cb.CheckboxData().radio {
		fill.UVs[1] = 0
	}
	fill.Size2D[2], fill.Size2D[3] = matrix.Float(masks.Width), matrix.Float(masks.Height)
	fill.FgColor = color
	if !cb.Base().submitPanel(man, masks, &fill, model, nil) {
		return false
	}
	ink := ShaderData{UVs: fill.UVs, Size2D: fill.Size2D, Scissor: fill.Scissor, FgColor: mark}
	ink.UVs[0] = .5
	cb.Base().submitPanel(man, masks, &ink, model, nil)
	return true
}
