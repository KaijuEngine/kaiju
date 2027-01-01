package material_workspace

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/localization"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// All Studio automation runs on the editor thread. Source crossing that
// boundary is detached so a subsequent Lua edit cannot mutate Studio history.
type PreviewOptions struct {
	Playing                *bool
	Speed                  *float64
	Pose                   *authoring.StudioPose
	Ground, Shadows        *bool
	DisplayRevision        string
	Input                  string
	Fraction               matrix.Float
	Mesh, Rig, Scope, Node string
	Exposure               *matrix.Float
	Compare                *bool
	Origin                 ms.State
	Audition               *ms.State
}

func (w *Workspace) AutomationState() (map[string]any, error) {
	if w.state.Doc.Version == 0 {
		return nil, errors.New("open Materials or preview a material first")
	}
	source := w.state.Clone()
	base, path := "", ""
	if w.assetID != "" {
		base = ms.Revision(w.baseline)
		path = w.ed.Cache().SourcePath(w.assetID)
	}
	info := map[string]any{
		"state": source, "id": w.assetID, "path": path, "revision": ms.Revision(source),
		"baseRevision": base, "dirty": w.dirty, "active": w.active, "build": w.previewStatus(),
		"mesh": w.preview.meshID, "rig": strings.ToLower(rigs[w.preview.rig]),
		"exposure": w.preview.exposure, "compare": w.preview.comparing(), "node": w.soloID, "scope": w.soloScope,
	}
	x := &w.exploration
	info["pose"], info["shadows"], info["ground"] = w.preview.motion.pose(), w.preview.shadows, !w.preview.hideGround
	info["clips"] = w.preview.motion.clips
	info["playing"], info["speed"] = w.preview.motion.playing, w.preview.motion.speed
	info["displayRevision"] = info["revision"]
	if x.sampling || x.audition != nil && x.tool == "Responses" {
		sample := w.previewSource().Clone()
		info["input"], info["fraction"] = x.response, x.value
		info["sample"], info["displayRevision"] = sample, ms.Revision(sample)
	}
	return info, nil
}

func (w *Workspace) previewStatus() string {
	if !w.active {
		return "Inactive"
	}
	if w.preview.pending != nil {
		return "Building preview"
	}
	return w.preview.status
}

func (w *Workspace) checkEdit(revision, displayRevision string) error {
	x := &w.exploration
	// An automation audition can be replaced or dismissed from its own
	// snapshot. A manual scrub, a branch comparison or a pending gesture
	// still owns the artist's view.
	if x.drag != nil || x.busy || x.sampling || x.audition != nil && (x.tool != "Responses" || revision == "" || displayRevision != ms.Revision(*x.audition)) {
		return errors.New("finish the active surface edit or audition first")
	}
	if displayRevision != "" && displayRevision != ms.Revision(w.previewSource()) {
		return errors.New("Material Studio preview changed, refresh material.current")
	}
	if w.cancelSave != nil || w.quality.job != nil || w.graph.drag != "" || w.dragEffect != "" || w.dragLayer != "" ||
		w.active && (w.IsBlurred || w.IsFocusedOnInput()) {
		return errors.New("finish the current Material Studio operation first")
	}
	if revision != "" && (w.state.Doc.Version == 0 || revision != ms.Revision(w.state)) {
		return errors.New("Material Studio changed, inspect material.current and retry")
	}
	return nil
}

func (w *Workspace) validatePreview(s ms.State, id, revision string, o PreviewOptions) (int, error) {
	if err := w.checkEdit(revision, o.DisplayRevision); err != nil {
		return 0, err
	}
	if w.dirty && (w.assetID != id || (revision == "" && ms.Revision(w.state) != ms.Revision(s))) {
		return 0, errors.New("unsaved changes in Material Studio, edit material.current or save the open document")
	}
	if revision != "" && w.assetID != id {
		return 0, errors.New("Material Studio switched documents, inspect material.current and retry")
	}
	if s.Doc.Domain == materials.DomainCamera && (o.Node != "" || o.Compare != nil && *o.Compare || o.Audition != nil) {
		return 0, errors.New("Camera Effects use the full-frame preview. Omit node, compare and audition")
	}
	if o.Compare != nil && *o.Compare && w.preview.pinned == nil && (!w.active || w.previewStatus() != "Live" || w.preview.live == nil) {
		return 0, errors.New("wait for a live studio preview before using compare")
	}
	if o.Audition != nil && (w.preview.pinned != nil || o.Node != "" || o.Compare != nil && *o.Compare) {
		return 0, errors.New("release Compare and node preview before auditioning")
	}
	if o.Node != "" {
		if _, err := previewNode(s.Doc, o.Scope, o.Node); err != nil {
			return 0, err
		}
	} else if o.Scope != "" {
		return 0, errors.New("scope requires a node to preview")
	}
	if o.Exposure != nil && !(*o.Exposure >= .01 && *o.Exposure <= 16) {
		return 0, errors.New("exposure must be in [0.01,16]")
	}
	if o.Rig == "" {
		return w.preview.rig, nil
	}
	for i, name := range rigs {
		if strings.EqualFold(o.Rig, name) {
			return i, nil
		}
	}
	return 0, errors.New("choose studio, daylight, night or stage lighting")
}

