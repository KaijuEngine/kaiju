// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"kaijuengine.com/localization"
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
	var help string
	switch target.Kind {
	case "node":
		help = w.messages().Label("editor.material.help.protectNode", "Protect this node and any parameter or function it references. Connected input nodes remain editable.")
		if target.ID == ms.GraphOutput {
			help = w.messages().Label("editor.material.help.protectOutputs", "Lock the graph's output connections. You can still edit the nodes that supply those outputs.")
		}
	case "parameter":
		help = w.messages().Label("editor.material.help.protectValue", "Protect the control's value and settings, including response tracks that drive it.")
	case "function":
		help = w.messages().Label("editor.material.help.protectFunction", "Protect this function's definition and the functions and parameters it references.")
	case "group":
		help = w.messages().Label("editor.material.help.protectFrame", "Protect the frame and all nodes it contains, including their referenced functions and parameters.")
	case "layer":
		help = w.messages().Label("editor.material.help.protectLayer", "Protect the layer's settings, mask, lighting curve, controls and effect function from manual and automated edits.")
	}
	r.check(w.fixedCaption(label), help, enabled, func(on bool) { w.setProtection(target, on) })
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
		w.status(w.messages().Label("editor.material.controls.protected", "Protected ") + w.fixedCaption(target.Kind) + " " + target.ID + " · " + w.messages().Label("editor.material.more.saveProtection", "Save to keep this protection"))
	} else {
		w.status(w.messages().Label("editor.material.controls.releasedProtectionOn", "Released protection on ") + w.fixedCaption(target.Kind) + " " + target.ID)
	}
}

func (w *Workspace) protectionSettings(r controls) {
	r.heading(r.w.messages().Label("editor.material.controls.artistProtections", "Artist protections"))
	r.hint(w.messages().Label("editor.material.help.protect", "Protect a selection or control to prevent manual and automated edits. Save to keep protections."))
	w.protectionToggle(r, "Lock outputs", ms.Lock{Kind: "node", ID: ms.GraphOutput})
	for _, target := range w.state.Protections {
		if target.Kind == "node" && target.Scope == "" && target.ID == ms.GraphOutput {
			continue
		}
		name := target.ID
		if target.Scope != "" {
			name = target.Scope + " / " + name
		}
		r.button(r.w.messages().Label("editor.material.controls.release", "Release ")+w.fixedCaption(target.Kind)+" · "+name, w.messages().FormatLabel("editor.material.more.removeProtection", "Remove this protection from the {kind}. Other protections still apply.", localization.Args{"kind": w.fixedCaption(target.Kind)}), func() { w.setProtection(target, false) })
	}
}
