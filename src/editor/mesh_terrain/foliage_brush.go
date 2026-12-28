// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// IDs are scoped to a species. Explicit selections, pin edits and moves
// must never leak into another species sharing the same candidate numbers.
func (s *Session) foliageBrushTargets(index int, edit FoliageEdit) []int {
	active := &s.Doc.Foliage[index]
	if active.BrushGroup == "" || len(edit.Candidates) > 0 || edit.Action == "move" || edit.Action == "reset" || edit.Action == "reattach" {
		return []int{index}
	}
	var indices []int
	var total uint64
	for i, f := range s.Doc.Foliage {
		if !f.Hidden && f.BrushGroup == active.BrushGroup {
			indices = append(indices, i)
			total += f.NextPin
		}
	}
	// Count authored singles, including erased ones. The next species
	// remains reproducible after undo, save/reopen and scripted edits.
	if edit.Action == "single" && active.SingleMode == "cycle" {
		return []int{indices[total%uint64(len(indices))]}
	}
	return indices
}

// A group stamp is one undo event. Several species may deliberately share
// a density channel, in which case a single paint operation serves them all.
func (s *Session) paintSpecies(d Document, targets []int, edit FoliageEdit) error {
	refs := layerRefs(&d)
	if s.Active < 0 || s.Active >= len(refs) || refs[s.Active].hidden || refs[s.Active].locked {
		return errors.New("choose a visible, unlocked layer for density paint")
	}
	if edit.Action == "paint" && edit.Radius <= 0 {
		return errors.New("density paint needs a positive radius")
	}
	seen := make(map[string]bool)
	var ops []Operation
	updated := false
	for _, index := range targets {
		f := &d.Foliage[index]
		if f.Mask == "" {
			for i := 1; ; i++ {
				channel := fmt.Sprintf("Foliage%d", i)
				if _, exists := s.Mesh.Weights[channel]; !exists && !slices.ContainsFunc(d.Foliage, func(other Foliage) bool { return other.Mask == channel || other.ExcludeMask == channel }) {
					f.Mask = channel
					updated = true
					break
				}
			}
		}
		if f.Density == 0 {
			f.Density = 1
			updated = true
		}
		if edit.Action == "fill" && edit.Strength >= 0 {
			f.Pins = slices.DeleteFunc(slices.Clone(f.Pins), func(pin FoliagePin) bool { return pin.Hidden })
		}
		if seen[f.Mask] {
			continue
		}
		seen[f.Mask] = true
		op := Operation{Tool: "paint", Channel: f.Mask, Center: edit.Center, Radius: edit.Radius, Falloff: .5, Value: 1, Strength: matrix.Abs(edit.Strength)}
		if edit.Strength < 0 {
			op.Value = 0
		}
		if edit.Strength == 0 {
			op.Strength = 1
		}
		if edit.Action == "fill" {
			op.Tool = "attribute"
		}
		ops = append(ops, op)
	}
	if edit.Action == "paint" && len(ops) == 1 && !updated {
		return s.Apply(ops[0])
	}
	d.Layers = cloneLayers(d.Layers, false)
	l := layerRefs(&d)[s.Active].layer
	l.Operations = append(l.Operations, ops...)
	return s.replace(d, s.Active)
}

// Reapply selectively restores procedural overrides and rechecks pins.
// Failed pins remain editable so a later pass can bring them back.
func (s *Session) reapplyPins(f *Foliage, edit FoliageEdit, selected map[uint64]bool) {
	rules := f.defaults()
	filters := rules.colorFilters()
	seed := rules.scatterSeed()
	check := rules.ReapplyHeight || rules.ReapplySlope || rules.ReapplyMask || rules.ReapplyColor || rules.ReapplySpacing
	restore := !check && !rules.ReapplyDensity && !rules.ReapplyMoves && !rules.ReapplyExclusions && !rules.ReapplyScale && !rules.ReapplyRotation && !rules.ReapplyOffset
	grid := make(foliageGrid)
	within := func(pin FoliagePin, p matrix.Vec3, attached bool) bool {
		if len(selected) > 0 {
			return selected[pin.Candidate]
		}
		return edit.Radius == 0 || attached && p.SquareDistance(edit.Center) <= edit.Radius*edit.Radius
	}
	placed := func(pin FoliagePin, p, n matrix.Vec3) matrix.Vec3 {
		return p.Add(rules.surfaceNormal(&s.Mesh, n, pin.Corners, pin.Weights).Scale(rules.offset(seed, pin.Candidate)))
	}
	spacing := rules.ReapplySpacing && rules.Spacing > 0
	if spacing {
		for _, pin := range f.Pins {
			p, n, ok := pin.sample(&s.Mesh)
			if ok && !pin.Hidden && !pin.Suppressed && !within(pin, p, true) {
				grid.reserve(placed(pin, p, n), rules.Spacing)
			}
		}
	}
	kept := f.Pins[:0]
	for _, pin := range f.Pins {
		p, n, ok := pin.sample(&s.Mesh)
		if within(pin, p, ok) {
			if !pin.Manual() && (restore || pin.Hidden && rules.ReapplyExclusions || !pin.Hidden && rules.ReapplyMoves) {
				continue
			}
			if restore {
				pin.Suppressed = false
			}
			if ok && !pin.Hidden && check {
				pin.Suppressed = rules.ReapplyHeight && (p.Y() < rules.MinHeight || p.Y() > rules.MaxHeight) ||
					rules.ReapplySlope && (n.Y() < matrix.Cos(matrix.Deg2Rad(rules.MaxSlope))-matrix.FloatEpsilon || n.Y() > matrix.Cos(matrix.Deg2Rad(rules.MinSlope))+matrix.FloatEpsilon) ||
					rules.ReapplyColor && !filters.accepts(&s.Mesh, pin.Corners, pin.Weights) ||
					rules.ReapplyMask && !rules.acceptsPinWeight(&s.Mesh, pin) ||
					spacing && !grid.insert(placed(pin, p, n), rules.Spacing)
			}
		}
		kept = append(kept, pin)
	}
	f.Pins = kept
}

func (f *Foliage) acceptsPinWeight(m *Mesh, pin FoliagePin) bool {
	weight := func(name string) matrix.Float {
		channel := m.Weights[name]
		if len(channel) == 0 {
			return 0
		}
		a, b, c := channel[pin.Corners[0]], channel[pin.Corners[1]], channel[pin.Corners[2]]
		return a + (b-a)*pin.Weights[1] + (c-a)*pin.Weights[2]
	}
	if f.Mask != "" {
		v := weight(f.Mask)
		if v <= 0 || v < f.MinWeight {
			return false
		}
	}
	return f.ExcludeMask == "" || weight(f.ExcludeMask) <= f.ExcludeWeight
}
