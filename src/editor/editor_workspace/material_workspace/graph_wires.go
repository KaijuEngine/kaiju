package material_workspace

import (
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/matrix"
)

// The hit tester and painter share the same clipped curve traversal.
func (v *graphView) walkWires(test *matrix.Vec2) graphHit {
	for _, id := range v.model.Order {
		for pin, src := range v.model.Nodes[id].Args {
			if src == "" || v.model.Nodes[src] == nil {
				continue
			}
			h := graphHit{id, pin}
			a, b := v.screen(v.point(graphHit{src, -1})), v.screen(v.point(h))
			c := graphTone(v.model.Types[src])
			if v.selected[id] || v.selected[src] {
				c = graphRGB(editor_theme.Hot)
			}
			route, ok := v.routes[h]
			if v.drag == "route" && h == v.grab {
				route, ok = v.world(v.last), true
			}
			if ok {
				mid := v.screen(route)
				if v.curve(a, mid, c, test) || v.curve(mid, b, c, test) {
					return h
				}
				if test == nil {
					v.dot(mid, 5, c)
					v.dot(mid, 2, graphRGB(editor_theme.Base))
				}
			} else if v.curve(a, b, c, test) {
				return h
			}
		}
	}
	return graphHit{}
}
func (v *graphView) wires()                         { v.walkWires(nil) }
func (v *graphView) hitWire(p matrix.Vec2) graphHit { return v.walkWires(&p) }

func (v *graphView) curve(a, b matrix.Vec2, c uint32, test *matrix.Vec2) bool {
	bend := min(180, max(30, matrix.Abs(b[0]-a[0])*.44))
	if max(a[0], b[0])+bend < 0 || min(a[0], b[0])-bend > v.size[0] || max(a[1], b[1]) < 0 || min(a[1], b[1]) > v.size[1] {
		return false
	}
	p, q := a.Add(matrix.Vec2{bend, 0}), b.Subtract(matrix.Vec2{bend, 0})
	last := a
	steps := min(56, max(10, int(a.Distance(b)/10)))
	for i := 1; i <= steps; i++ {
		t := matrix.Float(i) / matrix.Float(steps)
		u := 1 - t
		cur := a.Scale(u * u * u).Add(p.Scale(3 * u * u * t)).Add(q.Scale(3 * t * t * u)).Add(b.Scale(t * t * t))
		if test != nil {
			d := cur.Subtract(last)
			f := min(1, max(0, matrix.Vec2Dot(test.Subtract(last), d)/max(.0001, matrix.Vec2Dot(d, d))))
			if last.Add(d.Scale(f)).Distance(*test) < 6 {
				return true
			}
		} else {
			v.segment(last, cur, c)
		}
		last = cur
	}
	return false
}

// Clip the major axis before walking its pixels so a wire from outside the
// visible canvas never costs more than one canvas span.
func (v *graphView) segment(a, b matrix.Vec2, c uint32) {
	axis := 0
	if matrix.Abs(a[0]-b[0]) < matrix.Abs(a[1]-b[1]) {
		axis = 1
	}
	if a[axis] > b[axis] {
		a, b = b, a
	}
	step := (b[1-axis] - a[1-axis]) / max(.001, b[axis]-a[axis])
	rgb := graphColor(c)
	for x, end := max(0, int(a[axis])), min(int(v.size[axis])-1, int(b[axis])); x <= end; x++ {
		y := a[1-axis] + (matrix.Float(x)-a[axis])*step
		for j := int(y) - 1; j <= int(y)+1; j++ {
			weight := min(1, max(0, min(1.6, .8+v.zoom)-matrix.Abs(matrix.Float(j)-y)))
			ix, iy := x, j
			if axis == 1 {
				ix, iy = j, x
			}
			col := v.img.RGBAAt(ix, iy)
			col.R = uint8(matrix.Lerp(matrix.Float(col.R), matrix.Float(rgb.R), weight))
			col.G = uint8(matrix.Lerp(matrix.Float(col.G), matrix.Float(rgb.G), weight))
			col.B = uint8(matrix.Lerp(matrix.Float(col.B), matrix.Float(rgb.B), weight))
			v.img.SetRGBA(ix, iy, col)
		}
	}
}

func (v *graphView) mapOrigin() matrix.Vec2 { return v.size.Subtract(matrix.Vec2{136, 103}) }
func (v *graphView) mapVisible() bool {
	return v.size[0] > 440 && v.size[1] > 235 && len(v.model.Order) > 3
}
func (v *graphView) inMap(pt matrix.Vec2) bool {
	if !v.mapVisible() {
		return false
	}
	p := pt.Subtract(v.mapOrigin())
	return p[0] >= 0 && p[0] <= 126 && p[1] >= 0 && p[1] <= 74
}
func (v *graphView) mapTransform() (matrix.Vec2, matrix.Float) {
	lo, hi := v.bounds(v.model.Order)
	extent := hi.Subtract(lo)
	scale := min(116/extent[0], 64/extent[1])
	return v.mapOrigin().Add(matrix.Vec2{63, 37}).Subtract(hi.Add(lo).Scale(scale / 2)), scale
}
func (v *graphView) recenter(pt matrix.Vec2) {
	shift, scale := v.mapTransform()
	v.pan = v.size.Scale(.5).Subtract(pt.Subtract(shift).Scale(v.zoom / scale))
}
func (v *graphView) drawMap() {
	if !v.mapVisible() {
		return
	}
	origin := v.mapOrigin()
	x, y := int(origin[0]), int(origin[1])
	v.box(x, y, 126, 74, graphRGB(editor_theme.Panel))
	v.outline(x, y, 126, 74, 0x4b5d71)
	shift, scale := v.mapTransform()
	for _, id := range v.model.Order {
		p := shift.Add(v.position(id).Scale(scale))
		c := uint32(0x6b829b)
		if v.selected[id] {
			c = graphRGB(editor_theme.Hot)
		}
		v.box(int(p[0]), int(p[1]), max(1, int(cardWidth*scale)), max(1, int(v.height(id)*scale)), c)
	}
	lo := matrix.Vec2Max(origin, shift.Add(v.world(matrix.Vec2{}).Scale(scale)))
	hi := matrix.Vec2Min(origin.Add(matrix.Vec2{126, 74}), shift.Add(v.world(v.size).Scale(scale)))
	if hi[0] > lo[0] && hi[1] > lo[1] {
		v.outline(int(lo[0]), int(lo[1]), int(hi[0]-lo[0]), int(hi[1]-lo[1]), 0xbce7ff)
	}
}
