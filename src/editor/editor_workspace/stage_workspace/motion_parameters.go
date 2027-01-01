package stage_workspace

import (
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strconv"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	motion "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Resolve the clicked binding rather than the preview, which always shows
// the first Motion component. Stage overrides stay on their owning entity.
func (dui *WorkspaceDetailsUI) openMotion(e *document.Element) {
	_, entry, ok := dui.entityDataForElement(e)
	if !ok || entry.Gen.RegisterKey != motion.BindingKey() {
		return
	}
	id, _ := entry.FieldValueByName("Id").(content_id.Motion)
	dui.openMotionAsset(string(id))
}

func (dui *WorkspaceDetailsUI) openMotionAsset(id string) {
	if id == "" {
		return
	}
	ed := dui.workspace.Value().ed
	cc, err := ed.Cache().Read(id)
	if err != nil || cc.Missing || cc.Config.Type != "Motion" {
		return
	}
	if err := ed.SelectWorkspace("motion"); err != nil {
		slog.Warn("Motion FX unavailable", "error", err)
		return
	}
	if view, ok := ed.Workspace("motion"); ok {
		if opener, ok := view.(interface{ OpenAsset(string) }); ok {
			opener.OpenAsset(id)
		}
	}
}

func (w *StageWorkspace) refreshMotion(id string) {
	if string(w.detailsUI.motionPreview.config.Id) == id {
		w.detailsUI.motionPreview.close()
	}
	if !w.isOpen {
		return
	}
	selected := w.detailsUI.selection()
	if len(selected) != 1 {
		return
	}
	for _, entry := range selected[0].DataBindingsByKey(motion.BindingKey()) {
		if entry.FieldValueByName("Id") == content_id.Motion(id) {
			w.detailsUI.reload()
			return
		}
	}
}

func motionFieldHidden(g *entity_data_binding.EntityDataEntry, name string) bool {
	return (name == "Slot" || name == "Width" || name == "Height") &&
		g.Gen.RegisterKey == motion.BindingKey() && g.FieldValueByName("Output") != "texture"
}

func motionLayoutField(g *entity_data_binding.EntityDataEntry, name string) bool {
	return (name == "Id" || name == "Output") && g.Gen.RegisterKey == motion.BindingKey()
}

func motionControls(db assets.Database, id string) ([]motiondoc.Control, error) {
	raw, err := db.Read(id)
	if err != nil {
		return nil, err
	}
	d, err := motiondoc.Decode(raw)
	if err != nil {
		return nil, err
	}
	return d.Controls()
}

func (dui *WorkspaceDetailsUI) motionParameterRows(g *entity_data_binding.EntityDataEntry, template *document.Element, bindIdx int) {
	if g.Gen.RegisterKey != motion.BindingKey() {
		return
	}
	id := fmt.Sprint(g.FieldValueByName("Id"))
	if id == "" {
		return
	}
	params, err := motionControls(dui.workspace.Value().Host.AssetDatabase(), id)
	if err != nil {
		slog.Warn("loading Motion controls", "asset", id, "error", err)
		return
	}
	field := reflect.ValueOf(g.BoundData).Elem().FieldByName("Parameters")
	// Preserve obsolete keys after a source edit and let the designer
	// explicitly remove them. Never discard unrelated instance overrides.
	unmatched, _ := motion.Overrides(field.String())
	for _, p := range params {
		delete(unmatched, p.Name)
	}
	for _, name := range slices.Sorted(maps.Keys(unmatched)) {
		params = append(params, motiondoc.Control{Name: name})
	}
	if len(params) == 0 {
		return
	}
	rows := dui.doc.DuplicateElementRepeatWithoutApplyStyles(template, len(params))
	for i, p := range params {
		row := rows[i]
		row.SetAttribute("data-bindidx", strconv.Itoa(bindIdx))
		row.SetAttribute("data-parameter", p.Name)
		row.SetAttribute("data-motion", p.Type)
		for _, child := range row.Children {
			child.UI.Hide()
		}
		label := row.Children[0]
		label.UI.Show()
		label.InnerLabel().SetText(p.Name)
		help := row.UI.Host().Messages.FormatLabel("editor.stage.ui.motionHelp", "Override {type} on this entity. Reset to inherit {value} from the Motion asset.", localization.Args{"type": p.Type, "value": p.Default})
		switch p.Type {
		case "color":
			row.Children[6].UI.Show()
		case "text", "number":
			dui.showParameterInputs(row.Children[1])
		default:
			row.SetAttribute("data-motion", "obsolete")
			help = row.UI.Host().Messages.Label("editor.stage.ui.motionRemoved", "The Motion asset no longer declares this parameter. Reset to remove its override.")
		}
		row.Children[len(row.Children)-1].SetAttribute("title", row.UI.Host().Messages.Label("editor.stage.restoreMotion", "Restore Motion default"))
		dui.bindProperty(row, help)
	}
	refresh := func() {
		values, _ := motion.Overrides(field.String())
		for i, p := range params {
			row := rows[i]
			value, ok := values[p.Name]
			if !ok {
				value = p.Default
			}
			switch p.Type {
			case "color":
				color, _ := matrix.ColorFromHexString(fmt.Sprint(value))
				setColorField(row.Children[6].Children[0], color)
			case "number", "text":
				row.Children[1].Children[0].UI.ToInput().SetTextWithoutEvent(fmt.Sprint(value))
			default:
				row.UI.SetVisibility(ok)
			}
			row.Children[len(row.Children)-1].UI.SetVisibility(ok)
		}
	}
	dui.TargetedElementValueReload[field] = refresh
	refresh()
}

func (dui *WorkspaceDetailsUI) changeMotionParameter(row, input *document.Element) bool {
	entity, g, ok := dui.entityDataForElement(row)
	if !ok || g.Gen.RegisterKey != motion.BindingKey() {
		return false
	}
	field := reflect.ValueOf(g.BoundData).Elem().FieldByName("Parameters")
	defer dui.refreshParameters(field)
	values, err := motion.Overrides(field.String())
	if err != nil {
		return false
	}
	if values == nil {
		values = make(map[string]any)
	}
	name := row.Attribute("data-parameter")
	if input == nil {
		delete(values, name)
	} else {
		switch row.Attribute("data-motion") {
		case "number":
			n, err := strconv.ParseFloat(input.UI.ToInput().Text(), 64)
			if err != nil {
				return false
			}
			values[name] = n
		case "text":
			values[name] = input.UI.ToInput().Text()
		case "color":
			values[name] = input.UIPanel.Color().Hex()
		default:
			return false
		}
		id := fmt.Sprint(g.FieldValueByName("Id"))
		c, err := motiondoc.Load(dui.workspace.Value().Host.AssetDatabase(), id, values)
		if err != nil {
			slog.Warn("editing Motion parameter", "asset", id, "error", err)
			return false
		}
		c.Canvas.Close()
	}
	return dui.commitParameters(entity, g, field, values)
}
