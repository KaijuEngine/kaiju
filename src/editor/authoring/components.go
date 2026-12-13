package authoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	particles "kaijuengine.com/engine_entity_data/engine_entity_data_particles"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	animation "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	terrain "kaijuengine.com/engine_entity_data/engine_entity_data_terrain"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
)

// Only concrete, built-in data types are writable. Unknown game-defined
// bindings survive edits unchanged.
var componentTypes = map[string]engine.EntityData{
	"camera":    camera.CameraEntityData{},
	"light":     light.LightEntityData{},
	"particles": particles.ParticleSystemEntityData{},
	"rigidbody": physics.Box3DBodyEntityData{},
	"terrain":   terrain.TerrainEntityData{},
	"sound":     audio.PlaySoundEntityData{},
	"music":     audio.PlayMusicEntityData{},
	"animation": animation.SkinAnimationEntityData{},
	"tween":     tween.TweenTransformEntityData{},
}
var componentNames = map[string]string{}

func init() {
	for _, joint := range physics.JointBindings() {
		componentTypes[reflect.TypeOf(joint).Name()] = joint
	}
	for kind, data := range componentTypes {
		componentNames[pod.QualifiedNameForLayout(data)] = kind
	}
}

// ComponentBindings is independent of the built-in aliases used by stage
// edits. Content-only projects can still inspect the stock components.
func (d *Document) ComponentBindings(ctx context.Context) (project.ComponentBindings, error) {
	if d.Bindings != nil {
		return d.Bindings, nil
	}
	if d.Files != nil && d.Files.FileExists(project_file_system.ProjectModFile) {
		return project.DiscoverComponentBindings(ctx, d.Files)
	}
	bindings := make(project.ComponentBindings, 0, len(componentTypes))
	for id, alias := range componentNames {
		bindings = append(bindings, codegen.GeneratedTypeFromValue(id, componentTypes[alias]))
	}
	return bindings, nil
}

func initialBinding(data engine.EntityData) (stages.EntityDataBinding, error) {
	t := reflect.TypeOf(data)
	schema, err := go_binding.Describe(pod.QualifiedNameForLayout(data), t.Name(), reflect.VisibleFields(t), nil)
	if err != nil {
		return stages.EntityDataBinding{}, err
	}
	// Keep concrete reference and enum types for the stage without registering
	// a temporary layout in the runtime POD registry.
	instance := reflect.New(t).Elem()
	fields := make(args, len(schema.Fields))
	for _, field := range schema.Fields {
		dst := instance.FieldByName(field.Name)
		if err := go_binding.ApplyDefault(dst, field); err != nil {
			return stages.EntityDataBinding{}, fmt.Errorf("%s.%s: %w", schema.ID, field.Name, err)
		}
		fields[field.Name] = dst.Interface()
	}
	return stages.EntityDataBinding{RegistraionKey: schema.ID, Fields: fields}, nil
}

func componentSpecs() ([]args, error) {
	out := make([]args, 0, len(componentTypes))
	for _, name := range slices.Sorted(maps.Keys(componentTypes)) {
		binding, err := initialBinding(componentTypes[name])
		if err != nil {
			return nil, err
		}
		out = append(out, args{"name": name, "fields": binding.Fields})
	}
	return out, nil
}

func (d *Document) editComponents(e *entity, a args) error {
	if a["components"] == nil && a["fields"] == nil {
		return nil
	}
	changes := args{}
	if value, exists := a["components"]; exists {
		obj, ok := value.(args)
		if !ok {
			return errors.New("components must be a table")
		}
		changes = maps.Clone(obj)
	}
	if fields, exists := a["fields"]; exists {
		kind := entityKind(e)
		if _, present := changes[kind]; present {
			return errors.New("cannot combine fields and components for the same component")
		}
		changes[kind] = fields
	}
	e.DataBinding = slices.Clone(e.DataBinding)
	e.RawDataBinding = nil
	for _, name := range slices.Sorted(maps.Keys(changes)) {
		data, ok := componentTypes[name]
		if !ok {
			return fmt.Errorf("unknown component %q", name)
		}
		idx := -1
		for i, b := range e.DataBinding {
			if componentNames[b.RegistraionKey] == name {
				if idx != -1 {
					return fmt.Errorf("ambiguous component %q", name)
				}
				idx = i
			}
		}
		if changes[name] == false {
			if idx < 0 {
				return fmt.Errorf("missing component %q", name)
			}
			e.DataBinding = slices.Delete(e.DataBinding, idx, idx+1)
			continue
		}
		fields, ok := changes[name].(args)
		if !ok {
			return fmt.Errorf("%s needs a table of fields", name)
		}
		if idx == -1 {
			binding, err := initialBinding(data)
			if err != nil {
				return err
			}
			idx = len(e.DataBinding)
			e.DataBinding = append(e.DataBinding, binding)
		}
		b := &e.DataBinding[idx]
		b.Fields = maps.Clone(b.Fields)
		if b.Fields == nil {
			b.Fields = args{}
		}
		for key, value := range fields {
			f, ok := reflect.TypeOf(data).FieldByName(key)
			if !ok || !f.IsExported() || value == nil {
				return fmt.Errorf("invalid field %s.%s", name, key)
			}
			converted, err := d.fieldValue(f.Type, value)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", name, key, err)
			}
			b.Fields[key] = converted
		}
	}
	return nil
}

func (d *Document) fieldValue(t reflect.Type, value any) (any, error) {
	if t == reflect.TypeFor[matrix.Vec3]() {
		return vector(value)
	}
	if t.PkgPath() == reflect.TypeFor[content_id.Mesh]().PkgPath() && value != "" {
		id, ok := value.(string)
		if !ok {
			return nil, errors.New("expected asset ID")
		}
		cc, err := d.asset(id, t.Name())
		if err != nil {
			return nil, err
		}
		value = cc.Id()
	}
	if t == reflect.TypeFor[engine.EntityId]() && value != "" {
		id, _ := value.(string)
		l, err := d.find(id)
		if err != nil {
			return nil, err
		}
		value = l.id()
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	v := reflect.New(t)
	if err = json.Unmarshal(raw, v.Interface()); err != nil {
		return nil, err
	}
	return v.Elem().Interface(), nil
}
