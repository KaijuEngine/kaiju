package mesh_terrain_workspace

import (
	"fmt"
	"reflect"

	terrain "kaijuengine.com/editor/mesh_terrain"
)

// Describe one visible setting without claiming it is the entire change.
// Source buffers, strokes and foliage pins can be large and are never scanned.
func proposalSummary(current, draft *terrain.Session) string {
	before, after := current.Layers(), draft.Layers()
	const note = ". Controls show current values."
	summary := fmt.Sprintf("AI proposal · %d layers, %d faces, %d plants", len(after), len(draft.Mesh.Indices)/3, len(draft.Placements))
	if len(before) != len(after) {
		return fmt.Sprintf("AI proposal · Layers %d to %d, faces %d to %d", len(before), len(after), len(current.Mesh.Indices)/3, len(draft.Mesh.Indices)/3) + note
	}
	// Keep UI work bounded even for documents with thousands of brush stamps.
	budget := 2048
	for i, layer := range after {
		old := before[i]
		if old.Name != layer.Name || len(old.Children) != len(layer.Children) {
			return summary + note
		}
		if len(old.Operations) != len(layer.Operations) {
			return fmt.Sprintf("%s · Operations %d to %d", layer.Name, len(old.Operations), len(layer.Operations)) + note
		}
		if change := settingChange(old, layer, layerFields); change != "" {
			return layer.Name + " · " + change + note
		}
		for j, op := range layer.Operations {
			if budget == 0 {
				return summary + note
			}
			budget--
			prev := old.Operations[j]
			if prev.Label != op.Label || prev.Tool != op.Tool {
				return summary + note
			}
			prev.Source, prev.Raster, prev.Points = nil, nil, nil
			op.Source, op.Raster, op.Points = nil, nil, nil
			if reflect.DeepEqual(prev, op) {
				continue
			}
			if change := settingChange(&prev, &op, toolFields); change != "" {
				name := op.Label
				if name == "" {
					name = fmt.Sprintf("%s · %s #%d", layer.Name, tool(op.Tool).Name, j+1)
				}
				return name + " · " + change + note
			}
		}
	}
	return summary + note
}

func settingChange(before, after any, fields []field) string {
	for _, f := range fields {
		a, b := fieldValue(before, f.ID), fieldValue(after, f.ID)
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			from, to := fieldText(a), fieldText(b)
			if from != "" && to != "" {
				return fmt.Sprintf("%s %s to %s", f.Label, from, to)
			}
		}
	}
	return ""
}
