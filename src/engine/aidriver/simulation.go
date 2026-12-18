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
	sequence "kaijuengine.com/engine_entity_data/engine_entity_data_sequence"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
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

type playback interface {
	Name() string
	Mode() string
	Time() float64
	Duration() float64
	Speed() float64
	Playing() bool
	Pause()
	Seek(float64) error
}

func entityOperation(h *engine.Host, key, name string, seek *float64) (session.Args, error) {
	return playbackOperation(h, key, name, seek, "")
}

func playbackOperation(h *engine.Host, key, name string, seek *float64, kind string) (session.Args, error) {
	e, err := lookupEntity(h, key)
	if err != nil {
		return nil, err
	}
	if name == "game.entity" {
		return describeEntity(h, e), nil
	}
	var p playback
	var play func()
	var seq *sequence.Player
	var frames *sprite.Playback
	if q := sequence.SequenceFor(e); q != nil && (kind == "" || kind == "sequence") {
		p, seq, kind = q, q, "sequence"
		play = func() { err = q.Play() }
	} else if q := tween.TimelineFor(e); q != nil && (kind == "" || kind == "timeline") {
		p, play, kind = q, q.Play, "timeline"
	} else if q := sprite.PlaybackFor(e); q != nil && (q.Name() != "" || name == "game.timeline" && q.Rigged()) && (kind == "" || kind == "sprite") {
		p, frames, play, kind = q, q, q.Play, "sprite"
	} else {
		return nil, fmt.Errorf("entity %q has no matching animation (sequence, timeline or sprite)", key)
	}
	switch name {
	case "game.play":
		play()
		if err != nil {
			return nil, err
		}
	case "game.pause_timeline":
		p.Pause()
	case "game.seek":
		if seek == nil {
			return nil, errors.New("game.seek requires time in seconds")
		}
		if err := p.Seek(*seek); err != nil {
			return nil, err
		}
	}
	result := session.Args{"id": string(e.Id()), "name": p.Name(), "kind": kind, "mode": p.Mode(), "speed": p.Speed(), "duration": p.Duration(), "time": p.Time(), "playing": p.Playing()}
	if seq != nil {
		result["samples"], result["eventCount"] = seq.Samples(), seq.EventCount()
		if seq.EventCount() > 0 {
			result["lastEvent"] = seq.LastEvent()
		}
		if seq.Err() != nil {
			result["error"] = seq.Err().Error()
		}
	}
	if frames != nil {
		result["frame"] = frames.Current()
		if points := frames.RigAttachments(); points != nil {
			result["rigAttachments"] = points
			if box, ok := frames.Bounds(); ok {
				result["bounds"] = session.Args{"min": box.Min(), "max": box.Max()}
			}
		}
	}
	return result, nil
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
	record := b.recording != nil && (name == "game.input" || name == "game.step" || name == "game.checkpoint" || name == "game.check_resolutions")
	if record && len(b.recording) >= 512 {
		return nil, errors.New("input recording exceeds 512 events")
	}
	result, err := b.execute(name, a)
	if record && err == nil {
		b.recording = append(b.recording, event{name, a})
	}
	return result, err
}
