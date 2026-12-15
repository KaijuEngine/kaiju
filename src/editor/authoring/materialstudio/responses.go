// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"fmt"
	"math"
	"slices"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

type Response = m.Response
type ResponseTrack = m.ResponseTrack
type ResponseKey = m.ResponseKey

func validateResponses(s State) error {
	if len(s.Responses) == 0 {
		return nil
	}
	if err := m.ValidateResponses(s.Responses, func(id string) m.Type {
		if p := Parameter(&s.Doc, id); p != nil {
			return p.Type
		}
		return ""
	}); err != nil {
		return err
	}
	live, err := responseTargets(s)
	if err != nil {
		return err
	}
	for _, r := range s.Responses {
		for _, t := range r.Tracks {
			if !live[t.Parameter] {
				return fmt.Errorf("inactive gameplay parameter %s, reconnect it or remove its track from %s", t.Parameter, r.ID)
			}
		}
	}
	return nil
}

func responseTargets(s State) (map[string]bool, error) {
	p, err := m.Compile(s.Doc)
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, mod := range p.Modules {
		for _, ins := range mod.Instructions {
			if ins.Op == "param" {
				live[ins.Name] = true
			}
		}
	}
	return live, nil
}

func SetResponse(s *State, r Response) error {
	next := *s
	next.Responses = slices.Clone(s.Responses)
	i := slices.IndexFunc(next.Responses, func(q Response) bool { return q.ID == r.ID })
	switch {
	case len(r.Tracks) == 0:
		if i < 0 {
			return fmt.Errorf("missing response %q", r.ID)
		}
		next.Responses = slices.Delete(next.Responses, i, i+1)
	case i < 0:
		next.Responses = append(next.Responses, r.Clone())
	default:
		next.Responses[i] = r.Clone()
	}
	if err := validateResponses(next); err != nil {
		return err
	}
	*s = next
	return nil
}

// SampleResponse creates a disposable preview. Never commit the temporary
// parameter values to the authored defaults or the undo stack.
func SampleResponse(s State, id string, input matrix.Float) (State, error) {
	if !(input >= -math.MaxFloat32 && input <= math.MaxFloat32) {
		return State{}, fmt.Errorf("nonfinite response input")
	}
	if err := validateResponses(s); err != nil {
		return State{}, err
	}
	for _, r := range s.Responses {
		if r.ID != id {
			continue
		}
		x, err := r.Normalize(input)
		if err != nil {
			return State{}, err
		}
		next := s.clone()
		for _, t := range r.Tracks {
			v := t.Sample(x)
			p := Parameter(&next.Doc, t.Parameter)
			p.Default = slices.Clone(v[:len(t.Keys[0].Value)])
		}
		return next, nil
	}
	return State{}, fmt.Errorf("missing response %q", id)
}

// ResponsePreset builds editable tracks only for controls present on this
// material. Multiple changes can be driven by a single game property.
func ResponsePreset(s State, id string) (Response, error) {
	live, err := responseTargets(s)
	if err != nil {
		return Response{}, err
	}
	r := Response{ID: id, Type: "float", Description: "Intensity of " + id, Range: &[2]matrix.Float{0, 1}}
	drive := func(id string, to ...matrix.Float) bool {
		p := Parameter(&s.Doc, id)
		if !live[id] || p == nil || (p.Type != m.Color && p.Type != m.Float) || len(p.Default) != len(to) {
			return false
		}
		for _, other := range s.Responses {
			if other.ID != r.ID && slices.ContainsFunc(other.Tracks, func(t ResponseTrack) bool { return t.Parameter == id }) {
				return false
			}
		}
		r.Tracks = append(r.Tracks, ResponseTrack{Parameter: id, Keys: []ResponseKey{
			{Position: 0, Mode: "smooth", Value: slices.Clone(p.Default)},
			{Position: 1, Mode: "smooth", Value: to},
		}})
		return true
	}
	var tint matrix.Vec3
	switch id {
	case "charge":
		tint = matrix.Vec3{.48, .18, 1.65}
		drive("layer.magic.speed", 6)
		drive("layer.rim.intensity", 5)
	case "freeze":
		tint = matrix.Vec3{.6, .92, 1}
		drive("roughness", .73)
		drive("layer.frost.scale", 48)
	case "wetness":
		tint = matrix.Vec3{.06, .15, .26}
		drive("roughness", .05)
		drive("layer.wet.dampen", .95)
	case "damage":
		tint = matrix.Vec3{1.6, .035, .015}
		drive("layer.highlight.width", .4)
	case "corruption":
		tint = matrix.Vec3{.19, .015, .29}
		drive("layer.rim.tint", .4, 1, .07)
	default:
		return Response{}, fmt.Errorf("unknown response preset %q", id)
	}
	if !drive("tint", tint[:]...) {
		for _, p := range s.Doc.Parameters {
			if p.Type == m.Color && drive(p.ID, tint[:]...) {
				break
			}
		}
	}
	if len(r.Tracks) == 0 {
		return Response{}, fmt.Errorf("no available controls for %s, choose an exposed parameter", id)
	}
	return r, nil
}