// Publish validates all requested inputs before changing the active workspace.
// Opening a different asset establishes its own saved baseline, just like Open.
// The differences between that baseline and the proposal form one undo step.
func (w *Workspace) Publish(s ms.State, id, revision, baseRevision string, o PreviewOptions) error {
	rig, err := w.validatePreview(s, id, revision, o)
	if err != nil {
		return err
	}
	var baseline ms.State
	var raw []byte
	switchDocument := id != w.assetID
	if id == "" && revision == "" && !w.dirty && o.Origin.Doc.Version != 0 {
		// Keep Reset, Undo and Redo relative to the requested preset instead
		// of the default graph loaded by Studio.Open on first activation.
		baseline = o.Origin.Clone()
		switchDocument = switchDocument || ms.Revision(baseline) != ms.Revision(w.state)
	}
	if id != "" && (switchDocument || (revision == "" && baseRevision != ms.Revision(w.baseline))) {
		if raw, err = w.read(id); err != nil {
			return err
		}
		if baseline, err = ms.ReadSource(raw); err != nil {
			return err
		}
		if baseRevision != "" && ms.Revision(baseline) != baseRevision {
			return errors.New("material changed on disk, reopen the asset")
		}
		switchDocument = true
	}
	// Reject a protected edit before switching meshes, changing the rig
	// or pinning the previous preview.
	before := w.state
	if switchDocument {
		before = baseline
	}
	if before.Doc.Version != 0 {
		if err := ms.CheckLocks(before, s, nil); err != nil {
			return err
		}
	}
	motion := w.preview.motion
	var mesh *rendering.Mesh
	index := 6
	if o.Mesh != "" {
		for i, name := range []string{"sphere", "cube", "plane", "capsule", "selected", "bottle"} {
			if name == o.Mesh {
				index = i
			}
		}
		if index == 6 {
			c, err := w.ed.Cache().Read(kaiju_mesh.ParseMeshRef(o.Mesh).Asset)
			if err != nil || c.Config.Type != "Mesh" || c.Missing {
				return errors.New("choose sphere, cube, plane, capsule, bottle, selected or a project mesh ID")
			}
		}
		if mesh, motion, err = previewMesh(w.ed, o.Mesh); err != nil {
			return err
		}
	}
	idMesh, targetMesh := w.preview.meshID, w.preview.shape
	if mesh != nil {
		idMesh, targetMesh = o.Mesh, mesh
	}
	if o.Pose != nil {
		if err := motion.sample(w.ed, idMesh, targetMesh, *o.Pose); err != nil {
			return err
		}
		motion.playing = o.Pose.Stage
	}
	if o.Speed != nil {
		if !(*o.Speed >= .1 && *o.Speed <= 3) || motion.pose().Clip == "" {
			return errors.New("choose a clip and playback speed from 0.1 to 3")
		}
		motion.speed = *o.Speed
	}
	if o.Playing != nil {
		if *o.Playing && motion.palette == nil {
			return errors.New("choose a clip or Stage pose before starting playback")
		}
		motion.playing = *o.Playing
	}
	shadows, hidden := w.preview.shadows, w.preview.hideGround
	if o.Shadows != nil {
		shadows = *o.Shadows
	}
	if o.Ground != nil {
		hidden = !*o.Ground
	}
	pinned := w.preview.pinned != nil
	if o.Compare != nil {
		pinned = *o.Compare
	}
	if pinned && (shadows != w.preview.shadows || (motion.palette == nil) != (w.preview.motion.palette == nil) || mesh != nil && w.preview.motion.palette != nil) {
		return errors.New("release Compare before changing shadow or skinning variants")
	}
	if !w.active {
		if err := w.ed.SelectWorkspace(ID); err != nil {
			return err
		}
	}
	p := &w.preview
	if o.Compare != nil && *o.Compare != p.comparing() {
		if err := p.compare(); err != nil {
			return err
		}
	}
	if mesh != nil {
		if err := p.setMesh(o.Mesh, mesh, motion); err != nil {
			return err
		}
		w.el("mesh").UI.ToSelect().PickOptionWithoutEvent(index)
	}
	if mesh == nil && (o.Pose != nil || o.Playing != nil || o.Speed != nil) {
		p.motion = motion
	}
	if err := p.setStudy(shadows, hidden); err != nil {
		return err
	}
	exposure := p.exposure
	if o.Exposure != nil {
		exposure = *o.Exposure
	}
	p.lighting(rig, exposure)
	w.el("rig").UI.ToSelect().PickOptionWithoutEvent(rig)
	if switchDocument {
		if id == "" && baseline.Doc.Version == 0 {
			baseline = s.Clone()
		}
		w.install(baseline, id, raw)
	}
	w.expanded = false
	w.soloID, w.soloScope = o.Node, o.Scope
	if _, err := w.history.Edit(&w.state, "", func(dst *ms.State) error {
		*dst = s.Clone()
		return nil
	}); err != nil {
		return err
	}
	w.status(w.messages().Label("editor.panel.materialPreview", "Material preview"))
	w.changed()
	if o.Audition != nil {
		w.startExploration()
		w.exploration.tool = "Responses"
		w.exploration.response, w.exploration.value = o.Input, o.Fraction
		sample := o.Audition.Clone()
		w.exploration.audition = &sample
		w.requestPreview()
		w.status(w.messages().Label("editor.panel.temporaryResponsePreviewEscapeToRestore", "Temporary response preview · Escape to restore"))
	}
	return nil
}

