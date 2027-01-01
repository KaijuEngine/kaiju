package mesh_terrain_workspace

import (
	"errors"
	"path"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/localization"
)

func (w *Workspace) newSourcePath(name string) string {
	if folder := w.ed.Cache().Destination(); folder != "Content" {
		return terrain.SourcePath(folder, name)
	}
	return terrain.DefaultPath(name)
}

func (w *Workspace) refreshFolderHint() {
	w.el("saveFolder").UI.ToInput().SetPlaceholder(path.Dir(w.newSourcePath("Terrain")))
}

func (w *Workspace) resetFolder() {
	text := ""
	if w.session.Path != "" {
		text = path.Dir(w.session.Path)
	}
	w.el("saveFolder").UI.ToInput().SetTextWithoutEvent(text)
	w.refreshFolderHint()
}

// The folder field only sets a destination for new assets. Moving an existing
// asset is a Content Browser operation, which preserves its GUID.
func (w *Workspace) saveDestination(asCopy bool, folder string) (string, error) {
	s := w.session
	if s == nil {
		return "", errors.New("Open the Terrain tab first.")
	}
	if s.Stroking() {
		return "", errors.New("Finish the active Mesh Terrain stroke first.")
	}
	if w.preview != nil {
		return "", errors.New("Apply or discard the tool preview before saving.")
	}
	if !asCopy && s.Path != "" {
		if folder != "" {
			return "", errors.New("existing terrain assets save in place. Use Save as to choose another folder")
		}
		if w.assetID != "" && w.ed.Cache().SourcePath(w.assetID) != s.Path {
			return "", errors.New("the terrain asset moved or was removed. Reopen it or use Save as to keep your changes")
		}
		return s.Path, nil
	}
	if folder == "" {
		folder = w.el("saveFolder").UI.ToInput().Text()
	}
	file := w.newSourcePath(s.Doc.Name)
	if folder != "" {
		folder = strings.TrimSuffix(strings.ReplaceAll(strings.TrimSpace(folder), "\\", "/"), "/")
		file = terrain.SourcePath(folder, s.Doc.Name)
	}
	if !strings.HasPrefix(file, "Content/") || !terrain.IsSourcePath(file) {
		return "", errors.New("choose a project folder under Content, such as Content/Terrains")
	}
	if strings.EqualFold(file, s.Path) {
		return "", errors.New("change the terrain name or save folder before saving a copy")
	}
	return file, nil
}

func (w *Workspace) watchTerrainAsset() {
	renamed := &w.ed.Events().OnContentRenamed
	token := renamed.Add(func(id string) {
		if w.assetID == "" || id != w.assetID {
			return
		}
		if err := w.followTerrainAsset(); err != nil {
			w.status(w.terrainDiagnostic(err))
			return
		}
		if w.opened {
			w.showDocument()
			w.status(w.messages().FormatLabel("editor.terrain.editingPath", "Editing {path}", localization.Args{"path": w.session.Path}))
		}
	})
	w.stopWatchingAsset = func() { renamed.Remove(token) }
}

func (w *Workspace) ContentGuidChanged(c project.ContentGuidChange) {
	if w.assetID == c.From {
		w.assetID = c.To
	}
}

// Keep the session and its undo history when the browser moves the asset.
// Relocate checks the original digest before adopting the new path.
func (w *Workspace) followTerrainAsset() error {
	if w.assetID == "" {
		return nil
	}
	file := w.ed.Cache().SourcePath(w.assetID)
	if file == w.session.Path {
		return nil
	}
	if file == "" {
		return errors.New("terrain asset unavailable. Use Save as to keep your changes")
	}
	old := path.Dir(w.session.Path)
	if err := w.session.Relocate(w.ed.ProjectFileSystem().Root, file); err != nil {
		return err
	}
	if w.el("saveFolder").UI.ToInput().Text() == old {
		w.resetFolder()
	}
	return nil
}
