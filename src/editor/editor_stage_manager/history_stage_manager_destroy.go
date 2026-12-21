/******************************************************************************/
/* history_stage_manager_destroy.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	"kaijuengine.com/platform/profiler/tracing"
)

type objectDeleteHistory struct {
	m *StageManager
	// TODO:  Only add the root-most entities to this list
	entities []*StageEntity
	detached []silhouetteOwner
}

type silhouetteOwner struct {
	entity *StageEntity
	slot   int
	owner  engine.EntityId
}

// A surviving silhouette becomes standalone if its owner is removed. Keep
// the binding slot, since another edit may replace the component before undo.
func (h *objectDeleteHistory) planSilhouettes() error {
	deleted := make(map[engine.EntityId]bool, len(h.entities))
	for _, e := range h.entities {
		deleted[engine.EntityId(e.StageData.Description.Id)] = true
	}
	key := pod.QualifiedNameForLayout(data.NavigationSilhouette{})
	for _, e := range h.m.entities {
		if e.IsDeleted() || deleted[engine.EntityId(e.StageData.Description.Id)] {
			continue
		}
		for i, binding := range e.dataBindings {
			if binding.Gen.RegisterKey != key {
				continue
			}
			owner := entityIdFromBindingValue(binding.FieldValueByName("Owner"))
			if owner != "" && deleted[owner] {
				if e.IsLocked() {
					return fmt.Errorf("unlock navigation silhouette %q before deleting its owner", e.Name())
				}
				h.detached = append(h.detached, silhouetteOwner{e, i, owner})
			}
		}
	}
	return nil
}

func (link silhouetteOwner) set(owner engine.EntityId) {
	entries := link.entity.dataBindings
	if link.slot < len(entries) && entries[link.slot].Gen.RegisterKey == pod.QualifiedNameForLayout(data.NavigationSilhouette{}) {
		entries[link.slot].SetFieldByName("Owner", owner)
	}
}

func (h *objectDeleteHistory) Redo() {
	defer tracing.NewRegion("objectDeleteHistory.Redo").End()
	for _, link := range h.detached {
		link.set("")
	}
	for _, e := range h.entities {
		e.Deactivate()
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Deactivate()
		}
		if e.StageData.PickingShaderData != nil {
			e.StageData.PickingShaderData.Deactivate()
		}
		h.m.OnEntityDestroy.Execute(e)
		e.isDeleted = true
		if e.StageData.Bvh != nil {
			h.m.RemoveEntityBVH(e)
		}
	}
}

func (h *objectDeleteHistory) Undo() {
	defer tracing.NewRegion("objectDeleteHistory.Undo").End()
	for _, link := range h.detached {
		link.set(link.owner)
	}
	for _, e := range h.entities {
		e.Activate()
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Activate()
		}
		if e.StageData.PickingShaderData != nil {
			e.StageData.PickingShaderData.Activate()
		}
		h.m.OnEntitySpawn.Execute(e)
		e.isDeleted = false
		if e.StageData.Bvh != nil {
			h.m.AddBVH(e)
		}
	}
	for _, e := range h.entities {
		if e.Parent != nil {
			h.m.OnEntityChangedParent.Execute(e)
		}
	}
}

func (h *objectDeleteHistory) Delete() {}

func (h *objectDeleteHistory) Exit() {
	for _, e := range h.entities {
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Destroy()
		}
		if e.StageData.PickingShaderData != nil {
			e.StageData.PickingShaderData.Destroy()
		}
		h.m.host.DestroyEntity(&e.Entity)
	}
}
