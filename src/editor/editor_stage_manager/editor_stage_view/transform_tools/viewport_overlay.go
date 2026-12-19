package transform_tools

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// ViewportOverlay batches editor guides in the same viewport-local,
// bottom-left pixel coordinates as TransformGizmo. Each overlay owns its
// submissions so clearing one tool leaves the other tools visible.
type ViewportOverlay struct{ canvas gizmoCanvas }

func (o *ViewportOverlay) Initialize(host *engine.Host, stage StageInterface) {
	o.canvas.init(host, stage)
}

func (o *ViewportOverlay) Begin(size matrix.Vec2) { o.canvas.begin(size) }
func (o *ViewportOverlay) End()                   { o.canvas.end() }
func (o *ViewportOverlay) Hide()                  { o.canvas.hide() }

func (o *ViewportOverlay) Line(a, b matrix.Vec2, width matrix.Float, color matrix.Color) {
	o.canvas.line(a, b, width, color)
}
func (o *ViewportOverlay) Disc(at matrix.Vec2, radius matrix.Float, color matrix.Color) {
	o.canvas.disc(at, radius, color)
}
func (o *ViewportOverlay) Label(at matrix.Vec2, text string, color matrix.Color) {
	o.canvas.label(at, text, color)
}

// Close releases the transient drawings and the dynamic mesh cache entries.
func (o *ViewportOverlay) Close() {
	c := &o.canvas
	for _, b := range c.batches {
		b.Destroy()
		if b.key != "" {
			c.host.MeshCache().RemoveMesh(b.key)
		}
	}
	for _, background := range c.backgrounds {
		background.Destroy()
	}
	for _, glyph := range c.glyphs {
		glyph.Destroy()
	}
	*o = ViewportOverlay{}
}
