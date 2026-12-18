package gameplay

import (
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine_entity_data/content_id"
	shapes "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

//kaiju:component sky-card
type SkyCard struct {
	Face     content_id.Texture `field:"face" tip:"Two cards with the same face form a pair."`
	back     content_id.Texture
	revealed bool
}

func (c *SkyCard) Start(ctx engine.Context) {
	if s := sprite.RuntimeFor(ctx.Entity); s != nil {
		c.back = s.Texture
	}
}

func (c *SkyCard) turn(h *engine.Host, e *engine.Entity, show bool) bool {
	s := sprite.RuntimeFor(e)
	if s == nil || c.revealed == show {
		return false
	}
	next := *s
	next.Texture = c.back
	if show {
		next.Texture = c.Face
	}
	if err := next.Refresh(e, h); err != nil {
		slog.Warn("turning card", "error", err)
		return false
	}
	c.revealed = show
	return true
}

// A table owns only the cards parented to it. Pairs stay visible. A
// mismatch blocks new turns while the player studies the two faces.
//
//kaiju:component sky-table
type SkyTable struct {
	Memory        matrix.Float `field:"memory" default:"1" tip:"Seconds to study an unmatched pair."`
	first, second *engine.Entity
	remaining     matrix.Float
}

func (t *SkyTable) Update(ctx engine.Context, dt matrix.Float) {
	h := ctx.Host
	hide := func(e *engine.Entity) {
		if c, ok := engine.GetComponent[SkyCard](e); ok {
			c.turn(h, e, false)
		}
	}
	if h.Input.Pressed("reset") {
		for _, child := range ctx.Entity.Children {
			hide(child)
		}
		t.first, t.second = nil, nil
		return
	}
	if t.second != nil {
		t.remaining -= dt
		if t.remaining <= 0 {
			hide(t.first)
			hide(t.second)
			t.first, t.second = nil, nil
		}
		return
	}
	if !h.Window.Mouse.Pressed(hid.MouseButtonLeft) {
		return
	}
	for _, hit := range shapes.Pointer(h, 0) {
		e := h.EntityById(engine.EntityId(hit.ID))
		if e == nil || e.Parent != ctx.Entity {
			continue
		}
		card, ok := engine.GetComponent[SkyCard](e)
		if !ok || !card.turn(h, e, true) {
			return
		}
		if previous, ok := engine.GetComponent[SkyCard](t.first); !ok {
			t.first = e
		} else if previous.Face == card.Face {
			t.first = nil
		} else {
			t.second, t.remaining = e, t.Memory
		}
		return
	}
}
