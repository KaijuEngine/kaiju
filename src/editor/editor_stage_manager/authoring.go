package editor_stage_manager

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/stages"
)

// BindingReplacement reports a whole binding list published by ApplyStage
// or its history. Renderers need the old entries to retire their previews.
type BindingReplacement struct {
	Entity   *StageEntity
	Previous []*entity_data_binding.EntityDataEntry
}

// Snapshot uses the exact same description that SaveStage serializes. The
// caller must clone before passing this data to another goroutine.
func (m *StageManager) Snapshot() stages.Stage { return m.toStage() }

// ApplyStage updates only the changed objects. Replacing the entire stage
// would invalidate references held by the editor's existing undo history.
// The caller owns the outer history transaction and rolls back on failure.
func (m *StageManager) ApplyStage(p *project.Project, s stages.Stage) error {
	return m.ApplyStageContext(context.Background(), p, s, new(StageImport))
}

// ApplyStageContext checks for cancellation between edits. As with ApplyStage
// the caller must roll back the history transaction on any error.
func (m *StageManager) ApplyStageContext(ctx context.Context, p *project.Project, s stages.Stage, models *StageImport) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.CheckStageReady(); err != nil {
		return err
	}
	if s.Id != m.stageId {
		return errors.New("active stage has changed")
	}
	old := map[string]*StageEntity{}
	for _, e := range m.List() {
		old[e.StageData.Description.Id] = e
	}
	var apply func([]stages.EntityDescription, *StageEntity) error
	apply = func(list []stages.EntityDescription, parent *StageEntity) error {
		for _, d := range list {
			if err := ctx.Err(); err != nil {
				return err
			}
			kids := d.Children
			d.Children = nil
			e := old[d.Id]
			delete(old, d.Id)
			if e == nil {
				hadMesh := d.Mesh != ""
				var err error
				e, err = m.importEntity(m.host, p, parent, &d, models)
				if err != nil {
					return err
				}
				if hadMesh && e.StageData.Mesh == nil {
					return fmt.Errorf("mesh unavailable for %s", e.Name())
				}
				// OnEntitySpawn runs before the bindings and transform are ready.
				if len(e.dataBindings) > 0 {
					m.OnBindingsReplaced.Execute(BindingReplacement{Entity: e})
				}
			} else {
				prev := e.StageData.Description
				prev.RawDataBinding = nil
				prev.Children = nil
				prevParent := EntityToStageEntity(e.Parent)
				if parent != prevParent || !reflect.DeepEqual(prev, d) {
					change := &descriptionChange{m: m, e: e, project: p, prev: prev, next: d, prevParent: prevParent, nextParent: parent}
					m.history.Add(change)
					if err := change.set(d, parent, models); err != nil {
						return err
					}
				}
			}
			if err := apply(kids, e); err != nil {
				return err
			}
		}
		return nil
	}
	if err := apply(s.Entities, nil); err != nil {
		return err
	}
	if len(old) > 0 {
		deleted := &objectDeleteHistory{m: m}
		for _, e := range m.List() {
			if err := ctx.Err(); err != nil {
				return err
			}
			if old[e.StageData.Description.Id] != nil {
				if m.IsSelected(e) {
					m.DeselectEntity(e)
				}
				deleted.entities = append(deleted.entities, e)
			}
		}
		m.history.Add(deleted)
		deleted.Redo()
	}
	return ctx.Err()
}

type descriptionChange struct {
	m                      *StageManager
	e                      *StageEntity
	project                *project.Project
	prev, next             stages.EntityDescription
	prevParent, nextParent *StageEntity
}

func (c *descriptionChange) Delete() {}
func (c *descriptionChange) Exit()   {}
func (c *descriptionChange) Undo()   { c.set(c.prev, c.prevParent, new(StageImport)) }
func (c *descriptionChange) Redo()   { c.set(c.next, c.nextParent, new(StageImport)) }
func (c *descriptionChange) set(d stages.EntityDescription, parent *StageEntity, models *StageImport) error {
	e, m := c.e, c.m
	from := e.StageData.Description
	if EntityToStageEntity(e.Parent) != parent {
		if parent == nil {
			e.SetParent(nil)
		} else {
			e.SetParent(&parent.Entity)
		}
	}
	e.SetName(d.Name)
	e.Transform.SetPosition(d.Position)
	e.Transform.SetRotation(d.Rotation)
	e.Transform.SetScale(d.Scale)
	e.StageData.Description = d
	if !reflect.DeepEqual(from.DataBinding, d.DataBinding) {
		previous := e.dataBindings
		e.loadDataBindings(c.project, d.DataBinding)
		m.OnBindingsReplaced.Execute(BindingReplacement{Entity: e, Previous: previous})
	}
	m.SetEntityLocked(e, d.Locked)
	if from.Mesh != d.Mesh || from.Material != d.Material || !reflect.DeepEqual(from.Textures, d.Textures) {
		m.RemoveEntityBVH(e)
		m.ClearPickingDrawing(e)
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Destroy()
		}
		e.StageData.Mesh = nil
		e.StageMaterial(nil)
		e.StageData.Bvh = nil
		e.StageData.ShaderData = nil
		e.StageData.SnapVertices = nil
		if d.Mesh != "" {
			if err := m.spawnLoadedEntity(e, m.host, models); err != nil {
				return err
			}
			m.AddBVH(e)
		}
	}
	if e.StageData.ShaderData != nil {
		if err := stages.ApplyShaderData(e.StageData.ShaderData, d.ShaderData); err != nil {
			return fmt.Errorf("entity %q shader data: %w", d.Name, err)
		}
	}
	// A transform-only group can move every indexed descendant.
	m.RefitBVH(e)
	m.OnEntityChangedParent.Execute(e)
	return nil
}

// ResetUnsavedIdentity undoes a failed first save.
func (m *StageManager) ResetUnsavedIdentity() { m.stageId = ""; m.stageName = "" }
