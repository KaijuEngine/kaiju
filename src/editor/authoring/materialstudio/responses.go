// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"fmt"
	"slices"
	"strings"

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
	samples, err := SampleResponseStates(s, []ResponseState{{Name: "audition", Inputs: map[string]matrix.Float{id: input}}})
	if err != nil {
		return State{}, err
	}
	next := s.clone()
	for id, v := range samples[0].Parameters {
		Parameter(&next.Doc, id).Default = v
	}
	return next, nil
}

type ResponseState struct {
	Name   string                  `json:"name"`
	Inputs map[string]matrix.Float `json:"inputs,omitempty"`
}

// ResponseSample keeps only the driven controls per cell.
type ResponseSample struct {
	ResponseState
	Normalized map[string]matrix.Float   `json:"normalized"`
	Parameters map[string][]matrix.Float `json:"parameters"`
}

// SampleResponseStates evaluates simultaneous inputs in gameplay units.
// Each state starts from authored parameter defaults, even during an audition.
func SampleResponseStates(s State, states []ResponseState) ([]ResponseSample, error) {
	if len(states) == 0 || len(states) > 8 {
		return nil, fmt.Errorf("provide 1..8 gameplay states")
	}
	if err := validateResponses(s); err != nil {
		return nil, err
	}
	responses := make(map[string]Response, len(s.Responses))
	for _, r := range s.Responses {
		responses[r.ID] = r
	}
	names := map[string]bool{}
	samples := make([]ResponseSample, len(states))
	for i, state := range states {
		if strings.TrimSpace(state.Name) == "" || len(state.Name) > 64 || names[state.Name] {
			return nil, fmt.Errorf("state %d needs a unique name of 1..64 bytes", i+1)
		}
		names[state.Name] = true
		sample := ResponseSample{ResponseState: state, Normalized: map[string]matrix.Float{}, Parameters: map[string][]matrix.Float{}}
		for id, input := range state.Inputs {
			r, ok := responses[id]
			if !ok {
				return nil, fmt.Errorf("state %q: missing response %q", state.Name, id)
			}
			x, err := r.Normalize(input)
			if err != nil {
				return nil, fmt.Errorf("state %q: %w", state.Name, err)
			}
			sample.Normalized[id] = x
			for _, t := range r.Tracks {
				v := t.Sample(x)
				sample.Parameters[t.Parameter] = v[:len(t.Keys[0].Value)]
			}
		}
		samples[i] = sample
	}
	return samples, nil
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
