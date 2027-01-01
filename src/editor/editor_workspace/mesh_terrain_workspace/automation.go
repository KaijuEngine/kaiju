package mesh_terrain_workspace

import (
	"errors"
	"reflect"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// The editor asks about readiness frequently. No mesh copies or GPU readbacks
// are needed until a capture is requested.
func (w *Workspace) AutomationPreviewStatus() (ready, dirty bool) {
	s, v := w.previewSession(), w.PreviewRenderView()
	dirty = w.session != nil && w.session.Dirty
	ready = w.opened && s != nil && !s.Stroking() && len(s.Mesh.Indices) != 0 &&
		v != nil && v.Enabled() && v.Target() != nil && w.view.surface.data != nil &&
		(!w.view.needsSections(s) || (w.view.currentCook(s, w.view.activeRegion()) && len(w.view.cook.drawings) > 0))
	if ready && w.view.mode == rvtView {
		stats, ok := w.view.cook.rvt.stats(w.Host)
		ready = ok && stats.Resident > 0
	}
	return
}

// TerrainFrame identifies the visible preview across an asynchronous readback.
// A trial can differ from the document returned by terrain.current.
type TerrainFrame struct {
	View     *rendering.RenderView
	ID, Mode string
	Revision uint64
	Trial    bool
	// Compare snapshots, not the mutable render view. A new trial may
	// have the same document ID and revision as the previous trial.
	session       *mt.Session
	channel       string
	eye, target   matrix.Vec3
	yaw, pitch    matrix.Float
	surface       displayMode
	overlays      uint64
	width, height int
	clusters      clusterOptions
	buildBounds   bool
}

func (w *Workspace) TerrainCaptureFrame() (TerrainFrame, error) {
	if ready, _ := w.AutomationPreviewStatus(); !ready {
		return TerrainFrame{}, errors.New("show a Mesh Terrain surface, finish the current stroke and wait for the preview")
	}
	s := w.previewSession()
	v := &w.view
	v.applyPendingFrame()
	c := v.view.Camera().(*cameras.TurntableCamera)
	width, height := v.view.Target().Size()
	return TerrainFrame{
		overlays: v.overlayRevision,
		View:     v.view, ID: s.Doc.ID, Revision: s.Revision, Mode: displayNames[v.mode], Trial: w.preview != nil,
		session: s, channel: v.weightChannel(), surface: v.surfaceMode(), clusters: v.cook.options, buildBounds: w.buildBounds,
		eye: c.Position(), target: c.LookAt(), yaw: c.Yaw(), pitch: c.Pitch(), width: width, height: height,
	}, nil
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

// A visible tool trial belongs to the person who started it. Even a
// revision-matched request cannot replace that trial or a half-typed edit.
func (w *Workspace) canChangeTerrain() error {
	if w.preview != nil {
		return errors.New("accept or discard the existing Mesh Terrain preview first")
	}
	return w.checkInteraction()
}

// CheckAutomationAction protects trials and in-progress edits from editor
// commands dispatched through MCP, including workspace undo and redo.
func (w *Workspace) CheckAutomationAction() error { return w.canChangeTerrain() }

func (w *Workspace) checkInteraction() error {
	if w.session == nil || w.terrainInteracting() || w.IsBlurred || w.IsFocusedOnInput() {
		return errors.New("finish the current Mesh Terrain interaction first")
	}
	return nil
}

// ShowTerrain loads through the same source store as the workspace picker.
// It never treats a new document as permission to discard existing work.
func (w *Workspace) ShowTerrain(path, name string) error {
	if err := w.canChangeTerrain(); err != nil {
		return err
	}
	if w.session.Dirty {
		return errors.New("save the unsaved Mesh Terrain document before switching")
	}
	var next *mt.Session
	var err error
	if path != "" {
		next, err = mt.Open(w.ed.ProjectFileSystem().Root, path)
	} else if name != "" {
		if w.ed.ProjectFileSystem().FileExists(w.newSourcePath(name)) {
			return errors.New("terrain already exists, open its saved path or choose a new name")
		}
		next, err = mt.New(name, mt.Mesh{})
		if err == nil {
			next.MarkClean()
		}
	} else {
		next, err = w.fresh()
	}
	if err != nil {
		return err
	}
	w.replace(next)
	w.status(terrainText{w.messages()}.Format("editor.terrain.openedName", "Opened {name}", localization.Args{"name": next.Doc.Name}))
	return nil
}

// A proposal owns its private draft until the artist or a subsequent
// revision-checked command explicitly accepts or discards it.
func (w *Workspace) PreviewTerrain(draft *mt.Session) error {
	if err := w.canChangeTerrain(); err != nil {
		return err
	}
	if draft == nil || draft.Doc.ID != w.session.Doc.ID || draft.Path != w.session.Path {
		return errors.New("preview belongs to a different terrain")
	}
	w.preview, w.proposal, w.previewReplace = draft, draft, false
	w.trialControls()
	w.view.refresh()
	if len(w.session.Mesh.Indices) == 0 {
		w.view.frame()
	}
	w.status(proposalSummary(w.session, draft))
	return nil
}

func (w *Workspace) TerrainProposal() (*mt.Session, error) {
	if w.proposal == nil || w.preview != w.proposal {
		return nil, errors.New("no pending Mesh Terrain proposal")
	}
	return w.proposal.Clone(), nil
}

func (w *Workspace) AcceptTerrain() error {
	if err := w.checkInteraction(); err != nil {
		return err
	}
	if w.proposal == nil || w.preview != w.proposal {
		return errors.New("no pending Mesh Terrain proposal")
	}
	return w.commitTerrain(w.proposal)
}

func (w *Workspace) DiscardTerrain() error {
	if err := w.checkInteraction(); err != nil {
		return err
	}
	if w.proposal == nil || w.preview != w.proposal {
		return errors.New("no pending Mesh Terrain proposal")
	}
	w.cancelTrial()
	return nil
}

// ApplyTerrain receives a revision-checked copy on the editor thread.
func (w *Workspace) ApplyTerrain(draft *mt.Session) error {
	if err := w.canChangeTerrain(); err != nil {
		return err
	}
	return w.commitTerrain(draft)
}

func (w *Workspace) commitTerrain(draft *mt.Session) error {
	if draft == nil || draft.Doc.ID != w.session.Doc.ID || draft.Path != w.session.Path {
		return errors.New("draft belongs to a different terrain")
	}
	wasEmpty := len(w.session.Mesh.Indices) == 0
	oldLayer := w.session.Layer(w.session.Active)
	oldActive := w.session.Active
	if err := w.session.Edit(func(doc *mt.Document) error { *doc = draft.Doc; return nil }); err != nil {
		return err
	}
	w.session.Active = draft.Active
	// A document patch can arrive between finishing a numeric edit and
	// pressing Update. Keep that draft, but never bind it to a changed row.
	detached := false
	if w.loaded && oldLayer != nil && w.operation >= 0 && w.operation < len(oldLayer.Operations) {
		next := w.session.Layer(w.session.Active)
		before := oldLayer.Operations[w.operation]
		if oldActive != draft.Active || next == nil || oldLayer.Name != next.Name ||
			w.operation >= len(next.Operations) || !reflect.DeepEqual(before, next.Operations[w.operation]) {
			before.Hidden = false
			detached = !reflect.DeepEqual(before, w.op)
			w.loaded = false
			if !detached && next != nil && oldActive == draft.Active && oldLayer.Name == next.Name && w.operation < len(next.Operations) {
				w.op = next.Operations[w.operation].CloneSettings()
				w.op.Hidden = false
				w.loaded = true
			}
		}
	}
	if !w.loaded {
		w.operation = -1
		if wasEmpty && reflect.DeepEqual(w.op, defaultOperation("rectangle")) && len(w.session.Mesh.Indices) > 0 {
			w.op = defaultOperation("offset")
		}
	}
	w.plants.selected = nil
	if _, ok := w.session.Mesh.Weights[w.view.channel]; !ok {
		w.view.channel = ""
	}
	w.changed()
	if w.opened {
		w.showTool()
	}
	if wasEmpty && len(w.session.Mesh.Indices) > 0 {
		w.view.frame()
	}
	if detached {
		w.status(w.messages().Label("editor.terrain.theSelectedOperationChangedYourSettingsAre", "The selected operation changed. Your settings are still here. Load a row before updating."))
	} else {
		w.status(w.messages().Label("editor.terrain.appliedTerrainEdits", "Applied terrain edits."))
	}
	return nil
}
