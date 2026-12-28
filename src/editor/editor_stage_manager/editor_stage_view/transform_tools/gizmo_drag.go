package transform_tools

import (
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// GizmoEdit is an absolute preview relative to the selection at press.
// The stage applies the same values to every hierarchy root and records
// exactly one history entry at release.
type GizmoEdit struct {
	ConsumedPress                    bool // Includes pivot edits that don't transform the selection.
	Start, Duplicate, Commit, Cancel bool
	Pivot, Delta, Scale              matrix.Vec3
	Rotation                         matrix.Quaternion
}

type gizmoDrag struct {
	handle                                        gizmoHandle
	pivot, up                                     matrix.Vec3
	basis                                         matrix.Quaternion
	start, last, motion, center                   matrix.Vec2
	bounds                                        geometry.AABB
	angle, offset, spin                           matrix.Float
	entry                                         string
	gesture, pivotEdit, duplicate, invalid, guide bool
}

func gizmoAxis(axis int) matrix.Vec3 {
	var v matrix.Vec3
	v[axis] = 1
	return v
}

func quantize(value, step matrix.Float) matrix.Float {
	if step <= 0 {
		return value
	}
	return matrix.Round(value/step) * step
}

func (d *gizmoDrag) constrain(f *gizmoFrame, kb *hid.Keyboard) {
	if d.gesture && d.motion.Length() >= 5 {
		best := matrix.Float(-1)
		for i, axis := range f.axes {
			if d.handle.kind == ToolStateRotate && !f.rotationVisible[i] {
				continue
			}
			if !f.visible[i] || depthAxis(f, i) {
				continue
			}
			score := matrix.Abs(matrix.Vec2Dot(d.motion, axis.Normal()))
			if score > best {
				best = score
				d.handle.axis = i
			}
		}
		d.gesture = false
	}
	for _, key := range kb.KeyPresses() {
		switch key.Key {
		case hid.KeyboardKeyX, hid.KeyboardKeyY, hid.KeyboardKeyZ:
			axis := key.Key - hid.KeyboardKeyX
			rotate := d.handle.kind == ToolStateRotate
			if (rotate && !f.rotationVisible[axis]) || (!rotate && !f.visible[axis]) {
				continue
			}
			plane := key.Shift && !rotate
			if d.handle.axis == axis && d.handle.plane == plane {
				axis = 3
				plane = false
			}
			d.gesture = false
			d.handle.axis, d.handle.plane = axis, plane
			d.angle = 0
			if rotate {
				d.start = f.cursor
				d.last = f.cursor
				d.motion = matrix.Vec2Zero()
			}
		default:
			d.keyPress(key)
		}
	}
}

// Resolve relative pointer motion in the projected basis. For an end-on
// axis the vertical depth handle replaces a singular projection.
func moveVector(f *gizmoFrame, h gizmoHandle, m matrix.Vec2) matrix.Vec3 {
	if h.axis >= 3 {
		return f.cam.Right().Scale(m.X() * f.unit).Add(f.cam.Up().Scale(m.Y() * f.unit))
	}
	// A drag along a receding axis changes depth. Solve at the cursor's
	// projected position so the grab point tracks it on long drags. Bound
	// the correction near a vanishing point to avoid huge jumps.
	axes := f.axes
	var depthRate matrix.Vec3
	if !f.cam.IsOrthographic() {
		depthRate = f.toAxes(f.cam.Forward()).Scale(2 / (f.size.Y() * matrix.Abs(f.cam.Projection()[matrix.Mat4x1y1])))
		offset := f.project(f.pivot).Subtract(f.size.Scale(.5))
		for i := range axes {
			axes[i].SubtractAssign(offset.Scale(depthRate[i]))
		}
	}
	correct := func(delta matrix.Vec3) matrix.Vec3 {
		return f.toWorld(delta.Scale(f.unit / max(.2, 1-depthRate.Dot(delta))))
	}
	if !h.plane {
		axis := axes[h.axis]
		if depthAxis(f, h.axis) || axis.Length() < .15 {
			return f.toWorld(gizmoAxis(h.axis)).Scale(m.Y() * f.unit)
		}
		distance := matrix.Vec2Dot(m, axis) / matrix.Vec2Dot(axis, axis)
		return correct(gizmoAxis(h.axis).Scale(distance))
	}
	i, j := (h.axis+1)%3, (h.axis+2)%3
	a, b := axes[i], axes[j]
	det := handleCross(a, b)
	var delta matrix.Vec3
	if matrix.Abs(det) < .12 {
		// Keyboard-selected edge-on plane. Use the visible axis and reserve
		// perpendicular mouse motion for the foreshortened one.
		if a.Length() < b.Length() {
			a, b = b, a
			i, j = j, i
		}
		delta[i] = matrix.Vec2Dot(m, a.Normal())
		delta[j] = handleCross(a.Normal(), m)
		return f.toWorld(delta.Scale(f.unit))
	} else {
		delta[i] = handleCross(m, b) / det
		delta[j] = handleCross(a, m) / det
	}
	return correct(delta)
}

func scaleVector(f *gizmoFrame, h gizmoHandle, m matrix.Vec2, step, value matrix.Float, typed bool) matrix.Vec3 {
	direction := matrix.Vec2{1, 1}.Normal()
	if h.plane {
		direction = f.axes[(h.axis+1)%3].Add(f.axes[(h.axis+2)%3])
		if direction.Length() < .1 {
			direction = matrix.Vec2Up()
		}
	} else if h.axis < 3 {
		direction = f.axes[h.axis]
		if depthAxis(f, h.axis) {
			direction = matrix.Vec2Up()
		}
	}
	if !typed {
		distance := matrix.Vec2Dot(m, direction.Normal()) / f.length
		value = matrix.Pow(2, matrix.Clamp(distance, -10, 10))
		value = max(.001, 1+quantize(value-1, step))
	}
	factors := matrix.Vec3One()
	for i := range 3 {
		if h.axis >= 3 || (i == h.axis) != h.plane {
			factors[i] = value
		}
	}
	return factors
}

func trackballPoint(f *gizmoFrame, p matrix.Vec2) matrix.Vec3 {
	xy := p.Subtract(f.center).Shrink(ringRadius(f, 3))
	r2 := matrix.Vec2Dot(xy, xy)
	z := matrix.Sqrt(max(0, 1-r2))
	if r2 > .5 {
		z = .5 / matrix.Sqrt(r2)
	}
	return f.cam.Right().Scale(xy.X()).Add(f.cam.Up().Scale(xy.Y())).Subtract(f.cam.Forward().Scale(z)).Normal()
}

func (d *gizmoDrag) rotate(f *gizmoFrame, gain, value matrix.Float, typed bool) matrix.Quaternion {
	axis := d.handle.axis
	normal := f.cam.Forward().Negative()
	f.start = d.start
	switch {
	case axis == 5:
		a, b := trackballPoint(f, d.start), trackballPoint(f, d.start.Add(d.motion))
		cross := a.Cross(b)
		if cross.Length() > .00001 {
			normal = cross.Normal()
		}
		d.angle = matrix.Rad2Deg(matrix.Atan2(cross.Length(), a.Dot(b)))
	case axis == 3 || d.start.Distance(f.center) < 3:
		// The center has no reliable polar angle. Scrub horizontally from
		// there; the outer rim always follows the mouse around the dial.
		f.start = f.center.Add(matrix.Vec2Right())
		d.angle = d.motion.X() * 180 / f.length
	default:
		if d.last.Distance(f.center) > 2 && f.cursor.Distance(f.center) > 2 {
			delta := ringAngle(f, axis, f.cursor) - ringAngle(f, axis, d.last)
			d.angle += gain * matrix.Rad2Deg(matrix.Atan2(matrix.Sin(delta), matrix.Cos(delta)))
		}
	}
	if axis < 3 {
		normal = f.toWorld(gizmoAxis(axis))
	}
	f.angle = quantize(d.angle, f.snap)
	if typed {
		f.angle = value
	}
	return matrix.QuaternionAxisAngle(normal, matrix.Deg2Rad(f.angle))
}

func (d *gizmoDrag) preview(f *gizmoFrame, kb *hid.Keyboard, scroll matrix.Float, settings *editor_settings.SnapSettings, s *gizmoSnap) GizmoEdit {
	gain := matrix.Float(1)
	if kb.HasShift() && !d.duplicate {
		gain = .1
	}
	d.motion.AddAssign(f.cursor.Subtract(d.last).Scale(gain))
	d.constrain(f, kb)
	h := d.handle
	f.active = h
	edit := GizmoEdit{Pivot: d.pivot, Scale: matrix.Vec3One(), Rotation: matrix.QuaternionIdentity()}
	step := matrix.Float(0)
	if kb.HasCtrlOrMeta() {
		switch h.kind {
		case ToolStateMove:
			step = matrix.Float(settings.TranslateIncrement)
			if step <= 0 {
				step = 1
			}
		case ToolStateRotate:
			step = matrix.Float(settings.RotateIncrement)
			if step <= 0 {
				step = 15
			}
		case ToolStateScale:
			step = matrix.Float(settings.ScaleIncrement)
			if step <= 0 {
				step = .1
			}
		}
	}
	f.snap = step
	if d.gesture {
		d.last = f.cursor
		return edit
	}
	value, typed := gizmoNumber(d.entry, h.kind)
	d.invalid = d.entry != "" && !typed
	d.guide = false
	switch h.kind {
	case ToolStateMove:
		delta := moveVector(f, h, d.motion)
		if typed {
			dir := delta
			if h.axis < 3 && !h.plane {
				dir = f.toWorld(gizmoAxis(h.axis))
			} else if dir.Length() < .00001 {
				dir = moveVector(f, h, matrix.Vec2Right())
				if dir.Length() < .00001 {
					dir = moveVector(f, h, matrix.Vec2Up())
				}
			}
			delta = dir.Normal().Scale(value)
		} else if step > 0 {
			if h.axis >= 3 {
				// Keep the screen handle on its view plane.
				delta = moveVector(f, h, matrix.Vec2{quantize(d.motion.X()*f.unit, step), quantize(d.motion.Y()*f.unit, step)}.Shrink(f.unit))
			} else {
				components := f.toAxes(delta)
				for i := range components {
					components[i] = quantize(components[i], step)
				}
				delta = f.toWorld(components)
			}
		}
		surface := kb.KeyHeld(hid.KeyboardKeyU)
		if !typed && (surface || kb.KeyHeld(hid.KeyboardKeyN) || d.pivotEdit) {
			d.guide = true
			pos, n, hit := s.adjust(f, d.pivot.Add(delta), surface, d.pivotEdit)
			if hit {
				if surface && n.Length() > .001 && !d.pivotEdit {
					if kb.KeyHeld(hid.KeyboardKeyA) {
						edit.Rotation = matrix.QuatAngleBetween(d.up, n)
					}
					if kb.KeyHeld(hid.KeyboardKeyR) {
						d.spin += scroll * 15 * gain
					} else {
						d.offset += scroll * f.unit * 10 * gain
					}
					edit.Rotation = matrix.QuaternionAxisAngle(n, matrix.Deg2Rad(d.spin)).Multiply(edit.Rotation)
					pos = s.surfacePosition(edit.Rotation).Add(n.Scale(d.offset))
				}
				delta = pos.Subtract(d.pivot)
			}
		}
		edit.Delta = delta
	case ToolStateScale:
		edit.Scale = scaleVector(f, h, d.motion, step, value, typed)
		f.scale = edit.Scale
	case ToolStateRotate:
		edit.Rotation = d.rotate(f, gain, value, typed)
	}
	d.last = f.cursor
	return edit
}
