package stage_workspace

import (
	"cmp"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

// Resolve the region before creating an entity. The shelf can go stale if a
// document is resliced during a drag. Never substitute a different region.
func (w *StageWorkspace) spawnSprite(cc *db.CachedContent, key string, point matrix.Vec3) {
	name, source, ok := w.spriteSource(cc, key)
	if !ok {
		return
	}
	history := w.ed.History()
	history.BeginTransaction()
	defer history.CommitTransaction()
	e, ok := w.createDataBoundEntityAt(name, sprite.BindingKey(), point)
	if !ok {
		return
	}
	for _, de := range e.DataBindingsByKey(sprite.BindingKey()) {
		source.apply(de)
		data_binding_renderer.Updated(de, weak.Make(w.Host), e)
	}
	if sel := w.detailsUI.selection(); len(sel) == 1 && sel[0] == e {
		w.detailsUI.reload()
	}
}

func (w *StageWorkspace) refreshSprites(id string) {
	data_binding_renderer.ReloadSprites(w.Host, w.stageView.Manager(), id)
	if sel := w.detailsUI.selection(); len(sel) == 1 {
		for _, b := range sel[0].DataBindingsByKey(sprite.BindingKey()) {
			if d, ok := data_binding_renderer.SpriteSettings(b); ok && string(d.Sprite) == id {
				w.detailsUI.reload()
				return
			}
		}
	}
}

type spriteSource struct{ sprite, region, texture, variation, layer, clip string }

func (s spriteSource) apply(binding *entity_data_binding.EntityDataEntry) {
	binding.SetFieldByName("Sprite", s.sprite)
	binding.SetFieldByName("Region", s.region)
	binding.SetFieldByName("Texture", s.texture)
	binding.SetFieldByName("Variation", s.variation)
	binding.SetFieldByName("Layer", s.layer)
	binding.SetFieldByName("Clip", s.clip)
}

func (w *StageWorkspace) spriteSource(cc *db.CachedContent, key string) (string, spriteSource, bool) {
	if cc.Config.Type == "Texture" {
		return cc.Config.Name, spriteSource{texture: cc.Id()}, true
	}
	data, err := w.ed.ProjectFileSystem().ReadFile(cc.Path)
	if err != nil {
		slog.Error("Reading sprite", "error", err)
		return "", spriteSource{}, false
	}
	doc, err := visual2d.DecodeSprite(data, cc.Id())
	if err != nil {
		slog.Error("Opening sprite", "error", err)
		return "", spriteSource{}, false
	}
	if key == "" && len(doc.Layers) > 0 {
		return cc.Config.Name, spriteSource{sprite: cc.Id()}, true
	}
	if key == "" && len(doc.Regions) == 1 {
		key = doc.Regions[0].ID
	}
	region, ok := doc.Region(key)
	if !ok {
		if key == "" {
			editor_workspace.VisitAsset(w.ed, editor_workspace.AssetTarget{Asset: cc.Id()})
		} else {
			slog.Warn("Sprite region no longer exists", "asset", cc.Id(), "region", key)
		}
		return "", spriteSource{}, false
	}
	return region.Name, spriteSource{sprite: cc.Id(), region: key}, true
}

// A dropped sprite replaces its source and stable choices as one undo step.
func (dui *WorkspaceDetailsUI) dropSpriteSource(e *document.Element, cc *db.CachedContent, key string) bool {
	if cc.Config.Type != "Sprite" && cc.Config.Type != "Texture" {
		return false
	}
	entity, binding, ok := dui.entityDataForElement(e)
	if !ok || binding.Gen.RegisterKey != sprite.BindingKey() {
		return false
	}
	w := dui.workspace.Value()
	_, source, ok := w.spriteSource(cc, key)
	if !ok {
		return true
	}
	dui.changeSpriteSource(entity, binding, source)
	return true
}

func (dui *WorkspaceDetailsUI) changeSpriteRegion(entity *editor_stage_manager.StageEntity, binding *entity_data_binding.EntityDataEntry, id string) bool {
	if binding.Gen.RegisterKey != sprite.BindingKey() {
		return false
	}
	if binding.FieldValueByName("Region") != id {
		dui.changeSpriteSource(entity, binding, spriteSource{sprite: fmt.Sprint(binding.FieldValueByName("Sprite")), region: id})
	}
	return true
}

func (dui *WorkspaceDetailsUI) changeSpriteClip(entity *editor_stage_manager.StageEntity, binding *entity_data_binding.EntityDataEntry, id string) bool {
	if binding.Gen.RegisterKey != sprite.BindingKey() {
		return false
	}
	current, ok := data_binding_renderer.SpriteSettings(binding)
	if !ok || current.Clip == id {
		return true
	}
	source := spriteSource{sprite: string(current.Sprite), clip: id}
	if id == "" {
		doc, err := current.Source(dui.workspace.Value().Host.AssetDatabase().Read)
		if err == nil && len(doc.Layers) == 0 {
			source.region = doc.Regions[0].ID
			if clip, ok := doc.Clip(current.Clip); ok {
				source.region = clip.Frames[0].Region
			}
		}
	}
	dui.changeSpriteSource(entity, binding, source)
	return true
}

func (dui *WorkspaceDetailsUI) changeSpriteSource(entity *editor_stage_manager.StageEntity, binding *entity_data_binding.EntityDataEntry, source spriteSource) {
	w := dui.workspace.Value()
	current, ok := data_binding_renderer.SpriteSettings(binding)
	if !ok {
		return
	}
	old := spriteSource{string(current.Sprite), current.Region, string(current.Texture), current.Variation, current.Layer, current.Clip}
	if old == source {
		return
	}
	// A replacement sheet owns different rig IDs. Keep a copy of all the
	// previous playback controls so undo can restore the complete selection.
	h := &detailsDataChangeHistory{From: old, To: source, ValueChangeProcedure: func(v reflect.Value) {
		next := v.Interface().(spriteSource)
		next.apply(binding)
		if old.sprite != source.sprite || source.clip != "" {
			rig := current
			if next == source {
				rig = sprite.SpriteRendererEntityData{RigSpeed: 1}
			}
			value := reflect.ValueOf(rig)
			for i := range value.NumField() {
				name := value.Type().Field(i).Name
				if strings.HasPrefix(name, "Rig") {
					binding.SetFieldByName(name, value.Field(i).Interface())
				}
			}
		}
		data_binding_renderer.Updated(binding, weak.Make(w.Host), entity)
		dui.reload()
	}}
	h.Redo()
	w.ed.History().Add(h)
}

// Only show composition choices for a layered source. Labels are editable
// artwork names. Values stored in the binding remain stable on reimport.
func (dui *WorkspaceDetailsUI) spriteOptions(g *entity_data_binding.EntityDataEntry) map[string][]ui.SelectOption {
	if g.Gen.RegisterKey != sprite.BindingKey() {
		return nil
	}
	d, ok := data_binding_renderer.SpriteSettings(g)
	if !ok {
		return nil
	}
	opts := map[string][]ui.SelectOption{
		"Variation": nil, "Layer": nil, "Clip": nil,
		"DrawMode": {{Name: "Simple", Value: "0"}, {Name: "Fit", Value: "1"}, {Name: "Nine Slice", Value: "2"}},
	}
	if d.Clip == "" {
		opts["ClipSpeed"] = nil
	}
	var rig *visual2d.Rig
	if d.Sprite != "" {
		doc, err := d.Source(dui.workspace.Value().Host.AssetDatabase().Read)
		if err == nil && d.Clip == "" {
			rig = doc.Rig
		}
		if err == nil && len(doc.Clips) > 0 {
			opts["Clip"] = []ui.SelectOption{{Name: "Still image"}}
			for _, c := range doc.Clips {
				opts["Clip"] = append(opts["Clip"], ui.SelectOption{Name: c.Name, Value: c.ID})
			}
		}
		if err == nil && len(doc.Layers) > 0 {
			opts["Region"] = []ui.SelectOption{{Name: "Composition"}}
			for _, r := range doc.Regions {
				opts["Region"] = append(opts["Region"], ui.SelectOption{Name: r.Name, Value: r.ID})
			}
		}
		if d.Clip != "" {
			opts["Region"] = nil
		}
		if err == nil && len(doc.Layers) > 0 && d.Region == "" && d.Clip == "" {
			opts["Variation"] = []ui.SelectOption{{Name: "Default visibility"}}
			for _, v := range doc.Variations {
				opts["Variation"] = append(opts["Variation"], ui.SelectOption{Name: v.Name, Value: v.ID})
			}
			opts["Layer"] = []ui.SelectOption{{Name: "All visible layers"}}
			for _, l := range doc.Layers {
				opts["Layer"] = append(opts["Layer"], ui.SelectOption{Name: l.Name, Value: l.ID})
			}
		}
	}
	if rig == nil {
		// If a rig was removed on disk, keep stale controls reachable so
		// the artist can clear them and recover the sprite.
		if d.ValidateRig(visual2d.SpriteDocument{}) == nil {
			for _, f := range g.Fields {
				if strings.HasPrefix(f.Name, "Rig") {
					opts[f.Name] = nil
				}
			}
		}
	} else {
		poses := []ui.SelectOption{{Name: "Bind pose"}}
		for _, p := range rig.Poses {
			poses = append(poses, ui.SelectOption{Name: cmp.Or(p.Name, p.ID), Value: p.ID})
		}
		opts["RigPose"] = poses
		clips := []ui.SelectOption{{Name: "None"}}
		for _, c := range rig.Clips {
			clips = append(clips, ui.SelectOption{Name: cmp.Or(c.Name, c.ID), Value: c.ID})
		}
		for _, name := range []string{"RigClip", "RigBlendClip", "RigAdditiveClip"} {
			opts[name] = clips
		}
	}
	for key, id := range map[string]string{"Variation": d.Variation, "Layer": d.Layer, "Clip": d.Clip, "RigPose": d.RigPose, "RigClip": d.RigClip, "RigBlendClip": d.RigBlendClip, "RigAdditiveClip": d.RigAdditiveClip} {
		if id != "" && len(opts[key]) == 0 {
			opts[key] = []ui.SelectOption{{Name: "Clear selection"}}
		}
	}
	return opts
}

func reloadSpriteOptions(sel *ui.Select, options []ui.SelectOption, value string) {
	sel.ClearOptions()
	index := -1
	count := make(map[string]int, len(options))
	for _, opt := range options {
		count[opt.Name]++
	}
	for i, opt := range options {
		if count[opt.Name] > 1 && opt.Value != "" {
			opt.Name += " (" + opt.Value + ")"
		}
		sel.AddOption(opt.Name, opt.Value)
		if opt.Value == value {
			index = i
		}
	}
	if index < 0 {
		index = len(options)
		sel.AddOption("Missing ("+value+")", value)
	}
	sel.PickOptionWithoutEvent(index)
}
