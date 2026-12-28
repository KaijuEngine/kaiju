// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"cmp"
	"errors"
	"slices"

	"kaijuengine.com/matrix"
)

// FoliageTransform stores only explicitly edited fields. A procedural
// candidate keeps following its distribution and a pin keeps its anchor.
type FoliageTransform struct {
	Candidate uint64       `json:"candidate"`
	Rotation  *matrix.Vec3 `json:"rotation,omitempty"`
	Scale     *matrix.Vec3 `json:"scale,omitempty"`
	Offset    *matrix.Vec3 `json:"offset,omitempty"`
}

func cloneTransforms(rows []FoliageTransform) []FoliageTransform {
	out := slices.Clone(rows)
	for i, v := range rows {
		out[i].Rotation = clonePtr(v.Rotation)
		out[i].Scale = clonePtr(v.Scale)
		out[i].Offset = clonePtr(v.Offset)
	}
	return out
}

func (tr FoliageTransform) empty() bool {
	return tr.Rotation == nil && tr.Scale == nil && tr.Offset == nil
}

func (f *Foliage) validateOverrides() error {
	if len(f.Overrides) > 100000 {
		return errors.New("too many plant transform overrides")
	}
	for i, tr := range f.Overrides {
		if tr.empty() || tr.Candidate >= firstManualPlant+f.NextPin || i > 0 && tr.Candidate <= f.Overrides[i-1].Candidate {
			return errors.New("invalid or unordered plant transform override")
		}
		if tr.Rotation != nil && !validVector(*tr.Rotation) || tr.Offset != nil && !validVector(*tr.Offset) {
			return errors.New("enter finite XYZ coordinates")
		}
		if v := tr.Scale; v != nil && (!validVector(*v) || min(v[0], v[1], v[2]) <= 0) {
			return errors.New("plant scale must be positive on all axes")
		}
	}
	return nil
}

// Transform looks up the stored override for an instance, if any.
func (f *Foliage) Transform(id uint64) (FoliageTransform, bool) {
	if len(f.Overrides) > 0 {
		i, ok := slices.BinarySearchFunc(f.Overrides, id, func(v FoliageTransform, key uint64) int { return cmp.Compare(v.Candidate, key) })
		if ok {
			return f.Overrides[i], true
		}
	}
	return FoliageTransform{Candidate: id}, false
}

func (tr *FoliageTransform) clear(rotation, scale, offset bool) {
	if rotation {
		tr.Rotation = nil
	}
	if scale {
		tr.Scale = nil
	}
	if offset {
		tr.Offset = nil
	}
}

func (s *Session) editTransforms(f *Foliage, index int, edit FoliageEdit) error {
	reset := edit.Action == "resetTransform"
	if !reset && edit.Rotation == nil && edit.Scale == nil && edit.Offset == nil {
		return errors.New("provide rotation, scale or offset")
	}
	for _, name := range edit.Reset {
		if name != "rotation" && name != "scale" && name != "offset" {
			return errors.New("reset accepts rotation, scale or offset")
		}
	}
	ids := make(map[uint64]bool, len(edit.Candidates))
	for _, id := range edit.Candidates {
		ids[id] = true
	}
	if len(ids) == 0 || len(ids) != len(edit.Candidates) {
		return errors.New("select unique plant candidates")
	}
	if !reset {
		count := 0
		for _, p := range s.Placements {
			if p.Species == index && ids[p.Candidate] {
				count++
			}
		}
		if count != len(ids) {
			return errors.New("plant selection changed, select visible plants again")
		}
	}
	out := make([]FoliageTransform, 0, len(f.Overrides)+len(ids))
	for _, tr := range f.Overrides {
		if !ids[tr.Candidate] {
			out = append(out, tr)
		}
	}
	for id := range ids {
		tr, ok := f.Transform(id)
		if reset {
			if !ok {
				return errors.New("choose a plant with transform overrides")
			}
			all := len(edit.Reset) == 0
			tr.clear(all || slices.Contains(edit.Reset, "rotation"), all || slices.Contains(edit.Reset, "scale"), all || slices.Contains(edit.Reset, "offset"))
		} else {
			if edit.Rotation != nil {
				tr.Rotation = clonePtr(edit.Rotation)
			}
			if edit.Scale != nil {
				tr.Scale = clonePtr(edit.Scale)
			}
			if edit.Offset != nil {
				tr.Offset = clonePtr(edit.Offset)
			}
		}
		if !tr.empty() {
			out = append(out, tr)
		}
	}
	slices.SortFunc(out, func(a, b FoliageTransform) int { return cmp.Compare(a.Candidate, b.Candidate) })
	f.Overrides = out
	return nil
}

func (f *Foliage) cleanupTransforms(placements []Placement, index int, edit FoliageEdit) {
	if len(f.Overrides) == 0 {
		return
	}
	reapply := edit.Action == "reapply" && (f.ReapplyRotation || f.ReapplyScale || f.ReapplyOffset)
	if !reapply && edit.Action != "erase" && edit.Action != "reset" {
		return
	}
	selected := make(map[uint64]bool)
	if reapply {
		for _, id := range edit.Candidates {
			selected[id] = true
		}
		if len(edit.Candidates) == 0 {
			for _, p := range placements {
				if p.Species == index && (edit.Radius == 0 || p.Position.Distance(edit.Center) <= edit.Radius) {
					selected[p.Candidate] = true
				}
			}
		}
	} else {
		for _, pin := range f.Pins {
			if pin.Manual() {
				selected[pin.Candidate] = true
			}
		}
	}
	out := make([]FoliageTransform, 0, len(f.Overrides))
	for _, tr := range f.Overrides {
		if reapply && selected[tr.Candidate] {
			tr.clear(f.ReapplyRotation, f.ReapplyScale, f.ReapplyOffset)
		}
		if !reapply && tr.Candidate >= firstManualPlant && !selected[tr.Candidate] {
			continue
		}
		if !tr.empty() {
			out = append(out, tr)
		}
	}
	f.Overrides = out
}
