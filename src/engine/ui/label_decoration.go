package ui

import (
	"kaijuengine.com/matrix"
)

type textDecoration struct {
	line, style string
	color       *matrix.Color
}

func (l *Label) SetTextDecoration(line, style string, c *matrix.Color) {
	d := l.LabelData()
	if d.decoration == nil {
		if line == "" || line == "none" {
			return
		}
		d.decoration = new(textDecoration)
	}
	decor := d.decoration
	if decor.line == line && decor.style == style && ((c == nil && decor.color == nil) || (c != nil && decor.color != nil && *c == *decor.color)) {
		return
	}
	decor.line, decor.style, decor.color = line, style, c
	l.Base().SetDirty(DirtyTypeColorChange)
}

func (l *Label) prepareDecoration(man *Manager) {
	d := l.LabelData()
	if d.decoration == nil {
		return
	}
	style := d.decoration
	if style.line == "" || style.line == "none" || len(d.runeInstances) == 0 {
		return
	}
	color := d.fgColor
	if style.color != nil {
		color = *style.color
	}
	thickness := max(float32(1), matrix.Round(d.fontSize/16))
	for _, rect := range labelSelectionRects(d.runeInstances, 0, len(d.runeInstances)) {
		y := rect.Y() + matrix.Float(thickness)
		switch style.line {
		case "line-through":
			y = (rect.W() + rect.Y()) / 2
		case "overline":
			y = rect.W() - matrix.Float(thickness)
		}
		step := rect.Z() - rect.X()
		if step <= 0 {
			continue
		}
		width := step
		if style.style == "dotted" {
			width = matrix.Float(thickness)
			step = matrix.Float(2 * thickness)
		}
		for x := rect.X(); x < rect.Z(); x += step {
			w := min(width, rect.Z()-x)
			m := matrix.Mat4Identity()
			m.Scale(matrix.NewVec3(w, thickness, 1))
			m.Translate(matrix.Vec3{x + w/2, y, l.entity.Transform.WorldPosition().Z()})
			l.Base().paintQuad(man, nil, m, color)
		}
	}
}
