package gameplay

import (
	"kaijuengine.com/engine"
	shapes "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

//kaiju:component test-hotspot
type Hotspot struct {
	Shift matrix.Float `field:"shift" default:"4"`
}

func (h *Hotspot) Update(ctx engine.Context, dt matrix.Float) {
	if !ctx.Host.Window.Mouse.Pressed(hid.MouseButtonLeft) {
		return
	}
	hits := shapes.Pointer(ctx.Host, 0)
	if len(hits) > 0 && hits[0].ID == string(ctx.Entity.Id()) {
		p := ctx.Entity.Transform.Position()
		p[0] += h.Shift
		ctx.Entity.Transform.SetPosition(p)
	}
}
