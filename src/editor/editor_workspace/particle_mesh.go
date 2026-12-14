package editor_workspace

import (
	"log/slog"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
)

// RefreshParticleMeshes handles both watched source changes and Reimport.
func RefreshParticleMeshes(host *engine.Host, cc content_database.CachedContent) {
	var keys []string
	if cfg := cc.Config.Mesh; cfg != nil {
		for _, sub := range cfg.Submeshes {
			keys = append(keys, sub.Key)
		}
	}
	if err := effects.RefreshParticleMeshes(host, cc.Id(), keys); err != nil {
		slog.Warn("refreshing particle meshes", "path", cc.Path, "error", err)
	}
}
