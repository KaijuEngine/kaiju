package editor_workspace

import (
	"log/slog"
	"strings"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering/textures"
)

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
