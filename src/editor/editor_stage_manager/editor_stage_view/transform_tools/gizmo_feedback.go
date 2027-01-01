package transform_tools

import (
	"fmt"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// The lens points along local -Z in both transform spaces.
func (g *TransformGizmo) cameraDirection(f *gizmoFrame, forward matrix.Vec3) {
	dir := matrix.Vec2{forward.Dot(f.cam.Right()), forward.Dot(f.cam.Up())}
	ink := matrix.ColorRGBInt(255, 201, 92)
	c := &g.canvas
	m := c.messages()
	text := m.Label("editor.view", "View") + " -Z"
	at := f.center
	if dir.Length() < .15 {
		at[1] += f.length + 30
		if forward.Dot(f.cam.Forward()) < 0 {
			text += " " + m.Label("editor.stage.ui.toward", "toward you")
		} else {
			text += " " + m.Label("editor.stage.ui.away", "away from you")
		}
	} else {
		dir.Normalize()
		side := matrix.Vec2{-dir.Y(), dir.X()}
		tip := at.Add(dir.Scale(f.length + 30))
		base := tip.Subtract(dir.Scale(12))
		c.line(at.Add(dir.Scale(f.length+4)), base, 2, ink)
		c.triangle(tip, base.Add(side.Scale(6)), base.Subtract(side.Scale(6)), ink)
		at = tip.Add(dir.Scale(42))
	}
	c.label(at, text, ink)
}

func rulerStep(worldPerPixel matrix.Float) matrix.Float {
	target := worldPerPixel * 36
	step := matrix.Float(1)
	for step > target && step > 1e-8 {
		step *= .1
	}
	for step*10 <= target && step < 1e10 {
		step *= 10
	}
	for _, m := range []matrix.Float{1, 2, 5, 10} {
		if m*step >= target {
			return m * step
		}
	}
	return step
}

func (g *TransformGizmo) ruler(f *gizmoFrame) {
	d := &g.drag
	if d.handle.axis >= 3 || d.handle.plane || depthAxis(f, d.handle.axis) {
		return
	}
	axis := f.axes[d.handle.axis]
	dir := axis.Normal()
	normal := matrix.Vec2{-dir.Y(), dir.X()}
	color := axisColor(d.handle.axis)
	color[3] = .58
	length := f.size.Length()
	center := d.center
	g.canvas.line(center.Subtract(dir.Scale(length)), center.Add(dir.Scale(length)), 1.2, color)
	step := f.snap
	if step <= 0 {
		step = rulerStep(f.unit / axis.Length())
	}
	spacing := axis.Length() * step / f.unit
	if spacing < 7 {
		spacing *= matrix.Ceil(7 / spacing)
	}
	count := min(1000, int(length/max(7, spacing)))
	for i := -count; i <= count; i++ {
		point := center.Add(dir.Scale(matrix.Float(i) * spacing))
		tick := matrix.Float(4)
		if i%5 == 0 {
			tick = 7
		}
		g.canvas.line(point.Subtract(normal.Scale(tick)), point.Add(normal.Scale(tick)), 1.3, color)
	}
}

func (g *TransformGizmo) box(f *gizmoFrame, b geometry.AABB, color matrix.Color) {
	corners := b.Corners()
	for i := range corners {
		corners[i] = f.toWorld(corners[i])
	}
	for i, p := range corners {
		for _, mask := range []int{1, 2, 4} {
			if i&mask != 0 {
				continue
			}
			a, b := f.project(p), f.project(corners[i|mask])
			if a.X() > -1e5 && b.X() > -1e5 {
				g.canvas.line(a, b, 1, color)
			}
		}
	}
}

// Keep measurements clear of the handles, even when a diagonal drag
// crosses the pivot. Follow long drags outside the footprint of the tool.
func (f *gizmoFrame) readoutPosition() matrix.Vec2 {
	clearance := f.length + 32
	if f.active.kind == ToolStateRotate {
		clearance = ringRadius(f, 4) + 30
	}
	at := f.center
	if f.cursor.Distance(f.center) > clearance+50 {
		at = f.cursor
		clearance = 40
	}
	if at.Y() < clearance+20 && at.Y() < f.size.Y()*.5 {
		at[1] += clearance
	} else {
		at[1] -= clearance
	}
	return at
}

func (g *TransformGizmo) feedback(f *gizmoFrame, edit GizmoEdit) {
	d := &g.drag
	h := d.handle
	c := &g.canvas
	ink := axisColor(h.axis)
	m := c.messages()
	name := m.Label("editor.view", "View")
	if h.axis < 3 {
		name = string("XYZ"[h.axis])
		if h.plane {
			name = []string{"YZ", "XZ", "XY"}[h.axis]
		}
	} else if h.kind == ToolStateScale {
		name = "XYZ"
	} else if h.axis == 5 {
		name = m.Label("editor.stage.ui.trackball", "Trackball")
	}
	ghost := matrix.Color{.85, .93, 1, .32}
	var text string
	switch h.kind {
	case ToolStateMove:
		if d.pivotEdit {
			name = m.Label("editor.stage.ui.pivot", "Pivot")
		}
		if d.guide {
			g.snap.draw(c, f)
		}
		g.ruler(f)
		g.box(f, f.axisBounds(d.bounds), ghost)
		c.line(d.center, f.center, 2, ghost)
		for i, v := range f.axes {
			if f.visible[i] {
				c.line(d.center, d.center.Add(v.Scale(22)), 2, ghost)
			}
		}
		c.disc(d.center, 4, ghost)
		amount := edit.Delta.Length()
		if h.axis < 3 && !h.plane {
			amount = f.toAxes(edit.Delta)[h.axis]
		}
		text = fmt.Sprintf("%s %s   %+.3f m", m.Label("editor.stage.ui.move", "Move"), name, amount)
		if d.spin != 0 || d.offset != 0 {
			text += fmt.Sprintf("   %s %+.3f m   %+.1f°", m.Label("editor.stage.ui.lift", "Lift"), d.offset, d.spin)
		}
	case ToolStateRotate:
		text = m.Label("editor.stage.ui.rotate", "Rotate") + " " + name + "   " + angleCaption(f.angle)
	case ToolStateScale:
		b := f.axisBounds(d.bounds)
		g.box(f, b, ghost)
		before := b.Size()
		pivot := f.toAxes(d.pivot)
		b.Center = b.Center.Subtract(pivot).Multiply(edit.Scale).Add(pivot)
		b.Extent = b.Extent.Multiply(edit.Scale)
		g.box(f, b, matrix.Color{.72, .93, 1, .8})
		factor := edit.Scale[0]
		for _, v := range edit.Scale {
			if v != 1 {
				factor = v
			}
		}
		text = fmt.Sprintf("%s %s   %.3f×", m.Label("editor.stage.ui.scale", "Scale"), name, factor)
		if h.axis < 3 && !h.plane {
			text += fmt.Sprintf("   %.3f → %.3f m", before[h.axis], b.Size()[h.axis])
		} else {
			text += fmt.Sprintf("   %.2f × %.2f × %.2f m", b.Size().X(), b.Size().Y(), b.Size().Z())
		}
	}
	if d.entry != "" {
		if d.invalid {
			ink = matrix.ColorRGBInt(255, 124, 115)
			text = m.Label("editor.stage.ui.incomplete", "Incomplete expression")
		}
		text += "   [ " + d.entry + " ]"
	} else if f.snap > 0 {
		text += fmt.Sprintf("   %s %g", m.Label("editor.stage.ui.snap", "Snap"), f.snap)
	}
	if d.gesture {
		text = m.Label("editor.stage.ui.along", "Drag along an axis")
	}
	c.label(f.readoutPosition(), text, ink)
}

func (c *gizmoCanvas) messages() *localization.Messages {
	if c.host == nil {
		return nil
	}
	return c.host.Messages
}

// Features are also used by snapping and orientation logic. Translate only
// when a guide is drawn so axis selection keeps using the original names.
func (c *gizmoCanvas) featureLabel(name string) string {
	m := c.messages()
	switch name {
	case "Surface":
		return m.Label("editor.stage.ui.surface", "Surface")
	case "Origin":
		return m.Label("editor.stage.ui.origin", "Origin")
	case "Center":
		return m.Label("editor.stage.ui.center", "Center")
	case "Corner":
		return m.Label("editor.stage.ui.corner", "Corner")
	case "Vertex":
		return m.Label("editor.stage.ui.vertex", "Vertex")
	case "Edge":
		return m.Label("editor.stage.ui.edge", "Edge")
	case "Equal gaps":
		return m.Label("editor.stage.ui.equal", "Equal gaps")
	case "Left":
		return m.Label("editor.stage.ui.left", "Left")
	case "Right":
		return m.Label("editor.stage.ui.right", "Right")
	case "Bottom":
		return m.Label("editor.stage.ui.bottom", "Bottom")
	case "Top":
		return m.Label("editor.stage.ui.top", "Top")
	case "Back":
		return m.Label("editor.stage.ui.back", "Back")
	case "Front":
		return m.Label("editor.stage.ui.front", "Front")
	}
	return name
}
