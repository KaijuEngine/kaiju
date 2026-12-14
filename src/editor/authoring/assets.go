package authoring

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/rendering"
)

func (d *Document) instantiate(key string) (entity, error) {
	var e entity
	cc, err := d.asset(key, "Template")
	if err != nil {
		return e, err
	}
	if d.Files == nil {
		return e, errors.New("template requires a project filesystem")
	}
	raw, err := d.Files.ReadFile(cc.ContentPath())
	if err != nil {
		return e, err
	}
	if err = json.Unmarshal(raw, &e); err != nil {
		return e, fmt.Errorf("decode template %s: %w", cc.Path, err)
	}
	ids := map[string]bool{}
	list := []entity{e}
	if !visit(&list, nil, func(l *location) bool {
		id := l.id()
		if id == "" || ids[id] {
			return false
		}
		ids[id] = true
		return true
	}) {
		return e, errors.New("template has missing or duplicate entity IDs")
	}
	e.TemplateId = cc.Id()
	stages.RegenerateEntityIdsAndRewriteReferences(&e)
	return e, nil
}

// Load data only for an explicit lookup. Listing content should never need
// to open every source, compile a shader or allocate GPU resources.
func (d *Document) assetDetails(cc db.CachedContent) (args, error) {
	result := assetInfo(cc)
	result["tags"] = slices.Sorted(maps.Keys(cc.Config.Tags))
	result["inheritedTags"] = slices.Sorted(maps.Keys(cc.Defaults.Tags))
	result["filter"] = cc.Filter()
	if d.Files == nil || cc.Virtual {
		return result, nil
	}
	info, err := d.Files.Stat(cc.Path)
	if err != nil {
		return nil, err
	}
	result["size"] = info.Size()
	switch cc.Config.Type {
	case "Mesh":
		result["mesh"] = cc.Config.Mesh
	case "Material", "Shader":
		var target any = &rendering.MaterialData{}
		if cc.Config.Type == "Shader" {
			target = &rendering.ShaderData{}
		}
		if err := d.readAssetDocument(cc, target); err != nil {
			return nil, err
		}
		result[strings.ToLower(cc.Config.Type)] = target
	}
	return result, nil
}

func (d *Document) readAssetDocument(cc db.CachedContent, target any) error {
	if d.Files == nil || cc.Virtual {
		return fmt.Errorf("%s %q has no project document", cc.Config.Type, cc.Id())
	}
	raw, err := d.Files.ReadFile(cc.ContentPath())
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode %s: %w", cc.Path, err)
	}
	return nil
}
