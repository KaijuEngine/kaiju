// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

func IsSectionEdit(tool string) bool {
	return tool == "split" || tool == "merge" || tool == "resection"
}

func (e ElementEdit) checkSectionSelection(tool string, faces int) error {
	if len(e.Vertices) > 0 || e.Action != "" || e.Pivot != nil || e.Amount != 0 || e.Geometry {
		return errors.New("section edits accept only face or group IDs")
	}
	ids, kind, limit := e.Groups, "group", MaxTriangles+1
	if tool == "split" {
		if len(e.Groups) > 0 || len(e.Faces) == 0 || len(e.Faces) > faces {
			return errors.New("select faces to split")
		}
		ids, kind, limit = e.Faces, "face", faces
	} else if len(e.Faces) > 0 || len(e.Groups) == 0 || len(e.Groups) > MaxSections {
		return errors.New("select groups to edit sections")
	} else if tool == "merge" && len(e.Groups) < 2 {
		return errors.New("select at least two groups to merge")
	}
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id < 1 || id > limit || seen[id] {
			return fmt.Errorf("invalid or repeated %s ID %d", kind, id)
		}
		seen[id] = true
	}
	return nil
}

// ValidateSelection checks an operation against its input, before preview or
// replay. Group selection stores section IDs so a change in triangle order
// cannot silently move an edit to another group.
func (op Operation) ValidateSelection(m *Mesh) error {
	if op.Selection == nil {
		return nil
	}
	if !IsSectionEdit(op.Tool) {
		_, _, _, err := op.Selection.ElementFrame(m)
		return err
	}
	if err := op.Selection.checkSectionSelection(op.Tool, len(m.Indices)/3); err != nil {
		return err
	}
	if op.Tool == "split" {
		return nil
	}
	if op.Source != nil || op.Tool == "merge" && op.Mode != "" && op.Mode != "merge" && op.Mode != "weld" {
		return errors.New("clear the group selection before using a source or pair mode")
	}
	available := map[int]bool{}
	if len(m.Sections) == 0 && len(m.Indices) > 0 {
		available[0] = true
	}
	for _, id := range m.Sections {
		available[id] = true
	}
	for _, id := range op.Selection.Groups {
		if !available[id-1] {
			return fmt.Errorf("group %d no longer exists", id)
		}
	}
	return nil
}

func applySectionSelection(m *Mesh, op Operation) error {
	if err := op.ValidateSelection(m); err != nil {
		return err
	}
	if op.Tool == "split" {
		if len(op.Selection.Faces) == len(m.Indices)/3 {
			return nil
		}
		if len(m.Sections) == 0 {
			m.Sections = make([]int, len(m.Indices)/3)
		}
		id := op.Section
		if id == 0 {
			id = nextSection(m)
			if id > MaxTriangles {
				used := map[int]bool{}
				for _, section := range m.Sections {
					used[section] = true
				}
				id = 1
				for used[id] {
					id++
				}
			}
		}
		if id < 0 || id > MaxTriangles {
			return fmt.Errorf("invalid section ID %d", id)
		}
		for _, face := range op.Selection.Faces {
			m.Sections[face-1] = id
		}
		return nil
	}
	if len(m.Sections) == 0 {
		m.Sections = make([]int, len(m.Indices)/3)
	}
	selected := make(map[int]bool, len(op.Selection.Groups))
	for _, id := range op.Selection.Groups {
		selected[id-1] = true
	}
	if op.Mode == "weld" || op.Tool == "resection" && op.WeldEdges {
		if err := weldSelectedBorders(m, op.Value, -1, -1, selected); err != nil {
			return err
		}
	}
	if op.Tool == "merge" {
		for i, id := range m.Sections {
			if selected[id] {
				m.Sections[i] = op.Selection.Groups[0] - 1
			}
		}
		return nil
	}
	return resectionSelected(m, op, selected)
}

func resectionSelected(m *Mesh, op Operation, selected map[int]bool) error {
	// Only the selected geometry defines the grid bounds. The scratch mesh
	// needs positions and indices, never a duplicate of every paint channel.
	var indices []uint32
	occupied := map[int]bool{}
	for i, id := range m.Sections {
		if selected[id] {
			indices = append(indices, m.Indices[i*3:i*3+3]...)
		} else {
			occupied[id] = true
		}
	}
	part := compactMesh(&Mesh{Positions: m.Positions}, indices)
	if err := partitionMesh(&part, op); err != nil {
		return err
	}
	// Reuse the selected IDs in grid order, skipping empty cells. Additional
	// cells take unoccupied IDs. Preserve the original triangle order.
	remap := map[int]int{}
	for _, id := range part.Sections {
		remap[id] = 0
	}
	if len(remap)+len(occupied) > MaxSections {
		return fmt.Errorf("resection exceeds %d sections", MaxSections)
	}
	reuse := slices.Sorted(maps.Keys(selected))
	next := 0
	for i, cell := range slices.Sorted(maps.Keys(remap)) {
		if i < len(reuse) {
			remap[cell] = reuse[i]
			continue
		}
		for occupied[next] || selected[next] {
			next++
		}
		remap[cell] = next
		next++
	}
	j := 0
	for i, id := range m.Sections {
		if selected[id] {
			m.Sections[i] = remap[part.Sections[j]]
			j++
		}
	}
	return nil
}
