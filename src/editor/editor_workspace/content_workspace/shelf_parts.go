package content_workspace

import (
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// ShelfPart is a stable child selection in either asset browser.
type ShelfPart struct{ Key, Name string }

func shelfParts(ed editor_workspace.WorkspaceEditorInterface, cc db.CachedContent) []ShelfPart {
	var out []ShelfPart
	if cc.Config.Type == "Sprite" {
		data, err := ed.ProjectFileSystem().ReadFile(cc.Path)
		if err != nil {
			slog.Warn("Loading sprite", "error", err)
			return nil
		}
		d, err := visual2d.DecodeSprite(data, cc.Id())
		if err != nil {
			slog.Warn("Loading sprite", "error", err)
			return nil
		}
		for _, r := range d.Regions {
			out = append(out, ShelfPart{r.ID, r.Name})
		}
	} else {
		for _, m := range contentWorkspaceMeshSubmeshes(cc.Config.Mesh) {
			out = append(out, ShelfPart{m.Key, m.Name})
		}
	}
	return out
}

func EntryReference(e *document.Element, id, key string) string {
	if key != "" && e.Attribute("data-type") == "sprite" {
		return id + "#region=" + key
	}
	return kaiju_mesh.MeshRefString(id, key)
}

func PreviewEntryID(id string) string {
	if asset, key, ok := strings.Cut(id, "#region="); ok {
		return contentWorkspaceSubmeshElementId(asset, key)
	}
	ref := kaiju_mesh.ParseMeshRef(id)
	if ref.Key != "" {
		return contentWorkspaceSubmeshElementId(ref.Asset, ref.Key)
	}
	return id
}
