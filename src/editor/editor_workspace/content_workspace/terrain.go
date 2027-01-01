package content_workspace

import (
	"errors"

	"kaijuengine.com/localization"
	"log/slog"
	"path"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type terrainDrag struct {
	owner   *ContentWorkspace
	id      string
	preview *document.Element
}

func (w *ContentWorkspace) startTerrainDrag(tile *document.Element) {
	win := w.Host.Window
	if w.IsBlurred || !win.Cursor.Held() || win.Cursor.Cancelled() || !tile.UI.IsActive() {
		return
	}
	id := w.contentEntryId(tile)
	cc, err := w.cache.Read(id)
	if err != nil || cc.Missing || !cc.IsTerrain() || cc.ImportError() != nil {
		return
	}
	w.tooltip.Hide()
	d := &terrainDrag{owner: w, id: id, preview: w.el("terrainDragPreview")}
	windowing.SetDragData(d)
	windowing.OnDragStop.Add(d.preview.UI.Hide)
	d.preview.UIPanel.SetBackground(entryPreview(tile).UIPanel.Background())
	d.preview.UI.Show()
	d.DragUpdate()
}

func (w *ContentWorkspace) cancelTerrainDrag() {
	if d, ok := windowing.DragData().(*terrainDrag); ok && d.owner == w {
		windowing.SetDragData(nil)
	}
}

func (d *terrainDrag) DragUpdate() {
	pos := d.owner.Host.Window.NavigationPosition()
	size := d.preview.UI.Layout().PixelSize()
	d.preview.UI.Layout().SetOffset(float32(pos.X()-size.X()*0.5), float32(pos.Y()-size.Y()*0.5))
}

func (d *terrainDrag) DragEnterWorkspace(id string) {
	w := d.owner
	if id != "stage" || w.IsBlurred || !w.Doc.IsActive() {
		return
	}
	view, _ := w.editor.Workspace(id)
	target, ok := view.(interface {
		BeginTerrainDrop(string, *rendering.Texture)
	})
	if !ok {
		return
	}
	// Switching closes Content and ends its preview. Stage then owns the
	// same gesture and handles release exactly as a drag from its shelf.
	preview := d.preview.UIPanel.Background()
	if err := w.editor.SelectWorkspace(id); err != nil {
		slog.Warn("Cannot switch workspace", "error", err)
		w.contentError(w.Host.Messages.Label("editor.content.diagnostic.workspace", "Could not switch workspaces. Check pending edits and the editor log."))
		return
	}
	target.BeginTerrainDrop(d.id, preview)
}

func (w *ContentWorkspace) contentError(message string) {
	e := w.el("contentError")
	e.InnerLabel().SetText(message)
	e.UI.Show()
}

func (w *ContentWorkspace) terrainAction(id string) context_menu.ContextMenuOption {
	return context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.openTerrain", "Open Terrain"), Call: func() { w.openTerrain(id) }}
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
		slog.Warn("Cannot read terrain", "error", err)
		return errors.New(ed.Host().Messages.Label("editor.content.diagnostic.terrain", "Could not open the terrain. Check the source and editor log."))
	}
	if cc.Missing || !cc.IsTerrain() {
		return errors.New(ed.Host().Messages.Label("editor.content.relinkTheMissingTerrainBeforeOpeningIt", "Relink the missing terrain before opening it."))
	}
	const id = "mesh-terrain"
	view, _ := ed.Workspace(id)
	opener, ok := view.(interface{ OpenTerrainSource(string) })
	if !ok {
		return errors.New(ed.Host().Messages.Label("editor.content.enableTerrainInSettingsWorkspacesToOpenThis", "Enable Terrain in Settings > Workspaces to open this asset."))
	}
	if err := ed.SelectWorkspace(id); err != nil {
		slog.Warn("Cannot switch workspace", "error", err)
		return errors.New(ed.Host().Messages.Label("editor.content.diagnostic.workspace", "Could not switch workspaces. Check pending edits and the editor log."))
	}
	opener.OpenTerrainSource(cc.Path)
	return nil
}

func (w *ContentWorkspace) chooseTerrainFolder(cc db.CachedContent) {
	w.editor.BlurInterface()
	_, err := file_browser.Show(w.Host, file_browser.Config{
		Title:        w.Host.Messages.FormatLabel("editor.content.moveTerrain", "Move {name} to a Content folder", localization.Args{"name": cc.Config.Name}),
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
		slog.Warn("Cannot select folder", "error", err)
		w.contentError(w.Host.Messages.Label("editor.content.diagnostic.folder", "Choose an existing folder under Content."))
	}
}

func (w *ContentWorkspace) moveTerrain(id, folder string) {
	cc, err := w.cache.Move(id, folder, w.pfs)
	if err != nil {
		slog.Warn("moving terrain", "id", id, "error", err)
		w.contentError(contentDiagnostic(w.Host.Messages, err, w.Host.Messages.Label("editor.content.diagnostic.move", "Could not move the terrain. Check the destination and editor log.")))
		return
	}
	w.el("contentError").UI.Hide()
	w.editor.Events().OnContentRenamed.Execute(id)
	w.refreshPackaging()
	w.useFolder(path.Dir(cc.Path))
	w.focusContent(id)
}
