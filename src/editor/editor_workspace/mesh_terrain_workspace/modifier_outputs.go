package mesh_terrain_workspace

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"

	terrain "kaijuengine.com/editor/mesh_terrain"
)

func (w *Workspace) showModifierOutputs() {
	outputs := w.op.Outputs
	w.outputIndex = max(0, min(w.outputIndex, len(outputs)-1))
	w.show("modifierOutputEditor", len(outputs) > 0, "group")
	if len(outputs) == 0 {
		return
	}
	picker := w.el("modifierOutputList").UI.ToSelect()
	picker.ClearOptions()
	for i, out := range outputs {
		picker.AddOption(out.Channel, strconv.Itoa(i))
	}
	picker.PickOptionWithoutEvent(w.outputIndex)
	out := outputs[w.outputIndex]
	w.show("outputWater", w.op.Tool == "water", "propertyRow")
	for _, field := range []string{"Channel", "Source", "Value", "Scale", "Bias", "Opacity", "WaterBank", "WaterEdge"} {
		v := reflect.ValueOf(out).FieldByName(field)
		w.el("output" + field).UI.ToInput().SetTextWithoutEvent(fieldText(v))
	}
	w.el("outputInvert").UI.ToCheckbox().SetCheckedWithoutEvent(out.Invert)
	blend := w.el("outputBlend").UI.ToSelect()
	blend.ClearOptions()
	options := terrain.ToolChoices(w.op.Tool, "opWeightBlend")
	for _, label := range options {
		blend.AddOption(terrainChoice(w.messages(), label), label)
	}
	blend.PickOptionWithoutEvent(max(0, slices.Index(options, out.Blend)))
}

func (w *Workspace) modifierOutput(action string) {
	if w.proposal != nil || w.stackBuild != nil {
		w.showModifierOutputs()
		w.status(w.messages().Label("editor.terrain.finishTheCurrentPreviewFirst", "Finish the current preview first."))
		return
	}
	next := w.op.CloneSettings()
	i := w.outputIndex
	if action == "select" {
		w.outputIndex = selected(w.el("modifierOutputList"))
		w.showModifierOutputs()
		return
	}
	if action == "add" {
		name := ""
		for n := 1; ; n++ {
			name = fmt.Sprintf("Weight %d", n)
			if name != next.Channel && !slices.ContainsFunc(next.Outputs, func(out terrain.ModifierOutput) bool { return out.Channel == name }) {
				break
			}
		}
		i = len(next.Outputs)
		next.Outputs = append(next.Outputs, terrain.ModifierOutput{Channel: name, Source: "sample", Scale: 1, Blend: "set"})
		if next.Tool == "water" {
			next.Outputs[i].Source, next.Outputs[i].Blend = "coverage", "max"
		}
	} else if i < 0 || i >= len(next.Outputs) {
		return
	} else {
		switch action {
		case "remove":
			next.Outputs = slices.Delete(next.Outputs, i, i+1)
		case "Blend":
			next.Outputs[i].Blend = w.el("outputBlend").UI.ToSelect().Value()
		case "Invert":
			next.Outputs[i].Invert = w.el("outputInvert").UI.ToCheckbox().IsChecked()
		case "Channel", "Source", "Value", "Scale", "Bias", "Opacity", "WaterBank", "WaterEdge":
			v := reflect.ValueOf(&next.Outputs[i]).Elem().FieldByName(action)
			if err := setValue(v, w.el("output"+action).UI.ToInput().Text()); err != nil {
				w.showModifierOutputs()
				w.status(w.terrainDiagnostic(err))
				return
			}
		default:
			return
		}
	}
	if err := next.CheckOutputs(); err != nil {
		w.showModifierOutputs()
		w.status(w.terrainDiagnostic(err))
		return
	}
	w.op, w.outputIndex = next, i
	w.showModifierOutputs()
	w.refreshTrial()
}
