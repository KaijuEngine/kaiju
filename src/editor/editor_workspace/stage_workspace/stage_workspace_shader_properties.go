package stage_workspace

import (
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Reuse the ordinary Shader data template. The row and controls carry the
// persistent property ID, never a position in the visible subset of fields.
func (dui *WorkspaceDetailsUI) createPropertyEntry(draw *rendering.PropertyDrawInstance) {
	var visible []rendering.ShaderProperty
	for _, p := range draw.Properties() {
		if p.Visible && p.Active {
			visible = append(visible, p)
		}
	}
	if len(visible) == 0 {
		return
	}
	group := dui.doc.DuplicateElementWithoutApplyStyles(dui.shaderInstanceDataTemplate)
	first := group.Children[1].Children[0]
	rows := []*document.Element{first}
	if len(visible) > 1 {
		rows = append(rows, dui.doc.DuplicateElementRepeatWithoutApplyStyles(first, len(visible)-1)...)
	}
	for i, p := range visible {
		row := rows[i]
		row.SetAttribute("data-property", p.ID)
		dui.bindProperty(row, shaderPropertyHelp(row.UI.Host().Messages, p))
		row.Children[0].InnerLabel().SetText(p.Label)
		for _, c := range row.Children[1:] {
			c.UI.Hide()
		}
		// Index 1 is the numeric input, 3–5 are vectors and 6 is color.
		idx := 1
		if p.Color {
			idx = 6
		} else if len(p.Default) > 1 {
			idx = len(p.Default) + 1
		}
		control := row.Children[idx]
		control.UI.Show()
		if p.Color {
			control.Children[0].SetAttribute("data-property", p.ID)
			continue
		}
		for j, child := range control.Children {
			child.SetAttribute("data-property", p.ID)
			if len(p.Default) > 1 {
				child.SetAttribute("data-inneridx", strconv.Itoa(j))
			}
			child.UI.AddEvent(ui.EventTypeBlur, func() {
				if dui.propertyInput == child {
					dui.propertyInput, dui.propertyEdit = nil, nil
				}
				// A partially typed number is allowed during editing. Restore
				// the last valid value when leaving the field.
				if dui.propertyDraw == draw {
					reloadPropertyRow(draw, row)
				}
			})
		}
	}
	reload := func() {
		for _, row := range rows {
			reloadPropertyRow(draw, row)
		}
	}
	dui.TargetedElementValueReload[reflect.ValueOf(draw)] = reload
	reload()
	dui.doc.ApplySubtreeStyles(group)
	dui.doc.SetupInputTabIndexs()
}

func reloadPropertyRow(draw *rendering.PropertyDrawInstance, row *document.Element) {
	value, ok := draw.Property(row.Attribute("data-property"))
	if !ok {
		return
	}
	if color, ok := value.(matrix.Color); ok {
		setColorField(row.Children[6].Children[0], color)
		return
	}
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Array {
		for i, input := range row.Children[v.Len()+1].Children {
			input.UI.ToInput().SetTextWithoutEvent(fmt.Sprint(v.Index(i).Interface()))
		}
	} else {
		row.Children[1].Children[0].UI.ToInput().SetTextWithoutEvent(fmt.Sprint(value))
	}
}

func propertyNumber(value any, component, text string) (any, error) {
	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || component == "" {
		return number, err
	}
	i, err := strconv.Atoi(component)
	v := reflect.ValueOf(value)
	if err != nil || v.Kind() != reflect.Array || i < 0 || i >= v.Len() {
		return nil, fmt.Errorf("invalid vector component %q", component)
	}
	next := make([]float64, v.Len())
	for j := range next {
		next[j] = v.Index(j).Float()
	}
	next[i] = number
	return next, nil
}

func (dui *WorkspaceDetailsUI) changeProperty(entity *editor_stage_manager.StageEntity, e *document.Element) bool {
	draw := dui.propertyDraw
	if draw == nil || entity.StageData.ShaderData != draw || draw.PropertyRevision() != dui.propertyRevision {
		return false
	}
	id := e.Attribute("data-property")
	from, ok := draw.Property(id)
	if !ok {
		return false
	}
	var next any
	if e.HasClass("edColorPickInput") {
		next = e.UI.ToPanel().Color()
	} else {
		var err error
		next, err = propertyNumber(from, e.Attribute("data-inneridx"), e.UI.ToInput().Text())
		if err != nil {
			return false
		}
	}
	overridden := draw.PropertyOverridden(id)
	if err := draw.SetProperty(id, next); err != nil {
		return false
	}
	to, _ := draw.Property(id)
	if reflect.DeepEqual(from, to) {
		// Formatting an unchanged input must not pin a material default.
		if !overridden {
			return draw.ResetProperty(id) == nil
		}
		return true
	}
	history := dui.workspace.Value().ed.History()
	if !overridden {
		// A nil history value restores inheritance, even when the parent
		// or the shader's authored default has changed since the edit.
		from = nil
	}
	h := &detailsDataChangeHistory{From: from, To: to}
	h.ValueChangeProcedure = func(value reflect.Value) {
		// Material, mesh or automation undo may have rebuilt the draw.
		target, ok := entity.StageData.ShaderData.(*rendering.PropertyDrawInstance)
		if !ok {
			return
		}
		var err error
		if value.IsValid() {
			err = target.SetProperty(id, value.Interface())
		} else {
			err = target.ResetProperty(id)
		}
		if err != nil {
			slog.Warn("failed to restore shader property", "property", id, "error", err)
			return
		}
		if reload := dui.TargetedElementValueReload[reflect.ValueOf(target)]; reload != nil {
			reload()
		}
		dui.propertyEdit, dui.propertyInput = nil, nil
	}
	// Keystrokes in one focused input form a single undo step.
	last, _ := history.Last()
	if dui.propertyInput == e && last == dui.propertyEdit {
		h.From = dui.propertyEdit.From
		history.AddOrReplaceLast(h)
	} else {
		history.Add(h)
	}
	if e.UI.Type() == ui.ElementTypeInput && e.UI.ToInput().IsFocused() {
		dui.propertyEdit, dui.propertyInput = h, e
	}
	return true
}
