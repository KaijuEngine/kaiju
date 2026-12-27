package content_workspace

import (
	"log/slog"
	"path"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	terrain "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
)

// Terrain sources live outside Content and have no runtime asset ID.
// Keep them out of cache selection, packaging and batch asset operations.
func (w *ContentWorkspace) refreshTerrainSources() {
	w.el("terrainUnavailable").UI.Hide()
	paths, err := terrain.SourcePaths(w.pfs.Root)
	if err != nil {
		slog.Error("Listing terrain sources", "error", err)
	}
	for i, row := range w.rows(w.el("terrainTemplate"), len(paths)) {
		row.SetAttribute("data-path", paths[i])
		row.Children[1].InnerLabel().SetText(strings.TrimSuffix(path.Base(paths[i]), ".terrain.json"))
	}
}

func (w *ContentWorkspace) filterTerrainSources() bool {
	list := w.el("terrainSources")
	found := false
	for _, row := range list.Children[1:] {
		source := db.CachedContent{Path: row.Attribute("data-path")}
		source.Config.Type = "Terrain"
		match := w.query == "" || runQueryOnContent(&source, w.query)
		row.UI.SetVisibility(match)
		found = found || match
	}
	w.el("terrainHeading").UI.SetVisibility(found)
	if !found {
		w.el("terrainUnavailable").UI.Hide()
	}
	list.UI.SetVisibility(found)
	return found
}

func (w *ContentWorkspace) terrainMenu(row *document.Element) {
	w.tooltip.Hide()
	w.showContentMenu([]context_menu.ContextMenuOption{
		{Label: "Open Terrain", Call: func() { w.openTerrainSource(row) }},
	})
}

func (w *ContentWorkspace) openTerrainSource(row *document.Element) {
	const id = "mesh-terrain"
	view, _ := w.editor.Workspace(id)
	opener, ok := view.(interface{ OpenTerrainSource(string) })
	if !ok {
		w.el("terrainUnavailable").UI.Show()
		return
	}
	file := row.Attribute("data-path")
	if err := w.editor.SelectWorkspace(id); err != nil {
		w.el("terrainUnavailable").UI.Show()
		slog.Error("Opening Terrain workspace", "error", err)
		return
	}
	opener.OpenTerrainSource(file)
}
