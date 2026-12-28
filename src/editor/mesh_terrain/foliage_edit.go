// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type FoliageEdit struct {
	Rotation   *matrix.Vec3 `json:"rotation,omitempty"`
	Scale      *matrix.Vec3 `json:"scale,omitempty"`
	Offset     *matrix.Vec3 `json:"offset,omitempty"`
	Reset      []string     `json:"reset,omitempty"`
	Action     string       `json:"action"`
	Center     matrix.Vec3  `json:"center"`
	Radius     matrix.Float `json:"radius,omitempty"`
	Strength   matrix.Float `json:"strength,omitempty"`
	Candidates []uint64     `json:"candidates,omitempty"`
}

// FoliageModes lists the workspace tools in palette order. Selection modes
// belong to the live inspector and do not mutate the saved document.
func FoliageModes() []string {
	return []string{"scatter", "paint", "single", "select", "lasso", "move", "reapply", "erase", "fill", "deselect"}
}

// SpeciesAction keeps both authoring paths in agreement about duplication.
// The new species shares the named paint mask, but owns its pin history.
func (s *Session) SpeciesAction(index int, action string) error {
	return s.Edit(func(d *Document) error {
		if index < 0 || index >= len(d.Foliage) {
			return errors.New("select a foliage species first")
		}
		switch action {
		case "copy":
			dup := d.Foliage[index]
			if dup.Name == "" {
				dup.Name = dup.Mesh
			}
			dup.Name += " copy"
			dup.Seed++
			dup.Pins = slices.Clone(dup.Pins)
			dup.Overrides = cloneTransforms(dup.Overrides)
			d.Foliage = append(d.Foliage, dup)
		case "delete":
			d.Foliage = slices.Delete(d.Foliage, index, index+1)
		default:
			return fmt.Errorf("unknown species action %q", action)
		}
		return nil
	})
}

// SelectFoliage returns one nearest plant or all plants under a lasso brush.
func (s *Session) SelectFoliage(index int, center matrix.Vec3, radius matrix.Float, lasso bool) []uint64 {
	var ids []uint64
	limit := radius * radius
	for _, p := range s.Placements {
		if p.Species != index {
			continue
		}
		d := p.Position.SquareDistance(center)
		if d > limit {
			continue
		}
		if !lasso {
			limit = d
			ids = ids[:0]
		}
		ids = append(ids, p.Candidate)
	}
	return ids
}

// AllFoliageCandidates returns visible placements in the inspector order.
func (s *Session) AllFoliageCandidates(index int) []uint64 {
	ids := []uint64{}
	for _, p := range s.Placements {
		if p.Species == index {
			ids = append(ids, p.Candidate)
		}
	}
	return ids
}

// EditFoliage edits the species, with density paint stored in the same
// undoable layer stack as Attribute Paint. Pin and exclusion edits don't
// modify geometry, so they can reuse the evaluated surface.
func (s *Session) EditFoliage(index int, edit FoliageEdit) error {
	if edit.Action == "reset" && s.Stroking() {
		return errors.New("finish the active stroke before resetting pins")
	}
	if index < 0 || index >= len(s.Doc.Foliage) || (s.Doc.Foliage[index].Hidden && edit.Action != "reset" && edit.Action != "resetTransform") {
		return errors.New("select a visible foliage species")
	}
	if !validVector(edit.Center) || !validNumber(edit.Radius) || edit.Radius < 0 || !validNumber(edit.Strength) {
		return errors.New("invalid foliage edit")
	}
	if edit.Action != "transform" && (edit.Rotation != nil || edit.Scale != nil || edit.Offset != nil) || edit.Action != "resetTransform" && len(edit.Reset) != 0 {
		return errors.New("use transform or resetTransform for per-plant settings")
	}
	d := s.Doc
	d.Foliage = slices.Clone(d.Foliage)
	targets := s.foliageBrushTargets(index, edit)
	switch edit.Action {
	case "transform", "resetTransform":
		if s.Stroking() {
			return errors.New("finish the active foliage stroke first")
		}
		if err := s.editTransforms(&d.Foliage[index], index, edit); err != nil {
			return err
		}
	case "paint", "fill":
		return s.paintSpecies(d, targets, edit)
	case "single", "move", "erase", "reapply", "reset", "reattach", "snap":
		// All members of a brush group query the same surface.
		var tree *tinybvh.BVH
		snap := func(point matrix.Vec3, id uint64) (FoliagePin, error) {
			if tree == nil {
				var err error
				tree, err = tinybvh.New(s.Mesh.Positions, s.Mesh.Indices, tinybvh.Options{Builder: tinybvh.Quick})
				if err != nil {
					return FoliagePin{}, err
				}
			}
			pin, err := nearestPin(&s.Mesh, tree, point, id)
			if err == nil {
				pin.LastAnchor, pin.HasAnchor = pin.Anchor(&s.Mesh)
			}
			return pin, err
		}
		changed := false
		for _, i := range targets {
			f := &d.Foliage[i]
			f.Pins = slices.Clone(f.Pins)
			if err := s.editPins(f, i, edit, snap); err != nil {
				return err
			}
			f.cleanupTransforms(s.Placements, i, edit)
			if edit.Action == "reapply" && f.ReapplyDensity && len(edit.Candidates) == 0 {
				if err := s.reapplyDensity(f, i, edit, snap); err != nil {
					return err
				}
			}
			changed = changed || !slices.Equal(f.Pins, s.Doc.Foliage[i].Pins) || !slices.Equal(f.Overrides, s.Doc.Foliage[i].Overrides)
		}
		if !changed {
			return nil
		}
	default:
		return fmt.Errorf("unknown foliage action %q", edit.Action)
	}
	placements, err := Scatter(&s.Mesh, d.Foliage)
	if err != nil {
		return err
	}
	prior := s.current()
	s.Doc, s.Placements = d, placements
	s.record(prior)
	return nil
}

