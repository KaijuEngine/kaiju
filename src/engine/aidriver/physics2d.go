package aidriver

import (
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/matrix"
)

func (b *batch) inspectPhysics2D(h *engine.Host, name string, data []byte) (any, error) {
	var q struct {
		ID       string
		From, To []matrix.Float
		Mask     *uint32
	}
	if err := json.Unmarshal(data, &q); err != nil {
		return nil, err
	}
	if name == "game.ray2d" && (len(q.From) != 2 || len(q.To) != 2 || matrix.Vec2(q.From) == matrix.Vec2(q.To)) {
		return nil, errors.New("ray2d requires distinct from and to points with two coordinates each")
	}
	type result struct {
		value any
		err   error
	}
	r, err := dispatch(b.ctx, h, func(ch chan result) {
		w := h.Physics2D()
		switch name {
		case "game.physics2d":
			ch <- result{value: w.Stats()}
		case "game.ray2d":
			mask := ^uint32(0)
			if q.Mask != nil {
				mask = *q.Mask
			}
			hit, ok := w.Raycast(matrix.Vec2(q.From), matrix.Vec2(q.To), mask)
			info := session.Args{"hit": ok}
			if ok {
				info = session.Args{"hit": true, "id": hit.ID, "point": hit.Point, "normal": hit.Normal, "fraction": hit.Fraction, "trigger": hit.Trigger}
			}
			ch <- result{value: info}
		case "game.body2d":
			info, err := body2DInfo(h, q.ID)
			ch <- result{value: info, err: err}
		}
	})
	if err != nil {
		return nil, err
	}
	return r.value, r.err
}

func body2DInfo(h *engine.Host, key string) (session.Args, error) {
	e, err := lookupEntity(h, key)
	if err != nil {
		return nil, err
	}
	b := h.Physics2D().Body(string(e.Id()))
	if b == nil {
		return nil, fmt.Errorf("entity %q has no 2D body", key)
	}
	contacts := b.Contacts()
	if contacts == nil {
		contacts = []physics2d.Contact{}
	}
	return session.Args{"id": e.Id(), "kind": b.Kind, "position": b.Position, "velocity": b.Velocity,
		"grounded": b.Grounded(), "enabled": b.Enabled, "trigger": b.Trigger, "oneWay": b.OneWay,
		"layer": b.Layer, "mask": b.Mask, "contours": b.ContourCount(), "contacts": contacts}, nil
}
