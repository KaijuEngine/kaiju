// Copyright (c) 2015-present Brent Farris. MIT License.

package transform_tools

import (
	"cmp"
	"slices"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

const (
	orientationRadius = 48
	orientationInset  = orientationRadius + 10
	axisLength        = 35
)

type OrientationWidget struct {
	canvas gizmoCanvas
	last   orientationLayout
	drag   orientationDrag
}

type orientationDrag struct {
	active, orbit bool
	side          int
	start, last   matrix.Vec2
	yawSign       matrix.Float
}

type orientationTip struct {
	id    int
	at    matrix.Vec2
	depth matrix.Float
}

type orientationLayout struct {
	offset, center matrix.Vec2
	scale          matrix.Float
	tips           [6]orientationTip // ordered from far to near
	hover          int
	inside, orbit  bool
}

func orientationAxes(cam *cameras.TurntableCamera, size matrix.Vec2, scale matrix.Float) orientationLayout {
	l := orientationLayout{center: size.Subtract(matrix.Vec2{orientationInset, orientationInset}.Scale(scale)), scale: scale, hover: -1}
	right, up, forward := cam.Right(), cam.Up(), cam.ViewForward()
	for i := range l.tips {
		axis, sign := i/2, matrix.Float(2*(i%2)-1)
		d := matrix.Vec2{right[axis], up[axis]}.Scale(axisLength * scale * sign)
		l.tips[i] = orientationTip{i, l.center.Add(d), -forward[axis] * sign}
	}
	slices.SortStableFunc(l.tips[:], func(a, b orientationTip) int { return cmp.Compare(a.depth, b.depth) })
	return l
}

// Use the same projected tips and depth order for drawing and picking.
// Tips take priority over shafts. The center is free for orbiting except
// when looking straight along an axis.
func (l *orientationLayout) pick(p matrix.Vec2) int {
	for i := len(l.tips) - 1; i >= 0; i-- {
		tip := l.tips[i]
		if p.Distance(tip.at) <= 10*l.scale {
			return tip.id
		}
	}
	if p.Distance(l.center) > 8*l.scale {
		for i := len(l.tips) - 1; i >= 0; i-- {
			tip := l.tips[i]
			if segmentDistance(p, l.center, tip.at) <= 4*l.scale {
				return tip.id
			}
		}
	}
	return -1
}

func (l *orientationLayout) target(id int) string {
	if id < 0 {
		return ""
	}
	// Once snapped, both ends project to the center. A second click
	// exposes the opposite view without requiring an intermediate orbit.
	if near := l.tips[len(l.tips)-1]; near.id == id && near.depth > .99999 {
		id ^= 1
	}
	return viewSides[id].sign
}

func (o *OrientationWidget) draw(l orientationLayout) {
	c, s := &o.canvas, l.scale
	bg := matrix.Color{.028, .035, .05, .55}
	if l.inside || l.orbit {
		bg[3] = .85
	}
	c.disc(l.center, orientationRadius*s, bg)
	for _, tip := range l.tips {
		color := axisColor(tip.id / 2)
		width := matrix.Float(2)
		if tip.id%2 == 0 {
			color[3] = .55
			width = 1.5
		}
		if tip.id == l.hover {
			color = matrix.ColorWhite()
		}
		c.line(l.center, tip.at, width*s, color)
	}
	c.disc(l.center, 2.5*s, matrix.ColorWhite())
	for _, tip := range l.tips {
		color := axisColor(tip.id / 2)
		if tip.id == l.hover {
			color = matrix.ColorWhite()
		}
		drawOrientationTip(c, tip.at, tip.id, s, color)
	}
	if l.hover >= 0 {
		side := l.target(l.hover)
		for _, view := range viewSides {
			if view.sign == side {
				c.label(l.center.Subtract(matrix.Vec2{0, orientationRadius + 18}.Scale(s)), c.featureLabel(view.name)+"  "+side, matrix.ColorWhite())
				break
			}
		}
	}
}

// Draw the letter in the same batch as its disc so nearer tips occlude it.
func drawOrientationTip(c *gizmoCanvas, at matrix.Vec2, id int, s matrix.Float, color matrix.Color) {
	ink := matrix.Color{.045, .055, .08, 1}
	if id%2 == 0 {
		c.disc(at, 7*s, color)
		c.disc(at, 5.5*s, ink)
		c.line(at.Subtract(matrix.Vec2{3 * s, 0}), at.Add(matrix.Vec2{3 * s, 0}), 1.5*s, color)
		return
	}
	c.disc(at, 9*s, color)
	line := func(x1, y1, x2, y2 matrix.Float) {
		c.line(at.Add(matrix.Vec2{x1, y1}.Scale(s)), at.Add(matrix.Vec2{x2, y2}.Scale(s)), 1.5*s, ink)
	}
	switch id / 2 {
	case matrix.Vx:
		line(-3, 4, 3, -4)
		line(3, 4, -3, -4)
	case matrix.Vy:
		line(-3, 4, 0, 0)
		line(3, 4, 0, 0)
		line(0, 0, 0, -4)
	case matrix.Vz:
		line(-3, 4, 3, 4)
		line(3, 4, -3, -4)
		line(-3, -4, 3, -4)
	}
}

func (o *OrientationWidget) Hide() {
	o.drag = orientationDrag{}
	o.last = orientationLayout{}
	o.canvas.hide()
}

var viewSides = [...]struct {
	sign, name string
	yaw, pitch matrix.Float
}{
	{"-X", "Left", -90, 0}, {"+X", "Right", 90, 0},
	{"-Y", "Bottom", 0, 90}, {"+Y", "Top", 0, -90},
	{"-Z", "Back", 180, 0}, {"+Z", "Front", 0, 0},
}

// OrientView moves around the existing orbit target, preserving zoom and projection.
func OrientView(cam *cameras.TurntableCamera, sign string) bool {
	for _, side := range viewSides {
		if side.sign == sign {
			target := cam.LookAt()
			cam.SetYawPitchZoom(side.yaw, side.pitch, cam.Zoom())
			cam.SetLookAt(target)
			return true
		}
	}
	return false
}

// Dragging may start on any part of the disc, including a snap target.
// Keep ownership outside its bounds until release. Once the threshold is
// crossed, returning to the original point must never trigger a snap.
func (d *orientationDrag) move(cam *cameras.TurntableCamera, p matrix.Vec2, scale matrix.Float) {
	if !d.orbit && p.Distance(d.start) < 4*scale {
		return
	}
	d.orbit = true
	delta := p.Subtract(d.last).Scale(.01 / scale)
	d.last = p
	cam.Orbit(matrix.Vec3{delta.Y(), -delta.X() * d.yawSign, 0})
}

// Update returns the clicked signed axis and whether this gesture belongs to the widget.
func (o *OrientationWidget) Update(stage StageInterface, cam *cameras.TurntableCamera, interactive bool) (string, bool) {
	host := stage.WorkspaceHost()
	size := stage.ViewportSize()
	s := matrix.Float(host.UIScale())
	if size.X() < 210*s || size.Y() < 175*s || !host.HasRenderer() {
		o.Hide()
		return "", false
	}
	c := &o.canvas
	if c.host == nil {
		c.init(host, stage)
	}
	cursor := &host.Window.Cursor
	p := stage.ViewportCursorPosition(editor_controls.EditorCameraMode3d, cursor)
	l := orientationAxes(cam, size, s)
	d := &o.drag
	if !interactive || cursor.Cancelled() || (!cursor.Pressed() && !cursor.Held() && !cursor.Released()) {
		*d = orientationDrag{}
	}
	if interactive && !cursor.Cancelled() && p.Distance(l.center) <= orientationRadius*s {
		l.inside = true
		l.hover = l.pick(p)
		if cursor.Pressed() {
			*d = orientationDrag{active: true, side: l.hover, start: p, last: p, yawSign: 1}
			if cam.Up().Y() < 0 {
				d.yawSign = -1
			}
		}
	}
	consumed := d.active
	var side string
	if d.active {
		d.move(cam, p, s)
		if d.orbit {
			l = orientationAxes(cam, size, s)
			l.orbit = true
		}
		if cursor.Released() {
			if !d.orbit && d.side == l.hover {
				side = l.target(l.hover)
			}
			*d = orientationDrag{}
		}
	}
	c.begin(size)
	l.offset = c.offset
	if o.last != l {
		o.draw(l)
		c.end()
		o.last = l
	}
	return side, consumed
}
