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
	motion "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	navdata "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	animation "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// The original shorthand names remain available independently of source
// discovery. Gameplay components are addressed by stable schema ID.
var componentTypes = map[string]engine.EntityData{
	"camera":           camera.CameraEntityData{},
	"reference":        gameplay.StageReference{},
	"light":            light.LightEntityData{},
	"giContribution":   light.GIContribution{},
	"giVolume":         light.GIVolume{},
	"materialResponse": response.MaterialResponse{},
	"spatialMesh":      response.SpatialMesh{},
	"terrainVT":        response.TerrainVT{},
	"rvtVolume":        response.RVTVolume{},
	"effect":           effect.EffectEntityData{},
	"motion":           motion.MotionEntityData{},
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
	for _, binding := range navdata.Bindings() {
		componentTypes[reflect.TypeOf(binding).Name()] = binding.(engine.EntityData)
	}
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
	fields, err := bindingDefaults(schema, t)
	return stages.EntityDataBinding{RegistraionKey: schema.ID, Fields: fields}, schema, err
}

// Keep concrete reference and enum types for the stage without registering
// a temporary layout in the runtime POD registry.
func bindingDefaults(schema component_schema.Component, t reflect.Type) (args, error) {
	instance, err := go_binding.DefaultsFor(schema, t)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", schema.ID, err)
	}
	fields := make(args, len(schema.Fields))
	for _, field := range schema.Fields {
		dst := go_binding.FieldValue(instance, field.Name)
		if !dst.IsValid() {
			return nil, fmt.Errorf("%s: missing field %q", schema.ID, field.Name)
		}
		fields[field.Name] = go_binding.SavedValue(dst, field)
	}
	return fields, nil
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
	return c, nil, localization.Errorf("missing layout for component %q", name)
}

