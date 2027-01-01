package authoring

import (
	"encoding/json"
	"fmt"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/stages"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	motion "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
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
	minimized := s.ToMinimized()
	for _, issue := range project.CheckStageReferencesForDisplay(minimized, v.messages).Issues {
		at := loc
		at.Entity, at.Component = issue.ID, "reference"
		v.issue(at, "stage.reference", v.messages.FormatLabel("editor.validation.role", "Role {role}: {error}", localization.Args{"role": fmt.Sprintf("%q", issue.Role), "error": issue.Message}))
	}
	for _, issue := range project.StageAnimationIssuesForDisplay(minimized, v.doc.Bindings, v.animations, v.messages) {
		at := loc
		at.Entity, at.Component = issue.ID, issue.Component
		v.issue(at, "animation.binding", issue.Message)
	}
	if isStage && r.Stages == 1 && len(s.Entities) > 0 {
		if err := probeStage(minimized); err != nil {
			v.issue(loc, "stage.roundTrip", v.detail(err))
		} else {
			r.RoundTrips = append(r.RoundTrips, loc.Path)
		}
	}
	var pixels pixelCheck
	terrainVT := terrainVTCheck{
		volumes:      make(map[string]vtExtent),
		materials:    make(map[vtMaterialKey]vtReceiver),
		assets:       make(map[string]bool),
		participants: make(map[string]ValidationIssue),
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
						v.issue(at, "mesh.invalid", v.detail(err))
					}
				}
				if e.Material == "" {
					v.issue(at, "material.assignment", v.messages.Label("editor.validation.assign", "Assign a material to this mesh."))
				}
			}
			v.asset(at, e.Material, "Material")
			if n, ok := v.streamingSlots[e.Material]; ok && len(e.Textures) > n {
				v.issue(at, "material.textures", v.messages.FormatLabel("editor.validation.textures", "Material exposes {slots} texture slots, received {overrides} overrides.", localization.Args{"slots": n, "overrides": len(e.Textures)}))
			}
			for _, id := range e.Textures {
				v.asset(at, id, "Texture")
			}
			slots := map[int]bool{}
			for _, b := range e.DataBinding {
				r.Components++
				at.Component = b.RegistraionKey
				v.binding(at, b, ids, e, slots, &pixels, &terrainVT)
			}
			visit(e.Children)
		}
	}
	visit(s.Entities)
	if isStage {
		for id, at := range terrainVT.participants {
			if !terrainVT.assets[id] {
				v.issue(at, "rvtVolume.missing", v.messages.FormatLabel("editor.validation.volume", "Add an enabled RVTVolume referencing {id} to this Stage.", localization.Args{"id": fmt.Sprintf("%q", id)}))
			}
		}
	}
	if pixels.enabled {
		r.Warnings = append(r.Warnings, pixels.warnings...)
	}
}

// A camera can follow its sprites in the hierarchy. Keep advisories local
// to this Stage and independent of traversal order.
type pixelCheck struct {
	enabled  bool
	warnings []ValidationIssue
}

func (p *pixelCheck) warn(loc ValidationIssue, code, message string) {
	loc.Field, loc.Code, loc.Message = "TextureId", code, message
	p.warnings = append(p.warnings, loc)
}

