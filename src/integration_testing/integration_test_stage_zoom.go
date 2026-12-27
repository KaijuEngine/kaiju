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
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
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
	window.EnableScriptedInput()
	window.Navigation.Mode = func() windowing.ScrollMode { return windowing.ScrollAutomatic }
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
	host.RunAfterFrames(36, func() { window.Mouse.SetScroll(0, -1) })
	var wheelOffset float32
	host.RunAfterFrames(38, func() {
		wheelOffset = overlay.GetElementsByTagName("body")[0].UIPanel.ScrollY()
		if wheelOffset <= 0 || camera.Zoom() != farther {
			panic("wheel escaped overlay")
		}
		window.Touchpad.Push(hid.GestureEvent{ID: 1, Phase: hid.GestureBegin, Fields: hid.GesturePan | hid.GesturePosition, Position: window.Mouse.ScreenPosition(), Pan: matrix.Vec2{0, -16}}, matrix.Vec2{})
	})
	host.RunAfterFrames(39, func() {
		window.Touchpad.Push(hid.GestureEvent{ID: 1, Phase: hid.GestureUpdate, Momentum: true, Fields: hid.GesturePan, Pan: matrix.Vec2{0, -4}}, matrix.Vec2{})
	})
	host.RunAfterFrames(41, func() {
		body := overlay.GetElementsByTagName("body")[0].UIPanel
		if body.ScrollY() <= wheelOffset || camera.Zoom() != farther {
			editor.cleanup()
			panic(fmt.Sprintf("expected only the overlay to scroll, got offset %g and zoom %g", body.ScrollY(), camera.Zoom()))
		}
		content, _ := overlay.GetElementById("content")
		content.UI.Hide()
	})
	host.RunAfterFrames(45, func() { window.Touchpad.Push(hid.GestureEvent{ID: 1, Phase: hid.GestureCancel}, matrix.Vec2{}) })
	host.RunAfterFrames(48, func() {
		window.Touchpad.Push(hid.GestureEvent{ID: 2, Phase: hid.GestureBegin, Fields: hid.GesturePinch | hid.GesturePosition, Position: window.Mouse.ScreenPosition(), Scale: 1.1}, matrix.Vec2{})
	})
	var pivot matrix.Vec3
	var yaw matrix.Float
	host.RunAfterFrames(51, func() {
		body := overlay.GetElementsByTagName("body")[0].UIPanel
		if camera.Zoom() >= farther || body.ScrollY() != 0 {
			panic(fmt.Sprintf("expected Stage zoom after hiding content, got offset %g, range %v, zoom %g", body.ScrollY(), body.MaxScroll(), camera.Zoom()))
		}
		pivot = camera.LookAt()
		yaw = camera.Yaw()
		window.Touchpad.Push(hid.GestureEvent{ID: 3, Phase: hid.GestureBegin, Fields: hid.GesturePan | hid.GesturePosition, Position: window.Mouse.ScreenPosition(), Pan: matrix.Vec2{40, 0}}, matrix.Vec2{})
	})
	host.RunAfterFrames(54, func() {
		if camera.LookAt() == pivot || camera.Yaw() != yaw {
			panic("two fingers should pan, not orbit")
		}
		pivot = camera.LookAt()
		window.Touchpad.Push(hid.GestureEvent{ID: 4, Phase: hid.GestureBegin, Fields: hid.GesturePan | hid.GesturePosition, Position: window.Mouse.ScreenPosition(), Modifiers: hid.GestureModifiers{Alt: true}, Pan: matrix.Vec2{40, 0}}, matrix.Vec2{})
	})
	host.RunAfterFrames(57, func() {
		if camera.LookAt() != pivot || camera.Yaw() == yaw {
			panic("Alt slide should orbit around the pivot")
		}
		closer = camera.Zoom()
		window.Mouse.SetScroll(0, 1)
	})
	host.RunAfterFrames(60, func() {
		if camera.Zoom() >= closer {
			panic("wheel zoom failed after touchpad input")
		}
		// Start directly over Stage while the physical pointer remains over
		// the hierarchy. Combine a rightward pan with a 2x pinch.
		move(0.08)
		closer, pivot = camera.Zoom(), camera.LookAt()
	})
	touch := func(frame int, action func(int64, float32, float32, float32), left, right float32) {
		host.RunAfterFrames(frame, func() {
			width, height := float32(window.Width()), float32(window.Height())
			action(11, width*left, height*.35, height)
			action(23, width*right, height*.35, height)
		})
	}
	touch(62, window.Touch.SetDown, .45, .55)
	touch(64, window.Touch.SetMoved, .43, .63)
	host.RunAfterFrames(66, func() {
		width, height := float32(window.Width()), float32(window.Height())
		if camera.Zoom() >= closer || camera.LookAt() == pivot || window.Mouse.SX != width*.08 {
			panic(fmt.Sprintf("direct pinch and pan missed Stage: zoom %g -> %g, pivot %v -> %v, mouse %g", closer, camera.Zoom(), pivot, camera.LookAt(), window.Mouse.SX))
		}
		closer, pivot = camera.Zoom(), camera.LookAt()
		window.Touch.SetUp(11, width*.43, height*.35, height)
	})
	host.RunAfterFrames(67, func() {
		window.Touch.SetUp(23, float32(window.Width())*.63, float32(window.Height())*.35, float32(window.Height()))
	})
	host.RunAfterFrames(69, func() {
		if camera.Zoom() != closer || camera.LookAt() != pivot || window.Navigation.Owner() != nil {
			panic("lifting a finger restarted navigation")
		}
		editor.cleanup()
		os.Exit(0)
	})
}
