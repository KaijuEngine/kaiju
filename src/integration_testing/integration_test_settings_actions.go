//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["settings-actions"] = testSettingsActions }

// Exercise the actual Go template and event handlers in a disposable project.
func testSettingsActions(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed.actions = editor_action.NewService()
	w := new(settings_workspace.SettingsWorkspace)
	if err := w.Initialize(ed); err != nil {
		panic(err)
	}
	w.Open()
	get := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok || !e.UI.IsActive() {
			panic("missing or hidden input control " + id)
		}
		return e.UI
	}
	click := func(id string) { get(id).ExecuteEvent(ui.EventTypeClick) }
	set := func(id, value string) { get(id).ToInput().SetText(value) }
	checkControlHelp := func(want string) {
		row, _ := w.Doc.GetElementById("bindingControlRow")
		if !strings.Contains(row.Attribute("title"), want) {
			panic("binding tooltip did not follow the input type")
		}
	}
	host.RunAfterFrames(5, func() {
		click("navInput")
		click("newInputAction")
		set("gameActionName", "Move")
		set("repeatDelay", "0.35")
		set("repeatInterval", "0.08")
		click("addKey")
		checkControlHelp("keyboard")
		get("bindingControl").ToSelect().PickOptionByLabel("d")
		click("addButton")
		checkControlHelp("button")
		get("bindingControl").ToSelect().PickOptionByLabel("right")
		click("addAxis")
		checkControlHelp("analog")
		set("bindingScale", "-1")
		set("gamepadDevice", "1")
		set("bindingDeadzone", "1")
		click("saveInputMap")
		if ed.ProjectFileSystem().Exists(pfs.InputActionsPath) {
			panic("saved invalid deadzone")
		}
		set("bindingDeadzone", "0.2")
		click("addGesture")
		checkControlHelp("touchpad")
		set("bindingScale", "2")
		get("bindingMomentum").ToSelect().PickOption(1)
		click("saveInputMap")
	})
	host.RunAfterFrames(12, func() {
		cfg, rev, err := pfs.ReadInputActions(ed.ProjectFileSystem())
		if err != nil || len(cfg) != 1 || cfg[0].Name != "Move" || cfg[0].RepeatDelay != .35 || cfg[0].RepeatInterval != .08 || len(cfg[0].Bindings) != 4 {
			panic(fmt.Sprintf("saved input configuration %+v, %v", cfg, err))
		}
		b := cfg[0].Bindings
		if b[3].Gesture != "pinch" || b[3].Scale != 2 || !b[3].Momentum {
			panic(fmt.Sprintf("bad gesture binding %+v", b[3]))
		}
		if b[0].Key != "d" || b[1].Button != "right" || b[2].Axis != "left_x" || b[2].Deadzone != .2 || b[2].Scale != -1 || b[2].Device != 1 {
			panic(fmt.Sprintf("saved bindings %+v", b))
		}
		takeScreenshotToFile(host, "integration_test_settings_actions.png")
		click("removeBinding")
		click("newInputAction")
		click("removeAction")
		click("reloadInputMap")
		get("gameBindings").ToSelect().PickOption(3)
		if get("bindingControl").ToSelect().Value() != "pinch" || get("bindingMomentum").ToSelect().Value() != "on" {
			panic("gesture did not reopen")
		}
		set("bindingScale", "3")
		click("saveInputMap")
		click("reloadInputMap")
		get("gameBindings").ToSelect().PickOption(3)
		if get("bindingScale").ToInput().Text() != "3" {
			panic("failed to reopen edited scale")
		}
		set("bindingScale", "2")
		click("saveInputMap")
		click("reloadInputMap")
		cfg, rev, err = pfs.ReadInputActions(ed.ProjectFileSystem())
		if err != nil || cfg[0].Bindings[3].Scale != 2 {
			panic("failed to restore gesture")
		}
		get("gameBindings").ToSelect().PickOption(2)
		if get("bindingDeadzone").ToInput().Text() != "0.2" {
			panic("failed to restore saved bindings")
		}
		cfg[0].Name = "ChangedExternally"
		if _, err := pfs.SaveInputActions(ed.ProjectFileSystem(), cfg, rev); err != nil {
			panic(err)
		}
		click("saveInputMap")
		status, _ := w.Doc.GetElementById("inputStatus")
		if !strings.Contains(status.InnerLabel().Text(), "reload") {
			panic("stale settings did not require reload")
		}
		click("reloadInputMap")
		if get("gameActionName").ToInput().Text() != "ChangedExternally" {
			panic("reload failed")
		}
		ed.cleanup()
		os.Exit(0)
	})
}
