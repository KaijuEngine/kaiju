package ui

import (
	"kaijuengine.com/matrix"
)

func (u *UI) obliqueAncestorClip() *paintClip {
	if man := u.man.Value(); man == nil || man.paint.rotated.Load() == 0 {
		return nil
	}
	var head, last *paintClip
	for parent := u.entity.Parent; parent != nil; parent = parent.Parent {
		p := FirstPanelOnEntity(parent)
		if p == nil {
			continue
		}
		cx, cy := p.clipsPaintAxes()
		if !cx && !cy {
			continue
		}
		m := p.Base().childClipModel()
		if (m[1] == 0 && m[4] == 0) || (m[0] == 0 && m[5] == 0) {
			continue
		}
		s := p.paintState(true)
		if s.obliqueClip == nil {
			s.obliqueClip = new(paintClip)
		}
		c := s.obliqueClip
		c.Parent = nil
		c.Count = 0
		det := m[0]*m[5] - m[1]*m[4]
		add := func(x, y matrix.Float) { c.Axes[c.Count] = matrix.Vec4{x, y, -x*m[12] - y*m[13], .5}; c.Count++ }
		if matrix.Abs(det) < 1e-8 {
			c.Axes[0] = matrix.Vec4{0, 0, 1, 0}
			c.Count = 1
		} else {
			if cx {
				add(m[5]/det, -m[4]/det)
			}
			if cy {
				add(-m[1]/det, m[0]/det)
			}
		}
		if last != nil {
			last.Parent = c
		} else {
			head = c
		}
		last = c
	}
	return head
}

type paintClip struct {
	Parent *paintClip
	Axes   [2]matrix.Vec4
	Count  int
}
