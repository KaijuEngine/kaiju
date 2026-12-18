package editor_stage_view

import (
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/matrix"
)

func (t *compositionTool) pixelSize() matrix.Vec2 {
	cam := t.view.activeCamera().Camera()
	return matrix.Vec2{cam.Width(), cam.Height()}.Divide(t.view.ViewportSize())
}
func (t *compositionTool) toWorld(p matrix.Vec2) matrix.Vec2 {
	center := t.view.activeCamera().Camera().Position().AsVec2()
	return p.Subtract(t.view.ViewportSize().Scale(.5)).Multiply(t.pixelSize()).Add(center)
}
func (t *compositionTool) toScreen(p matrix.Vec2) matrix.Vec2 {
	center := t.view.activeCamera().Camera().Position().AsVec2()
	return p.Subtract(center).Divide(t.pixelSize()).Add(t.view.ViewportSize().Scale(.5))
}

type composeHandle struct {
	at    matrix.Vec2
	mode  string
	index int
}

func (t *compositionTool) handles(s composeSprite) [6]composeHandle {
	var h [6]composeHandle
	for i, p := range s.corners() {
		h[i] = composeHandle{t.toScreen(p), "resize", i}
	}
	pivot := s.pivot
	if t.view.ToolStrokeActive() && t.gesture.mode == "pivot" {
		pivot = t.gesture.end
	}
	h[4] = composeHandle{t.toScreen(pivot), "pivot", 0}
	top := h[2].at.Add(h[3].at).Scale(.5)
	out := h[2].at.Subtract(h[1].at).Normal()
	h[5] = composeHandle{top.Add(out.Scale(t.view.host.Window.ScalePixels(24))), "rotate", 0}
	return h
}

func (t *compositionTool) paint(v *StageView) {
	if v.activeCamera().Mode() != editor_controls.EditorCameraMode2d {
		v.StopInteractiveTool()
		return
	}
	t.resetStage()
	if !v.ToolStrokeActive() {
		t.gesture = composeGesture{}
	}
	c := &t.overlay
	size := v.ViewportSize()
	scale := v.host.Window.UIScale()
	c.Begin(v.host, v, size)
	defer c.End()
	accent := matrix.Color{.2, .85, 1, 1}
	guide := matrix.Color{1, .38, .72, 1}
	pivot := matrix.Color{1, .68, .12, 1}
	dark := matrix.Color{.04, .06, .1, 1}
	line := func(axis int, point matrix.Vec2, color matrix.Color) {
		a, b := point, point
		a[1-axis], b[1-axis] = 0, size[1-axis]
		c.Line(a, b, scale, color)
	}
	outline := func(corners [4]matrix.Vec2, color matrix.Color) {
		for i, p := range corners {
			c.Line(t.toScreen(p), t.toScreen(corners[(i+1)%4]), 1.5*scale, color)
		}
	}
	box := func(a, b matrix.Vec2, color matrix.Color) {
		outline([4]matrix.Vec2{a, {b[0], a[1]}, b, {a[0], b[1]}}, color)
	}
	if t.snap.Camera {
		if frame := v.compositionCamera(); frame.Valid() {
			box(frame.Min, frame.Max, matrix.Color{.35, 1, .45, .9})
		}
	}
	for _, x := range t.snap.GuidesX {
		line(0, t.toScreen(matrix.Vec2{x, 0}), guide)
	}
	for _, y := range t.snap.GuidesY {
		line(1, t.toScreen(matrix.Vec2{0, y}), guide)
	}
	cursor := v.ViewportMousePosition(&v.host.Window.Mouse)
	if t.placeGuide == "vertical" {
		line(0, cursor, guide)
	} else if t.placeGuide == "horizontal" {
		line(1, cursor, guide)
	}
	d := &t.gesture
	if d.mode == "box" {
		box(d.start, d.end, accent)
	}
	for axis, active := range d.match.Active {
		if active {
			line(axis, t.toScreen(d.match.Guide), guide)
		}
	}
	selection := v.manager.Selection()
	for _, e := range selection {
		s, ok := v.composed(e, false)
		if !ok {
			continue
		}
		outline(s.corners(), accent)
		if len(selection) > 1 {
			continue
		}
		h := t.handles(s)
		c.Line(h[2].at.Add(h[3].at).Scale(.5), h[5].at, 1.5*scale, accent)
		for _, handle := range h {
			p := handle.at
			color := accent
			if handle.mode == "rotate" {
				color = matrix.ColorWhite()
			}
			if handle.mode == "pivot" {
				color = pivot
			}
			if p.Distance(cursor) < 7*scale {
				color = matrix.ColorWhite()
			}
			c.Disc(p, 6*scale, dark)
			c.Disc(p, 4*scale, color)
			if handle.mode == "pivot" {
				c.Line(p.Subtract(matrix.Vec2{9 * scale, 0}), p.Add(matrix.Vec2{9 * scale, 0}), 1.5*scale, pivot)
				c.Line(p.Subtract(matrix.Vec2{0, 9 * scale}), p.Add(matrix.Vec2{0, 9 * scale}), 1.5*scale, pivot)
			}
		}
	}
	message := t.message
	if t.placeGuide != "" {
		message = "Click to place a " + t.placeGuide + " guide"
	}
	if message == "" && len(selection) == 0 {
		message = "Drag a box to select sprites   |   Alt + click cycles overlaps"
	}
	if message != "" {
		c.Label(matrix.Vec2{12, 12}.Scale(scale), message, matrix.ColorWhite())
	}
}
