package editor_stage_manager

import (
	"errors"
	"fmt"
	"reflect"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/stages"
)

// Snapshot uses the exact same description that SaveStage serializes. The
// caller must clone before passing this data to another goroutine.
func (m *StageManager) Snapshot() stages.Stage { return m.toStage() }

// ApplyStage updates only the changed objects. Replacing the entire stage
// would invalidate references held by the editor's existing undo history.
// The caller owns the outer history transaction and rolls back on failure.
func (m *StageManager) ApplyStage(p *project.Project, s stages.Stage) error {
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
			kids := d.Children
			d.Children = nil
			e := old[d.Id]
			delete(old, d.Id)
			if e == nil {
				for _, binding := range d.DataBinding {
					if _, ok := p.EntityDataBinding(binding.RegistraionKey); !ok {
						return fmt.Errorf("unknown binding %s", binding.RegistraionKey)
					}
				}
				hadMesh := d.Mesh != ""
				var err error
				e, err = m.importEntityByDescription(m.host, p, parent, &d)
				if err != nil {
					return err
				}
				if hadMesh && e.StageData.Mesh == nil {
					return fmt.Errorf("mesh unavailable for %s", e.Name())
				}
			} else {
				prev := e.StageData.Description
				prev.RawDataBinding = nil
				prev.Children = nil
				prevParent := EntityToStageEntity(e.Parent)
				if parent != prevParent || !reflect.DeepEqual(prev, d) {
					change := &descriptionChange{m: m, e: e, project: p, prev: prev, next: d, prevParent: prevParent, nextParent: parent}
					m.history.Add(change)
					if err := change.set(d, parent); err != nil {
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
	return nil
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
func (c *descriptionChange) Undo()   { c.set(c.prev, c.prevParent) }
func (c *descriptionChange) Redo()   { c.set(c.next, c.nextParent) }
func (c *descriptionChange) set(d stages.EntityDescription, parent *StageEntity) error {
	e, m := c.e, c.m
	from := e.StageData.Description
	if !reflect.DeepEqual(from.DataBinding, d.DataBinding) {
		bindings := make([]*entity_data_binding.EntityDataEntry, 0, len(d.DataBinding))
		for _, db := range d.DataBinding {
			g, ok := c.project.EntityDataBinding(db.RegistraionKey)
			if !ok {
				return fmt.Errorf("unknown binding %s", db.RegistraionKey)
			}
			entry := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(g)
			for k, v := range db.Fields {
				entry.SetFieldByName(k, v)
			}
			bindings = append(bindings, entry)
		}
		e.dataBindings = bindings
	}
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
	m.SetEntityLocked(e, d.Locked)
	if from.Mesh != d.Mesh || from.Material != d.Material || !reflect.DeepEqual(from.Textures, d.Textures) {
		m.RemoveEntityBVH(e)
		m.ClearPickingDrawing(e)
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Destroy()
		}
		e.StageData.Mesh = nil
		e.StageData.Bvh = nil
		e.StageData.ShaderData = nil
		e.StageData.SnapVertices = nil
		if d.Mesh != "" {
			if err := m.spawnLoadedEntity(e, m.host, c.project.FileSystem()); err != nil {
				return err
			}
		}
	}
	if e.StageData.ShaderData != nil {
		data := entity_data_binding.ToDataBinding("Shader data", e.StageData.ShaderData)
		for _, f := range d.ShaderData {
			data.SetFieldByName(f.Name, f.Value)
		}
	}
	if e.StageData.Bvh != nil {
		m.RefitBVH(e)
	}
	m.OnEntityChangedParent.Execute(e)
	return nil
}

// ResetUnsavedIdentity undoes a failed first save.
func (m *StageManager) ResetUnsavedIdentity() { m.stageId = ""; m.stageName = "" }
