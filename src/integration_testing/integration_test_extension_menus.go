//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["extension-menus"] = integrationExtensionMenus }

func integrationExtensionMenus(host *engine.Host) {
	root := automationEditorFixture()
	docs := map[string]*document.Document{}
	markup.InspectDocument = func(path string, doc *document.Document) {
		docs[filepath.Base(path)] = doc
	}
	const id = "org.example.selection"
	ed, cleanup, err := editor.IntegrationToolEditor(host, root, editor_plugin.LuaExtension{
		ID: id, Name: "Selection", Enabled: true, Source: `return kaiju.editor.tool{
			name="Selection Tool", ui={menu="Geometry",contextMenu=true,inspector=true},
			parameters={count={type="int",default=1}}, execute=function() error("unexpected execution") end
		}`,
	})
	if err != nil {
		panic(err)
	}
	element := func(doc, id string) *document.Element {
		if d := docs[doc+".go.html"]; d != nil {
			if el, ok := d.GetElementById(id); ok {
				return el
			}
		}
		panic("missing " + doc + " element " + id)
	}
	checkForm := func() {
		if !element("scripting_workspace", "toolForm").UI.IsActive() {
			panic("expected extension tool form to open")
		}
		if err := ed.SelectWorkspace("stage"); err != nil {
			panic(err)
		}
	}
	host.RunAfterFrames(6, func() {
		for _, entry := range docs["menu_bar.go.html"].GetElementsByClass("menuEntry") {
			if entry.Attribute("data-target") == "toolsPopup" {
				entry.UI.ExecuteEvent(ui.EventTypeClick)
			}
		}
		popup := element("menu_bar", "toolsPopup")
		if !popup.UI.IsActive() || len(popup.Children) != 2 || popup.Children[0].InnerLabel().Text() != "Geometry" ||
			popup.Children[1].Attribute("data-extension") != id {
			panic("expected Tools > Geometry > Selection Tool")
		}
		popup.Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	})
	var entityID string
	host.RunAfterFrames(10, func() {
		checkForm()
		r := ed.Actions().Run(editor_action.Request{ID: editor.ActionStageSpawnEntity})
		if !r.OK || len(r.SelectedEntityIDs) != 1 {
			panic(fmt.Sprintf("failed to create selected entity: %+v", r))
		}
		entityID = r.SelectedEntityIDs[0]
	})
	host.RunAfterFrames(14, func() {
		rows := element("stage_workspace_details", "extensionRows")
		if len(rows.Children) != 2 || !rows.Children[1].UI.IsActive() || rows.Children[1].InnerLabel().Text() != "Selection Tool" {
			panic("missing inspector extension button")
		}
		pin := element("stage_workspace_details", "pinDetails")
		pin.UI.ExecuteEvent(ui.EventTypeClick)
		if rows.Children[1].UI.IsActive() {
			panic("selection tool still active on a pinned inspector")
		}
		pin.UI.ExecuteEvent(ui.EventTypeClick)
		rows.Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(18, checkForm)
	host.RunAfterFrames(22, func() {
		// The row contains its children. Only its header owns the context menu.
		element("stage_workspace_hierarchy", entityID).Children[0].UI.ExecuteEvent(ui.EventTypeRightClick)
		for _, el := range element("context_menu", "window").Children {
			if el.HasClass("contextOption") && el.InnerLabel().Text() == "Selection Tool" {
				el.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		panic("missing hierarchy extension action")
	})
	host.RunAfterFrames(26, func() {
		checkForm()
		markup.InspectDocument = nil
		cleanup()
		os.RemoveAll(root)
		fmt.Println("extension-menus passed")
		os.Exit(0)
	})
}
