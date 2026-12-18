package content_previews

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"kaijuengine.com/editor/automation"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/visual2d"
	spriteData "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Keep the effective profile and bake in the cache key. A lighting save can
// affect a single Stage, all stages, or only another target platform.
func (p *ContentPreviewer) LightingSaved() {
	var ids []string
	for _, cc := range p.ed.Cache().ListByType(db.Stage{}.TypeName()) {
		if !cc.Missing {
			ids = append(ids, cc.Id())
		}
	}
	p.GeneratePreviews(ids)
}

type stagePreviewInputs struct {
	Lighting string
	Files    map[string]stageFileStamp
}

type stageFileStamp struct {
	Path, Product, Filter                      string
	Modified, Size, SourceModified, SourceSize int64
}

func stageInputsPath(preview string) string {
	return filepath.Join(filepath.Dir(preview), "stage-inputs", filepath.Base(preview)+".json")
}

func lightingKey(cfg lighting.Config, id string) (string, error) {
	raw, err := json.Marshal([]any{cfg.Resolve(id, runtime.GOOS), cfg.BakeFor(id, runtime.GOOS)})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func (p *ContentPreviewer) stageStamp(cc db.CachedContent) (stageFileStamp, error) {
	if cc.Missing {
		return stageFileStamp{}, fmt.Errorf("missing Stage dependency %q", cc.Id())
	}
	fs := p.ed.ProjectFileSystem()
	info, err := fs.Stat(cc.ContentPath())
	if err != nil {
		return stageFileStamp{}, err
	}
	stamp := stageFileStamp{Path: cc.Path, Product: cc.Product, Filter: cc.Filter(),
		Modified: info.ModTime().UnixNano(), Size: info.Size()}
	// The isolated worker reads original model sources, while reimport can
	// also replace a converted product or an embedded texture.
	if cc.Product != "" {
		source, err := fs.Stat(cc.Path)
		if err != nil {
			return stageFileStamp{}, err
		}
		stamp.SourceModified, stamp.SourceSize = source.ModTime().UnixNano(), source.Size()
	}
	return stamp, nil
}

func (p *ContentPreviewer) stageInputsCurrent(inputs stagePreviewInputs, id, key string) bool {
	if _, found := inputs.Files[id]; !found || inputs.Lighting != key {
		return false
	}
	for asset, stamp := range inputs.Files {
		cc, err := p.ed.Cache().Read(asset)
		if err != nil {
			return false
		}
		if current, err := p.stageStamp(cc); err != nil || current != stamp {
			return false
		}
	}
	return true
}

// The minimized Stage tables already include every descendant. Track the
// owning model for submeshes, plus both instance and default material textures.
func (p *ContentPreviewer) stageInputs(cc db.CachedContent, profile lighting.Profile, key string) (stagePreviewInputs, error) {
	inputs := stagePreviewInputs{Lighting: key, Files: make(map[string]stageFileStamp)}
	fs := p.ed.ProjectFileSystem()
	stamp, err := p.stageStamp(cc)
	if err != nil {
		return inputs, err
	}
	inputs.Files[cc.Id()] = stamp
	raw, err := fs.ReadFile(cc.ContentPath())
	if err != nil {
		return inputs, err
	}
	var refs stages.StageJson
	if err := json.Unmarshal(raw, &refs); err != nil {
		return inputs, err
	}
	pending := append(refs.Materials, refs.Textures...)
	hasGeometry := slices.ContainsFunc(refs.Meshes, func(mesh string) bool { return mesh != "" })
	var visit func([]stages.EntityDescriptionJson)
	visit = func(entities []stages.EntityDescriptionJson) {
		for i := range entities {
			for _, b := range entities[i].DataBinding {
				if b.RegistraionKey != spriteData.BindingKey() && b.RegistraionKey != grid.LayerBindingKey() {
					continue
				}
				hasGeometry = true
				for _, field := range []string{"Sprite", "Texture", "Material", "Tileset"} {
					if id, ok := b.Fields[field].(string); ok && id != "" {
						pending = append(pending, id)
					}
				}
			}
			visit(entities[i].Children)
		}
	}
	visit(refs.Entities)
	if !hasGeometry {
		return inputs, fmt.Errorf("stage %q has no mesh geometry", cc.Id())
	}
	for _, mesh := range refs.Meshes {
		pending = append(pending, kaiju_mesh.ParseMeshRef(mesh).Asset)
	}
	for _, pass := range profile.Post.Passes {
		if pass.Asset != "" {
			pending = append(pending, pass.Asset)
		}
	}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		if _, ok := inputs.Files[id]; ok || id == "" {
			continue
		}
		asset, err := p.ed.Cache().Read(id)
		if err != nil { // Built-in meshes, materials and textures have no project file.
			continue
		}
		stamp, err := p.stageStamp(asset)
		if err != nil {
			return inputs, err
		}
		inputs.Files[id] = stamp
		if asset.Config.Type == (db.Sprite{}).TypeName() {
			raw, err := fs.ReadFile(asset.ContentPath())
			if err != nil {
				return inputs, err
			}
			doc, err := visual2d.DecodeSprite(raw, id)
			if err != nil {
				return inputs, err
			}
			pending = append(pending, doc.TextureIDs()...)
		}
		if asset.Config.Type == (db.Material{}).TypeName() {
			raw, err := fs.ReadFile(asset.ContentPath())
			if err != nil {
				return inputs, err
			}
			var mat struct {
				Textures        []rendering.MaterialTextureData
				PrepassMaterial string
			}
			if err := json.Unmarshal(raw, &mat); err != nil {
				return inputs, err
			}
			pending = append(pending, mat.PrepassMaterial)
			for _, slot := range mat.Textures {
				pending = append(pending, slot.Texture)
			}
		}
	}
	return inputs, nil
}

