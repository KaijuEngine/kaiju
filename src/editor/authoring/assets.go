package authoring

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering"
)

func (d *Document) instantiate(key string) (entity, error) {
	e, err := d.readTemplate(key)
	if err == nil {
		d.regenerateIDs(&e)
	}
	return e, err
}

func (d *Document) readTemplate(key string) (entity, error) {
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
	return e, nil
}

// Load data only for an explicit lookup. Listing content should never need
// to open every source, compile a shader or allocate GPU resources.
func (d *Document) assetDetails(cc db.CachedContent) (args, error) {
	result := assetInfo(cc)
	result["tags"] = slices.Sorted(maps.Keys(cc.Config.Tags))
	result["inheritedTags"] = slices.Sorted(maps.Keys(cc.Defaults.Tags))
	result["filter"] = cc.Filter()
	d.virtualTextureDetails(cc, result)
	if cc.CanSetTextureFilter() {
		result["filterMode"] = cmp.Or(cc.Config.Filter, "Inherit")
		result["inheritedFilter"] = cc.Defaults.Filter
	}
	if d.Files == nil || cc.Virtual {
		return result, nil
	}
	info, err := d.Files.Stat(cc.Path)
	if err != nil {
		return nil, err
	}
	result["size"] = info.Size()
	switch cc.Config.Type {
	case "SVG":
		if err := cc.ImportError(); err != nil {
			result["importError"] = err.Error()
		} else if meta, ok := cc.SVGMetadata(); ok {
			details := args{}
			if meta.HasWidth {
				details["width"], details["widthUnit"] = meta.Width, meta.WidthUnit
			}
			if meta.HasHeight {
				details["height"], details["heightUnit"] = meta.Height, meta.HeightUnit
			}
			if meta.HasViewBox {
				details["viewBox"] = meta.ViewBox
			}
			result["svg"] = details
		}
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

func (d *Document) AlwaysPackage() (args, error) {
	if d.Files == nil || d.Cache == nil {
		return nil, errors.New("project assets unavailable")
	}
	review, err := project.ReviewAlwaysPackage(d.Files, d.Cache, d.KeepAssets)
	if err != nil {
		return nil, err
	}
	rows := []args{}
	for _, id := range slices.Sorted(maps.Keys(review.Assets)) {
		r := review.Assets[id]
		rows = append(rows, args{"id": r.ID, "path": r.Path, "asset": r.Asset, "folders": r.Folders, "expressions": r.Expressions, "export": r.Export, "stock": r.Stock})
	}
	return args{"assets": rows, "warnings": review.Warnings}, nil
}

func (d *Document) SetAlwaysPackage(a args) (args, error) {
	if d.Files == nil || d.Cache == nil {
		return nil, errors.New("project assets unavailable")
	}
	id, _ := a["id"].(string)
	dir, _ := a["folder"].(string)
	enabled, ok := a["enabled"].(bool)
	if !ok || (id == "") == (dir == "") {
		return nil, errors.New("provide enabled and either an asset id or a Content folder")
	}
	var err error
	if dir != "" {
		err = db.EditFolderDefaults(d.Files, dir, func(defaults *db.FolderDefaults) { defaults.AlwaysPackage = enabled })
	} else {
		err = d.Cache.SetAlwaysPackage(d.Files, []string{id}, enabled)
	}
	if err != nil {
		return nil, err
	}
	return args{"packaging": true, "id": id, "folder": dir, "enabled": enabled}, nil
}

// SetTextureFilter runs at commit, under the editor or headless project lock.
func (d *Document) SetTextureFilter(id, mode string) (args, error) {
	if d.Files == nil || d.Cache == nil {
		return nil, errors.New("project assets unavailable")
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	if err := d.Cache.SetTextureFilter(d.Files, id, mode); err != nil {
		return nil, err
	}
	return args{"id": id, "updated": true, "filterMode": mode}, nil
}

func (d *Document) virtualTextureDetails(cc db.CachedContent, result args) {
	if !cc.CanSetVirtualTexture() {
		return
	}
	result["virtualTexture"] = cc.VirtualTextureMode()
	result["udimAvailable"] = cc.CanSetUDIM()
	if d.Files != nil {
		if set, err := cc.UDIMInfo(d.Files); err != nil {
			result["udimError"] = err.Error()
		} else if set != nil {
			result["udim"] = set
		}
	}
}

func (d *Document) SetVirtualTexture(ctx context.Context, id, mode string) (args, error) {
	if d.Files == nil || d.Cache == nil {
		return nil, errors.New("project assets unavailable")
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	changed, err := d.Cache.SetVirtualTexture(ctx, d.Files, id, mode)
	if err != nil {
		return nil, err
	}
	return args{"id": id, "updated": true, "virtualTexture": mode, "updatedMaterials": changed}, nil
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
