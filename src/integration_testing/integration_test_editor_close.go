//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["editor-close"] = testEditorClose }

var requestEditorClose = func(host *engine.Host) { host.Window.RequestClose() }

func testEditorClose(host *engine.Host) {
	root := automationEditorFixture()
	var menu, screen, scripting, prompt, naming *document.Document
	previous := markup.InspectDocument
	warnings := 0
	markup.InspectDocument = func(path string, doc *document.Document) {
		switch {
		case strings.HasSuffix(path, "/menu_bar.go.html"):
			menu = doc
		case strings.HasSuffix(path, "/ui_workspace.go.html"):
			screen = doc
		case strings.HasSuffix(path, "/scripting_workspace.go.html"):
			scripting = doc
		case strings.HasSuffix(path, "/confirm_prompt.go.html"):
			prompt = doc
			warnings++
		case strings.HasSuffix(path, "/input_prompt.go.html"):
			naming = doc
		}
	}
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	ed, cleanup, err := editor.IntegrationCloseEditor(host, root)
	must(err)
	sm := ed.StageView().Manager()
	element := func(doc *document.Document, id string) *ui.UI {
		if doc != nil {
			if e, ok := doc.GetElementById(id); ok {
				return e.UI
			}
		}
		panic("missing editor close control: " + id)
	}
	click := func(id string) { element(prompt, id).ExecuteEvent(ui.EventTypeClick) }
	var starter string
	cleanExit := false
	host.Updater.AddUpdate(func(float64) {
		if host.Closing {
			if warnings != 3 || sm.IsNew() || cleanExit {
				panic("unexpected early editor shutdown")
			}
			cleanExit, host.Closing = true, false
		}
	})
	host.RunAfterFrames(3, func() {
		sm.AddEntity("Forest", matrix.Vec3Zero())
		must(ed.SelectWorkspace("ui"))
		source := element(screen, "source").ToTextArea()
		source.SetTextWithoutEvent(strings.Replace(source.Text(), "North station", "South station", 1))
		must(ed.SelectWorkspace("scripting"))
		lua := element(scripting, "script").ToTextArea()
		starter = lua.Text()
		lua.SetTextWithoutEvent("return 42")
		requestEditorClose(host)
		requestEditorClose(host)
	})
	host.RunAfterFrames(10, func() {
		if warnings != 1 || prompt.FocusedUI() != element(prompt, "cancel") {
			panic("expected one close warning focused on Cancel")
		}
		rows := prompt.GetElementsByClass("pendingItem")
		if len(rows) != 3 || !strings.Contains(rows[0].InnerLabel().Text(), "Stage") ||
			!strings.Contains(rows[1].InnerLabel().Text(), "UI Studio") ||
			!strings.Contains(rows[2].InnerLabel().Text(), "Script.lua") {
			panic("expected Stage, UI Studio and Lua drafts in tab order")
		}
		takeScreenshotToFile(host, "integration_test_editor_close.png")
		host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
		host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(14, func() {
		lua := element(scripting, "script").ToTextArea()
		if host.Closing || prompt.IsActive() || lua.Text() != "return 42" {
			panic("Escape did not preserve the draft")
		}
		lua.SetTextWithoutEvent(starter)
		must(ed.SelectWorkspace("stage"))
		for _, el := range menu.GetElementsByTagName("div") {
			if el.Attribute("onclick") == "clickCloseEditor" {
				el.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		panic("missing Close Editor command")
	})
	host.RunAfterFrames(19, func() {
		if warnings != 2 || len(prompt.GetElementsByClass("pendingItem")) != 2 {
			panic("menu did not check both remaining drafts")
		}
		click("confirm")
	})
	host.RunAfterFrames(23, func() {
		naming.GetElementsByClass("cancel")[0].UI.ExecuteEvent(ui.EventTypeClick)
		if host.Closing || !sm.IsNew() {
			panic("canceled naming prompt closed the editor or saved the stage")
		}
		host.Window.RequestClose()
	})
	host.RunAfterFrames(28, func() { click("confirm") })
	host.RunAfterFrames(32, func() {
		element(naming, "input").ToInput().SetTextWithoutEvent("Grove")
		naming.GetElementsByClass("confirm")[0].UI.ExecuteEvent(ui.EventTypeClick)
		if !host.Closing || sm.HasUnsavedContent() {
			panic(fmt.Sprintf("Save All did not finish, warnings=%d", warnings))
		}
		// Continue this isolated test after intercepting the authorized exit.
		host.Closing = false
		cc, err := ed.Cache().Read(sm.StageId())
		must(err)
		raw, err := ed.ProjectFileSystem().ReadFile(cc.ContentPath())
		must(err)
		stage, err := authoring.DecodeStage(raw)
		must(err)
		if len(stage.Entities) != 1 || stage.Entities[0].Name != "Forest" {
			panic("Stage did not round-trip")
		}
		raw, err = ed.ProjectFileSystem().ReadFile(element(screen, "path").ToInput().Text())
		must(err)
		if !strings.Contains(string(raw), "South station") {
			panic("UI Studio did not round-trip")
		}
		// The standalone File command must save both inactive tabs and
		// return to the editor without triggering another close prompt.
		sm.AddEntity("Stream", matrix.Vec3One())
		source := element(screen, "source").ToTextArea()
		source.SetTextWithoutEvent(strings.Replace(source.Text(), "South station", "West station", 1))
		for _, entry := range menu.GetElementsByClass("popupEntry") {
			if entry.Attribute("data-action") == "editor.saveAll" {
				entry.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		panic("missing Save All command")
	})
	host.RunAfterFrames(38, func() {
		if cleanExit || host.Closing || warnings != 3 || sm.HasUnsavedContent() {
			panic("standalone Save All did not resume editing")
		}
		cc, err := ed.Cache().Read(sm.StageId())
		must(err)
		raw, err := ed.ProjectFileSystem().ReadFile(cc.ContentPath())
		must(err)
		stage, err := authoring.DecodeStage(raw)
		must(err)
		if len(stage.Entities) != 2 || stage.Entities[1].Name != "Stream" {
			panic("Save All did not persist stage")
		}
		raw, err = ed.ProjectFileSystem().ReadFile(element(screen, "path").ToInput().Text())
		must(err)
		if !strings.Contains(string(raw), "West station") {
			panic("Save All did not persist UI")
		}
		sm.SelectEntity(sm.List()[0])
		requestEditorClose(host)
	})
	host.RunAfterFrames(44, func() {
		if !cleanExit || warnings != 3 {
			panic("selection alone should close silently")
		}
		sm.AddEntity("Discard me", matrix.Vec3One())
		requestEditorClose(host)
	})
	host.RunAfterFrames(50, func() {
		click("cancel")
		if host.Closing || !sm.HasUnsavedContent() {
			panic("Cancel should retain the pending change")
		}
		requestEditorClose(host)
	})
	host.RunAfterFrames(56, func() {
		click("discard")
		if !host.Closing || warnings != 5 {
			panic("Discard and Close did not exit")
		}
		cc, err := ed.Cache().Read(sm.StageId())
		must(err)
		raw, err := ed.ProjectFileSystem().ReadFile(cc.ContentPath())
		must(err)
		stage, err := authoring.DecodeStage(raw)
		must(err)
		if len(stage.Entities) != 2 {
			panic("discard wrote to the saved stage")
		}
		markup.InspectDocument = previous
		cleanup()
		// Windows can hold the temporary directory while background content
		// readers release their last file handles.
		for deadline := time.Now().Add(3 * time.Second); ; {
			err := os.RemoveAll(root)
			if err == nil {
				break
			}
			if time.Now().After(deadline) {
				panic(err)
			}
			runtime.GC()
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Println("editor-close passed")
		os.Exit(0)
	})
}
