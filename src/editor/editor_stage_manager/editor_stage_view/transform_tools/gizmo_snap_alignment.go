/******************************************************************************/
/* gizmo_snap_alignment.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

const (
	snapPreviewPixels = 18
	snapCapturePixels = 7
)

// Keep each constrained component independent. Show a guide before the
// magnetic capture radius, even if a second axis is already snapped.
func (s *gizmoSnap) align(f *gizmoFrame, proposed matrix.Vec3) (matrix.Vec3, matrix.Vec3, bool) {
	box := s.source
	box.Center.AddAssign(proposed.Subtract(s.pivot))
	s.preview = proposed.Subtract(s.pivot)
	adjusted := proposed
	snapped := false
	// Resolve the local mesh feature once for all constrained components.
	// Require proximity in 3D so a distant backdrop never pulls the pivot.
	var feature snapGuide
	if _, tri, hit := s.cast(f.ray(f.project(proposed)), matrix.Float(f.cam.FarPlane()), false); hit != nil {
		best := snapPreviewPixels * f.unit
		for _, p := range tri {
			if d := proposed.Distance(p); d < best {
				feature.label, feature.to, best = "Vertex", p, d
			}
		}
		if p := closestSnapEdge(proposed, tri); feature.label == "" && proposed.Distance(p) < best {
			feature.label, feature.to = "Edge", p
		}
	}
	box = f.axisBounds(box)
	feature.to = f.toAxes(feature.to)
	for axis := range 3 {
		if !f.visible[axis] || f.active.axis < 3 && (f.active.axis == axis) == f.active.plane {
			continue
		}
		if f.active.axis == 3 && f.axes[axis].Length() < .15 {
			continue
		}
		guide := s.alignment(f, box, f.toAxes(proposed), axis, feature)
		guide.from, guide.to = f.toWorld(guide.from), f.toWorld(guide.to)
		s.guides[axis] = guide
		if guide.snapped {
			adjusted.AddAssign(f.toWorld(gizmoAxis(axis).Scale(guide.delta)))
			snapped = true
		}
	}
	return adjusted, matrix.Vec3Zero(), snapped
}

func (s *gizmoSnap) alignment(f *gizmoFrame, box geometry.AABB, pivot matrix.Vec3, axis int, feature snapGuide) snapGuide {
	unit := f.unit / max(.4, f.axes[axis].Length())
	best := matrix.Float(snapPreviewPixels) * unit
	var guide snapGuide
	offer := func(label string, from, to matrix.Vec3) {
		delta := to[axis] - from[axis]
		d := matrix.Abs(delta)
		if d < best {
			best = d
			guide = snapGuide{label: label, from: from, to: to, delta: delta, snapped: d <= snapCapturePixels*unit}
		}
	}
	if feature.label != "" {
		offer(feature.label, pivot, feature.to)
	}
	// Find facing surfaces in the same row in one pass. This measures the
	// actual gaps, including on unequal-width objects with offset pivots.
	var left, right matrix.Vec3
	left[axis], right[axis] = matrix.Inf(-1), matrix.Inf(1)
	for i := range s.objects {
		o := &s.objects[i]
		if o.selected {
			continue
		}
		target := f.axisBounds(o.box)
		distance := target.Center.Subtract(box.Center).Abs().Subtract(target.Extent).Subtract(box.Extent)
		if distance.LargestAxis() > max(f.size.X(), f.size.Y())*f.unit {
			continue
		}
		offer("Center", box.Center, target.Center)
		offer("Origin", pivot, f.toAxes(o.world.TransformPoint(matrix.Vec3Zero())))
		lo, hi := target.Center, target.Center
		lo[axis] -= target.Extent[axis]
		hi[axis] += target.Extent[axis]
		for _, side := range []matrix.Float{-1, 1} {
			at := box.Center
			at[axis] += side * box.Extent[axis]
			offer("Edge", at, lo)
			offer("Edge", at, hi)
		}
		if distance[(axis+1)%3] > snapPreviewPixels*unit || distance[(axis+2)%3] > snapPreviewPixels*unit {
			continue
		}
		if hi[axis] <= box.Center[axis] && hi[axis] > left[axis] {
			left = hi
		}
		if lo[axis] >= box.Center[axis] && lo[axis] < right[axis] {
			right = lo
		}
	}
	if !matrix.IsInf(left[axis], -1) && !matrix.IsInf(right[axis], 1) && right[axis]-left[axis] > 2*box.Extent[axis] {
		offer("Equal gaps", box.Center, left.Add(right).Scale(.5))
		if guide.label == "Equal gaps" {
			guide.from, guide.to = left, right
		}
	}
	return guide
}

func (f *gizmoFrame) axisBounds(box geometry.AABB) geometry.AABB {
	if f.basis.IsZero() {
		return box
	}
	return box.Transform(f.basis.ToMat4().Transpose())
}

func (s *gizmoSnap) draw(c *gizmoCanvas, f *gizmoFrame) {
	var label string
	var preview matrix.Vec3
	ghost := false
	tint := matrix.ColorRGBInt(110, 235, 248)
	for axis, guide := range s.guides {
		if guide.label == "" {
			continue
		}
		from, to := f.project(guide.from), f.project(guide.to)
		if !guide.snapped {
			ghost = true
			d := to.Subtract(from)
			length := d.Length()
			if length > 0 && length < 3*f.size.Length() {
				dir := d.Normal()
				for t := matrix.Float(0); t < length; t += 8 {
					c.line(from.Add(dir.Scale(t)), from.Add(dir.Scale(min(t+4, length))), 1.5, tint)
				}
			}
		} else {
			c.line(from, to, 2, tint)
		}
		preview[axis] = guide.delta
		c.disc(from, 3, tint)
		c.disc(to, 5, tint)
		c.disc(to, 2, matrix.ColorBlack())
		if label != "" {
			label += "   "
		}
		if s.aligning {
			label += "XYZ"[axis:axis+1] + " "
		}
		label += c.featureLabel(guide.label)
	}
	if label == "" {
		return
	}
	if ghost {
		box := s.source
		box.Center.AddAssign(s.preview.Add(f.toWorld(preview)))
		points := box.Corners()
		faint := tint
		faint[3] = .45
		for i, p := range points {
			for _, bit := range []int{1, 2, 4} {
				if i&bit == 0 {
					c.line(f.project(p), f.project(points[i|bit]), 1, faint)
				}
			}
		}
		label = c.messages().Label("editor.stage.ui.near", "Near") + "  " + label
	}
	c.label(f.cursor.Add(matrix.Vec2{0, 52}), label, tint)
}
