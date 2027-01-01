package material_workspace

import (
	"encoding/json"
	"fmt"
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	entry "kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type bindingState struct {
	key, field string
	bounds     [2]matrix.Float
	remap      bool
}

func (w *Workspace) responseBindingPanel(r controls, id string) {
	r.heading(r.w.messages().Label("editor.panel.stageBinding", "Stage binding"))
	selection := w.ed.StageView().Manager().Selection()
	if len(selection) != 1 || w.assetID == "" || w.dirty || selection[0].StageData.Description.Material != w.assetID || selection[0].StageData.PendingMaterialChange || w.stale[w.assetID] {
		r.hint(w.messages().Label("editor.material.help.binding.selectMesh", "Save and apply this material to one selected Stage mesh."))
		return
	}
	e := selection[0]
	i := slices.IndexFunc(w.state.Responses, func(x ms.Response) bool { return x.ID == id })
	if i < 0 {
		return
	}
	input := w.state.Responses[i]
	var old *entry.EntityDataEntry
	names := []string{}
	choices := map[string]response.Binding{}
	for _, b := range e.DataBindings() {
		if b.Gen.RegisterKey == response.BindingKey() {
			if old != nil {
				r.hint(w.messages().Label("editor.material.help.binding.duplicate", "Duplicate material response components."))
				return
			}
			old = b
			continue
		}
		if b.BoundData == nil || len(e.DataBindingsByKey(b.Gen.RegisterKey)) != 1 {
			continue
		}
		schema, err := b.Gen.ComponentSchema()
		if err != nil {
			continue
		}
		for _, f := range schema.Fields {
			candidate := response.Binding{Response: id, Component: schema.ID, Field: f.Name}
			if candidate.Validate(input, schema) != nil {
				continue
			}
			label := schema.ID + "." + f.Name
			names = append(names, label)
			choices[label] = candidate
		}
	}
	raw := ""
	if old != nil {
		raw, _ = old.FieldValueByName("Bindings").(string)
	}
	var list []response.Binding
	if raw != "" && json.Unmarshal([]byte(raw), &list) != nil {
		r.hint(w.messages().Label("editor.material.help.binding.repair", "Repair invalid response bindings in Stage."))
		return
	}
	bound := slices.IndexFunc(list, func(x response.Binding) bool { return x.Response == id })
	key := fmt.Sprint(e.Id(), "/", id, "/", raw)
	if w.binding.key != key {
		w.binding = bindingState{key: key, bounds: [2]matrix.Float{0, 1}}
		if bound >= 0 {
			v := list[bound]
			w.binding.field = v.Component + "." + v.Field
			if v.Range != nil {
				w.binding.remap = true
				w.binding.bounds = *v.Range
			}
		}
	}
	commit := func(remove bool) {
		if e.IsLocked() || e.IsDeleted() || e.StageData.Description.Material != w.assetID || w.dirty {
			w.status(w.messages().Label("editor.panel.stageSelectionOrMaterialChanged", "Stage selection or material changed"))
			return
		}
		b := choices[w.binding.field]
		if remove {
			b = response.Binding{Response: id}
		} else {
			if b.Response == "" {
				w.status(w.messages().Label("editor.panel.chooseACompatibleField", "Choose a compatible field"))
				return
			}
			if w.binding.remap {
				if !(w.binding.bounds[1] > w.binding.bounds[0]) {
					w.status(w.messages().Label("editor.panel.chooseAnIncreasingInputRange", "Choose an increasing input range"))
					return
				}
				b.Range = &w.binding.bounds
			}
		}
		next, err := response.Update(raw, b, remove)
		if err != nil {
			w.report(err)
			return
		}
		if next == raw {
			return
		}
		change := &bindingChange{target: e, before: old, index: len(e.DataBindings())}
		if old != nil {
			change.index = slices.Index(e.DataBindings(), old)
		}
		if next != "" {
			g, ok := w.ed.Project().EntityDataBinding(response.BindingKey())
			if !ok {
				w.status(w.messages().Label("editor.panel.missingMaterialResponseComponent", "Missing material response component"))
				return
			}
			change.after = new(entry.EntityDataEntry)
			if err := change.after.LoadSaved(g, 0, map[string]any{"Bindings": next}, true); err != nil {
				w.report(err)
				return
			}
		}
		change.Redo()
		w.ed.History().Add(change)
		w.refresh()
		w.status(w.messages().Label("editor.panel.bindingUpdatedReviewUndoOrSaveIn", "Binding updated. Review, undo or save in Stage."))
	}
	if bound >= 0 {
		r.hint(w.messages().Format("editor.material.help.binding.link", localization.Args{"field": list[bound].Field, "entity": e.Name()}))
		r.button(r.w.messages().Label("editor.panel.detachInput", "Detach input"), w.messages().Label("editor.material.help.binding.detach", "Remove the link from this Stage entity to the response input. The material's response tracks stay intact."), func() { commit(true) })
	}
	if len(names) == 0 {
		r.hint(w.messages().Format("editor.material.help.binding.attach", localization.Args{"name": e.Name()}))
		return
	}
	if _, ok := choices[w.binding.field]; !ok {
		w.binding.field = names[0]
	}
	r.choose(r.w.messages().Label("editor.panel.sourceField", "Source field"), w.messages().Label("editor.material.help.binding.source", "Choose a compatible field on the selected entity's gameplay component to drive the response at runtime."), names, w.binding.field, func(v string) { w.binding.field = v })
	if input.Type != "bool" {
		r.check(r.w.messages().Label("editor.panel.remapRange", "Remap range"), w.messages().Label("editor.material.help.binding.map", "Map a source field range onto the response input range. Leave off to use the field value directly."), w.binding.remap, func(v bool) { w.binding.remap = v; w.refresh() })
		if w.binding.remap {
			r.vector(r.w.messages().Label("editor.panel.minMax", "Min Max"), w.messages().Label("editor.material.help.binding.range", "Enter the source field values that map to the low and high ends of the response. The second must exceed the first."), w.binding.bounds[:], func(v []matrix.Float) { copy(w.binding.bounds[:], v) })
		}
	}
	r.button(r.w.messages().Label("editor.panel.bindInput", "Bind input"), w.messages().Label("editor.material.help.binding.bind", "Save this field link on the selected Stage entity. Other instances of the material keep their own bindings."), func() { commit(false) })
}

type bindingChange struct {
	target        *editor_stage_manager.StageEntity
	before, after *entry.EntityDataEntry
	index         int
}

func (b *bindingChange) swap(from, to *entry.EntityDataEntry) {
	if from != nil {
		b.target.DetachDataBinding(from)
	}
	if to != nil {
		b.target.InsertDataBinding(b.index, to)
	}
}
func (b *bindingChange) Redo() { b.swap(b.before, b.after) }
func (b *bindingChange) Undo() { b.swap(b.after, b.before) }
func (*bindingChange) Delete() {}
func (*bindingChange) Exit()   {}
