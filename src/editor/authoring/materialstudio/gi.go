// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"errors"

	m "kaijuengine.com/materials"
)

// CompileBakeInputs resolves exactly the same live parameters in the inspector,
// automation and Stage bake. A response track must never be silently frozen.
func (s State) CompileBakeInputs() (m.BakeProgram, []m.RendererSampler, error) {
	dynamic := make(map[string]bool)
	for _, response := range s.Responses {
		for _, track := range response.Tracks {
			dynamic[track.Parameter] = true
		}
	}
	return m.CompileBake(s.Doc, dynamic)
}

// ConnectBakeOutput makes the inherited surface links explicit for editing.
// Reconnecting preserves any channels the artist has already supplied.
func ConnectBakeOutput(d *m.Document) error {
	if !m.SupportsBakeOutput(d.Domain) || d.Outputs == nil {
		return errors.New("Bake Output needs a surface or unlit graph")
	}
	for _, p := range m.BakeOutputs() {
		if id := d.Outputs[m.BakeSurfacePin(p.ID)]; id != "" && d.Outputs[p.ID] == "" {
			d.Outputs[p.ID] = id
		}
	}
	return nil
}
