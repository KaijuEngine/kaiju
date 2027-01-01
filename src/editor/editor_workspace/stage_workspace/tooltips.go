package stage_workspace

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/rendering"
)

func (w *StageWorkspace) initTooltips() {
	t := &w.tooltips
	t.Init(&w.UiMan)
	t.Bind(w.Doc, "viewRow")
	t.BindPanel(w.detailsDoc, "identity", "field", "dataActions")
	t.BindPanel(w.hierarchyDoc, "edSearch")
	t.BindPanel(w.contentDoc, "edSearch", "shelfTitle")
	t.BindPanel(w.DisplayPanel.Document, "propertyRow")

	// Toolbar buttons have independent titles. Property rows bind only the
	// parent so moving between inputs does not restart the hover delay.
	bindTitled := func(elements []*document.Element) {
		for _, el := range elements {
			if el.Attribute("title") != "" {
				t.BindRow(el)
			}
		}
	}
	bindTitled(w.toolbar.Children)
	for _, button := range w.toolbar.Children {
		id := editor_action.ActionID(button.Attribute("data-binding"))
		if id == "" {
			continue
		}
		name, hint, _ := strings.Cut(button.Attribute("title"), " · ")
		button.UI.AddEvent(ui.EventTypeEnter, func() {
			keys := w.ed.Actions().ActiveBindings(w.ed.Settings().ActionBindings)
			text := name
			if shortcut := editor_action.ShortcutLabel(keys, id, ID); shortcut != "" {
				text += " (" + shortcut + ")"
			}
			button.SetAttribute("title", text+" · "+hint)
		})
	}
	bindTitled(w.NavigationPanel.Document.GetElementsByTagName("button"))
	bindTitled(w.NavigationPanel.Document.GetElementsByClass("navOption"))
	bindTitled(w.hierarchyDoc.GetElementsByTagName("button"))
	bindTitled(w.contentDoc.GetElementsByTagName("button"))
	for _, row := range w.contentDoc.GetElementsByClass("filterBtn") {
		if row.Attribute("id") != "tagTemplate" {
			t.BindRow(row)
		}
	}
	pin, _ := w.detailsDoc.GetElementById("pinDetails")
	t.BindRow(pin)
	for _, row := range w.DisplayPanel.Document.GetElementsByClass("row") {
		if row.Attribute("title") != "" {
			t.BindRow(row)
		} else {
			bindTitled(row.Children)
		}
	}
}

func (dui *WorkspaceDetailsUI) bindProperty(row *document.Element, help string) {
	row.SetAttribute("title", help)
	dui.workspace.Value().tooltips.BindRow(row)
}

// Project components supply their own semantics through the Go or Lua schema.
// For an undocumented field, describe the actual binding and its constraints.
func componentHelp(m *localization.Messages, g *entity_data_binding.EntityDataEntry, field component_schema.Field) string {
	help := engineFieldTip(m, g.Gen, field.Name, strings.TrimSpace(field.Tip))
	if help == "" && jointComponents[g.Gen.RegisterKey] {
		help = jointFieldHelp(m, field.Name)
	}
	if help == "" {
		target := g.Name + "." + field.Name
		switch field.Kind {
		case component_schema.Entity:
			help = m.FormatLabel("editor.stage.ui.linkHelp", "Choose or drag a Stage entity to link it to {target}. Click × to clear the link.", localization.Args{"target": target})
		case component_schema.Content:
			help = m.FormatLabel("editor.stage.ui.assetHelp", "Choose or drop a {type} asset to store its ID in {target} on this entity.", localization.Args{"type": field.ContentType, "target": target})
		case component_schema.Bool:
			help = m.FormatLabel("editor.stage.ui.boolHelp", "Set {target} to true when checked or false when unchecked on this entity.", localization.Args{"target": target})
		default:
			help = m.FormatLabel("editor.stage.ui.fieldHelp", "Set the {type} value passed to {target} on this entity.", localization.Args{"type": field.Kind, "target": target})
		}
	}
	if field.Kind == component_schema.Entity {
		help += " " + m.Label("editor.stage.ui.linkRight", "Right-click the field to select the linked entity.")
	} else if field.Kind == component_schema.Content {
		switch field.ContentType {
		case (content_database.Material{}).TypeName():
			help += " " + m.Label("editor.stage.ui.materialRight", "Right-click the field to open it in Material Studio.")
		case (content_database.Mesh{}).TypeName():
			help += " " + m.Label("editor.stage.ui.meshRight", "Right-click the field to open it in the Content browser.")
		}
	}
	if len(field.Min) > 0 && len(field.Max) > 0 {
		help = strings.TrimSuffix(help, ".") + ". " + m.FormatLabel("editor.stage.ui.limits", "Range {min} to {max}.", localization.Args{"min": string(field.Min), "max": string(field.Max)})
	}
	return help
}

func shaderPropertyHelp(m *localization.Messages, p rendering.ShaderProperty) string {
	kind := p.Type
	switch {
	case p.Boolean:
		kind = m.Label("editor.stage.ui.switchKind", "switch (0 off, 1 on)")
	case p.Color && len(p.Default) == 4:
		kind = m.Label("editor.stage.ui.rgba", "RGBA color")
	case p.Color:
		kind = m.Label("editor.stage.ui.rgb", "RGB color")
	}
	return m.FormatLabel("editor.stage.ui.shaderHelp", "Override the {type} input {name} on this entity only. The material default is {value}.", localization.Args{"type": kind, "name": fmt.Sprintf("%q", p.Label), "value": p.Default})
}
