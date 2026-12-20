package ui

import (
	"image"
	"image/color"

	"kaijuengine.com/matrix"
)

func (p *Panel) SetListMarker(shape string) {
	if s := p.paintState(true); s != nil && s.listStyle != shape {
		s.listStyle = shape
		p.Base().paintSubtreeChanged() // List items inherit it.
	}
}
func (p *Panel) SetListItem(on bool) {
	if s := p.paintState(false); s != nil {
		s.listItem = on
		p.Base().paintChanged()
	}
}
func (p *Panel) SetListMarkerInside(inside bool, fontSize float32) {
	if s := p.paintState(true); s != nil {
		s.markerInside, s.markerEm = inside, fontSize
		p.Base().paintChanged()
	}
}

func listMarkerDiameter(s *paintState, shape string) int {
	if shape == "disclosure-open" || shape == "disclosure-closed" {
		return max(1, int(matrix.Round(s.markerEm*.66)))
	}
	return max(3, int(matrix.Round(s.lineHeight*.23)))
}

func insideMarkerAdvance(s *paintState) float32 {
	if s == nil || !s.listItem || !s.markerInside || s.listStyle == "none" {
		return 0
	}
	if s.listStyle == "disclosure-open" || s.listStyle == "disclosure-closed" {
		// Chromium uses a .66em symbol and .4em trailing margin. Each
		// component is truncated to a 1/64-pixel CSS layout unit.
		return (matrix.Floor(s.markerEm*.66*64) + matrix.Floor(s.markerEm*.4*64)) / 64
	}
	return float32(listMarkerDiameter(s, s.listStyle)) + s.markerEm
}

func (p *Panel) queueListMarker(man *Manager, s *paintState) {
	shape := s.listStyle
	for ent := p.entity.Parent; shape == "" && ent != nil; ent = ent.Parent {
		if ancestor := FirstPanelOnEntity(ent); ancestor != nil {
			if style := ancestor.paintState(false); style != nil {
				shape = style.listStyle
			}
		}
	}
	if shape == "none" {
		return
	}
	e := &s.marker
	diameter := listMarkerDiameter(s, shape)
	fg := p.ForegroundColor()
	cacheKey := matrix.NewVec2(diameter, 0)
	switch shape {
	case "circle":
		cacheKey[1] = 1
	case "square":
		cacheKey[1] = 2
	case "disclosure-open":
		cacheKey[1] = 3
	case "disclosure-closed":
		cacheKey[1] = 4
	}
	if e.size != cacheKey || e.foreground != fg {
		*e = paintEffect{size: cacheKey, foreground: fg}
		r := image.NewNRGBA(image.Rect(0, 0, diameter, diameter))
		c := fg.AsColor8()
		radius := float32(diameter) / 2
		for y := range diameter {
			for x := range diameter {
				dx, dy := float32(x)+.5-radius, float32(y)+.5-radius
				d := dx*dx + dy*dy
				paint := d <= radius*radius
				switch shape {
				case "circle":
					paint = paint && d >= (radius-1)*(radius-1)
				case "square":
					paint = true
				case "disclosure-closed":
					paint = matrix.Abs(dy) < (radius-dx)/2
				case "disclosure-open":
					paint = matrix.Abs(dx) < (radius-dy)/2
				}
				if paint {
					r.SetNRGBA(x, y, color.NRGBA{R: c.R(), G: c.G(), B: c.B(), A: c.A()})
				}
			}
		}
		e.failed = e.upload(p.Base().Host(), r) != nil
	}
	x, y := -diameter*2-2, int(s.lineHeight/2)-diameter/2
	if s.markerInside {
		x = int(p.layout.padding.Left() + p.layout.border.Left())
		y += int(p.layout.padding.Top() + p.layout.border.Top())
	}
	if shape == "disclosure-open" || shape == "disclosure-closed" {
		y = int(matrix.Round(p.layout.padding.Top()+p.layout.border.Top()+matrix.Float(s.lineHeight)-matrix.Float(s.descent))) - diameter
	}
	e.bounds = image.Rect(x, y, x+diameter, y+diameter)
	p.queuePaintEffect(man, e)
}
