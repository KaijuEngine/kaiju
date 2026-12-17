package stage_workspace

import (
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_overlay/context_menu"
)

func (w *StageWorkspace) extensionTools() []session.ToolInfo {
	if provider, ok := w.ed.(interface{ LuaExtensionTools() []session.ToolInfo }); ok {
		return provider.LuaExtensionTools()
	}
	return nil
}

func (w *StageWorkspace) appendExtensionOptions(options []context_menu.ContextMenuOption) []context_menu.ContextMenuOption {
	for _, info := range w.extensionTools() {
		if info.UI.ContextMenu {
			id := info.ID
			options = append(options, context_menu.ContextMenuOption{
				Label: info.Label,
				Call:  func() { w.ed.Actions().OpenLuaExtension(id) },
			})
		}
	}
	return options
}

// RefreshExtensionTools replaces only the extension controls, preserving open
// property groups, focus, and any unfinished edits elsewhere in Details.
func (w *StageWorkspace) RefreshExtensionTools() {
	if menu := w.hierarchyUI.extensionMenu; menu != nil {
		menu.Close()
	}
	dui := &w.detailsUI
	if w.detailsDoc == nil || dui.extensionRows == nil {
		return
	}
	w.tooltips.Hide()
	rows := dui.extensionRows
	template := rows.Children[0]
	template.UI.Hide()
	for i := len(rows.Children) - 1; i > 0; i-- {
		dui.doc.RemoveElementWithoutApplyStyles(rows.Children[i])
	}
	for _, info := range w.extensionTools() {
		if !info.UI.Inspector {
			continue
		}
		row := dui.doc.DuplicateElementWithoutApplyStyles(template)
		row.SetAttribute("data-extension", info.ID)
		dui.bindProperty(row, "Open "+info.Label+" for the current selection ("+info.ID+").")
		row.InnerLabel().SetText(info.Label)
		row.UI.Show()
	}
	dui.doc.ApplySubtreeStyles(rows)
	dui.updateExtensionVisibility()
}

func (dui *WorkspaceDetailsUI) updateExtensionVisibility() {
	// Extension actions operate on the current selection, which can differ
	// from the entity displayed by a pinned inspector.
	dui.extensionGroup.UI.SetVisibility(dui.pinned == nil && len(dui.extensionRows.Children) > 1)
}
