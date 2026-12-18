// Package composition implements freeform 2D layout in world coordinates.
package composition

import (
	"cmp"
	"errors"
	"kaijuengine.com/matrix"
	"slices"
)

type Box struct{ Min, Max matrix.Vec2 }

func (b Box) Center() matrix.Vec2              { return b.Min.Add(b.Max).Scale(.5) }
func (b Box) Translate(offset matrix.Vec2) Box { return Box{b.Min.Add(offset), b.Max.Add(offset)} }
func (b Box) Union(other Box) Box {
	for i := range 2 {
		b.Min[i] = min(b.Min[i], other.Min[i])
		b.Max[i] = max(b.Max[i], other.Max[i])
	}
	return b
}
func (b Box) Valid() bool {
	for i := range 2 {
		if !(b.Min[i] < b.Max[i]) || matrix.IsInf(b.Min[i], 0) || matrix.IsInf(b.Max[i], 0) {
			return false
		}
	}
	return true
}

type Item struct {
	ID     string
	Bounds Box
}

// Arrange returns XY deltas from each item's original world transform. Alignment
// uses the common selection bounds. Distribution keeps both outside items fixed
// and makes the gaps between consecutive edges equal, even for mixed sizes.
func Arrange(items []Item, operation string) (map[string]matrix.Vec2, error) {
	if len(items) < 2 {
		return nil, errors.New("select at least two sprites")
	}
	bounds := items[0].Bounds
	result := make(map[string]matrix.Vec2, len(items))
	for _, item := range items {
		if _, seen := result[item.ID]; seen || item.ID == "" || !item.Bounds.Valid() {
			return nil, errors.New("each item needs a unique ID and finite, positive extents")
		}
		bounds = bounds.Union(item.Bounds)
		result[item.ID] = matrix.Vec2{}
	}
	axis := 0
	switch operation {
	case "left", "right", "centerX", "distributeX":
	case "bottom", "top", "centerY", "distributeY":
		axis = 1
	default:
		return nil, errors.New("unknown composition operation")
	}
	set := func(id string, amount matrix.Float) { var move matrix.Vec2; move[axis] = amount; result[id] = move }
	if operation == "distributeX" || operation == "distributeY" {
		if len(items) < 3 {
			return nil, errors.New("select at least three sprites to distribute")
		}
		sorted := slices.Clone(items)
		slices.SortStableFunc(sorted, func(a, b Item) int { return cmp.Compare(a.Bounds.Center()[axis], b.Bounds.Center()[axis]) })
		cursor := sorted[0].Bounds.Max[axis]
		space := sorted[len(sorted)-1].Bounds.Min[axis] - cursor
		middle := sorted[1 : len(sorted)-1]
		for _, item := range middle {
			space -= item.Bounds.Max[axis] - item.Bounds.Min[axis]
		}
		gap := space / matrix.Float(len(sorted)-1)
		for _, item := range middle {
			cursor += gap
			set(item.ID, cursor-item.Bounds.Min[axis])
			cursor += item.Bounds.Max[axis] - item.Bounds.Min[axis]
		}
		return result, nil
	}
	for _, item := range items {
		switch operation {
		case "left", "bottom":
			set(item.ID, bounds.Min[axis]-item.Bounds.Min[axis])
		case "right", "top":
			set(item.ID, bounds.Max[axis]-item.Bounds.Max[axis])
		default:
			set(item.ID, bounds.Center()[axis]-item.Bounds.Center()[axis])
		}
	}
	return result, nil
}

type Snapping struct {
	Edges, Centers, Camera, Grid, Rotation bool
	CameraBounds                           Box
	GridSize                               matrix.Vec2
	Degrees, Tolerance                     matrix.Float
	GuidesX, GuidesY                       []matrix.Float
}

// Match reports the adjustment and its guide on each axis.
type Match struct {
	Delta, Guide matrix.Vec2
	Active       [2]bool
}

func Snap(box Box, targets []Box, s Snapping) matrix.Vec2 { return MatchGuides(box, targets, s).Delta }

// MatchGuides chooses the closest enabled alignment independently on each
// axis. Grid rounds the lower-left corner even outside the magnetic radius.
// A zero-size box represents a single handle.
func MatchGuides(box Box, targets []Box, s Snapping) Match {
	var m Match
	for axis := range 2 {
		lo, hi, center := box.Min[axis], box.Max[axis], box.Center()[axis]
		consider := func(source, target matrix.Float) {
			delta := target - source
			if matrix.Abs(delta) <= s.Tolerance && (!m.Active[axis] || matrix.Abs(delta) < matrix.Abs(m.Delta[axis])) {
				m.Active[axis] = true
				m.Delta[axis] = delta
				m.Guide[axis] = target
			}
		}
		edge := func(value matrix.Float) { consider(lo, value); consider(hi, value) }
		guides := s.GuidesX
		if axis == 1 {
			guides = s.GuidesY
		}
		for _, guide := range guides {
			edge(guide)
			consider(center, guide)
		}
		if s.Camera && s.CameraBounds.Valid() {
			edge(s.CameraBounds.Min[axis])
			edge(s.CameraBounds.Max[axis])
			consider(center, s.CameraBounds.Center()[axis])
		}
		for _, other := range targets {
			if s.Edges {
				edge(other.Min[axis])
				edge(other.Max[axis])
			}
			if s.Centers {
				consider(center, other.Center()[axis])
			}
		}
		if step := s.GridSize[axis]; s.Grid && step > 0 && !matrix.IsInf(step, 0) && !m.Active[axis] {
			m.Active[axis] = true
			m.Guide[axis] = matrix.Round(lo/step) * step
			m.Delta[axis] = m.Guide[axis] - lo
		}
	}
	return m
}

func SnapRotation(angle matrix.Float, s Snapping) matrix.Float {
	if s.Rotation && s.Degrees > 0 && !matrix.IsInf(s.Degrees, 0) {
		return matrix.Round(angle/s.Degrees) * s.Degrees
	}
	return angle
}
