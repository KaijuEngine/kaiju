/******************************************************************************/
/* gizmo_handles_rotation.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"fmt"

	"kaijuengine.com/matrix"
)

const ringSegments = 120

var ringSamples = func() [ringSegments + 1]matrix.Vec2 {
	var samples [ringSegments + 1]matrix.Vec2
	for i := range ringSegments {
		angle := matrix.Deg2Rad(i * 360 / ringSegments)
		samples[i] = matrix.Vec2{matrix.Cos(angle), matrix.Sin(angle)}
	}
	samples[ringSegments] = samples[0]
	return samples
}()

func ringRadius(f *gizmoFrame, axis int) matrix.Float {
	if f.mode == ToolStateUnified {
		if axis >= 3 {
			return f.length + scaleTipGap(f) + 21
		}
		return f.length * .8
	}
	if axis >= 3 {
		return f.length*.86 + max(20, f.length*.21)
	}
	return f.length * .86
}

func ringBasis(f *gizmoFrame, axis int) (u, v matrix.Vec2) {
	if axis >= 3 {
		return matrix.Vec2Right(), matrix.Vec2Up()
	}
	return f.axes[(axis+1)%3], f.axes[(axis+2)%3]
}

// Use the inverse of the drawn ellipse's basis. Nearly edge-on rings switch
// to a round screen dial so the cursor never has to follow a narrow sliver.
func dialBasis(f *gizmoFrame, axis int) (u, v matrix.Vec2) {
	u, v = ringBasis(f, axis)
	if matrix.Abs(handleCross(u, v)) <= .2 {
		return matrix.Vec2Right(), matrix.Vec2Up()
	}
	return
}

func ringAngle(f *gizmoFrame, axis int, point matrix.Vec2) matrix.Float {
	p := point.Subtract(f.center)
	if p.Length() < .001 {
		return 0
	}
	u, v := dialBasis(f, axis)
	det := handleCross(u, v)
	return matrix.Atan2(handleCross(u, p)/det, handleCross(p, v)/det)
}

type handleRing struct {
	points   [ringSegments + 1]matrix.Vec2
	rear     [ringSegments]bool
	segments int
}

func (r *handleRing) distance(p matrix.Vec2) matrix.Float {
	dist := matrix.Float(1e6)
	for j := 0; j < r.segments; j++ {
		dist = min(dist, segmentDistance(p, r.points[j], r.points[j+1]))
	}
	return dist
}

func newHandleRing(f *gizmoFrame, axis int) handleRing {
	first, last := 0, ringSegments
	arc := axis < 3 && f.mode == ToolStateUnified && f.active.kind != ToolStateRotate
	if arc {
		first, last = 4, ringSegments/4-4
	}
	ring := handleRing{segments: last - first}
	u, v := ringBasis(f, axis)
	radius := ringRadius(f, axis)
	var depth matrix.Vec2
	// In unified mode the end-on axis is drawn in the empty quadrant.
	// Its two arcs must follow it or they collapse directly onto the shafts.
	if arc {
		if depthAxis(f, (axis+1)%3) {
			u = shaftVector(f, (axis+1)%3).Normal()
		}
		if depthAxis(f, (axis+2)%3) {
			v = shaftVector(f, (axis+2)%3).Normal()
		}
	}
	if axis < 3 && !arc {
		// The cofactors of the projected basis give camera-facing depth,
		// including in the editor's flipped orthographic panels.
		depth = matrix.Vec2{handleCross(v, f.axes[axis]), handleCross(f.axes[axis], u)}
		if depth.Length() < .05 {
			depth = matrix.Vec2Zero()
		}
	}
	edgeOn := arc && matrix.Abs(handleCross(u, v)) <= .2
	for i := range ring.segments + 1 {
		sample := ringSamples[i+first]
		offset := u.Scale(sample.X()).Add(v.Scale(sample.Y()))
		if edgeOn {
			// The edge-on screen dial can start on either side. Bow the
			// arc away from the third shaft to keep it selectable.
			offset.SubtractAssign(f.axes[axis].Scale(1.5 * sample.X() * sample.Y()))
		}
		// Keep the arcs clear of the plane pads without changing their polar
		// angle. Grabbing one expands it into the full projected dial.
		if length := offset.Length(); arc && length > .001 {
			offset.ScaleAssign((.66 + .34*length*length) / length)
		}
		ring.points[i] = f.center.Add(offset.Scale(radius))
		if i < ring.segments {
			ring.rear[i] = matrix.Vec2Dot(depth, sample) < 0
		}
	}
	return ring
}

func (h *gizmoHandles) drawRings(c *gizmoCanvas, f *gizmoFrame) {
	if f.active.kind == ToolStateRotate {
		drawDial(c, f)
	}
	var rings [5]handleRing
	var colors [5]matrix.Color
	var widths [5]matrix.Float
	for i := range rings {
		if i == 3 || (i < 3 && !f.rotationVisible[i]) {
			continue
		}
		rings[i] = newHandleRing(f, i)
		color, hot := h.style(f, gizmoHandle{kind: ToolStateRotate, axis: i})
		if i == 4 && f.active.kind == ToolStateRotate && f.active.axis >= 3 {
			color, hot = h.style(f, f.active)
		}
		colors[i] = color
		widths[i] = f.width + 1.3*hot
		if i == 4 {
			widths[i] *= .78
		}
	}
	// Paint all rear arcs before all front arcs. Separate outline and color
	// passes keep adjacent segment joins from looking like a string of beads.
	for pass := range 2 {
		rear := pass == 0
		for i := range rings {
			ring := &rings[i]
			if ring.segments == 0 {
				continue
			}
			color, width := colors[i], widths[i]
			if rear {
				color[matrix.A] *= .52
				width *= .8
			}
			for layer := range 2 {
				lineColor, lineWidth := color, width
				if layer == 0 {
					lineColor = handleInk(matrix.Float(color.A()))
					lineWidth += 2.25
				}
				for j := range ring.segments {
					if ring.rear[j] != rear || (rear && j%4 >= 2) {
						continue
					}
					c.curveSegment(ring.points[:ring.segments+1], j, lineWidth, lineColor)
				}
			}
		}
	}
}

func angleCaption(angle matrix.Float) string {
	turns := int(matrix.Abs(angle) / 360)
	if turns == 0 {
		return fmt.Sprintf("%+.2f°", angle)
	}
	if angle < 0 {
		turns = -turns
	}
	unit := "turns"
	if turns == 1 || turns == -1 {
		unit = "turn"
	}
	return fmt.Sprintf("%+d %s  %05.2f°", turns, unit, matrix.Mod(matrix.Abs(angle), 360))
}

func drawDial(c *gizmoCanvas, f *gizmoFrame) {
	axis := f.active.axis
	u, v := dialBasis(f, axis)
	start := ringAngle(f, axis, f.start)
	radius := ringRadius(f, axis)
	direction := func(degrees matrix.Float) matrix.Vec2 {
		rad := start + matrix.Deg2Rad(degrees)
		return u.Scale(matrix.Cos(rad)).Add(v.Scale(matrix.Sin(rad)))
	}
	color := axisColor(axis)
	color[matrix.A] = float32(f.opacity)
	fill := color
	fill[matrix.A] *= .28
	delta := matrix.Mod(f.angle, 360)
	if delta == 0 && f.angle != 0 {
		delta = 360
	}
	steps := int(matrix.Ceil(matrix.Abs(delta) / 3))
	first := f.center.Add(direction(0).Scale(radius))
	last := first
	for i := range steps {
		next := f.center.Add(direction(delta * matrix.Float(i+1) / matrix.Float(steps)).Scale(radius))
		c.triangle(f.center, last, next, fill)
		last = next
	}
	step := f.snap
	if step <= 0 {
		step = 15
	}
	if step < 3 {
		step *= matrix.Ceil(3 / step)
	}
	for i := range int(matrix.Ceil(360 / step)) {
		degrees := matrix.Float(i) * step
		dir := direction(degrees)
		outer := f.center.Add(dir.Scale(radius))
		length := matrix.Float(6)
		if matrix.ApproxTo(matrix.Mod(degrees, 45), 0, .01) {
			length = 12
		}
		c.line(outer, f.center.Add(dir.Scale(radius-length)), 1.6, color)
	}
	c.line(f.center, f.cursor, 1.25, handleInk(f.opacity))
	c.line(f.center, first, 1.5, matrix.Color{1, 1, 1, float32(f.opacity)})
	c.line(f.center, last, 2.5, color)
	c.disc(last, 4.5, color)
}