func (s *Session) editPins(f *Foliage, index int, edit FoliageEdit, snap func(matrix.Vec3, uint64) (FoliagePin, error)) error {
	if edit.Action == "single" || edit.Action == "reattach" {
		id := firstManualPlant + f.NextPin
		target := -1
		if edit.Action == "reattach" {
			if len(edit.Candidates) != 1 {
				return errors.New("reattach needs one pin ID")
			}
			id = edit.Candidates[0]
			target = slices.IndexFunc(f.Pins, func(p FoliagePin) bool { return p.Candidate == id && !p.Hidden })
			if target < 0 {
				return errors.New("choose a pin other than an exclusion")
			}
		}
		pin, err := snap(edit.Center, id)
		if err != nil {
			return err
		}
		if target >= 0 {
			f.Pins[target] = pin
			return nil
		}
		if f.SingleRadius > 0 {
			pos, normal, ok := pin.sample(&s.Mesh)
			if !ok {
				return errors.New("single foliage needs a valid surface")
			}
			normal = f.surfaceNormal(&s.Mesh, normal, pin.Corners, pin.Weights)
			pos.AddAssign(normal.Scale(f.offset(f.scatterSeed(), pin.Candidate)))
			for _, p := range s.Placements {
				if p.Species == index && pos.SquareDistance(p.Position) < f.SingleRadius*f.SingleRadius {
					return errors.New("another plant lies within the single placement radius")
				}
			}
		}
		f.NextPin++
		f.Pins = append(f.Pins, pin)
		return nil
	}
	selected := make(map[uint64]bool)
	for _, id := range edit.Candidates {
		selected[id] = true
	}
	if edit.Action == "snap" {
		if len(selected) == 0 || len(selected) != len(edit.Candidates) {
			return errors.New("select unique plant candidates to snap")
		}
		return s.snapFoliage(f, index, selected, snap)
	}
	// Reset targets the stored override directly. A detached pin, an
	// exclusion or a hidden species has no visible placement to select.
	if edit.Action == "reset" {
		if len(selected) == 0 || len(selected) != len(edit.Candidates) {
			return errors.New("reset needs unique pin candidate IDs")
		}
		before := len(f.Pins)
		f.Pins = slices.DeleteFunc(f.Pins, func(pin FoliagePin) bool { return selected[pin.Candidate] })
		if before-len(f.Pins) != len(selected) {
			return errors.New("foliage pins changed, inspect pins again")
		}
		return nil
	}
	if edit.Action == "reapply" {
		s.reapplyPins(f, edit, selected)
		return nil
	}
	if len(selected) == 0 {
		if edit.Action == "move" {
			return errors.New("select plants before moving")
		}
		if edit.Radius <= 0 {
			return errors.New("erase needs a radius or selection")
		}
		ids := s.SelectFoliage(index, edit.Center, edit.Radius, true)
		for _, id := range f.eraseCandidates(ids, edit.Radius) {
			selected[id] = true
		}
		if len(selected) == 0 {
			return nil
		}
	}
	var current []Placement
	var center matrix.Vec3
	for _, p := range s.Placements {
		if p.Species == index && selected[p.Candidate] {
			if tr, ok := f.Transform(p.Candidate); ok && tr.Offset != nil {
				p.Position = p.Position.Subtract(*tr.Offset)
			}
			current = append(current, p)
			center.AddAssign(p.Position)
		}
	}
	if len(current) != len(selected) {
		return errors.New("foliage selection changed, select plants again")
	}
	delta := edit.Center.Subtract(center.Shrink(matrix.Float(len(current))))
	f.Pins = slices.DeleteFunc(f.Pins, func(pin FoliagePin) bool { return selected[pin.Candidate] })
	for _, p := range current {
		if edit.Action == "erase" && p.Candidate >= firstManualPlant {
			continue
		}
		target := p.Position
		if edit.Action == "move" {
			target.AddAssign(delta)
		}
		pin, err := snap(target, p.Candidate)
		if err != nil {
			return err
		}
		pin.Hidden = edit.Action == "erase"
		f.Pins = append(f.Pins, pin)
	}
	return nil
}
