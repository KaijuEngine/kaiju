package stage_workspace

import (
	"encoding/json/v2"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	effect "kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// The stage stores one sparse object. Draw one ordinary inspector row per
// declared parameter, including controls that still use the asset default.
func (dui *WorkspaceDetailsUI) effectParameterRows(g *entity_data_binding.EntityDataEntry, template *document.Element, bindIdx int) {
	if g.Gen.RegisterKey != effect.BindingKey() {
		return
	}
	id, _ := g.FieldValueByName("Id").(content_id.Effect)
	if id == "" {
		return
	}
	plan, err := effects.Load(dui.workspace.Value().Host, string(id))
	if err != nil {
		slog.Warn("loading effect controls", "error", err)
		return
	}
	params := plan.Parameters()
	if len(params) == 0 {
		return
	}
	targets := effectParameterTargets(plan)
	rows := dui.doc.DuplicateElementRepeatWithoutApplyStyles(template, len(params))
	for i, p := range params {
		row := rows[i]
		row.SetAttribute("data-parameter", p.Name)
		row.SetAttribute("data-bindidx", strconv.Itoa(bindIdx))
		for _, el := range row.Children {
			el.UI.Hide()
		}
		label := row.Children[0]
		label.InnerLabel().SetText(p.Name)
		label.UI.Show()
		dui.bindProperty(row, effectParameterHelp(row.UI.Host().Messages, p, targets[p.Name]))
		switch p.Type {
		case "float":
			dui.showParameterInputs(row.Children[1])
		case "vector":
			dui.showParameterInputs(row.Children[4])
		case "color":
			row.Children[6].UI.Show()
		}
	}
	refresh := func() {
		raw, _ := g.FieldValueByName("Parameters").(string)
		values, _ := effect.Overrides(plan, raw)
		for i, def := range params {
			p := values.Value(def)
			row := rows[i]
			switch p.Type {
			case "float":
				row.Children[1].Children[0].UI.ToInput().SetTextWithoutEvent(parameterText(p.Default))
			case "vector":
				for j, n := range p.Vector {
					row.Children[4].Children[j].UI.ToInput().SetTextWithoutEvent(parameterText(n))
				}
			case "color":
				setColorField(row.Children[6].Children[0], p.Color)
			}
			_, overridden := values[p.Name]
			row.Children[len(row.Children)-1].UI.SetVisibility(overridden)
		}
	}
	field := reflect.ValueOf(g.BoundData).Elem().FieldByName("Parameters")
	dui.TargetedElementValueReload[field] = refresh
	refresh()
}

func effectParameterTargets(plan *vfx.Plan) map[string][]string {
	targets := make(map[string][]string)
	for i := range plan.Layers() {
		for _, b := range plan.LayerBindings(i) {
			targets[b.Parameter] = append(targets[b.Parameter], plan.LayerName(i)+" "+b.Target)
		}
	}
	return targets
}

func effectParameterHelp(m *localization.Messages, p vfx.Parameter, targets []string) string {
	if len(targets) == 0 {
		return m.FormatLabel("editor.stage.ui.noLayer", "No effect layer uses {name}. An override is stored on this entity but has no visible effect.", localization.Args{"name": p.Name})
	}
	what := strings.Join(targets, ", ")
	var help string
	switch p.Type {
	case "float":
		help = m.FormatLabel("editor.stage.ui.multiply", "Multiply {target} by a value from {min} to {max}.", localization.Args{"target": what, "min": parameterText(p.Min), "max": parameterText(p.Max)})
	case "vector":
		help = m.FormatLabel("editor.stage.ui.replaceVector", "Replace {target} with this X, Y and Z vector.", localization.Args{"target": what})
	case "color":
		help = m.FormatLabel("editor.stage.ui.tint", "Multiply {target} by this linear RGBA tint. White preserves the original colors.", localization.Args{"target": what})
	}
	return help + " " + m.Label("editor.stage.ui.resetEffect", "Reset removes this entity's override and restores the effect default.")
}

// Commit on Enter or blur. Intermediate text such as "-" and "1." must
// survive typing and a single edit should create only one undo record.
func (dui *WorkspaceDetailsUI) showParameterInputs(group *document.Element) {
	group.UI.Show()
	for _, input := range group.Children {
		input.UI.Event(ui.EventTypeChange).Clear()
		input.UI.AddEvent(ui.EventTypeSubmit, func() { dui.changeData(input) })
	}
}

func parameterText(n matrix.Float) string {
	return strconv.FormatFloat(float64(n), 'g', -1, 32)
}

func (dui *WorkspaceDetailsUI) resetEffectParameter(button *document.Element) {
	dui.changeParameter(button.Parent.Value(), nil)
}

func (dui *WorkspaceDetailsUI) changeParameter(row, input *document.Element) bool {
	if row.Attribute("data-motion") != "" {
		return dui.changeMotionParameter(row, input)
	}
	entity, g, ok := dui.entityDataForElement(row)
	if !ok || g.Gen.RegisterKey != effect.BindingKey() {
		return false
	}
	w := dui.workspace.Value()
	field := reflect.ValueOf(g.BoundData).Elem().FieldByName("Parameters")
	defer dui.refreshParameters(field)
	id, _ := g.FieldValueByName("Id").(content_id.Effect)
	plan, err := effects.Load(w.Host, string(id))
	if err != nil {
		slog.Warn("loading effect controls", "error", err)
		return false
	}
	overrides, _ := effect.Overrides(plan, field.String())
	name := row.Attribute("data-parameter")
	if input == nil {
		delete(overrides, name)
	} else if input.HasClass("edColorPickInput") {
		overrides[name] = input.UIPanel.Color()
	} else {
		group := input.Parent.Value()
		if len(group.Children) == 3 {
			var vec matrix.Vec3
			for j, el := range group.Children {
				n, err := strconv.ParseFloat(el.UI.ToInput().Text(), 32)
				if err != nil {
					return false
				}
				vec[j] = matrix.Float(n)
			}
			overrides[name] = vec
		} else {
			n, err := strconv.ParseFloat(input.UI.ToInput().Text(), 32)
			if err != nil {
				return false
			}
			overrides[name] = matrix.Float(n)
		}
	}
	if err := overrides.Validate(plan); err != nil {
		slog.Warn("editing effect parameter", "error", err)
		return false
	}
	return dui.commitParameters(entity, g, field, overrides)
}

func (dui *WorkspaceDetailsUI) refreshParameters(field reflect.Value) {
	if refresh := dui.TargetedElementValueReload[field]; refresh != nil {
		refresh()
	}
}

func (dui *WorkspaceDetailsUI) commitParameters(entity *editor_stage_manager.StageEntity, g *entity_data_binding.EntityDataEntry, field reflect.Value, overrides map[string]any) bool {
	w := dui.workspace.Value()
	next := ""
	if len(overrides) != 0 {
		raw, err := json.Marshal(overrides, json.Deterministic(true))
		if err != nil {
			return false
		}
		next = string(raw)
	}
	if field.String() == next {
		return true
	}
	h := &detailsDataChangeHistory{From: field.String(), To: next, ValueChangeProcedure: func(v reflect.Value) {
		field.Set(v)
		data_binding_renderer.Updated(g, weak.Make(w.Host), entity)
		dui.refreshParameters(field)
	}}
	h.Redo()
	w.ed.History().Add(h)
	return true
}
