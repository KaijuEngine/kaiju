package transform_tools

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// Overlay reuses the gizmo painter and its active viewport clip for contextual
// tools. Keep one per view so switching tools reuses the dynamic mesh buffers.
type Overlay struct{ canvas gizmoCanvas }

func (o *Overlay) Begin(host *engine.Host, stage StageInterface, size matrix.Vec2) {
	if o.canvas.host == nil {
		o.canvas.init(host, stage)
	}
	o.canvas.begin(size)
}
func (o *Overlay) Line(a, b matrix.Vec2, width matrix.Float, c matrix.Color) {
	o.canvas.line(a, b, width, c)
}
func (o *Overlay) Disc(at matrix.Vec2, r matrix.Float, c matrix.Color) { o.canvas.disc(at, r, c) }
func (o *Overlay) Label(at matrix.Vec2, text string, c matrix.Color)   { o.canvas.label(at, text, c) }
func (o *Overlay) End()                                                { o.canvas.end() }
func (o *Overlay) Hide()                                               { o.canvas.hide() }
