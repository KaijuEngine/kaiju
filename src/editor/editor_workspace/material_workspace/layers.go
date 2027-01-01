package material_workspace

import (
	"fmt"
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func (w *Workspace) addEffect(effect string, to int) {
	var selected string
	if w.edit(func(s *ms.State) error {
		if err := ms.AddLayer(&s.Doc, effect); err != nil {
			return err
		}
		ls := ms.Layers(s.Doc)
		selected = ls[len(ls)-1].ID
		if to >= 0 {
			return ms.MoveLayer(&s.Doc, selected, to)
		}
		return nil
	}) {
		w.layer = selected
		if w.tab != "layers" {
			w.showTab("layers")
		} else {
			w.inspect("selection")
		}
	}
}
func (w *Workspace) saveLayer(l ms.Layer) {
	w.edit(func(s *ms.State) error { return ms.SetLayer(&s.Doc, l) })
}
func (w *Workspace) moveLayer(id string, to int) {
	w.edit(func(s *ms.State) error { return ms.MoveLayer(&s.Doc, id, to) })
}
func (w *Workspace) layers() {
	r := w.rows("layerRows")
	ls := ms.Layers(w.state.Doc)
	for i := len(ls) - 1; i >= 0; i-- {
		l := ls[i]
		b := r.row("layer", w.messages().Format("editor.material.help.layers.layerRow", localization.Args{"name": w.libraryName(l.ID, l.Name)})).Children
		title := w.libraryName(l.ID, l.Name)
		if w.quality.overlay {
			title = fmt.Sprintf("%d IR  %s", w.quality.layers[l.ID], title)
		}
		if _, ok := w.graph.protections[ms.Lock{Kind: "layer", ID: l.ID}]; ok {
			title = w.messages().Label("editor.material.more.protected", "Protected") + " · " + title
		}
		b[0].InnerLabel().SetText(title)
		if l.ID == w.layer {
			w.Doc.SetElementClassesWithoutApply(b[0], "layerName", "active")
		}
		if !l.Enabled {
			b[1].InnerLabel().SetText(w.fixedCaption("Off"))
		}
		if l.Solo {
			w.Doc.SetElementClassesWithoutApply(b[2], "isolateLayer", "active")
		}
		click(b[0], func() { w.layer = l.ID; w.inspect("selection") })
		b[0].UI.AddEvent(ui.EventTypeDragStart, func() { w.dragLayer = l.ID })
		// Local drags do not claim the window's global content drag payload.
		b[0].UI.AddEvent(ui.EventTypeUp, func() {
			if w.dragEffect != "" {
				w.addEffect(w.dragEffect, i)
			} else if w.dragLayer != "" {
				w.moveLayer(w.dragLayer, i)
			}
		})
		click(b[1], func() { l.Enabled = !l.Enabled; w.saveLayer(l) })
		click(b[2], func() { l.Solo = !l.Solo; w.saveLayer(l) })
		b[3].UI.SetDisabled(i == len(ls)-1)
		b[4].UI.SetDisabled(i == 0)
		click(b[3], func() { w.moveLayer(l.ID, i+1) })
		click(b[4], func() { w.moveLayer(l.ID, i-1) })
		click(b[5], func() { w.edit(func(s *ms.State) error { return ms.RemoveStudioLayer(s, l.ID) }) })
	}
	r.heading(r.w.messages().Label("editor.material.controls.base", "Base  /  ") + w.state.Doc.Name)
	r.button(r.w.messages().Label("editor.material.controls.importEffectStackFromMaterial", "Import effect stack from material"), w.messages().Label("editor.material.help.layers.stack", "Append the layers and dependencies from another Studio material to the current effect stack."), func() {
		w.pick("Material", func(id string) {
			data, err := w.read(id)
			if err != nil {
				w.report(err)
				return
			}
			src, err := ms.ReadSource(data)
			if err != nil {
				w.report(err)
				return
			}
			w.edit(func(s *ms.State) error { return ms.AppendStack(&s.Doc, src.Doc) })
		})
	})
}
func (w *Workspace) layerControls(r controls) {
	ls := ms.Layers(w.state.Doc)
	i := slices.IndexFunc(ls, func(l ms.Layer) bool { return l.ID == w.layer })
	if i < 0 {
		if len(ls) == 0 {
			r.hint(w.messages().Label("editor.material.help.layers.addLayer", "Click an effect in the library to add a layer."))
			return
		}
		i = len(ls) - 1
		w.layer = ls[i].ID
	}
	l := ls[i]
	r.heading(r.w.messages().Label("editor.material.controls.layer", "Layer  /  ") + w.libraryName(l.ID, l.Name))
	w.protectionToggle(r, "Protect layer", ms.Lock{Kind: "layer", ID: l.ID})
	r.field(r.w.messages().Label("editor.material.name", "Name"), w.messages().Label("editor.material.help.layers.rename", "Rename this effect layer and its linked control group. The underlying function keeps its ID."), l.Name, func(v string) { l.Name = v; w.saveLayer(l) })
	r.chooseFixed(r.w.messages().Label("editor.material.controls.blend", "Blend"), w.messages().Label("editor.material.help.layers.blendMode", "Mix fades toward the effect result. Add sums it with the previous color. Multiply scales the previous color by the result. Amount and Mask set the blend weight."), []string{"mix", "add", "multiply"}, l.Blend, func(v string) { l.Blend = v; w.saveLayer(l) })
	r.labeledSlider(r.w.messages().Label("editor.matControls.amount", "Amount"), w.messages().Label("editor.material.help.layers.amount", "Sets how much of the blended result reaches the next layer. Zero bypasses it and 1 applies the full result wherever the mask is white."), l.Amount, 0, 1, false, func(x matrix.Float, drag bool) {
		l.Amount = x
		key := ""
		if drag {
			key = l.ID
		}
		w.gesture(key, func(s *ms.State) error { return ms.SetLayer(&s.Doc, l) })
	})
	g, _ := ms.OpenGraph(&w.state.Doc, "")
	masks := []string{"None"}
	for _, id := range g.Order {
		if g.Types[id] == materials.Float {
			masks = append(masks, id)
		}
	}
	r.choice(r.w.messages().Label("editor.material.controls.mask", "Mask"), w.messages().Label("editor.material.help.layers.mask", "Multiply Amount by a float from the graph, clamped from 0 to 1. Zero hides the effect and 1 applies the full amount. None uses Amount alone."), masks, l.Mask, func(v string) string {
		if v == "None" {
			return w.fixedCaption(v)
		}
		return v
	}, func(v string) {
		if v == "None" {
			v = ""
		}
		l.Mask = v
		w.saveLayer(l)
	})
	if !l.Local {
		r.button(r.w.messages().Label("editor.material.controls.makeLocalCopy", "Make local copy"), w.messages().Label("editor.material.help.layers.local", "Give this layer its own copy of the effect function so its graph can be edited independently of other layers."), func() { w.edit(func(s *ms.State) error { return ms.MakeLocal(&s.Doc, l.ID) }) })
	}
	help := w.messages().Label("editor.material.help.layers.shared", "Open the effect function. Edits affect all layers sharing this function.")
	if l.Local {
		help = w.messages().Label("editor.material.help.layers.editLocal", "Open this layer's local copy of the effect function for editing.")
	}
	r.button(r.w.messages().Label("editor.material.controls.editEffectGraph", "Edit effect graph"), help, func() { w.enter(l.Function) })
	for _, n := range w.state.Doc.Nodes {
		if n.Op == "param" && n.Role == "control:"+l.ID {
			if p := ms.Parameter(&w.state.Doc, n.Ref); p != nil {
				w.control(r, *p)
			}
		}
	}
}
