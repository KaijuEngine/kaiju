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

// EditFoliage edits the species, with density paint stored in the same
// undoable layer stack as Attribute Paint. Pin and exclusion edits don't
// modify geometry, so they can reuse the evaluated surface.
func (s *Session) EditFoliage(index int, edit FoliageEdit) error {
	if edit.Action == "reset" && s.Stroking() {
		return errors.New("finish the active stroke before resetting pins")
	}
	if index < 0 || index >= len(s.Doc.Foliage) || (s.Doc.Foliage[index].Hidden && edit.Action != "reset") {
		return errors.New("select a visible foliage species")
	}
	if !validVector(edit.Center) || !validNumber(edit.Radius) || edit.Radius < 0 || !validNumber(edit.Strength) {
		return errors.New("invalid foliage edit")
	}
	d := s.Doc
	d.Foliage = slices.Clone(d.Foliage)
	f := &d.Foliage[index]
	f.Pins = slices.Clone(f.Pins)
	switch edit.Action {
	case "paint", "fill":
		refs := layerRefs(&d)
		if s.Active < 0 || s.Active >= len(refs) || refs[s.Active].hidden || refs[s.Active].locked {
			return errors.New("choose a visible, unlocked layer for density paint")
		}
		if f.Mask == "" {
			for i := 1; ; i++ {
				channel := fmt.Sprintf("Foliage%d", i)
				if _, exists := s.Mesh.Weights[channel]; !exists && !slices.ContainsFunc(d.Foliage, func(other Foliage) bool { return other.Mask == channel }) {
					f.Mask = channel
					break
				}
			}
		}
		if f.Density == 0 {
			f.Density = 1
		}
		op := Operation{Tool: "paint", Channel: f.Mask, Center: edit.Center, Radius: edit.Radius, Falloff: .5, Value: 1, Strength: matrix.Abs(edit.Strength)}
		if edit.Strength < 0 {
			op.Value = 0
		}
		if edit.Strength == 0 {
			op.Strength = 1
		}
		if edit.Action == "paint" && f.Mask == s.Doc.Foliage[index].Mask && f.Density == s.Doc.Foliage[index].Density {
			// Once the species has a mask, ordinary brush updates can use
			// the incremental path instead of replaying every earlier stroke.
			return s.Apply(op)
		}
		if edit.Action == "fill" {
			op.Tool = "attribute"
			f.Pins = slices.DeleteFunc(f.Pins, func(pin FoliagePin) bool { return pin.Hidden })
		}
		d.Layers = cloneLayers(d.Layers, false)
		l := layerRefs(&d)[s.Active].layer
		l.Operations = append(l.Operations, op)
		return s.replace(d, s.Active)
	case "single", "move", "erase", "reapply", "reset":
		if err := s.editPins(f, index, edit); err != nil {
			return err
		}
		if slices.Equal(f.Pins, s.Doc.Foliage[index].Pins) {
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

func (s *Session) editPins(f *Foliage, index int, edit FoliageEdit) error {
	if edit.Action == "single" {
		tree, err := tinybvh.New(s.Mesh.Positions, s.Mesh.Indices, tinybvh.Options{Builder: tinybvh.Quick})
		if err != nil {
			return err
		}
		pin, err := nearestPin(&s.Mesh, tree, edit.Center, firstManualPlant+f.NextPin)
		if err != nil {
			return err
		}
		f.NextPin++
		f.Pins = append(f.Pins, pin)
		return nil
	}
	selected := make(map[uint64]bool)
	for _, id := range edit.Candidates {
		selected[id] = true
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
		f.Pins = slices.DeleteFunc(f.Pins, func(pin FoliagePin) bool {
			if pin.Candidate >= firstManualPlant {
				return false
			}
			if len(selected) > 0 {
				return selected[pin.Candidate]
			}
			p, _, ok := pin.sample(&s.Mesh)
			return edit.Radius == 0 || ok && p.Distance(edit.Center) <= edit.Radius
		})
		return nil
	}
	if len(selected) == 0 {
		if edit.Action == "move" {
			return errors.New("select plants before moving")
		}
		if edit.Radius <= 0 {
			return errors.New("erase needs a radius or selection")
		}
		for _, id := range s.SelectFoliage(index, edit.Center, edit.Radius, true) {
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
			current = append(current, p)
			center.AddAssign(p.Position)
		}
	}
	if len(current) != len(selected) {
		return errors.New("foliage selection changed, select plants again")
	}
	delta := edit.Center.Subtract(center.Shrink(matrix.Float(len(current))))
	f.Pins = slices.DeleteFunc(f.Pins, func(pin FoliagePin) bool { return selected[pin.Candidate] })
	tree, err := tinybvh.New(s.Mesh.Positions, s.Mesh.Indices, tinybvh.Options{Builder: tinybvh.Quick})
	if err != nil {
		return err
	}
	for _, p := range current {
		if edit.Action == "erase" && p.Candidate >= firstManualPlant {
			continue
		}
		target := p.Position
		if edit.Action == "move" {
			target.AddAssign(delta)
		}
		pin, err := nearestPin(&s.Mesh, tree, target, p.Candidate)
		if err != nil {
			return err
		}
		pin.Hidden = edit.Action == "erase"
		f.Pins = append(f.Pins, pin)
	}
	return nil
}
