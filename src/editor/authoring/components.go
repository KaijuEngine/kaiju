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
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	effect "kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	animation "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// The original shorthand names remain available independently of source
// discovery. Gameplay components are addressed by stable schema ID.
var componentTypes = map[string]engine.EntityData{
	"camera":           camera.CameraEntityData{},
	"reference":        gameplay.StageReference{},
	"light":            light.LightEntityData{},
	"materialResponse": response.MaterialResponse{},
	"effect":           effect.EffectEntityData{},
	"rigidbody":        physics.Box3DBodyEntityData{},
	"sound":            audio.PlaySoundEntityData{},
	"music":            audio.PlayMusicEntityData{},
	"animation":        animation.SkinAnimationEntityData{},
	"animationPlayer":  anim.AnimationPlayer{},
	"animationClip":    anim.AnimationClip{},
	"animationTarget":  anim.AnimationTarget{},
	"sprite":           sprite.SpriteEntityData{},
	"tween":            tween.TweenTransformEntityData{},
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
	binding, _, err := describeBinding(data)
	return binding, err
}

func describeBinding(data engine.EntityData) (stages.EntityDataBinding, component_schema.Component, error) {
	t := reflect.TypeOf(data)
	schema, err := go_binding.Describe(pod.QualifiedNameForLayout(data), t.Name(), reflect.VisibleFields(t), nil)
	if err != nil {
		return stages.EntityDataBinding{}, schema, err
	}
	// Keep concrete reference and enum types for the stage without registering
	// a temporary layout in the runtime POD registry.
	instance := reflect.New(t).Elem()
	fields := make(args, len(schema.Fields))
	for _, field := range schema.Fields {
		dst := go_binding.FieldValue(instance, field.Name)
		if err := go_binding.ApplyDefault(dst, field); err != nil {
			return stages.EntityDataBinding{}, schema, fmt.Errorf("%s.%s: %w", schema.ID, field.Name, err)
		}
		fields[field.Name] = dst.Interface()
	}
	return stages.EntityDataBinding{RegistraionKey: schema.ID, Fields: fields}, schema, nil
}

// NeedsComponentBindings keeps ordinary built-in edits available even if a
// project cannot currently compile. Automation resolves only one discovery
// snapshot for all script edits and schema queries in a transaction.
func NeedsComponentBindings(a map[string]any) bool {
	changes, _ := a["components"].(args)
	for key := range changes {
		if _, ok := componentTypes[key]; !ok {
			return true
		}
	}
	return false
}

func (d *Document) componentLayout(name string) (component_schema.Component, reflect.Type, error) {
	if typ, ok := componentTypes[name]; ok {
		t := reflect.TypeOf(typ)
		c, err := go_binding.Describe(pod.QualifiedNameForLayout(typ), t.Name(), reflect.VisibleFields(t), nil)
		return c, t, err
	}
	c, err := d.Bindings.ComponentSchema(name)
	if err != nil {
		return c, nil, err
	}
	for _, g := range d.Bindings {
		if g.RegisterKey == name && g.Type != nil && g.Type.Kind() == reflect.Struct {
			return c, g.Type, nil
		}
	}
	return c, nil, fmt.Errorf("missing layout for component %q", name)
}

// Saved references arrive as JSON strings. A non-debug authoring host lacks
// the game's debug type registry, but still has the inspector field schemas.
func (d *Document) regenerateIDs(root *entity) {
	ids := stages.RegenerateEntityIdsAndRewriteReferences(root)
	var rewrite func(*entity)
	rewrite = func(e *entity) {
		for _, b := range e.DataBinding {
			name := b.RegistraionKey
			if alias, ok := componentNames[name]; ok {
				name = alias
			}
			for key, value := range b.Fields {
				s, ok := value.(string)
				if !ok {
					continue
				}
				id, ok := ids[engine.EntityId(s)]
				if !ok {
					continue
				}
				schema, _, err := d.componentLayout(name)
				if err != nil {
					continue
				}
				if field, ok := schema.SavedField(b.Version, key); ok && field.Kind == component_schema.Entity {
					b.Fields[key] = id
				}
			}
		}
		for i := range e.Children {
			rewrite(&e.Children[i])
		}
	}
	rewrite(root)
}