// CheckSave is called under the project write lock, immediately before the
// disk write. A separate asset may be saved without switching documents.
func (w *Workspace) CheckSave(id, revision string) error {
	if revision != "" && id != "" && id != w.assetID {
		return errors.New("Material Studio switched documents, inspect material.current and retry")
	}
	if revision != "" || (id != "" && id == w.assetID) {
		if err := w.checkEdit(revision, ""); err != nil {
			return err
		}
		if revision == "" && w.dirty {
			return errors.New("unsaved changes in Material Studio, start from material.current")
		}
	}
	return nil
}

// Saved updates a matching open document, preserving its undo history. A
// failure here is a post-commit warning, never grounds to repeat a disk write.
func (w *Workspace) Saved(s ms.State, id, revision string) error {
	if revision != "" || w.assetID == id {
		raw, err := w.read(id)
		if err != nil {
			return err
		}
		if _, err := w.history.Edit(&w.state, "", func(dst *ms.State) error {
			*dst = s.Clone()
			return nil
		}); err != nil {
			return err
		}
		w.assetID, w.original, w.baseline = id, raw, w.state
		w.changed()
		w.status(w.messages().FormatLabel("editor.material.more.saved", "Saved {path}", localization.Args{"path": w.ed.Cache().SourcePath(id)}))
	}
	return w.reloadMaterial(id)
}

// AutomationPreviewStatus reports readiness without cloning the graph.
func (w *Workspace) AutomationPreviewStatus() (ready, dirty bool) {
	return w.active && !w.expanded && w.preview.pending == nil && w.preview.live != nil && w.preview.status == "Live" && w.state.Doc.Version != 0, w.dirty
}

// CaptureState rejects the stale fallback image shown while editing a broken
// graph. The caller checks again after GPU readback to detect intervening edits.
func (w *Workspace) CaptureState() (map[string]any, error) {
	if !w.active || w.expanded {
		return nil, errors.New("show the Materials preview before capturing")
	}
	if w.preview.pending != nil {
		return nil, nil
	}
	if w.preview.live == nil || w.preview.status != "Live" {
		return nil, fmt.Errorf("material preview unavailable: %s", w.preview.status)
	}
	meta, err := w.AutomationState()
	if err != nil {
		return nil, err
	}
	delete(meta, "state")
	delete(meta, "sample")
	return meta, nil
}
