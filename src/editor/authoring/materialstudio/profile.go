// Copyright (c) 2026 Brent Farris. MIT License.
package materialstudio

import (
	"fmt"
	"math"
	"slices"
)

// LayerProfile pairs a complete view with the same frozen view after
// bypassing one effect. The difference includes changes to all downstream
// work, compiler pruning, and timing noise.
type LayerProfile struct {
	WithoutLayer string       `json:"withoutLayer"`
	Bypassed     GPUProfile   `json:"bypassed"`
	Change       *FrameChange `json:"change,omitempty"`
}

type FrameChange struct {
	MedianMS     float64 `json:"medianMS"`
	P95MS        float64 `json:"p95MS"`
	WithinSpread bool    `json:"withinSpread"`
}

// ChangeTo compares two replays of the same frame. Positive values indicate
// a slower second run. The MAD check is descriptive, not a significance test.
func (p GPUProfile) ChangeTo(next GPUProfile) *FrameChange {
	if !p.Supported || !next.Supported || p.Device != next.Device || p.Driver != next.Driver ||
		p.Mesh != next.Mesh || p.Width != next.Width || p.Height != next.Height || p.Time != next.Time ||
		p.Frames == 0 || next.Frames == 0 {
		return nil
	}
	d := next.MedianMS - p.MedianMS
	return &FrameChange{MedianMS: d, P95MS: next.P95MS - p.P95MS, WithinSpread: math.Abs(d) <= p.MADMS+next.MADMS}
}

// ProfileLayers lists effects which actually feed the current stack.
func (s State) ProfileLayers() []Layer {
	stack := readStack(&s.Doc)
	if stack.checkConnections() != nil {
		return nil
	}
	return slices.DeleteFunc(stack.layers, func(l Layer) bool {
		n := stack.nodes[l.ID]
		return l.Amount == 0 || n.Args[0] == n.Args[1]
	})
}

// BypassLayer returns a private measurement control. Merely setting amount
// to zero can leave texture samples alive. Removing the last solo must also
// leave every previously muted layer bypassed.
func (s State) BypassLayer(id string) (State, error) {
	if !slices.ContainsFunc(s.ProfileLayers(), func(l Layer) bool { return l.ID == id }) {
		return State{}, fmt.Errorf("choose an active material layer to bypass, got %q", id)
	}
	next := s.Clone()
	stack := readStack(&next.Doc)
	for i, l := range stack.layers {
		n := stack.nodes[l.ID]
		if l.ID == id || n.Args[0] == n.Args[1] {
			stack.layers[i].Enabled, stack.layers[i].Solo = false, false
		}
	}
	stack.wire()
	return next, nil
}
