// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
)

func (v *graphView) nodeProtection(id string) (ms.Lock, bool) {
	scope := v.Scope()
	owner, ok := v.protections[ms.Lock{Kind: "node", Scope: scope, ID: id}]
	if !ok && scope != "" {
		owner, ok = v.protections[ms.Lock{Kind: "function", ID: scope}]
	}
	return owner, ok
}

func (w *Workspace) protectionToggle(r controls, label string, target ms.Lock) {
	enabled := slices.Contains(w.state.Protections, target)
	r.check(label, enabled, func(on bool) { w.setProtection(target, on) })
	r.root.Children[len(r.root.Children)-1].Children[1].SetAttribute("data-protection", target.Kind)
}

func (w *Workspace) setProtection(target ms.Lock, on bool) {
	ok, err := w.history.SetProtection(&w.state, target, on)
	if !ok {
		w.refresh()
		w.report(err)
		return
	}
	w.changed()
	if on {
		w.status("Protected " + target.Kind + " " + target.ID + " · Save to keep this protection")
	} else {
		w.status("Released protection on " + target.Kind + " " + target.ID)
	}
}

func (w *Workspace) protectionSettings(r controls) {
	r.heading("Artist protections")
	r.hint("Protect a selection or control to prevent manual and automated edits. Save to keep protections.")
	w.protectionToggle(r, "Lock outputs", ms.Lock{Kind: "node", ID: ms.GraphOutput})
	for _, target := range w.state.Protections {
		if target.Kind == "node" && target.Scope == "" && target.ID == ms.GraphOutput {
			continue
		}
		name := target.ID
		if target.Scope != "" {
			name = target.Scope + " / " + name
		}
		r.button("Release "+target.Kind+" · "+name, func() { w.setProtection(target, false) })
	}
}
