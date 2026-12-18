package authoring

import (
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/stages"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/rendering"
)

func (v *projectCheck) hierarchy(loc ValidationIssue, s stages.Stage, isStage bool) {
	r := &v.report
	if isStage {
		r.Stages++
	}
	ids := map[string]bool{}
	var index func([]stages.EntityDescription)
	index = func(list []stages.EntityDescription) {
		for i := range list {
			e := &list[i]
			ids[e.Id] = true
			index(e.Children)
		}
	}
	index(s.Entities)
	scene := Document{Stage: s, Bindings: v.doc.Bindings, Cache: v.doc.Cache, Files: v.doc.Files}
	minimized := s.ToMinimized()
	for _, issue := range project.CheckStageReferences(minimized).Issues {
		at := loc
		at.Entity, at.Component = issue.ID, "reference"
		v.issue(at, "stage.reference", "Role %q: %s", issue.Role, issue.Message)
	}
	if isStage && r.Stages == 1 && len(s.Entities) > 0 {
		if err := probeStage(minimized); err != nil {
			v.issue(loc, "stage.roundTrip", "%v", err)
		} else {
			r.RoundTrips = append(r.RoundTrips, loc.Path)
		}
	}
	var visit func([]stages.EntityDescription)
	visit = func(list []stages.EntityDescription) {
		for i := range list {
			e := &list[i]
			at := loc
			at.Entity, at.Name = e.Id, e.Name
			r.Entities++
			v.asset(at, e.TemplateId, "Template")
			if e.Mesh != "" {
				if _, _, ok := rendering.BuiltInMeshData(e.Mesh); !ok {
					if _, err := v.doc.projectMeshCached(e.Mesh, v.meshes); err != nil {
						v.issue(at, "mesh.invalid", "%v", err)
					}
				}
				if e.Material == "" {
					v.issue(at, "material.assignment", "Assign a material to this mesh.")
				}
			}
			v.asset(at, e.Material, "Material")
			for _, id := range e.Textures {
				v.asset(at, id, "Texture")
			}
			if err := scene.checkShapes(e); err != nil {
				v.issue(at, "shape2d.invalid", "%v", err)
			}
			checkedGrid := false
			for _, b := range e.DataBinding {
				r.Components++
				at.Component = b.RegistraionKey
				v.binding(at, b, ids)
				if kind := componentNames[b.RegistraionKey]; !checkedGrid && (kind == "grid" || kind == "tileLayer" || kind == "tileCollider") {
					checkedGrid = true
					if l, err := scene.find(e.Id); err != nil {
						v.issue(at, "grid.invalid", "%v", err)
					} else if err = scene.checkGrid(e, l.parent); err != nil {
						v.issue(at, "grid.invalid", "%v", err)
					}
				}
				if componentNames[b.RegistraionKey] == "sequence" {
					if _, err := scene.checkedSequence(e); err != nil {
						v.issue(at, "sequence.invalid", "%v", err)
					} else if isStage && v.dialogueSequences != nil {
						v.dialogueSequences[e.Id] = true
					}
				}
			}
			visit(e.Children)
		}
	}
	visit(s.Entities)
}

func (v *projectCheck) binding(loc ValidationIssue, b stages.EntityDataBinding, ids map[string]bool) {
	key := b.RegistraionKey
	if alias, ok := componentNames[key]; ok {
		key = alias
	}
	schema, typ, err := v.doc.componentLayout(key)
	if err != nil {
		v.issue(loc, "component.missing", "%v", err)
		return
	}
	fields, err := schema.Migrate(b.Version, b.Fields)
	if err != nil {
		v.issue(loc, "component.version", "%v", err)
		return
	}
	if key == "effect" {
		if err := v.doc.validateEffect2D(b); err != nil {
			v.issue(loc, "effect.invalid", "%v", err)
		}
	}
	if key == "ui" {
		if _, err := v.doc.Presentation(b); err != nil {
			v.issue(loc, "ui.invalid", "%v", err)
		}
	}
	if key == "sprite" {
		if _, _, _, err := v.doc.spriteParts(b); err != nil {
			v.issue(loc, "sprite.invalid", "%v", err)
		}
	}
	instance, err := go_binding.DefaultsFor(schema, typ)
	if err != nil {
		v.issue(loc, "component.defaults", "%v", err)
		return
	}
	for name, value := range fields {
		loc.Field = name
		dst := go_binding.FieldValue(instance, name)
		if !dst.IsValid() {
			v.issue(loc, "component.field", "Unknown saved field %q.", name)
			continue
		}
		if err := engine.TrySetEntityDataValue(dst, value); err != nil {
			v.issue(loc, "component.field", "%v", err)
		}
	}
	if cam, ok := instance.Interface().(camera.CameraEntityData); ok {
		if err := cam.ValidateFraming(); err != nil {
			loc.Field = ""
			v.issue(loc, "camera.framing", "%v", err)
		}
	}
	for _, f := range schema.Fields {
		if f.Kind != component_schema.Entity && f.Kind != component_schema.Content {
			continue
		}
		field := go_binding.FieldValue(instance, f.Name)
		if !field.IsValid() {
			continue
		}
		id := fmt.Sprint(field.Interface())
		loc.Field = f.Name
		if f.Kind == component_schema.Content {
			v.asset(loc, id, f.ContentType)
		} else if id != "" && !ids[id] && key != "reference" {
			v.issue(loc, "entity.reference", "Entity %q does not exist in this Stage.", id)
		}
	}
}

func probeStage(s stages.StageJson) error {
	// ToMinimized creates a detached hierarchy. Never change shared field maps.
	name := s.Entities[0].Name + " check"
	s.Entities[0].Name = name
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	reopened, err := DecodeStage(raw)
	if err != nil {
		return err
	}
	if len(reopened.Entities) == 0 || reopened.Entities[0].Name != name {
		return errors.New("Stage edit lost on reopen")
	}
	return nil
}
