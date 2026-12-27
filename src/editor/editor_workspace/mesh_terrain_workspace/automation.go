package mesh_terrain_workspace

import (
	"errors"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/rendering"
)

// The editor asks about readiness frequently. No mesh copies or GPU readbacks
// are needed until a capture is requested.
func (w *Workspace) AutomationPreviewStatus() (ready, dirty bool) {
	s, v := w.previewSession(), w.PreviewRenderView()
	dirty = w.session != nil && w.session.Dirty
	ready = w.opened && s != nil && !s.Stroking() && len(s.Mesh.Indices) != 0 &&
		v != nil && v.Enabled() && v.Target() != nil && w.view.surface.data != nil &&
		(w.view.mode != clusters || len(w.view.cook.drawings) > 0)
	return
}

// TerrainFrame identifies the visible preview across an asynchronous readback.
// A trial can differ from the document returned by terrain.current.
type TerrainFrame struct {
	View     *rendering.RenderView
	ID, Mode string
	Revision uint64
	Trial    bool
}

func (w *Workspace) TerrainCaptureFrame() (TerrainFrame, error) {
	if ready, _ := w.AutomationPreviewStatus(); !ready {
		return TerrainFrame{}, errors.New("show a Mesh Terrain surface, finish the current stroke and wait for the preview")
	}
	s := w.previewSession()
	return TerrainFrame{View: w.PreviewRenderView(), ID: s.Doc.ID, Revision: s.Revision, Mode: displayNames[w.view.mode], Trial: w.preview != nil}, nil
}

func (w *Workspace) EditingTerrain(path string) bool {
	return w.session != nil && w.session.Path != "" && strings.EqualFold(path, w.session.Path)
}

// TerrainSnapshot leaves the live document and undo stacks on the UI thread.
func (w *Workspace) TerrainSnapshot() (*mt.Session, error) {
	if w.session == nil || w.session.Stroking() {
		return nil, errors.New("finish the active Mesh Terrain stroke first")
	}
	return w.session.Clone(), nil
}

// ApplyTerrain receives a revision-checked copy on the editor thread.
func (w *Workspace) ApplyTerrain(draft *mt.Session) error {
	wasEmpty := len(w.session.Mesh.Indices) == 0
	if err := w.session.Edit(func(doc *mt.Document) error { *doc = draft.Doc; return nil }); err != nil {
		return err
	}
	w.session.Active = draft.Active
	w.operation, w.species = -1, 0
	w.changed()
	if wasEmpty && len(w.session.Mesh.Indices) > 0 {
		w.view.frame()
	}
	w.status("Applied terrain edits.")
	return nil
}
