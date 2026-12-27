package content_workspace

import (
	"errors"
	"log/slog"
	"path"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
)

func (w *ContentWorkspace) contentError(message string) {
	e := w.el("contentError")
	e.InnerLabel().SetText(message)
	e.UI.Show()
}

func (w *ContentWorkspace) terrainAction(id string) context_menu.ContextMenuOption {
	return context_menu.ContextMenuOption{Label: "Open Terrain", Call: func() { w.openTerrain(id) }}
}

func (w *ContentWorkspace) openTerrain(id string) {
	if err := OpenTerrain(w.editor, id); err != nil {
		w.contentError(err.Error())
	}
}

// OpenTerrain resolves a tile's current location after a move or rename.
// Both the Stage shelf and Content Browser use the workspace's draft guard.
func OpenTerrain(ed editor_workspace.WorkspaceEditorInterface, assetID string) error {
	cc, err := ed.Cache().Read(assetID)
	if err != nil {
		return err
	}
	if cc.Missing || !cc.IsTerrain() {
		return errors.New("Relink the missing terrain before opening it.")
	}
	const id = "mesh-terrain"
	view, _ := ed.Workspace(id)
	opener, ok := view.(interface{ OpenTerrainSource(string) })
	if !ok {
		return errors.New("Enable Terrain in Settings → Workspaces to open this asset.")
	}
	if err := ed.SelectWorkspace(id); err != nil {
		return err
	}
	opener.OpenTerrainSource(cc.Path)
	return nil
}

func (w *ContentWorkspace) chooseTerrainFolder(cc db.CachedContent) {
	w.editor.BlurInterface()
	_, err := file_browser.Show(w.Host, file_browser.Config{
		Title:        "Move " + cc.Config.Name + " to a Content folder",
		StartingPath: w.pfs.FullPath(path.Dir(cc.Path)),
		OnlyFolders:  true,
		OnCancel:     w.editor.FocusInterface,
		OnConfirm: func(paths []string) {
			w.editor.FocusInterface()
			if len(paths) > 0 {
				w.moveTerrain(cc.Id(), w.pfs.NormalizePath(paths[0]))
			}
		},
	})
	if err != nil {
		w.editor.FocusInterface()
		w.contentError(err.Error())
	}
}

func (w *ContentWorkspace) moveTerrain(id, folder string) {
	cc, err := w.cache.Move(id, folder, w.pfs)
	if err != nil {
		slog.Warn("moving terrain", "id", id, "error", err)
		w.contentError(err.Error())
		return
	}
	w.el("contentError").UI.Hide()
	w.editor.Events().OnContentRenamed.Execute(id)
	w.refreshPackaging()
	w.useFolder(path.Dir(cc.Path))
	w.focusContent(id)
}
