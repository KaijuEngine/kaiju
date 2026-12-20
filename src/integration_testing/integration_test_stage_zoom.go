//go:build editor

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func init() { tests["stage-zoom"] = testStageZoom }

func testStageZoom(host *engine.Host) {
	editor, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	workspace := new(stage_workspace.StageWorkspace)
	if err := workspace.Initialize(editor); err != nil {
		editor.cleanup()
		panic(err)
	}
	workspace.Open()
	host.Updater.AddUpdate(workspace.Update)
	window := host.Window
	camera := editor.StageView().Camera().Camera().(*cameras.TurntableCamera)
	move := func(horizontalFraction float32) {
		width, height := float32(window.Width()), float32(window.Height())
		window.Mouse.SetPosition(width*horizontalFraction, height*0.35, width, height)
	}
	var overlay *document.Document
	var initial, closer, farther matrix.Float
	host.RunAfterFrames(10, func() { move(0.5) })
	host.RunAfterFrames(15, func() {
		initial = camera.Zoom()
		window.Mouse.SetScroll(0, 1)
	})
	host.RunAfterFrames(18, func() {
		closer = camera.Zoom()
		window.Mouse.SetScroll(0, -1)
	})
	host.RunAfterFrames(21, func() {
		farther = camera.Zoom()
		move(0.08)
	})
	host.RunAfterFrames(26, func() { window.Mouse.SetScroll(0, -1) })
	host.RunAfterFrames(29, func() {
		if closer >= initial || farther <= closer || camera.Zoom() != farther {
			editor.cleanup()
			panic(fmt.Sprintf("Stage zoom initial/in/out/over hierarchy: %g/%g/%g/%g", initial, closer, farther, camera.Zoom()))
		}
		overlay = markup.DocumentFromHTMLString(&workspace.UiMan,
			`<!DOCTYPE html><body><div id="content" style="height: 200vh"></div></body>`, "", nil, nil, nil)
	})
	host.RunAfterFrames(34, func() { move(0.5) })
	host.RunAfterFrames(38, func() { window.Mouse.SetScroll(0, -1) })
	host.RunAfterFrames(41, func() {
		body := overlay.GetElementsByTagName("body")[0].UIPanel
		if body.ScrollY() <= 0 || camera.Zoom() != farther {
			editor.cleanup()
			panic(fmt.Sprintf("expected only the overlay to scroll, got offset %g and zoom %g", body.ScrollY(), camera.Zoom()))
		}
		content, _ := overlay.GetElementById("content")
		content.UI.Hide()
	})
	host.RunAfterFrames(48, func() { window.Mouse.SetScroll(0, 1) })
	host.RunAfterFrames(51, func() {
		editor.cleanup()
		body := overlay.GetElementsByTagName("body")[0].UIPanel
		if camera.Zoom() >= farther || body.ScrollY() != 0 {
			panic(fmt.Sprintf("expected Stage zoom after hiding content, got offset %g, range %v, zoom %g", body.ScrollY(), body.MaxScroll(), camera.Zoom()))
		}
		os.Exit(0)
	})
}
