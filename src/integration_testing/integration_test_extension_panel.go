//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["extension-panel"] = integrationExtensionPanel }

func integrationExtensionPanel(host *engine.Host) {
	root := automationEditorFixture()
	ext, err := editor_plugin.ReadLuaExtension("docs/examples/extensions/markers")
	if err != nil {
		panic(err)
	}
	// Use a unique project scope. The placement button makes no preference writes.
	ext.Project = root
	ed, cleanup, err := editor.IntegrationToolEditor(host, root, ext)
	if err != nil {
		panic(err)
	}
	id := "lua." + ext.ID
	var doc *document.Document
	element := func(id string) *document.Element {
		e, ok := doc.GetElementById(id)
		if !ok || !e.UI.IsActive() {
			panic("missing active panel control " + id)
		}
		return e
	}
	host.RunAfterFrames(5, func() {
		if err := ed.SelectWorkspace(id); err != nil {
			panic(err)
		}
		w, _ := ed.Workspace(id)
		doc = w.(interface{ PanelDocument() *document.Document }).PanelDocument()
	})
	host.RunAfterFrames(13, func() {
		height := element("height").UI.ToInput()
		if height.Text() != "2" {
			panic("tool default missing")
		}
		height.SetTextWithoutEvent("30")
		element("place").UI.ExecuteEvent(ui.EventTypeClick)
		if element("_panelStatus").InnerLabel().Text() == "Running…" {
			panic("accepted invalid height")
		}
		height.SetTextWithoutEvent("4")
		element("place").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(32, func() {
		objects := ed.StageView().Manager().List()
		if len(objects) != 1 || objects[0].Transform.Scale()[1] != 4 || element("_panelStatus").InnerLabel().Text() != "Placed a marker at the origin" {
			panic(fmt.Sprintf("panel edit failed (%d objects): %s", len(objects), element("_panelStatus").InnerLabel().Text()))
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_extension_panel.png"); err != nil {
			panic(err)
		}
		// A workspace switch is itself an entry in editor history.
		if result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorUndo}); !result.OK || len(ed.StageView().Manager().List()) != 0 {
			panic(fmt.Sprintf("failed to undo panel edit: %+v", result))
		}
		cleanup()
		os.RemoveAll(root)
		fmt.Println("extension-panel passed")
		os.Exit(0)
	})
}
