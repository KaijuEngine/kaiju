package game_host

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

// Only the response names belong to gameplay. Materials, controls and response
// curves all come from Stage and Material Studio.
type velvetLooks struct {
	player       materialSignal
	watch, sight [2]materialSignal
}

func (l *velvetLooks) init(scene map[string]*engine.Entity) {
	if e := scene["Velvet"]; e != nil {
		l.player = bindSignal(e.ShaderData(), "vanish")
	}
	for i := range l.watch {
		if e := scene[fmt.Sprint("Sentry", i+1)]; e != nil {
			l.watch[i] = bindSignal(e.ShaderData(), "alert")
		}
	}
}

func (l *velvetLooks) bindSight(i int, draw rendering.DrawInstance) {
	l.sight[i] = bindSignal(draw, "alert")
}

func (l *velvetLooks) vanish(active bool) { l.player.set(active) }

func (l *velvetLooks) alert(i int, active bool) {
	l.watch[i].set(active)
	l.sight[i].set(active)
}

type materialSignal struct {
	input  *rendering.ResponseInput
	active bool
}

func bindSignal(draw rendering.DrawInstance, id string) materialSignal {
	instance, ok := draw.(*rendering.PropertyDrawInstance)
	if !ok {
		slog.Warn("Material has no Studio controls", "response", id)
		return materialSignal{}
	}
	input, err := instance.Response(id)
	if err != nil {
		slog.Warn("Material response unavailable", "response", id, "error", err)
	}
	return materialSignal{input: input}
}

func (s *materialSignal) set(active bool) {
	if s.input == nil || s.active == active {
		return
	}
	var err error
	if active {
		err = s.input.Set(1)
	} else {
		// Return to the artist's current defaults, including Stage overrides.
		err = s.input.Reset()
	}
	if err != nil {
		slog.Warn("Material response failed", "error", err)
		s.input = nil
	}
	s.active = active
}
