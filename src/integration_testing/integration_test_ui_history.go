//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["ui-history"] = testUIHistory }

// Start in Stage so a stray global undo really would switch workspaces.
func testUIHistory(host *engine.Host) {
	root := automationEditorFixture()
	var menu *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(path string, doc *document.Document) {
		if strings.HasSuffix(path, "/menu_bar.go.html") {
			menu = doc
		}
	}
	ed, cleanup, err := editor.IntegrationCloseEditor(host, root)
	markup.InspectDocument = previous
	if err != nil {
		panic(err)
	}
	if err := ed.SelectWorkspace(ui_workspace.ID); err != nil {
		panic(err)
	}
	ws, _ := ed.Workspace(ui_workspace.ID)
	studio := ws.(*ui_workspace.UIWorkspace)
	control := func(id string) *ui.UI {
		e, ok := studio.Doc.GetElementById(id)
		if !ok {
			panic("missing " + id)
		}
		return e.UI
	}
	source := control("source").ToTextArea()
	initial := source.Text()
	switchEntry, _ := ed.History().Last()
	check := func(want string, undo, redo bool) {
		last, _ := ed.History().Last()
		if !studio.Doc.IsActive() || last != switchEntry || source.Text() != want ||
			control("undo").IsDisabled() == undo || control("redo").IsDisabled() == redo {
			status, _ := studio.Doc.GetElementById("status")
			panic("unexpected UI history: " + status.InnerLabel().Text())
		}
	}
	selected := func(key string) {
		e, _ := studio.Doc.GetElementById("selection")
		if !strings.HasSuffix(e.InnerLabel().Text(), "/   "+key) {
			panic("unexpected layer selection: " + e.InnerLabel().Text())
		}
	}
	next := 6
	step := func(f func()) {
		host.RunAfterFrames(next, f)
		next += 3
	}
	chord := func(key hid.KeyboardKey, shift bool) {
		mod := hid.KeyboardKeyLeftCtrl
		if runtime.GOOS == "darwin" {
			mod = hid.KeyboardKeyLeftMeta
		}
		k := &host.Window.Keyboard
		step(func() {
			k.SetKeyDown(mod)
			if shift {
				k.SetKeyDown(hid.KeyboardKeyLeftShift)
			}
			k.SetKeyDown(key)
		})
		step(func() {
			k.SetKeyUp(key)
			if shift {
				k.SetKeyUp(hid.KeyboardKeyLeftShift)
			}
			k.SetKeyUp(mod)
		})
	}
	editMenu := func(action string) {
		step(func() {
			for _, el := range menu.Elements {
				if el.Attribute("data-target") == "editPopup" {
					el.UI.ExecuteEvent(ui.EventTypeClick)
					break
				}
			}
		})
		step(func() {
			for _, el := range menu.Elements {
				if el.Attribute("data-action") == action && el.UI.IsActive() {
					el.UI.ExecuteEvent(ui.EventTypeClick)
					return
				}
			}
			panic("missing Edit command " + action)
		})
	}
	chord(hid.KeyboardKeyZ, false)
	step(func() { check(initial, false, false) })
	chord(hid.KeyboardKeyD, false)
	var duplicate string
	step(func() {
		duplicate = source.Text()
		if duplicate == initial {
			panic("duplicate failed")
		}
		check(duplicate, true, false)
	})
	chord(hid.KeyboardKeyZ, false)
	step(func() {
		check(initial, false, true)
		selected("panel")
	})
	chord(hid.KeyboardKeyY, false)
	step(func() {
		check(duplicate, true, false)
		selected("panel2")
	})
	editMenu("editor.undo")
	step(func() { check(initial, false, true) })
	editMenu("editor.redo")
	step(func() {
		check(duplicate, true, false)
		control("undo").ExecuteEvent(ui.EventTypeClick)
	})
	chord(hid.KeyboardKeyZ, true)
	step(func() {
		check(duplicate, true, false)
		control("codeMode").ExecuteEvent(ui.EventTypeClick)
	})
	step(func() {
		source.Focus()
		source.InsertText("<")
	})
	chord(hid.KeyboardKeyZ, false)
	step(func() { check(duplicate, true, true) })
	chord(hid.KeyboardKeyZ, true)
	step(func() {
		check("<"+duplicate, true, false)
		source.RemoveFocus()
		control("undo").ExecuteEvent(ui.EventTypeClick)
	})
	step(func() {
		check(duplicate, true, true)
		control("applyCode").ExecuteEvent(ui.EventTypeClick)
	})
	chord(hid.KeyboardKeyZ, false)
	changed := strings.Replace(initial, "ARRIVAL", "DEPARTURE", 1)
	step(func() {
		check(initial, false, true)
		control("codeMode").ExecuteEvent(ui.EventTypeClick)
		source.SetText(changed)
	})
	step(func() { control("applyCode").ExecuteEvent(ui.EventTypeClick) })
	step(func() {
		check(changed, true, false)
		control("save").ExecuteEvent(ui.EventTypeClick)
	})
	chord(hid.KeyboardKeyZ, false)
	step(func() {
		check(initial, false, true)
		if len(studio.UnsavedChanges()) == 0 {
			panic("undo across save should mark the document dirty")
		}
		control("redo").ExecuteEvent(ui.EventTypeClick)
	})
	step(func() {
		check(changed, true, false)
		snap, err := studio.StudioSnapshot()
		if err != nil || snap.Document.ID() == "" || len(studio.UnsavedChanges()) != 0 {
			panic("redo did not restore the saved document")
		}
		ed.Events().OnRequestOpenUI.Execute(snap.Document.ID())
	})
	step(func() {
		check(changed, false, false)
		cleanup()
		os.RemoveAll(root)
		fmt.Println("ui-history passed")
		os.Exit(0)
	})
}
