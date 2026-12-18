package stage_workspace

import (
	"log/slog"
	"reflect"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/visual2d"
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
}

type spriteSource struct{ sprite, region, texture string }

func (s spriteSource) apply(binding *entity_data_binding.EntityDataEntry) {
	binding.SetFieldByName("Sprite", s.sprite)
	binding.SetFieldByName("Region", s.region)
	binding.SetFieldByName("Texture", s.texture)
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

// A dropped region replaces all three source fields as one undo step.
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
	current, ok := data_binding_renderer.SpriteSettings(binding)
	if !ok {
		return true
	}
	old := spriteSource{string(current.Sprite), current.Region, string(current.Texture)}
	if old == source {
		return true
	}
	h := &detailsDataChangeHistory{From: old, To: source, ValueChangeProcedure: func(v reflect.Value) {
		v.Interface().(spriteSource).apply(binding)
		data_binding_renderer.Updated(binding, weak.Make(w.Host), entity)
		dui.reload()
	}}
	h.Redo()
	w.ed.History().Add(h)
	return true
}
