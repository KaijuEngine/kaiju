package animation_workspace

import (
	"errors"
	"fmt"
	"maps"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

func (w *Workspace) revision() string {
	if w.model == nil {
		return ""
	}
	return fmt.Sprintf("%q/%q/%s/%t/%q/%v/%d", w.asset.ID, w.asset.Path, w.model.Revision(), w.Dirty(), w.owner, w.links, w.model.Variants.Generation())
}

func (w *Workspace) Snapshot() (session.Args, error) {
	if w.model == nil {
		return nil, errors.New("open Animation or publish a preview first")
	}
	asset := w.asset
	asset.Model = w.model.Clone()
	links := maps.Clone(w.links)
	delete(links, "")
	slot := ""
	if target := w.currentTarget(); target != nil {
		slot = target.Slot
	}
	m := &w.preview.motion
	return session.Args{"asset": asset, "revision": w.revision(), "owner": w.owner, "time": w.time, "playing": w.playing, "isolated": w.isolated, "autoKey": w.autoKey, "links": links, "loop": w.loop, "target": slot, "point": m.point, "pathVisible": m.path, "ghosts": m.ghosts}, nil
}

func (w *Workspace) CheckRevision(token string) error {
	if w.timeline.drag.active || w.preview.motion.drag.active || (w.preview.initialized && w.preview.gizmo.Busy()) {
		return errors.New("finish editing the animation first")
	}
	if token != "" && token != w.revision() || token == "" && w.Dirty() {
		return errors.New("animation changed or has unsaved edits, inspect animation.current first")
	}
	return nil
}

func (w *Workspace) Publish(a authoring.AnimationAsset, options session.Args) {
	if options["variationsOnly"] == true {
		w.model.Variants = a.Model.Variants
		w.refreshPending = true
		return
	}
	if owner, _ := options["owner"].(string); owner != "" && owner != w.owner {
		w.owner = owner
		w.links = nil
	}
	if links, ok := options["links"].(map[string]string); ok && links != nil {
		w.links = maps.Clone(links)
		w.links[""] = w.owner
	}
	if w.model == nil || w.asset.Path != a.Path || w.model.Revision() != a.Model.Revision() {
		w.installSource(a)
	} else {
		w.asset, w.model = a, a.Model
		w.refreshTargets()
	}
	w.time, _ = options["time"].(float64)
	w.playing, _ = options["playing"].(bool)
	if loop, ok := options["loop"].(bool); ok {
		w.loop = loop
	}
	// The artist's recording preference survives switching clips. Only an
	// explicit transport change should replace it on publication.
	if autoKey, ok := options["autoKey"].(bool); ok {
		w.autoKey = autoKey
	}
	w.isolated, _ = options["isolated"].(bool)
	if slot, ok := options["target"].(string); ok {
		w.chooseTarget(animation.NormalizeTarget(slot))
	}
	if point, ok := options["point"].(matrix.Vec3); ok {
		w.preview.motion.point = point
	}
	if path, ok := options["pathVisible"].(bool); ok {
		w.preview.motion.path = path
	}
	if ghosts, ok := options["ghosts"].(bool); ok {
		w.preview.motion.ghosts = ghosts
	}
	w.changed()
}

func (w *Workspace) AutomationPreviewStatus() (bool, bool) {
	return w.opened && w.model != nil, w.Dirty()
}

func (w *Workspace) StageChanged() {
	if w.opened {
		w.links = nil
		w.refreshTargets()
		w.changed()
	}
}

func (w *Workspace) AnimateSelection() {
	m := w.ed.StageView().Manager()
	if len(m.Selection()) > 0 {
		w.owner = m.LastSelected().StageData.Description.Id
		w.links = nil
		w.refreshTargets()
		w.target = 0
		w.changed()
	}
}
