//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["stage-fly-focus"] = integrationTestStageFlyFocus }

func integrationTestStageFlyFocus(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) { ed.cleanup(); panic("stage-fly-focus: " + msg) }
	var search *ui.Input
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "stage_workspace_content.go.html" {
			for _, el := range doc.GetElementsByTagName("input") {
				if el.Attribute("onchange") == "inputFilter" {
					search = el.UI.ToInput()
				}
			}
		}
	}
	var stage stage_workspace.StageWorkspace
	if err := stage.Initialize(ed); err != nil {
		fail(err.Error())
	}
	markup.InspectDocument = nil
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	view, win := ed.StageView(), host.Window
	var start matrix.Vec3
	host.RunAfterFrames(10, func() {
		if search == nil || !search.Base().IsActive() {
			fail("missing content search")
		}
		search.Focus()
		search.SetText("mesh")
	})
	host.RunAfterFrames(14, func() {
		if !stage.IsFocusedOnInput() {
			fail("content search did not take focus")
		}
		left, top, w, h := view.ViewportRect()
		win.Mouse.SetPosition(left+w/2, top+h/2, float32(win.Width()), float32(win.Height()))
		win.Mouse.SetDown(hid.MouseButtonRight)
	})
	host.RunAfterFrames(15, func() {
		if search.IsFocused() || stage.IsFocusedOnInput() || !view.Camera().IsFlyCameraActive() {
			fail("first right press did not transfer focus to the camera")
		}
		start = view.Camera().Camera().Position()
		win.Keyboard.SetKeyDown(hid.KeyboardKeyW)
	})
	host.RunAfterFrames(20, func() {
		win.Keyboard.SetKeyUp(hid.KeyboardKeyW)
		win.Mouse.SetUp(hid.MouseButtonRight)
		if start == view.Camera().Camera().Position() || search.Text() != "mesh" {
			fail("W should move the camera and leave the query intact")
		}
	})
	host.RunAfterFrames(23, func() {
		if view.Camera().IsFlyCameraActive() || win.IsCursorLocked() {
			fail("camera did not release the pointer")
		}
		ed.cleanup()
		fmt.Println("stage-fly-focus passed")
		os.Exit(0)
	})
}
