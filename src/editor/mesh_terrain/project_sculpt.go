package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// A hidden root is a reusable brush source. Its children retain their own
// visibility, priority, opacity, blend and mask. Only sculpt and paint edits
// are allowed so links cannot recurse or reorder the projection triangles.
func (checked sourceChecks) projectSculptLayer(m, before *Mesh, op Operation) error {
	var found *Layer
	var visit func([]Layer, int, bool) error
	visit = func(layers []Layer, depth int, validate bool) error {
		if depth > 32 {
			return fmt.Errorf("too many nested sculpt layers")
		}
		for i := range layers {
			l := &layers[i]
			if validate {
				for _, edit := range l.Operations {
					group := toolGroup(edit.Tool)
					if group != "Sculpt" && group != "Paint" {
						return fmt.Errorf("brush source layer %q must contain only sculpt and paint operations", l.Name)
					}
				}
			} else if l.Name == op.SculptLayer {
				if found != nil {
					return fmt.Errorf("ambiguous brush source layer %q", l.Name)
				}
				found = l
			}
			if err := visit(l.Children, depth+1, validate); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(checked.sculptLayers, 0, false); err != nil {
		return err
	}
	if found == nil {
		return fmt.Errorf("missing brush source layer %q", op.SculptLayer)
	}
	layers := []Layer{*found}
	layers[0].Hidden = false
	if err := visit(layers, 0, true); err != nil {
		return err
	}
	input := op.Source
	if input == nil {
		input = m
	}
	sculpt := input.Clone()
	sculpt.RecalculateNormals()
	// Keep source channels and profiling out of the surrounding terrain.
	isolated := sourceChecks{hiddenChannels: make(map[string]bool), meshes: checked.meshes, rasters: checked.rasters}
	if err := isolated.evaluateLayers(&sculpt, layers, 0, true); err != nil {
		return err
	}
	if len(sculpt.Positions) != len(input.Positions) || !slices.Equal(input.Indices, sculpt.Indices) {
		return fmt.Errorf("brush source must retain the original topology")
	}
	if op.DiscardUntouched {
		indices := sculpt.Indices[:0]
		for i := 0; i < len(sculpt.Indices); i += 3 {
			tri := sculpt.Indices[i : i+3]
			for _, id := range tri {
				if sculpt.Positions[id] != input.Positions[id] {
					indices = append(indices, tri...)
					break
				}
			}
		}
		if len(indices) == 0 {
			checked.recordHidden(op)
			return nil
		}
		sculpt.Indices, sculpt.Sections = indices, nil
	}
	op.Source = &sculpt
	return applyOperation(m, before, op)
}

// Breadth-first search counts topological rings from open source edges.
// Closed shells have no fade and interior vertices saturate at full weight.
func projectionFade(m *Mesh, rings int) []matrix.Float {
	if rings == 0 {
		return nil
	}
	borders := borderEdges(m)
	if len(borders) == 0 {
		return nil
	}
	weight := make([]matrix.Float, len(m.Positions))
	start := make([]int, len(weight)+1)
	for _, id := range m.Indices {
		start[id] += 2
	}
	for i := range weight {
		start[i+1] += start[i]
		weight[i] = 1
	}
	neighbors := make([]uint32, len(m.Indices)*2)
	for i, a := range m.Indices {
		start[a] -= 2
		neighbors[start[a]], neighbors[start[a]+1] = m.Indices[i-i%3+(i+1)%3], m.Indices[i-i%3+(i+2)%3]
	}
	var queue []uint32
	for _, edge := range borders {
		for _, id := range []uint32{edge.a, edge.b} {
			if weight[id] != 0 {
				weight[id] = 0
				queue = append(queue, id)
			}
		}
	}
	for i := 0; i < len(queue); i++ {
		a := queue[i]
		w := weight[a] + 1/matrix.Float(rings)
		if w >= 1 {
			continue
		}
		for _, id := range neighbors[start[a]:start[a+1]] {
			if weight[id] == 1 {
				weight[id] = w
				queue = append(queue, id)
			}
		}
	}
	return weight
}
