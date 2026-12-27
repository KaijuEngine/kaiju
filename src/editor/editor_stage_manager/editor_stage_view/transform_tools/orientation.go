// Copyright (c) 2015-present Brent Farris. MIT License.

package transform_tools

import (
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

// Keep the six targets fixed beside a rotating triad. Projected endpoints
// alone overlap whenever the camera looks along an axis.
type OrientationWidget struct {
	canvas  gizmoCanvas
	pressed string
	last    orientationLayout
}

type orientationLayout struct {
	size, offset       matrix.Vec2
	scale              matrix.Float
	right, up, forward matrix.Vec3
	hover              int
}

func (l orientationLayout) button(i int) matrix.Vec2 {
	return l.size.Subtract(matrix.Vec2{matrix.Float(76 - 44*(i%2)), matrix.Float(24 + 31*(i/2))}.Scale(l.scale))
}

func (o *OrientationWidget) draw(layout orientationLayout) {
	c := &o.canvas
	s, size := layout.scale, layout.size
	center := size.Subtract(matrix.Vec2{138, 54}.Scale(s))
	c.disc(center, 37*s, matrix.Color{.028, .035, .05, .86})
	for i := range 3 {
		d := matrix.Vec2{layout.right[i], layout.up[i]}.Scale(28 * s)
		color := axisColor(i)
		dim := color
		dim[3] = .48
		c.line(center, center.Subtract(d), 2*s, dim)
		c.line(center, center.Add(d), 2.5*s, color)
		c.disc(center.Add(d), 4*s, color)
	}
	c.disc(center, 3*s, matrix.ColorWhite())
	for i, side := range viewSides {
		at := layout.button(i)
		color := axisColor(i / 2)
		if layout.hover == i {
			color = matrix.ColorWhite()
		}
		sign := matrix.Float(2*(i%2) - 1)
		if -layout.forward[i/2]*sign > .9999 {
			c.line(at.Add(matrix.Vec2{-11, -14}.Scale(s)), at.Add(matrix.Vec2{11, -14}.Scale(s)), 2*s, color)
		}
		c.label(at, side.sign, color)
	}
	if layout.hover >= 0 {
		c.label(size.Subtract(matrix.Vec2{54, 119}.Scale(s)), viewSides[layout.hover].name, matrix.ColorWhite())
	}
}

func (o *OrientationWidget) Hide() {
	o.pressed = ""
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

// Update returns the clicked signed axis and whether this gesture belongs to the widget.
func (o *OrientationWidget) Update(stage StageInterface, cam *cameras.TurntableCamera, interactive bool) (string, bool) {
	host := stage.WorkspaceHost()
	size := stage.ViewportSize()
	s := matrix.Float(host.UIScale())
	if size.X() < 245*s || size.Y() < 175*s || !host.HasRenderer() {
		o.Hide()
		return "", false
	}
	c := &o.canvas
	if c.host == nil {
		c.init(host, stage)
	}
	cursor := &host.Window.Cursor
	p := stage.ViewportCursorPosition(editor_controls.EditorCameraMode3d, cursor)
	c.begin(size)
	layout := orientationLayout{size: size, offset: c.offset, scale: s, right: cam.Right(), up: cam.Up(), forward: cam.ViewForward(), hover: -1}
	var hovered string
	for i, side := range viewSides {
		at := layout.button(i)
		if interactive && matrix.Abs(p.X()-at.X()) < 20*s && matrix.Abs(p.Y()-at.Y()) < 14*s {
			layout.hover, hovered = i, side.sign
			break
		}
	}
	// Retained drawings need no uploads or text layout while idle.
	if o.last != layout {
		o.draw(layout)
		c.end()
		o.last = layout
	}
	if !interactive || cursor.Cancelled() {
		o.pressed = ""
		return "", false
	}
	if cursor.Pressed() {
		o.pressed = hovered
	}
	if o.pressed != "" {
		if cursor.Released() {
			pressed := o.pressed
			o.pressed = ""
			if pressed == hovered {
				return hovered, true
			}
			return "", true
		}
		if cursor.Held() || cursor.Pressed() {
			return "", true
		}
		o.pressed = ""
	}
	return "", false
}