// StageKindSpec returns the field defaults and inspector metadata from the
// very same binding used for stage.create. Mesh and template need an asset.
func StageKindSpec(name string) (args, error) {
	spec := args{"name": name}
	if typ, ok := componentTypes[name]; ok {
		binding, schema, err := describeBinding(typ)
		if err != nil {
			return nil, err
		}
		spec["schema"] = schema
		spec["fields"] = componentFields(name, binding.Fields)
	} else if name == "mesh" || name == "template" {
		spec["required"] = []string{name}
	}
	return spec, nil
}

func componentSpecs(query string, limit int) ([]args, error) {
	out := make([]args, 0, len(componentTypes))
	for _, name := range slices.Sorted(maps.Keys(componentTypes)) {
		if !matches(query, name) {
			continue
		}
		spec, err := StageKindSpec(name)
		if err != nil {
			return nil, err
		}
		out = append(out, spec)
		if len(out) == limit {
			break
		}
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
	edited := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(changes)) {
		schema, typ, err := d.componentLayout(name)
		if err != nil {
			return err
		}
		if edited[schema.ID] {
			return fmt.Errorf("multiple edits to component %q", schema.ID)
		}
		edited[schema.ID] = true
		idx := -1
		for i, b := range e.DataBinding {
			if b.RegistraionKey == schema.ID {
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
		instance, err := go_binding.DefaultsFor(schema, typ)
		if err != nil {
			return err
		}
		binding := stages.EntityDataBinding{RegistraionKey: schema.ID, Fields: args{}}
		if schema.Version > 1 {
			binding.Version = schema.Version
		}
		if idx >= 0 {
			old := e.DataBinding[idx]
			saved, err := schema.Migrate(old.Version, old.Fields)
			if err != nil {
				return err
			}
			for key, value := range saved {
				dst := go_binding.FieldValue(instance, key)
				if !dst.IsValid() {
					binding.Fields[key] = value // preserve unknown fields on edit
				} else if err := engine.TrySetEntityDataValue(dst, value); err != nil {
					return fmt.Errorf("%s.%s: %w", name, key, err)
				}
			}
		}
		for _, field := range schema.Fields {
			binding.Fields[field.Name] = go_binding.FieldValue(instance, field.Name).Interface()
		}
		for key, value := range fields {
			f, ok := go_binding.LookupField(typ, key)
			if !ok || value == nil {
				return fmt.Errorf("invalid field %s.%s", name, key)
			}
			if schema.ID == effect.BindingKey() && key == "Parameters" {
				if table, ok := value.(args); ok {
					data, err := json.Marshal(table)
					if err != nil {
						return fmt.Errorf("effect.Parameters: %w", err)
					}
					value = string(data)
				}
			}
			converted, err := d.fieldValue(f.Type, value)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", name, key, err)
			}
			binding.Fields[key] = converted
		}
		if schema.ID == effect.BindingKey() {
			if raw, _ := binding.Fields["Parameters"].(string); raw != "" && raw != "{}" {
				id, _ := binding.Fields["Id"].(content_id.Effect)
				draft, err := openVFX(d, "", string(id))
				if err != nil {
					return fmt.Errorf("effect.Parameters: %w", err)
				}
				plan, err := vfx.Parse(draft.Data)
				if err != nil {
					return err
				}
				if _, err := effect.Overrides(plan, raw); err != nil {
					return err
				}
			}
		}
		if idx < 0 {
			e.DataBinding = append(e.DataBinding, binding)
		} else {
			e.DataBinding[idx] = binding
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
	v := reflect.New(t).Elem()
	if err := engine.TrySetEntityDataValue(v, value); err != nil {
		return nil, err
	}
	return v.Interface(), nil
}
