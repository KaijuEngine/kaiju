package editor_workspace

import (
	"errors"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering/textures"
)

// RefreshStreamingMaterials publishes a texture setting change after the
// asset index points at the new page product. Both inspector and MCP use it.
func RefreshStreamingMaterials(ed WorkspaceEditorInterface, ids []string) error {
	var failures []error
	for _, id := range ids {
		ed.Events().OnContentChangesSaved.Execute(id)
		if workspace, ok := ed.Workspace("material"); ok {
			if studio, ok := workspace.(interface{ StreamingMaterialUpdated(string) error }); ok {
				failures = append(failures, studio.StreamingMaterialUpdated(id))
				continue
			}
		}
		cache := ed.Host().MaterialCache()
		if _, loaded := cache.FindMaterial(id); loaded {
			if err := cache.ReplaceMaterial(id); err != nil {
				failures = append(failures, err)
			} else {
				ed.StageView().Manager().SyncMaterialBindings(id)
			}
		}
	}
	return errors.Join(failures...)
}

// RefreshTexture updates the same texture handles for a manual reimport
// and a file watcher event. UI documents may refer to a source by path.
func RefreshTexture(host *engine.Host, cc content_database.CachedContent) {
	keys := []string{cc.Id()}
	if !cc.Virtual {
		keys = append(keys, cc.Path, strings.TrimPrefix(cc.Path, "Content/"))
	}
	for _, key := range keys {
		for _, filter := range []textures.Filter{textures.TextureFilterLinear, textures.TextureFilterNearest} {
			if err := host.TextureCache().ReloadTexture(key, filter); err != nil {
				slog.Warn("reloading texture", "path", cc.Path, "error", err)
			}
			if cc.Filter() != "" {
				break
			}
		}
	}
}