// A silhouette survives the deletion of its optional owner as a standalone
// box. Check all locks before changing any bindings in the document.
func (d *Document) detachSilhouettes(removed map[string]bool) error {
	var detach []args
	var locked string
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		e := l.get()
		if removed[e.Id] {
			return true
		}
		for _, b := range e.DataBinding {
			if componentNames[b.RegistraionKey] != "NavigationSilhouette" {
				continue
			}
			id, ok := b.Fields["Owner"].(string)
			if !ok {
				owner, _ := b.Fields["Owner"].(engine.EntityId)
				id = string(owner)
			}
			if removed[id] {
				if e.Locked {
					locked = e.Id
					return false
				}
				detach = append(detach, b.Fields)
			}
		}
		return true
	})
	if locked != "" {
		return fmt.Errorf("cannot detach locked navigation silhouette %q", locked)
	}
	for _, fields := range detach {
		fields["Owner"] = engine.EntityId("")
	}
	return nil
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
			schema, _, err := d.componentLayout(name)
			if err == nil {
				stages.RewriteBindingIDs(&b, schema, ids)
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

func (d *Document) componentSpecs(query string, limit int) ([]args, error) {
	// Preserve alias order and precedence for existing scripts using a limit.
	// The same engine types are present in the discovery snapshot by ID.
	out := make([]args, 0, len(componentTypes))
	for _, name := range slices.Sorted(maps.Keys(componentTypes)) {
		typ := componentTypes[name]
		if !matches(query, name) && !matches(query, reflect.TypeOf(typ).Name()) && !matches(query, pod.QualifiedNameForLayout(typ)) {
			continue
		}
		spec, err := StageKindSpec(name)
		if err != nil {
			return nil, err
		}
		out = append(out, spec)
		if len(out) == limit {
			return out, nil
		}
	}
	var projectTypes project.ComponentBindings
	layouts := make(map[string]reflect.Type)
	for _, g := range d.Bindings {
		id := g.RegisterKey
		if componentNames[id] != "" || componentTypes[id] != nil {
			continue
		}
		projectTypes = append(projectTypes, g)
		layouts[id] = g.Type
	}
	// Match the public schema name, including Lua declarations whose
	// generated Go wrapper names differ from the inspector label.
	schemas, err := projectTypes.ComponentSchemas()
	if err != nil {
		return nil, err
	}
	for _, schema := range schemas {
		if !matches(query, schema.ID) && !matches(query, schema.Name) {
			continue
		}
		typ := layouts[schema.ID]
		if typ == nil || typ.Kind() != reflect.Struct {
			return nil, localization.Errorf("missing layout for component %q", schema.ID)
		}
		fields, err := bindingDefaults(schema, typ)
		if err != nil {
			return nil, err
		}
		out = append(out, args{"name": schema.ID, "schema": schema, "fields": fields})
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// SetTerrainWriter applies the Stage inspector schema to a pending generated
// placement. A large scatter must not search the entire Stage for every
// child. The caller owns the placement until the publish transaction commits.
func (d *Document) SetTerrainWriter(e *stages.EntityDescription, value any) error {
	return d.editComponents(e, args{"components": args{"terrainVT": value}})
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
				} else if err := go_binding.AssignField(instance, schema, key, value); err != nil {
					return fmt.Errorf("%s.%s: %w", name, key, err)
				}
			}
		}
		for _, field := range schema.Fields {
			binding.Fields[field.Name] = go_binding.SavedValue(go_binding.FieldValue(instance, field.Name), field)
		}
		_, gi := instance.Interface().(interface{ ValidateGI() error })
		for key, value := range fields {
			f, ok := go_binding.LookupField(typ, key)
			if !ok || value == nil {
				return fmt.Errorf("invalid field %s.%s", name, key)
			}
			if (schema.ID == effect.BindingKey() || schema.ID == motion.BindingKey()) && key == "Parameters" {
				if table, ok := value.(args); ok {
					data, err := json.Marshal(table)
					if err != nil {
						return fmt.Errorf("%s.Parameters: %w", name, err)
					}
					value = string(data)
				}
			}
			field, _ := schema.Field(key)
			if field.Composite() {
				dst := go_binding.FieldValue(instance, key)
				if err := go_binding.Assign(dst, field, value, d.fieldValue); err != nil {
					return fmt.Errorf("%s.%s: %w", name, key, err)
				}
				if err := go_binding.ValidateBounds(dst, field, key); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				binding.Fields[key] = go_binding.SavedValue(dst, field)
				continue
			}
			converted, err := d.fieldValue(f.Type, value)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", name, key, err)
			}
			binding.Fields[key] = converted
			if schema.ID == response.TerrainVTKey() || schema.ID == response.RVTVolumeKey() || schema.ID == response.SpatialMeshKey() || gi {
				if err := engine.TrySetEntityDataValue(go_binding.FieldValue(instance, key), converted); err != nil {
					return fmt.Errorf("%s.%s: %w", name, key, err)
				}
			}
		}
		if config, ok := instance.Interface().(interface{ ValidateGI() error }); ok {
			if err := config.ValidateGI(); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		if config, ok := instance.Interface().(response.SpatialMesh); ok {
			if err := config.Validate(); err != nil {
				return err
			}
		}
		if config, ok := instance.Interface().(response.TerrainVT); ok {
			if err := config.Validate(); err != nil {
				return err
			}
		}
		if config, ok := instance.Interface().(response.RVTVolume); ok {
			if err := config.Validate(); err != nil {
				return err
			}
		}
		if schema.ID == motion.BindingKey() {
			raw, _ := binding.Fields["Parameters"].(string)
			id, _ := binding.Fields["Id"].(content_id.Motion)
			if err := d.checkMotionParameters(string(id), raw); err != nil {
				return fmt.Errorf("motion.Parameters: %w", err)
			}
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

func (d *Document) checkMotionParameters(id, raw string) error {
	values, err := motion.Overrides(raw)
	if err != nil || len(values) == 0 {
		return err
	}
	sources := project.MotionSources{Files: d.Files, Index: d.Cache}
	return sources.ValidateOverrides(id, values)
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
