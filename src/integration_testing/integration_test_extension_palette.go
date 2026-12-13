//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["extension-palette"] = integrationExtensionPalette }

func integrationExtensionPalette(host *engine.Host) {
	source, err := os.ReadFile("docs/examples/extensions/stairs/main.lua")
	if err != nil {
		panic(err)
	}
	root := automationEditorFixture()
	docs := map[string]*document.Document{}
	markup.InspectDocument = func(path string, doc *document.Document) {
		docs[filepath.Base(path)] = doc
	}
	ed, cleanup, err := editor.IntegrationToolEditor(host, root, editor_plugin.LuaExtension{
		ID: "org.kaiju.stairs", Name: "Stair Generator", Enabled: true, Source: string(source),
	})
	if err != nil {
		panic(err)
	}
	panels := map[string]string{"hierarchy": "hierarchyArea", "details": "detailsArea", "content": "contentArea"}
	var stage *image.RGBA
	regions := map[string]image.Rectangle{}
	check := func(want bool) {
		for name, id := range panels {
			d := docs["stage_workspace_"+name+".go.html"]
			el, ok := d.GetElementById(id)
			if !ok || el.UI.IsActive() != want {
				panic(fmt.Sprintf("expected %s active=%v", id, want))
			}
			if want {
				regions[id] = elementBoundsRectangle(host, stage.Bounds(), el.UI)
			}
		}
	}
	host.RunAfterFrames(8, func() {
		stage, err = captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		check(true)
		r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorOpenPalette})
		if !r.OK {
			panic(r.Error)
		}
	})
	host.RunAfterFrames(13, func() {
		search, _ := docs["action_palette.go.html"].GetElementById("search")
		search.UI.ToInput().SetText("Create Stairs")
	})
	host.RunAfterFrames(18, func() {
		for _, row := range docs["action_palette.go.html"].GetElementsByClass("actionEntry") {
			if row.UI.IsActive() && strings.Contains(strings.ToLower(row.Attribute("data-search")), "create stairs") {
				moveToPaintedCenter(host, row.UI)
				return
			}
		}
		panic("missing Create Stairs palette action")
	})
	host.RunAfterFrames(21, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(23, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(34, func() {
		formImage, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(formImage, "integration_test_extension_palette.png"); err != nil {
			panic(err)
		}
		d := docs["scripting_workspace.go.html"]
		if d == nil {
			panic("Scripting did not open")
		}
		form, _ := d.GetElementById("toolForm")
		if !form.UI.IsActive() {
			panic("tool form not visible")
		}
		check(false)
		// Inactive entities can still have retained native paint instances.
		// Verify the actual pixels in each former panel changed substantially.
		for id, r := range regions {
			changed := 0
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					if stage.RGBAAt(x, y) != formImage.RGBAAt(x, y) {
						changed++
					}
				}
			}
			if r.Empty() || changed < r.Dx()*r.Dy()/10 {
				panic(fmt.Sprintf("stale %s over tool form (%d pixels changed in %v)", id, changed, r))
			}
		}
		if err := ed.SelectWorkspace("stage"); err != nil {
			panic(err)
		}
	})
	host.RunAfterFrames(44, func() {
		check(true)
		markup.InspectDocument = nil
		cleanup()
		os.RemoveAll(root)
		fmt.Println("extension-palette passed")
		os.Exit(0)
	})
}
