/******************************************************************************/
/* gizmo_handles.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type gizmoHandles struct {
	previous, hot gizmoHandle
	emphasis      matrix.Float
}

func axisColor(axis int) matrix.Color {
	switch axis {
	case 0:
		return matrix.ColorRGBInt(255, 79, 92)
	case 1:
		return matrix.ColorRGBInt(95, 232, 134)
	case 2:
		return matrix.ColorRGBInt(72, 158, 255)
	default:
		return matrix.ColorRGBInt(246, 249, 255)
	}
}

func handleInk(alpha matrix.Float) matrix.Color {
	return matrix.Color{.04, .06, .1, float32(alpha) * .84}
}

func handleCross(a, b matrix.Vec2) matrix.Float {
	return a.X()*b.Y() - a.Y()*b.X()
}

func segmentDistance(p, a, b matrix.Vec2) matrix.Float {
	ab := b.Subtract(a)
	t := matrix.Vec2Dot(p.Subtract(a), ab) / max(.000001, matrix.Vec2Dot(ab, ab))
	return p.Distance(a.Add(ab.Scale(matrix.Clamp(t, 0, 1))))
}

func depthAxis(f *gizmoFrame, axis int) bool {
	return axis < 3 && f.axes[axis].Length() < .24
}

func axisTowardViewer(f *gizmoFrame, axis int) bool {
	return handleCross(f.axes[(axis+1)%3], f.axes[(axis+2)%3]) > 0
}

func moveAxisLabel(m *localization.Messages, f *gizmoFrame, axis int) string {
	space := m.Label("editor.world", "World")
	if !f.basis.IsZero() {
		space = m.Label("editor.local", "Local")
	}
	label := space + [3]string{" +X", " +Y", " +Z"}[axis]
	if !depthAxis(f, axis) {
		return label
	}
	if axisTowardViewer(f, axis) {
		return label + " " + m.Label("editor.stage.ui.toward", "toward you")
	}
	return label + " " + m.Label("editor.stage.ui.away", "away from you")
}

// Give the end-on control its own spot in the empty quadrant opposite the
// two visible shafts. A depth control directly at the pivot would eat the pad.
func shaftVector(f *gizmoFrame, axis int) matrix.Vec2 {
	projected := f.axes[axis]
	if depthAxis(f, axis) {
		dir := f.axes[(axis+1)%3].Add(f.axes[(axis+2)%3]).Negative()
		if dir.Length() < .001 {
			dir = matrix.Vec2Down()
		}
		return dir.Normal().Scale(max(38, f.length*.42))
	}
	length := f.length * matrix.Clamp(projected.Length(), .61, 1)
	dir := projected.Normal()
	// Stagger nearly coincident tips to keep both accessible.
	for other := range 3 {
		if other != axis && f.visible[other] && !depthAxis(f, other) && matrix.Vec2Dot(dir, f.axes[other].Normal()) > .98 {
			if axis < other {
				length = f.length
			} else {
				length = f.length * .59
			}
		}
	}
	return dir.Scale(length)
}

// Plane handles use the same projected quadrilateral for painting and picking.
// Omit collapsed or edge-on planes instead of covering the shafts with slivers.
func handlePlane(f *gizmoFrame, normal int) ([4]matrix.Vec2, bool) {
	a, b := (normal+1)%3, (normal+2)%3
	if !f.visible[a] || !f.visible[b] || depthAxis(f, a) || depthAxis(f, b) {
		return [4]matrix.Vec2{}, false
	}
	u, v := f.axes[a].Normal(), f.axes[b].Normal()
	if matrix.Abs(handleCross(u, v)) < .42 {
		return [4]matrix.Vec2{}, false
	}
	diagonal := u.Add(v)
	start := max(f.length*.21, 19/diagonal.Length())
	size := matrix.Clamp(f.length*.205, 16, 32)
	p := f.center.Add(diagonal.Scale(start))
	q, r := p.Add(u.Scale(size)), p.Add(v.Scale(size))
	return [4]matrix.Vec2{p, q, q.Add(v.Scale(size)), r}, true
}

func planeDistance(p matrix.Vec2, corners [4]matrix.Vec2) matrix.Float {
	dist := matrix.Float(1e6)
	var positive, negative bool
	for i, a := range corners {
		b := corners[(i+1)%4]
		d := handleCross(b.Subtract(a), p.Subtract(a))
		positive = positive || d > 0
		negative = negative || d < 0
		dist = min(dist, segmentDistance(p, a, b))
	}
	if positive && negative {
		return dist
	}
	return 0
}

func padHandle(mode ToolState) gizmoHandle {
	if mode == ToolStateUnified {
		mode = ToolStateMove
	}
	return gizmoHandle{kind: mode, axis: 3}
}

func (h *gizmoHandles) pick(f *gizmoFrame) gizmoHandle {
	if f.mode == ToolStateNone {
		h.previous = gizmoHandle{}
		return h.previous
	}
	var hit gizmoHandle
	best := matrix.Float(1e6)
	// Hysteresis changes the winner only inside overlapping hit bands. It never
	// lets the previous handle capture a click out in the scene.
	offer := func(id gizmoHandle, dist, limit, bias matrix.Float) {
		if dist > limit {
			return
		}
		score := dist + bias
		if id == h.previous {
			score -= 2.5
		}
		if score < best {
			best, hit = score, id
		}
	}
	mouse := f.cursor
	radial := mouse.Distance(f.center)
	padRadius := matrix.Float(14)
	if f.mode == ToolStateRotate {
		padRadius = 19
	}
	if radial <= padRadius {
		hit = padHandle(f.mode)
	} else {
		if f.mode == ToolStateMove || f.mode == ToolStateScale || f.mode == ToolStateUnified {
			mode := padHandle(f.mode).kind
			for i := range 3 {
				if corners, ok := handlePlane(f, i); ok {
					offer(gizmoHandle{kind: mode, axis: i, plane: true}, planeDistance(mouse, corners), f.tolerance*.55, .6)
				}
				if !f.visible[i] {
					continue
				}
				shaft := shaftVector(f, i)
				tip := f.center.Add(shaft)
				id := gizmoHandle{kind: mode, axis: i}
				offer(id, segmentDistance(mouse, f.center, tip), f.tolerance, 0)
				offer(id, mouse.Distance(tip), max(f.tolerance+5, 12), -3)
				if f.mode == ToolStateUnified {
					box := tip.Add(shaft.Normal().Scale(scaleTipGap(f)))
					offer(gizmoHandle{kind: ToolStateScale, axis: i}, mouse.Distance(box), max(f.tolerance+5, 12), -3)
				}
			}
		}
		if f.mode == ToolStateRotate || f.mode == ToolStateUnified {
			for i := range 3 {
				if !f.rotationVisible[i] {
					continue
				}
				ring := newHandleRing(f, i)
				offer(gizmoHandle{kind: ToolStateRotate, axis: i}, ring.distance(mouse), f.tolerance, .5)
			}
			offer(gizmoHandle{kind: ToolStateRotate, axis: 4}, matrix.Abs(radial-ringRadius(f, 4)), f.tolerance, 0)
		}
	}
	h.previous = hit
	return hit
}

func (h *gizmoHandles) style(f *gizmoFrame, id gizmoHandle) (matrix.Color, matrix.Float) {
	color := axisColor(id.axis)
	highlight := matrix.Float(0)
	if h.hot == id || (h.hot.plane && !id.plane && h.hot.kind == id.kind && id.axis < 3 && id.axis != h.hot.axis) ||
		(h.hot.kind == ToolStateScale && h.hot.axis == 3 && id.kind == ToolStateScale && !id.plane) {
		highlight = h.emphasis
		color = matrix.ColorMix(color, matrix.ColorWhite(), .32*float32(highlight))
	} else if f.active.kind != ToolStateNone {
		color[matrix.A] = .22
	} else {
		color[matrix.A] -= .34 * float32(h.emphasis)
	}
	// In unified mode the arcs and scale tips are always discoverable, but
	// give the move handles priority until the pointer approaches them.
	if f.mode == ToolStateUnified && f.active.kind == ToolStateNone && id.kind != ToolStateMove && highlight == 0 {
		var distance matrix.Float
		idle := matrix.Float(.4)
		switch {
		case id.kind == ToolStateRotate:
			if id.axis < 3 {
				idle = .65
			}
			ring := newHandleRing(f, id.axis)
			distance = ring.distance(f.cursor)
		case id.axis < 3:
			shaft := shaftVector(f, id.axis)
			distance = f.cursor.Distance(f.center.Add(shaft).Add(shaft.Normal().Scale(scaleTipGap(f))))
		}
		color[matrix.A] *= float32(matrix.Lerp(1, idle, matrix.Clamp((distance-f.tolerance-4)/36, 0, 1)))
	}
	color[matrix.A] *= float32(f.opacity)
	return color, highlight
}

func (h *gizmoHandles) setHover(f *gizmoFrame, hover gizmoHandle) {
	if hover != h.hot {
		h.hot = hover
		h.emphasis = 0
	}
	if hover.kind != ToolStateNone {
		if f.active.kind == ToolStateNone && f.animation > 0 {
			h.emphasis = matrix.Clamp(h.emphasis+f.dt/(.085*f.animation), .2, 1)
		} else {
			h.emphasis = 1
		}
	}
}

func (h *gizmoHandles) draw(c *gizmoCanvas, f *gizmoFrame, hover gizmoHandle) {
	if f.active.kind != ToolStateNone {
		hover = f.active
	}
	h.setHover(f, hover)
	mode := f.mode
	if f.active.kind != ToolStateNone {
		mode = f.active.kind
	}
	if mode == ToolStateRotate || mode == ToolStateUnified {
		h.drawRings(c, f)
	}
	if mode != ToolStateRotate {
		kind := padHandle(mode).kind
		planeKind := kind
		if mode == ToolStateUnified && hover.kind == ToolStateScale && hover.plane {
			planeKind = ToolStateScale
		}
		for i := range 3 {
			if points, ok := handlePlane(f, i); ok {
				color, hot := h.style(f, gizmoHandle{kind: planeKind, axis: i, plane: true})
				drawPlane(c, points, color, hot, planeKind == ToolStateScale)
			}
		}
		for i := range 3 {
			if !f.visible[i] {
				continue
			}
			color, hot := h.style(f, gizmoHandle{kind: kind, axis: i})
			shaft := shaftVector(f, i)
			if kind == ToolStateScale && f.active.kind == ToolStateScale {
				shaft = shaft.Normal().Scale(matrix.Clamp(shaft.Length()*f.scale[i], 24, max(f.size.X(), f.size.Y())*2))
			}
			drawShaft(c, f, i, shaft, color, hot, kind)
			if mode == ToolStateUnified {
				color, hot = h.style(f, gizmoHandle{kind: ToolStateScale, axis: i})
				drawScaleTip(c, f.center.Add(shaft).Add(shaft.Normal().Scale(scaleTipGap(f))), color, hot)
			}
		}
	}
	pad := padHandle(mode)
	if hover.axis == 3 || hover.axis == 5 {
		pad = hover
	}
	color, hot := h.style(f, pad)
	drawPad(c, f.center, color, hot, pad)
	if f.active.kind == ToolStateNone && hover.kind == ToolStateMove && !hover.plane && hover.axis < 3 {
		c.label(f.readoutPosition(), moveAxisLabel(c.messages(), f, hover.axis), axisColor(hover.axis))
	}
}

func drawPlane(c *gizmoCanvas, p [4]matrix.Vec2, color matrix.Color, hot matrix.Float, scale bool) {
	fill := color
	fill[matrix.A] *= float32(.25 + .32*hot)
	c.triangle(p[0], p[1], p[2], fill)
	c.triangle(p[0], p[2], p[3], fill)
	for i, a := range p {
		b := p[(i+1)%4]
		c.line(a, b, 3+hot, handleInk(matrix.Float(color.A())*.65))
		c.line(a, b, 1.5+hot, color)
	}
	if scale {
		c.line(matrix.Vec2Lerp(p[0], p[2], .23), matrix.Vec2Lerp(p[0], p[2], .77), 1.8, color)
	}
}

func scaleTipGap(f *gizmoFrame) matrix.Float { return max(23, f.length*.21) }

func drawShaft(c *gizmoCanvas, f *gizmoFrame, axis int, shaft matrix.Vec2, color matrix.Color, hot matrix.Float, kind ToolState) {
	tip := f.center.Add(shaft)
	dir := shaft.Normal()
	width := f.width + 1.4*hot
	ink := handleInk(matrix.Float(color.A()))
	end := tip.Subtract(dir.Scale(6))
	c.line(f.center, end, width+2.5, ink)
	c.line(f.center, end, width, color)
	if depthAxis(f, axis) {
		c.disc(tip, 11+hot, ink)
		c.disc(tip, 9+hot, color)
		c.disc(tip, 6+hot, ink)
		if axisTowardViewer(f, axis) {
			c.disc(tip, 3, color)
		} else {
			for _, x := range []int{-3, 3} {
				v := matrix.NewVec2(x, 3)
				c.line(tip.Add(v), tip.Subtract(v), 2, color)
			}
		}
	} else if kind == ToolStateScale {
		drawScaleTip(c, tip, color, hot)
	} else {
		base := tip.Subtract(dir.Scale(19 + 3*hot))
		side := matrix.Vec2{-dir.Y(), dir.X()}.Scale(7.5 + 1.5*hot)
		left, right := base.Add(side), base.Subtract(side)
		c.line(left, right, 2.5, ink)
		c.line(left, tip, 2.5, ink)
		c.line(tip, right, 2.5, ink)
		c.triangle(left, tip, base, color)
		c.triangle(right, tip, base, color.ScaleWithoutAlpha(.84))
	}
}

func drawScaleTip(c *gizmoCanvas, p matrix.Vec2, color matrix.Color, hot matrix.Float) {
	side := matrix.Float(8) + hot*1.5
	d := matrix.Vec2{side, side}
	a, b := p.Subtract(d), p.Add(d)
	e, g := matrix.Vec2{a.X(), b.Y()}, matrix.Vec2{b.X(), a.Y()}
	ink := handleInk(matrix.Float(color.A()))
	c.line(a, e, 2.5, ink)
	c.line(e, b, 2.5, ink)
	c.line(b, g, 2.5, ink)
	c.line(g, a, 2.5, ink)
	c.triangle(a, e, b, color)
	c.triangle(a, g, b, color.ScaleWithoutAlpha(.84))
}

func drawPad(c *gizmoCanvas, p matrix.Vec2, color matrix.Color, hot matrix.Float, id gizmoHandle) {
	ink := handleInk(matrix.Float(color.A()))
	if id.kind == ToolStateScale {
		r := matrix.Float(12) + hot*2
		top, right, bottom, left := p.Add(matrix.Vec2{0, r}), p.Add(matrix.Vec2{r, 0}), p.Subtract(matrix.Vec2{0, r}), p.Subtract(matrix.Vec2{r, 0})
		c.line(top, right, 3, ink)
		c.line(right, bottom, 3, ink)
		c.line(bottom, left, 3, ink)
		c.line(left, top, 3, ink)
		c.triangle(top, right, left, color)
		c.triangle(left, right, bottom, color.ScaleWithoutAlpha(.78))
	} else {
		r := matrix.Float(9) + hot*1.5
		if id.kind == ToolStateRotate {
			r += 4
		}
		c.disc(p, r+1.5, ink)
		c.disc(p, r, color)
		c.disc(p, r-2.5, ink)
		c.disc(p, 2.5+hot, color)
	}
}
