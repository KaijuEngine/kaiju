package editor_stage_manager

import (
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
)

type RefreshedBinding struct {
	Entity   *StageEntity
	Entry    *entity_data_binding.EntityDataEntry
	Resolved bool // Previously missing or incompatible. Attach its preview.
}

// RefreshBindings runs on the editor thread after discovery. Keep each
// instance in place, including repeated components and undoable deletions.
// Do not interrupt a stage restore or move the undo cursor.
func (m *StageManager) RefreshBindings(catalog []codegen.GeneratedType) []RefreshedBinding {
	if m.CheckStageReady() != nil {
		return nil
	}
	lookup := catalogLookup(catalog)
	var changed []RefreshedBinding
	clean := false
	for _, e := range m.entities {
		for _, entry := range e.dataBindings {
			next := *entry
			if !next.Refresh(lookup) {
				continue
			}
			// Only digest the Stage if a schema actually changed. On a clean
			// Stage, new defaults should behave as if the Stage just opened.
			if len(changed) == 0 {
				clean = !m.HasUnsavedContent()
			}
			changed = append(changed, RefreshedBinding{e, entry, entry.BoundData == nil})
			*entry = next
		}
	}
	if clean {
		m.MarkContentSaved()
	}
	return changed
}
