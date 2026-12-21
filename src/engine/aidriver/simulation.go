package aidriver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
)

type simulationStatus struct {
	Paused  bool    `json:"paused"`
	Frame   uint64  `json:"frame"`
	Seconds float64 `json:"seconds"`
	Step    float64 `json:"step"`
}

func simulationState(host *engine.Host) simulationStatus {
	paused, frame, seconds := host.SimulationState()
	return simulationStatus{paused, frame, seconds, host.Physics().FixedTimeStep()}
}

// Request one step per host frame. The reply is delivered on the next
// frame, only after all updates and physics have processed the last step.
func stepFrames(ctx context.Context, host *engine.Host, count int, complete func()) {
	var advance func()
	advance = func() {
		if ctx.Err() != nil {
			return
		}
		if count == 0 {
			complete()
			return
		}
		count--
		host.StepSimulation()
		host.RunNextFrame(advance)
	}
	advance()
}

func describeEntity(host *engine.Host, e *engine.Entity) session.Args {
	data := session.Args{
		"id": string(e.Id()), "name": e.Name(), "active": e.IsActive(),
		"position": e.Transform.WorldPosition(), "rotation": e.Transform.WorldRotation(),
		"scale": e.Transform.WorldScale(), "children": e.ChildCount(),
	}
	if e.Parent != nil {
		data["parent"] = string(e.Parent.Id())
	}
	if body, ok := host.Physics().RigidBody(e); ok {
		v := box3d.BodyGetLinearVelocity(body)
		data["velocity"] = matrix.Vec3{matrix.Float(v.X), matrix.Float(v.Y), matrix.Float(v.Z)}
		data["awake"] = box3d.BodyIsAwake(body)
	}
	return data
}

func lookupEntity(h *engine.Host, key string) (*engine.Entity, error) {
	if key == "" {
		return nil, errors.New("an entity ID or name is required")
	}
	e := h.EntityById(engine.EntityId(key))
	if e == nil {
		for _, id := range h.EntityIDs() {
			candidate := h.EntityById(id)
			if candidate.Name() == key {
				if e != nil {
					return nil, fmt.Errorf("multiple entities named %q, use an ID", key)
				}
				e = candidate
			}
		}
	}
	if e == nil {
		return nil, fmt.Errorf("unknown entity %q", key)
	}
	return e, nil
}

type timeline interface {
	Name() string
	Mode() string
	Speed() float64
	Duration() float64
	Time() float64
	Playing() bool
	Pause()
	Seek(float64) error
}

func entityOperation(h *engine.Host, key, name string, seek *float64, clip string) (session.Args, error) {
	e, err := lookupEntity(h, key)
	if err != nil {
		return nil, err
	}
	if name == "game.entity" {
		return describeEntity(h, e), nil
	}
	player := anim.PlayerFor(e)
	legacy := tween.TimelineFor(e)
	var p timeline
	switch {
	case player != nil:
		p = player
	case clip != "" || name == "game.stop_timeline":
		return nil, fmt.Errorf("entity %q has no Animation Player", key)
	case legacy != nil:
		p = legacy
	default:
		return nil, fmt.Errorf("entity %q has no timeline", key)
	}
	switch name {
	case "game.play":
		if player == nil {
			legacy.Play()
		} else if clip != "" {
			err = player.Play(clip)
		} else {
			err = player.Resume()
		}
		if err != nil {
			return nil, err
		}
	case "game.pause_timeline":
		p.Pause()
	case "game.stop_timeline":
		player.Stop()
	case "game.seek":
		if seek == nil {
			return nil, errors.New("game.seek requires time in seconds")
		}
		if err := p.Seek(*seek); err != nil {
			return nil, err
		}
	}
	state := session.Args{"id": string(e.Id()), "name": p.Name(), "mode": p.Mode(), "speed": p.Speed(), "duration": p.Duration(), "time": p.Time(), "playing": p.Playing()}
	if player != nil {
		state["clips"] = player.Names()
		if err := player.Err(); err != nil {
			state["error"] = err.Error()
		}
	}
	return state, nil
}

func (b *batch) entities(data []byte) (any, error) {
	var list struct {
		Query string
		Limit int
	}
	list.Limit = 100
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	if list.Limit < 1 || list.Limit > 500 {
		return nil, errors.New("limit must be between 1 and 500")
	}
	h := b.d.host
	query := strings.ToLower(list.Query)
	return dispatch(b.ctx, h, func(ch chan []session.Args) {
		results := make([]session.Args, 0)
		for _, id := range h.EntityIDs() {
			e := h.EntityById(id)
			if strings.Contains(strings.ToLower(e.Name()), query) || strings.Contains(strings.ToLower(string(id)), query) {
				results = append(results, describeEntity(h, e))
				if len(results) == list.Limit {
					break
				}
			}
		}
		ch <- results
	})
}

// A recording is scoped to one script. It stores normalized, successful
// input and step calls, so replay uses the normal validated operations.
type event struct {
	Name string       `json:"name"`
	Args session.Args `json:"args"`
}

func (b *batch) Call(name string, a session.Args) (any, error) {
	switch name {
	case "game.record":
		if b.recording != nil {
			return nil, errors.New("recording already active")
		}
		b.recording = []event{}
		return true, nil
	case "game.stop_recording":
		if b.recording == nil {
			return nil, errors.New("no recording in progress")
		}
		events := b.recording
		b.recording = nil
		return events, nil
	}
	record := b.recording != nil && (name == "game.input" || name == "game.step" || name == "game.checkpoint" || name == "game.check_resolutions" ||
		name == "game.move_to" || name == "game.cancel_move" || name == "game.follow_route" || name == "game.set_silhouette" || name == "game.nav_stream")
	if record && len(b.recording) >= 512 {
		return nil, errors.New("input recording exceeds 512 events")
	}
	result, err := b.execute(name, a)
	if record && err == nil {
		b.recording = append(b.recording, event{name, a})
	}
	return result, err
}