// Restore the save subscriptions on a disk hit, without reopening the Stage.
func (p *ContentPreviewer) useCachedStagePreview(id, key string) bool {
	data, err := p.ed.ProjectFileSystem().ReadFile(stageInputsPath(p.previewPath(id)))
	var inputs stagePreviewInputs
	if err != nil || json.Unmarshal(data, &inputs) != nil || !p.previewExists(id) || !p.stageInputsCurrent(inputs, id, key) {
		return false
	}
	p.trackInputs(id, slices.Sorted(maps.Keys(inputs.Files)))
	return true
}

func (p *ContentPreviewer) cacheStagePreview(cc db.CachedContent) ([]byte, error) {
	fs, id := p.ed.ProjectFileSystem(), cc.Id()
	cfg, err := lighting.ReadProject(fs)
	if err != nil {
		return nil, err
	}
	key, err := lightingKey(cfg, id)
	if err != nil {
		return nil, err
	}
	if p.useCachedStagePreview(id, key) {
		return nil, nil
	}
	inputs, err := p.stageInputs(cc, cfg.Resolve(id, runtime.GOOS), key)
	if err != nil {
		return nil, err
	}
	p.trackInputs(id, slices.Sorted(maps.Keys(inputs.Files)))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	frame, err := automation.RenderStageThumbnail(ctx, fs.Root.Name(), id, cfg)
	if err != nil {
		return nil, err
	}
	thumb, err := wideThumbnail(frame)
	if err != nil {
		return nil, err
	}
	cfg, err = lighting.ReadProject(fs)
	if err != nil {
		return nil, err
	}
	key, err = lightingKey(cfg, id)
	if err != nil {
		return nil, err
	}
	if !p.stageInputsCurrent(inputs, id, key) {
		p.GeneratePreviews([]string{id})
		return nil, context.Canceled
	}
	data, err := json.Marshal(inputs)
	if err != nil {
		return nil, err
	}
	path := stageInputsPath(p.previewPath(id))
	if err := fs.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	if err := p.writePreviewFile(id, thumb); err != nil {
		return nil, err
	}
	return thumb, fs.WriteFile(path, data, 0644)
}
