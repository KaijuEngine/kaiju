package editor_workspace

import (
	"log/slog"

	"kaijuengine.com/rendering/textures"
)

// RefreshAtlas updates live draws and Content previews without waiting for
// the next disk scan. Both the Content menu and attached automation call it.
func RefreshAtlas(ed WorkspaceEditorInterface, id string) {
	cc, err := ed.Cache().Read(id)
	if err != nil {
		return
	}
	for _, f := range []textures.Filter{textures.TextureFilterNearest, textures.TextureFilterLinear} {
		if err := ed.Host().TextureCache().ReloadTexture(id, f); err != nil {
			slog.Warn("reloading atlas page", "id", id, "error", err)
		}
		if cc.Filter() != "" {
			break
		}
	}
	ed.Events().OnContentChangesSaved.Execute(id)
	ed.Events().OnContentRefreshed.Execute([]string{id})
}