func (v *projectCheck) binding(loc ValidationIssue, b stages.EntityDataBinding, ids map[string]bool, e *entity, slots map[int]bool, pixels *pixelCheck, terrainVT *terrainVTCheck) {
	key := b.RegistraionKey
	if alias, ok := componentNames[key]; ok {
		key = alias
	}
	schema, typ, err := v.doc.componentLayout(key)
	if err != nil {
		v.issue(loc, "component.missing", v.detail(err))
		return
	}
	fields, err := schema.Migrate(b.Version, b.Fields)
	if err != nil {
		v.issue(loc, "component.version", v.detail(err))
		return
	}
	instance, err := go_binding.DefaultsFor(schema, typ)
	if err != nil {
		v.issue(loc, "component.defaults", v.detail(err))
		return
	}
	for name, value := range fields {
		loc.Field = name
		dst := go_binding.FieldValue(instance, name)
		if !dst.IsValid() {
			v.issue(loc, "component.field", v.messages.FormatLabel("editor.validation.field", "Unknown saved field {name}.", localization.Args{"name": fmt.Sprintf("%q", name)}))
			continue
		}
		if err := go_binding.AssignField(instance, schema, name, value); err != nil {
			v.issue(loc, "component.field", v.detail(err))
		}
	}
	for _, f := range schema.Fields {
		field := go_binding.FieldValue(instance, f.Name)
		if !field.IsValid() {
			continue
		}
		if f.Composite() {
			loc.Field = f.Name
			if err := go_binding.ValidateBounds(field, f, f.Name); err != nil {
				v.issue(loc, "component.field", v.detail(err))
			}
		}
		if !f.Contains(component_schema.Content) && !f.Contains(component_schema.Entity) {
			continue
		}
		f.MapLeaves(f.Name, go_binding.SavedValue(field, f), func(path string, leaf component_schema.Field, value any) any {
			loc.Field = path
			id := fmt.Sprint(value)
			if leaf.Kind == component_schema.Content {
				v.asset(loc, id, leaf.ContentType)
			} else if leaf.Kind == component_schema.Entity && id != "" && !ids[id] && key != "reference" {
				v.issue(loc, "entity.reference", v.messages.FormatLabel("editor.validation.entity", "Entity {id} does not exist in this Stage.", localization.Args{"id": fmt.Sprintf("%q", id)}))
			}
			return value
		})
	}
	if config, ok := instance.Interface().(interface{ ValidateGI() error }); ok {
		if err := config.ValidateGI(); err != nil {
			loc.Field = ""
			v.issue(loc, "gi.binding", v.detail(err))
		}
	}
	if config, ok := instance.Interface().(response.SpatialMesh); ok {
		if err := config.Validate(); err != nil {
			loc.Field = ""
			v.issue(loc, "spatialMesh.binding", v.detail(err))
		}
	}
	if config, ok := instance.Interface().(response.TerrainVT); ok && config.Enabled {
		for i, id := range config.WriterAssets() {
			if id == "" {
				continue
			}
			loc.Field = [4]string{"Asset", "WriterAsset2", "WriterAsset3", "WriterAsset4"}[i]
			terrainVT.participants[string(id)] = loc
		}
		if err := terrainVT.validate(v.doc, e, config, slots); err != nil {
			loc.Field = ""
			v.issue(loc, "terrainVT.binding", v.detail(err))
		}
	}
	if config, ok := instance.Interface().(response.RVTVolume); ok && config.Enabled {
		id := string(config.Asset)
		loc.Field = "Asset"
		if err := config.Validate(); err != nil {
			v.issue(loc, "rvtVolume.invalid", v.detail(err))
		} else if terrainVT.assets[id] {
			v.issue(loc, "rvtVolume.duplicate", v.messages.FormatLabel("editor.validation.unique", "Only one enabled RVTVolume can reference {id} in a Stage.", localization.Args{"id": fmt.Sprintf("%q", id)}))
		} else {
			terrainVT.assets[id] = true
		}
	}
	if config, ok := instance.Interface().(motion.MotionEntityData); ok {
		if err := config.Validate(); err != nil {
			loc.Field = ""
			v.issue(loc, "motion.binding", v.detail(err))
		} else if err := v.doc.checkMotionParameters(string(config.Id), config.Parameters); err != nil {
			loc.Field = "Parameters"
			v.issue(loc, "motion.binding", v.detail(err))
		} else if config.UsesDynamicTextures() {
			loc.Field = "Slot"
			if slots[config.Slot] {
				v.issue(loc, "motion.binding", v.messages.FormatLabel("editor.validation.slot", "Texture slot {slot} is already bound.", localization.Args{"slot": config.Slot}))
			} else if err := v.doc.checkMotionSlot(e, config.Slot); err != nil {
				v.issue(loc, "motion.binding", v.detail(err))
			}
			slots[config.Slot] = true
		}
	}
	if c, ok := instance.Interface().(camera.CameraEntityData); ok && c.PixelPerfect {
		loc.Field = "PixelPerfect"
		switch {
		case c.Type != camera.CameraTypeOrthographic:
			v.issue(loc, "camera.pixel_grid", v.messages.Label("editor.validation.orthographic", "Pixel-perfect mode requires an orthographic camera."))
		case c.ReferenceWidth <= 0 || c.ReferenceHeight <= 0:
			v.issue(loc, "camera.pixel_grid", v.messages.Label("editor.validation.positive", "Reference dimensions must be positive integers."))
		case c.PixelFraming != "fixed" && c.PixelFraming != "expand":
			v.issue(loc, "camera.pixel_grid", v.messages.Label("editor.validation.framing", "Choose fixed or expand framing."))
		case c.PixelSnapping != "reference" && c.PixelSnapping != "screen":
			v.issue(loc, "camera.pixel_grid", v.messages.Label("editor.validation.snap", "Choose reference or screen snapping."))
		default:
			pixels.enabled = true
		}
	}
	if key == "sprite" {
		texField := go_binding.FieldValue(instance, "TextureId")
		spField := go_binding.FieldValue(instance, "SpriteKey")
		clipField := go_binding.FieldValue(instance, "ClipName")
		if texField.IsValid() {
			texID := fmt.Sprint(texField.Interface())
			if texID != "" {
				if cc, err := v.doc.Cache.Read(texID); err == nil && !cc.Missing {
					if cc.Filter() == "Linear" {
						pixels.warn(loc, "sprite.linear", v.messages.FormatLabel("editor.validation.linear", "Linear filtering on {path} can soften pixel-perfect sprites.", localization.Args{"path": fmt.Sprintf("%q", cc.Path)}))
					}
					projectPPU := v.doc.PixelsPerUnit()
					ratio := projectPPU / cc.Config.Texture.ResolvePPU(projectPPU)
					if ratio < 1 || !matrix.ApproxTo(ratio, matrix.Round(ratio), .00001) {
						pixels.warn(loc, "sprite.density", v.messages.FormatLabel("editor.validation.density", "At automatic size, each texel of {path} spans {ratio} reference pixels. Uneven sampling is possible.", localization.Args{"path": fmt.Sprintf("%q", cc.Path), "ratio": ratio}))
					}
					if spField.IsValid() {
						if spKey := fmt.Sprint(spField.Interface()); spKey != "" {
							if _, ok := cc.Config.Texture.SpriteByKey(spKey); !ok {
								loc.Field = "SpriteKey"
								v.issue(loc, "sprite.missing", v.messages.FormatLabel("editor.validation.sprite", "Sprite {sprite} does not exist on texture {path}.", localization.Args{"sprite": fmt.Sprintf("%q", spKey), "path": fmt.Sprintf("%q", cc.Path)}))
							}
						}
					}
					if clipField.IsValid() {
						if clipName := fmt.Sprint(clipField.Interface()); clipName != "" {
							if _, ok := cc.Config.Texture.AnimationByName(clipName); !ok {
								loc.Field = "ClipName"
								v.issue(loc, "sprite.clip_missing", v.messages.FormatLabel("editor.validation.clip", "Sprite animation clip {clip} does not exist on texture {path}.", localization.Args{"clip": fmt.Sprintf("%q", clipName), "path": fmt.Sprintf("%q", cc.Path)}))
							}
						}
					}
				}
			}
		}
	}
}

func (d *Document) checkMotionSlot(e *entity, slot int) error {
	if e.Mesh == "" || e.Material == "" {
		return localization.Errorf("texture output requires a mesh with a material on this entity")
	}
	n := max(1, len(e.Textures))
	switch {
	case SingleTextureMaterial(e.Material):
		n = 1
	case e.Material == assets.MaterialDefinitionPBROpaque:
		n = 4
	default:
		if cc, err := d.asset(e.Material, "Material"); err == nil {
			var m rendering.MaterialData
			if err := d.readAssetDocument(cc, &m); err != nil {
				return err
			}
			if m.Program != nil {
				n = m.PublicTextureCount()
			} else {
				n = max(n, len(m.Textures))
			}
		}
	}
	if slot >= n {
		return localization.Errorf("material has %d texture slots, cannot bind slot %d", n, slot)
	}
	return nil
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
		return localization.Errorf("Stage edit lost on reopen")
	}
	return nil
}
