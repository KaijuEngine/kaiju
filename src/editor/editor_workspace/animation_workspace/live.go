package animation_workspace

import (
	"errors"
	"fmt"
	"maps"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
)

func (w *Workspace) revision() string {
	if w.model == nil {
		return ""
	}
	return fmt.Sprintf("%q/%q/%s/%t/%q/%v", w.asset.ID, w.asset.Path, w.model.Revision(), w.Dirty(), w.owner, w.links)
}

func (w *Workspace) Snapshot() (session.Args, error) {
	if w.model == nil {
		return nil, errors.New("open Animation or publish a preview first")
	}
	asset := w.asset
	asset.Model = w.model.Clone()
	links := maps.Clone(w.links)
	delete(links, "")
	return session.Args{"asset": asset, "revision": w.revision(), "owner": w.owner, "time": w.time, "playing": w.playing, "isolated": w.isolated, "autoKey": w.autoKey, "links": links, "loop": w.loop}, nil
}

func (w *Workspace) CheckRevision(token string) error {
	if w.timeline.drag.active || (w.preview.initialized && w.preview.gizmo.Busy()) {
		return errors.New("finish editing the animation first")
	}
	if token != "" && token != w.revision() || token == "" && w.Dirty() {
		return errors.New("animation changed or has unsaved edits, inspect animation.current first")
	}
	return nil
}

func (w *Workspace) Publish(a authoring.AnimationAsset, options session.Args) {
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
	w.autoKey, _ = options["autoKey"].(bool)
	w.isolated, _ = options["isolated"].(bool)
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
