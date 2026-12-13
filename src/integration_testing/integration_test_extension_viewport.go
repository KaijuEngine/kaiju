//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
)

func init() { tests["extension-viewport"] = integrationExtensionViewport }

func integrationExtensionViewport(host *engine.Host) {
	root := automationEditorFixture()
	const id = "org.example.viewport"
	ed, cleanup, err := editor.IntegrationToolEditor(host, root, editor_plugin.LuaExtension{
		ID: id, Name: "Viewport", Enabled: true, Source: `return kaiju.editor.tool{
			name="Place Box", ui={viewport=true}, execute=function() error("unexpected execution") end,
			onEvent=function(e)
				if e.kind=="draw" then
					return {overlay={{from=vec3(-4,0,0),to=vec3(4,0,0),color={1,0,1}}}}
				end
				assert(e.kind=="viewport" and e.x>=0 and e.y>=0 and #e.origin==3 and #e.direction==3)
				kaiju.stage.current():create("cube",{name="Place Box"})
			end
		}`,
	})
	if err != nil {
		panic(err)
	}
	view, win := ed.StageView(), host.Window
	overlayPresent := func() bool {
		_, ok := host.MeshCache().FindMesh("_editor_lua_viewport_overlay")
		return ok
	}
	host.RunAfterFrames(6, func() {
		if overlayPresent() {
			panic("unexpected viewport overlay before activation")
		}
		r := ed.Actions().Run(editor_action.Request{ID: "lua.viewport." + id})
		if !r.OK {
			panic(r.Error)
		}
	})
	host.RunAfterFrames(18, func() {
		if view.InteractiveToolLabel() != "Place Box" || !overlayPresent() {
			panic("viewport tool did not draw")
		}
		// Verify the line actually reached the framebuffer, including its
		// vertex color. Merely creating a mesh would pass a cache check.
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		pixels := 0
		if err := writeScreenshotImage(img, "integration_test_extension_viewport.png"); err != nil {
			panic(err)
		}
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				c := img.RGBAAt(x, y)
				// The viewport can be scaled and filtered by the compositor.
				if int(c.R)-int(c.G) > 35 && int(c.B)-int(c.G) > 35 {
					pixels++
				}
			}
		}
		if pixels < 16 {
			panic(fmt.Sprintf("missing magenta overlay (%d pixels)", pixels))
		}
		left, top, width, height := view.ViewportRect()
		win.Mouse.SetPosition(left+width*.5, top+height*.8, float32(win.Width()), float32(win.Height()))
	})
	host.RunAfterFrames(21, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(23, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(34, func() {
		if len(view.Manager().List()) != 1 || !overlayPresent() {
			panic("expected one viewport edit and retained overlay")
		}
		win.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(36, func() {
		win.Keyboard.SetKeyUp(hid.KeyboardKeyEscape)
		if view.InteractiveToolLabel() != "" || overlayPresent() {
			panic("Escape did not release the viewport")
		}
		r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorUndo})
		if !r.OK || len(view.Manager().List()) != 0 {
			panic("expected one undo to revert the viewport edit")
		}
		cleanup()
		os.RemoveAll(root)
		fmt.Println("extension-viewport passed")
		os.Exit(0)
	})
}
